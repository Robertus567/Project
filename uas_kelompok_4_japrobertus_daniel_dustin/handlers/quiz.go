package handlers

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"hiragana-katakana-app/config"
	"hiragana-katakana-app/middleware"
	"hiragana-katakana-app/models"
	"hiragana-katakana-app/utils"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/mux"
	"go.uber.org/zap"
)

// B.3: Idempotency store for quiz submissions (in-memory, should be Redis in production)
var (
	idempotencyStore = make(map[string]*idempotencyRecord)
	idempotencyMutex sync.RWMutex
)

type idempotencyRecord struct {
	Response   models.SuccessResponse
	StatusCode int
	Timestamp  time.Time
}

// GetQuiz returns quiz questions for a specific level
// B.2: Added Context with Timeout
func GetQuiz(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	level := vars["level"]

	validLevels := map[string]bool{
		"1": true, "2": true, "3": true, "4": true, "5": true,
		"6": true, "7": true, "8": true, "9": true, "10": true,
	}

	if !validLevels[level] {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusBadRequest,
			"Invalid level. Must be 1, 2, 3, 4, 5, 6, 7, 8, 9, or 10",
			"INVALID_LEVEL",
		))
		return
	}

	// B.2: Create context with 5-second timeout
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	// Get timer from quiz_sets
	var timeLimit int
	err := config.DB.QueryRowContext(ctx,
		`SELECT COALESCE(time_limit_minutes, 10) 
		FROM quiz_sets 
		WHERE level = $1 AND status = 'approved' 
		LIMIT 1`,
		level,
	).Scan(&timeLimit)

	if err != nil {
		// Default 10 minutes if no quiz set found
		timeLimit = 10
	}

	// Get approved questions for the level with character_ids
	rows, err := config.DB.QueryContext(ctx,
		`SELECT id, character_id, COALESCE(character_ids, ''), question_text, correct_answer, option_a, option_b, option_c, option_d, level 
		FROM questions 
		WHERE level = $1 AND status = 'approved' 
		ORDER BY RANDOM() 
		LIMIT 10`,
		level,
	)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusRequestTimeout,
				"Request timeout while fetching quiz",
				"TIMEOUT",
			))
			return
		}
		utils.LogError("Get quiz query", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	defer rows.Close()

	var questions []models.Question
	for rows.Next() {
		var q models.Question
		if err := rows.Scan(&q.ID, &q.CharacterID, &q.CharacterIDs, &q.QuestionText, &q.CorrectAnswer,
			&q.OptionA, &q.OptionB, &q.OptionC, &q.OptionD, &q.Level); err != nil {
			utils.LogError("Question scan", err)
			continue
		}
		questions = append(questions, q)
	}

	if len(questions) == 0 {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusNotFound,
			"No questions available for this level",
			"NO_QUESTIONS",
		))
		return
	}

	// Return questions with timer info
	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Quiz retrieved successfully",
		Data: map[string]interface{}{
			"questions":          questions,
			"time_limit_minutes": timeLimit,
		},
	})
}

