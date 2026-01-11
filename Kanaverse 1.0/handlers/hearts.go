package handlers

import (
	"database/sql"
	"hiragana-katakana-app/config"
	"hiragana-katakana-app/middleware"
	"hiragana-katakana-app/models"
	"hiragana-katakana-app/utils"
	"net/http"
	"strconv"
	"time"
)

// GetStudentHearts returns current hearts for student
func GetStudentHearts(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.GetUserFromContext(r)
	if !ok {
		utils.RespondWithError(w, utils.ErrUnauthorized)
		return
	}

	// Check and reset hearts if needed
	hearts := checkAndResetHearts(claims.UserID)

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Hearts retrieved successfully",
		Data: map[string]interface{}{
			"hearts":     hearts,
			"max_hearts": 5,
		},
	})
}

// checkAndResetHearts checks if hearts need reset (daily) and returns current hearts
func checkAndResetHearts(userID int) int {
	var hearts int
	var lastReset time.Time

	// Try to get existing hearts record
	err := config.DB.QueryRow(
		`SELECT hearts, last_reset FROM student_hearts WHERE user_id = $1`,
		userID,
	).Scan(&hearts, &lastReset)

	if err == sql.ErrNoRows {
		// No record exists, create one with 5 hearts
		_, err = config.DB.Exec(
			`INSERT INTO student_hearts (user_id, hearts, last_reset, updated_at) 
			VALUES ($1, 5, NOW(), NOW())`,
			userID,
		)
		if err != nil {
			utils.LogError("Create hearts record", err)
			return 5 // Default to 5 on error
		}
		return 5
	}

	if err != nil {
		utils.LogError("Get hearts", err)
		return 5 // Default to 5 on error
	}

	// Check if it's a new day (reset condition)
	now := time.Now()
	if !isSameDay(lastReset, now) {
		// Reset hearts to 5
		_, err = config.DB.Exec(
			`UPDATE student_hearts SET hearts = 5, last_reset = NOW(), updated_at = NOW() 
			WHERE user_id = $1`,
			userID,
		)
		if err != nil {
			utils.LogError("Reset hearts", err)
		}
		return 5
	}

	return hearts
}

// isSameDay checks if two times are on the same day
func isSameDay(t1, t2 time.Time) bool {
	y1, m1, d1 := t1.Date()
	y2, m2, d2 := t2.Date()
	return y1 == y2 && m1 == m2 && d1 == d2
}

// A.2: REMOVED - deductHeart is now handled inside SubmitQuiz transaction
// This ensures ACID compliance - hearts, progress, and attempts are updated atomically

// GetStudentProgress returns student's progress for all levels
func GetStudentProgress(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.GetUserFromContext(r)
	if !ok {
		utils.RespondWithError(w, utils.ErrUnauthorized)
		return
	}

	rows, err := config.DB.Query(
		`SELECT level, best_score, total_questions, percentage, completed, completed_at 
		FROM student_progress 
		WHERE user_id = $1 
		ORDER BY level::integer`,
		claims.UserID,
	)
	if err != nil {
		utils.LogError("Get student progress", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	defer rows.Close()

	progressMap := make(map[string]interface{})

	// Initialize all levels as locked (except level 1)
	for i := 1; i <= 10; i++ {
		levelStr := strconv.Itoa(i)
		progressMap[levelStr] = map[string]interface{}{
			"level":           levelStr,
			"best_score":      0,
			"total_questions": 0,
			"percentage":      0.0,
			"completed":       false,
			"locked":          i > 1, // Level 1 always unlocked
		}
	}

	// Track highest completed level
	highestCompletedLevel := 0

	// Update with actual progress from database
	for rows.Next() {
		var level string
		var bestScore, totalQuestions int
		var percentage float64
		var completed bool
		var completedAt sql.NullTime

		if err := rows.Scan(&level, &bestScore, &totalQuestions, &percentage, &completed, &completedAt); err != nil {
			utils.LogError("Progress scan", err)
			continue
		}

		progressMap[level] = map[string]interface{}{
			"level":           level,
			"best_score":      bestScore,
			"total_questions": totalQuestions,
			"percentage":      percentage,
			"completed":       completed,
			"completed_at":    completedAt,
			"locked":          false, // Has progress, so unlocked
		}

		// Track highest completed level
		if completed {
			levelInt, err := strconv.Atoi(level)
			if err == nil && levelInt > highestCompletedLevel {
				highestCompletedLevel = levelInt
			}
		}
	}

	// UNLOCK LOGIC: Unlock all levels up to (highest_completed + 1)
	for i := 1; i <= highestCompletedLevel+1 && i <= 10; i++ {
		levelStr := strconv.Itoa(i)
		if progress, ok := progressMap[levelStr].(map[string]interface{}); ok {
			progress["locked"] = false
		}
	}

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Student progress retrieved successfully",
		Data:    progressMap,
	})
}