// SubmitQuiz handles quiz submission and calculates score with hearts system
// A.2: FIXED - Now uses TRANSACTION for ACID compliance
// B.1: Uses goroutines for concurrent answer checking
// B.2: Uses Context with Timeout
// B.3: Implements Idempotency Key mechanism
func SubmitQuiz(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.GetUserFromContext(r)
	if !ok {
		utils.RespondWithError(w, utils.ErrUnauthorized)
		return
	}

	// C.4: Structured logging
	utils.Logger.Info("SubmitQuiz called",
		zap.Int("user_id", claims.UserID),
		zap.String("username", claims.Username),
		zap.String("path", r.URL.Path),
	)

	// B.3: CHECK IDEMPOTENCY KEY
	idempotencyKey := r.Header.Get("Idempotency-Key")
	if idempotencyKey != "" {
		// Check if request already processed
		idempotencyMutex.RLock()
		if record, exists := idempotencyStore[idempotencyKey]; exists {
			idempotencyMutex.RUnlock()
			// Return cached response
			utils.RespondWithJSON(w, record.StatusCode, record.Response)
			utils.Logger.Info("Idempotent request detected - returning cached response",
				zap.String("idempotency_key", idempotencyKey),
				zap.Int("user_id", claims.UserID),
			)
			return
		}
		idempotencyMutex.RUnlock()
	}

	var req models.SubmitQuizRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondWithError(w, utils.ErrBadRequest)
		return
	}

	if len(req.Answers) == 0 {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusBadRequest,
			"No answers provided",
			"NO_ANSWERS",
		))
		return
	}

	// B.2: Create context with 15-second timeout for entire operation (increased for transaction)
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	// A.2: START TRANSACTION FOR ACID COMPLIANCE
	tx, err := config.DB.BeginTx(ctx, nil)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusRequestTimeout,
				"Request timeout during quiz submission",
				"TIMEOUT",
			))
			return
		}
		utils.Logger.Error("Failed to begin transaction for SubmitQuiz",
			zap.Error(err),
			zap.Int("user_id", claims.UserID),
		)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	defer tx.Rollback() // Auto-rollback if not committed

	// A.2: Get and lock hearts record (FOR UPDATE prevents race conditions)
	var currentHearts int
	var lastReset time.Time
	err = tx.QueryRowContext(ctx,
		`SELECT hearts, last_reset FROM student_hearts WHERE user_id = $1 FOR UPDATE`,
		claims.UserID,
	).Scan(&currentHearts, &lastReset)

	if err != nil {
		// If no hearts record exists, create one
		_, err = tx.ExecContext(ctx,
			`INSERT INTO student_hearts (user_id, hearts, last_reset, updated_at) 
			VALUES ($1, 5, NOW(), NOW())`,
			claims.UserID,
		)
		if err != nil {
			utils.Logger.Error("Failed to create hearts record",
				zap.Error(err),
				zap.Int("user_id", claims.UserID),
			)
			utils.RespondWithError(w, utils.ErrInternalServer)
			return
		}
		currentHearts = 5
		lastReset = time.Now()
	}

	// Check if hearts need reset (daily)
	now := time.Now()
	if !isSameDay(lastReset, now) {
		_, err = tx.ExecContext(ctx,
			`UPDATE student_hearts SET hearts = 5, last_reset = NOW(), updated_at = NOW() 
			WHERE user_id = $1`,
			claims.UserID,
		)
		if err != nil {
			utils.Logger.Error("Failed to reset hearts",
				zap.Error(err),
				zap.Int("user_id", claims.UserID),
			)
			utils.RespondWithError(w, utils.ErrInternalServer)
			return
		}
		currentHearts = 5
	}

	utils.Logger.Info("Current hearts before quiz",
		zap.Int("user_id", claims.UserID),
		zap.Int("hearts", currentHearts),
	)

	// B.1: Calculate score concurrently using Worker Pool pattern
	score, wrongCount := calculateScoreConcurrentlyWithTx(ctx, tx, req.Answers)

	// Check if context timed out
	if ctx.Err() == context.DeadlineExceeded {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusRequestTimeout,
			"Request timeout during quiz submission",
			"TIMEOUT",
		))
		return
	}

	// A.2: Deduct hearts within transaction
	heartsRemaining := currentHearts
	if wrongCount > 0 {
		heartsToDeduct := wrongCount
		if heartsToDeduct > currentHearts {
			heartsToDeduct = currentHearts
		}

		err = tx.QueryRowContext(ctx,
			`UPDATE student_hearts 
			SET hearts = GREATEST(hearts - $1, 0), updated_at = NOW() 
			WHERE user_id = $2 
			RETURNING hearts`,
			heartsToDeduct, claims.UserID,
		).Scan(&heartsRemaining)

		if err != nil {
			utils.Logger.Error("Failed to deduct hearts",
				zap.Error(err),
				zap.Int("user_id", claims.UserID),
				zap.Int("hearts_to_deduct", heartsToDeduct),
			)
			utils.RespondWithError(w, utils.ErrInternalServer)
			return
		}
	}

	// Calculate percentage
	percentage := float64(score) / float64(len(req.Answers)) * 100
	passed := percentage >= 60

	utils.Logger.Info("Quiz score calculated",
		zap.Int("user_id", claims.UserID),
		zap.Int("score", score),
		zap.Int("total", len(req.Answers)),
		zap.Float64("percentage", percentage),
		zap.Bool("passed", passed),
	)

	// A.2: Update student progress within transaction
	err = updateStudentProgressWithTx(ctx, tx, claims.UserID, req.Level, score, len(req.Answers))
	if err != nil {
		utils.Logger.Error("Failed to update student progress",
			zap.Error(err),
			zap.Int("user_id", claims.UserID),
			zap.String("level", req.Level),
		)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	// A.2: Save quiz attempt within transaction (only if hearts > 0 OR passed)
	if heartsRemaining > 0 || passed {
		_, err = tx.ExecContext(ctx,
			`INSERT INTO quiz_attempts (user_id, level, score, total_questions) 
			VALUES ($1, $2, $3, $4)`,
			claims.UserID, req.Level, score, len(req.Answers),
		)
		if err != nil {
			utils.Logger.Error("Failed to save quiz attempt",
				zap.Error(err),
				zap.Int("user_id", claims.UserID),
			)
			utils.RespondWithError(w, utils.ErrInternalServer)
			return
		}
	}

	// A.2: COMMIT TRANSACTION - All operations succeed or all fail
	if err := tx.Commit(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusRequestTimeout,
				"Request timeout during transaction commit",
				"TIMEOUT",
			))
			return
		}
		utils.Logger.Error("Failed to commit SubmitQuiz transaction",
			zap.Error(err),
			zap.Int("user_id", claims.UserID),
		)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	utils.Logger.Info("Quiz submitted successfully - transaction committed",
		zap.Int("user_id", claims.UserID),
		zap.String("level", req.Level),
		zap.Int("final_hearts", heartsRemaining),
	)

	// Prepare response
	responseData := map[string]interface{}{
		"score":            score,
		"total_questions":  len(req.Answers),
		"percentage":       percentage,
		"hearts_remaining": heartsRemaining,
		"hearts_deducted":  wrongCount,
		"passed":           passed,
	}

	// Check if student can continue
	if heartsRemaining == 0 && !passed {
		responseData["can_continue"] = false
		responseData["message"] = "Hearts habis! Progress tersimpan tapi kamu tidak bisa lanjut ke level berikutnya. Hearts akan reset besok."
	} else if passed {
		responseData["can_continue"] = true
		responseData["message"] = "Selamat! Kamu lulus level ini dan bisa lanjut ke level berikutnya!"
	} else {
		responseData["can_continue"] = true
		responseData["message"] = "Progress tersimpan. Coba lagi untuk mencapai nilai 60% agar bisa lanjut ke level berikutnya!"
	}

	response := models.SuccessResponse{
		Success: true,
		Message: "Quiz submitted successfully",
		Data:    responseData,
	}

	// B.3: STORE IDEMPOTENCY RESPONSE
	if idempotencyKey != "" {
		idempotencyMutex.Lock()
		idempotencyStore[idempotencyKey] = &idempotencyRecord{
			Response:   response,
			StatusCode: http.StatusOK,
			Timestamp:  time.Now(),
		}
		idempotencyMutex.Unlock()

		// Cleanup old idempotency records (older than 24 hours) in background
		go cleanupOldIdempotencyRecords()
	}

	utils.RespondWithJSON(w, http.StatusOK, response)
}

// B.1: calculateScoreConcurrentlyWithTx uses goroutines with WaitGroup for concurrent answer validation
// A.2: UPDATED - Now accepts transaction parameter
func calculateScoreConcurrentlyWithTx(ctx context.Context, tx *sql.Tx, answers []models.QuizAnswer) (int, int) {
	var wg sync.WaitGroup
	var mu sync.Mutex

	score := 0
	wrongCount := 0

	// Worker pool for answer checking
	for _, answer := range answers {
		wg.Add(1)
		go func(ans models.QuizAnswer) {
			defer wg.Done()

			var correctAnswer string
			err := tx.QueryRowContext(ctx,
				`SELECT correct_answer FROM questions WHERE id = $1`,
				ans.QuestionID,
			).Scan(&correctAnswer)

			if err == nil {
				mu.Lock()
				if ans.Answer == correctAnswer {
					score++
				} else {
					wrongCount++
				}
				mu.Unlock()
			} else {
				// Log error but don't fail entire submission
				utils.Logger.Warn("Failed to validate answer",
					zap.Error(err),
					zap.Int("question_id", ans.QuestionID),
				)
			}
		}(answer)
	}

	wg.Wait()
	return score, wrongCount
}

// A.2: updateStudentProgressWithTx - NEW function that uses transaction
func updateStudentProgressWithTx(ctx context.Context, tx *sql.Tx, userID int, level string, score, totalQuestions int) error {
	percentage := float64(score) / float64(totalQuestions) * 100
	completed := percentage >= 60.0

	var completedAt *time.Time
	if completed {
		now := time.Now()
		completedAt = &now
	}

	// Check if progress exists
	var exists bool
	err := tx.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM student_progress WHERE user_id = $1 AND level = $2)`,
		userID, level,
	).Scan(&exists)

	if err != nil {
		return err
	}

	if exists {
		// Update only if new score is better or level is now completed
		if completedAt != nil {
			_, err = tx.ExecContext(ctx,
				`UPDATE student_progress 
				SET best_score = GREATEST(best_score, $3),
					total_questions = $4,
					percentage = GREATEST(percentage, $5),
					completed = completed OR $6,
					completed_at = CASE WHEN completed = false AND $6 = true THEN $7 ELSE completed_at END,
					updated_at = NOW()
				WHERE user_id = $1 AND level = $2`,
				userID, level, score, totalQuestions, percentage, completed, completedAt,
			)
		} else {
			_, err = tx.ExecContext(ctx,
				`UPDATE student_progress 
				SET best_score = GREATEST(best_score, $3),
					total_questions = $4,
					percentage = GREATEST(percentage, $5),
					completed = completed OR $6,
					updated_at = NOW()
				WHERE user_id = $1 AND level = $2`,
				userID, level, score, totalQuestions, percentage, completed,
			)
		}
	} else {
		// Insert new progress
		if completedAt != nil {
			_, err = tx.ExecContext(ctx,
				`INSERT INTO student_progress (user_id, level, best_score, total_questions, percentage, completed, completed_at, updated_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())`,
				userID, level, score, totalQuestions, percentage, completed, completedAt,
			)
		} else {
			_, err = tx.ExecContext(ctx,
				`INSERT INTO student_progress (user_id, level, best_score, total_questions, percentage, completed, updated_at)
				VALUES ($1, $2, $3, $4, $5, $6, NOW())`,
				userID, level, score, totalQuestions, percentage, completed,
			)
		}
	}

	return err
}

// B.3: cleanupOldIdempotencyRecords removes expired idempotency records
func cleanupOldIdempotencyRecords() {
	idempotencyMutex.Lock()
	defer idempotencyMutex.Unlock()

	cutoff := time.Now().Add(-24 * time.Hour)
	for key, record := range idempotencyStore {
		if record.Timestamp.Before(cutoff) {
			delete(idempotencyStore, key)
		}
	}
}

// B.3: GenerateIdempotencyKey generates idempotency key from request data
func GenerateIdempotencyKey(userID int, level string, answers []models.QuizAnswer) string {
	data := ""
	data += "user:" + formatInt(userID)
	data += "level:" + level
	for _, ans := range answers {
		data += "q" + formatInt(ans.QuestionID) + ":" + ans.Answer
	}

	hash := sha256.Sum256([]byte(data))
	return hex.EncodeToString(hash[:])
}

func formatInt(n int) string {
	if n == 0 {
		return "0"
	}

	s := ""
	neg := false
	if n < 0 {
		neg = true
		n = -n
	}

	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}

	if neg {
		s = "-" + s
	}

	return s
}

// GetContributorQuestions returns questions created by the contributor
// B.2: Added Context with Timeout
func GetContributorQuestions(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.GetUserFromContext(r)
	if !ok {
		utils.RespondWithError(w, utils.ErrUnauthorized)
		return
	}

	// B.2: Create context with timeout
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	rows, err := config.DB.QueryContext(ctx,
		`SELECT id, character_id, question_text, correct_answer, option_a, option_b, option_c, option_d, 
		level, status, created_at, updated_at 
		FROM questions 
		WHERE contributor_id = $1 
		ORDER BY created_at DESC`,
		claims.UserID,
	)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusRequestTimeout,
				"Request timeout",
				"TIMEOUT",
			))
			return
		}
		utils.LogError("Get contributor questions", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	defer rows.Close()

	var questions []models.Question
	for rows.Next() {
		var q models.Question
		if err := rows.Scan(&q.ID, &q.CharacterID, &q.QuestionText, &q.CorrectAnswer,
			&q.OptionA, &q.OptionB, &q.OptionC, &q.OptionD, &q.Level, &q.Status,
			&q.CreatedAt, &q.UpdatedAt); err != nil {
			utils.LogError("Question scan", err)
			continue
		}
		questions = append(questions, q)
	}

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Questions retrieved successfully",
		Data:    questions,
	})
}

// CreateQuestion creates a new question
func CreateQuestion(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.GetUserFromContext(r)
	if !ok {
		utils.RespondWithError(w, utils.ErrUnauthorized)
		return
	}

	var req models.CreateQuestionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondWithError(w, utils.ErrBadRequest)
		return
	}

	// Validate input
	if req.QuestionText == "" || req.CorrectAnswer == "" {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusBadRequest,
			"Question text and correct answer are required",
			"VALIDATION_ERROR",
		))
		return
	}

	// B.2: Add context with timeout
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	var questionID int
	err := config.DB.QueryRowContext(ctx,
		`INSERT INTO questions (character_id, question_text, correct_answer, option_a, option_b, option_c, option_d, level, contributor_id, status) 
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'draft') 
		RETURNING id`,
		req.CharacterID, req.QuestionText, req.CorrectAnswer, req.OptionA, req.OptionB, req.OptionC, req.OptionD, req.Level, claims.UserID,
	).Scan(&questionID)

	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusRequestTimeout,
				"Request timeout",
				"TIMEOUT",
			))
			return
		}
		utils.LogError("Create question", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	utils.RespondWithJSON(w, http.StatusCreated, models.SuccessResponse{
		Success: true,
		Message: "Question created successfully",
		Data:    map[string]int{"question_id": questionID},
	})
}

// UpdateQuestion updates an existing question
func UpdateQuestion(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.GetUserFromContext(r)
	if !ok {
		utils.RespondWithError(w, utils.ErrUnauthorized)
		return
	}

	vars := mux.Vars(r)
	questionID := vars["id"]

	var req models.CreateQuestionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondWithError(w, utils.ErrBadRequest)
		return
	}

	// B.2: Add context with timeout
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	result, err := config.DB.ExecContext(ctx,
		`UPDATE questions 
		SET question_text = $1, correct_answer = $2, option_a = $3, option_b = $4, option_c = $5, option_d = $6, level = $7, updated_at = NOW() 
		WHERE id = $8 AND contributor_id = $9`,
		req.QuestionText, req.CorrectAnswer, req.OptionA, req.OptionB, req.OptionC, req.OptionD, req.Level, questionID, claims.UserID,
	)

	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusRequestTimeout,
				"Request timeout",
				"TIMEOUT",
			))
			return
		}
		utils.LogError("Update question", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		utils.RespondWithError(w, utils.ErrNotFound)
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Question updated successfully",
	})
}

// DeleteQuestion deletes a question
func DeleteQuestion(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.GetUserFromContext(r)
	if !ok {
		utils.RespondWithError(w, utils.ErrUnauthorized)
		return
	}

	vars := mux.Vars(r)
	questionID := vars["id"]

	// B.2: Add context with timeout
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	result, err := config.DB.ExecContext(ctx,
		`DELETE FROM questions WHERE id = $1 AND contributor_id = $2`,
		questionID, claims.UserID,
	)

	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusRequestTimeout,
				"Request timeout",
				"TIMEOUT",
			))
			return
		}
		utils.LogError("Delete question", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		utils.RespondWithError(w, utils.ErrNotFound)
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Question deleted successfully",
	})
}

// SubmitQuestionForApproval submits question to moderator
func SubmitQuestionForApproval(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.GetUserFromContext(r)
	if !ok {
		utils.RespondWithError(w, utils.ErrUnauthorized)
		return
	}

	vars := mux.Vars(r)
	questionID := vars["id"]

	// B.2: Add context with timeout
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	result, err := config.DB.ExecContext(ctx,
		`UPDATE questions SET status = 'pending', updated_at = NOW() 
		WHERE id = $1 AND contributor_id = $2 AND status = 'draft'`,
		questionID, claims.UserID,
	)

	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusRequestTimeout,
				"Request timeout",
				"TIMEOUT",
			))
			return
		}
		utils.LogError("Submit question for approval", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusBadRequest,
			"Question not found or already submitted",
			"CANNOT_SUBMIT",
		))
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Question submitted for approval",
	})
}
