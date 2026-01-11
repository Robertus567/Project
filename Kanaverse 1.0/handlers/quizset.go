package handlers

import (
	"database/sql"
	"encoding/json"
	"hiragana-katakana-app/config"
	"hiragana-katakana-app/middleware"
	"hiragana-katakana-app/models"
	"hiragana-katakana-app/utils"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"
	"go.uber.org/zap"
)

func GetContributorQuizSets(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.GetUserFromContext(r)
	if !ok {
		utils.RespondWithError(w, utils.ErrUnauthorized)
		return
	}

	// C.4: Structured logging with context
	utils.Logger.Info("GetContributorQuizSets called",
		zap.Int("user_id", claims.UserID),
		zap.String("username", claims.Username),
		zap.String("method", r.Method),
		zap.String("path", r.URL.Path),
	)

	rows, err := config.DB.Query(
		`SELECT qs.id, qs.title, 
		COALESCE(qs.description, '') as description, 
		qs.level, qs.status, 
		COALESCE(qs.time_limit_minutes, 10) as time_limit_minutes,
		qs.created_at, qs.updated_at
		FROM quiz_sets qs
		WHERE qs.contributor_id = $1
		ORDER BY qs.created_at DESC`,
		claims.UserID,
	)
	if err != nil {
		// C.4: Structured error logging
		utils.Logger.Error("Failed to query contributor quiz sets",
			zap.Error(err),
			zap.Int("user_id", claims.UserID),
			zap.String("path", r.URL.Path),
		)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	defer rows.Close()

	quizSets := []map[string]interface{}{}
	for rows.Next() {
		var id, timeLimit int
		var title, description, level, status string
		var createdAt, updatedAt interface{}

		if err := rows.Scan(&id, &title, &description, &level, &status, &timeLimit, &createdAt, &updatedAt); err != nil {
			utils.Logger.Error("Failed to scan quiz set row",
				zap.Error(err),
				zap.Int("user_id", claims.UserID),
			)
			continue
		}

		var questionCount int
		err := config.DB.QueryRow(
			`SELECT COUNT(*) FROM questions WHERE quiz_set_id = $1`,
			id,
		).Scan(&questionCount)
		if err != nil {
			utils.Logger.Warn("Failed to count questions for quiz set",
				zap.Error(err),
				zap.Int("quiz_set_id", id),
			)
			questionCount = 0
		}

		quizSetData := map[string]interface{}{
			"id":                 id,
			"title":              title,
			"description":        description,
			"level":              level,
			"status":             status,
			"time_limit_minutes": timeLimit,
			"created_at":         createdAt,
			"updated_at":         updatedAt,
			"question_count":     questionCount,
		}
		quizSets = append(quizSets, quizSetData)
	}

	utils.Logger.Info("Quiz sets retrieved successfully",
		zap.Int("user_id", claims.UserID),
		zap.Int("count", len(quizSets)),
	)

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Quiz sets retrieved successfully",
		Data:    quizSets,
	})
}

func CreateQuizSet(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.GetUserFromContext(r)
	if !ok {
		utils.RespondWithError(w, utils.ErrUnauthorized)
		return
	}

	var req models.CreateQuizSetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.Logger.Error("Failed to decode CreateQuizSet request",
			zap.Error(err),
			zap.Int("user_id", claims.UserID),
			zap.String("path", r.URL.Path),
		)
		utils.RespondWithError(w, utils.ErrBadRequest)
		return
	}

	utils.Logger.Info("Creating quiz set",
		zap.Int("user_id", claims.UserID),
		zap.String("title", req.Title),
		zap.String("level", req.Level),
		zap.Int("time_limit", req.TimeLimitMinutes),
		zap.Int("question_count", len(req.Questions)),
	)

	if req.Title == "" || len(req.Questions) == 0 {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusBadRequest,
			"Title and at least one question are required",
			"VALIDATION_ERROR",
		))
		return
	}

	if len(req.Questions) > 50 {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusBadRequest,
			"Maximum 50 questions per quiz set",
			"TOO_MANY_QUESTIONS",
		))
		return
	}

	if req.TimeLimitMinutes <= 0 {
		req.TimeLimitMinutes = 10
	}

	validLevels := map[string]bool{
		"1": true, "2": true, "3": true, "4": true, "5": true,
		"6": true, "7": true, "8": true, "9": true, "10": true,
	}
	if !validLevels[req.Level] {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusBadRequest,
			"Level must be between 1 and 10",
			"INVALID_LEVEL",
		))
		return
	}

	tx, err := config.DB.Begin()
	if err != nil {
		utils.Logger.Error("Failed to begin transaction for CreateQuizSet",
			zap.Error(err),
			zap.Int("user_id", claims.UserID),
		)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	defer tx.Rollback()

	var quizSetID int
	err = tx.QueryRow(
		`INSERT INTO quiz_sets (title, description, level, time_limit_minutes, contributor_id, status) 
		VALUES ($1, $2, $3, $4, $5, 'draft') 
		RETURNING id`,
		req.Title, req.Description, req.Level, req.TimeLimitMinutes, claims.UserID,
	).Scan(&quizSetID)

	if err != nil {
		utils.Logger.Error("Failed to insert quiz set",
			zap.Error(err),
			zap.Int("user_id", claims.UserID),
			zap.String("title", req.Title),
		)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	utils.Logger.Info("Quiz set created",
		zap.Int("quiz_set_id", quizSetID),
		zap.Int("user_id", claims.UserID),
	)

	insertedCount := 0
	for i, question := range req.Questions {
		charIDs := question.CharacterIDs
		if charIDs == "" && question.CharacterID > 0 {
			charIDs = strconv.Itoa(question.CharacterID)
		}

		firstCharID := question.CharacterID
		if firstCharID == 0 && charIDs != "" {
			ids := charIDs
			if len(ids) > 0 {
				firstIDStr := ids
				for idx := 0; idx < len(ids); idx++ {
					if ids[idx] == ',' {
						firstIDStr = ids[:idx]
						break
					}
				}
				if id, err := strconv.Atoi(firstIDStr); err == nil {
					firstCharID = id
				}
			}
		}

		var qID int
		err := tx.QueryRow(
			`INSERT INTO questions (quiz_set_id, character_id, character_ids, question_text, correct_answer, 
			option_a, option_b, option_c, option_d, level, contributor_id, status) 
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, 'draft') 
			RETURNING id`,
			quizSetID, firstCharID, charIDs, question.QuestionText, question.CorrectAnswer,
			question.OptionA, question.OptionB, question.OptionC, question.OptionD,
			req.Level, claims.UserID,
		).Scan(&qID)

		if err != nil {
			utils.Logger.Error("Failed to insert question in quiz set",
				zap.Error(err),
				zap.Int("quiz_set_id", quizSetID),
				zap.Int("question_index", i+1),
			)
			utils.RespondWithError(w, utils.ErrInternalServer)
			return
		}
		insertedCount++

		utils.Logger.Debug("Question inserted",
			zap.Int("question_id", qID),
			zap.Int("quiz_set_id", quizSetID),
			zap.String("character_ids", charIDs),
		)
	}

	if err := tx.Commit(); err != nil {
		utils.Logger.Error("Failed to commit CreateQuizSet transaction",
			zap.Error(err),
			zap.Int("quiz_set_id", quizSetID),
		)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	utils.Logger.Info("Quiz set created successfully",
		zap.Int("quiz_set_id", quizSetID),
		zap.Int("questions_created", insertedCount),
		zap.Int("user_id", claims.UserID),
	)

	utils.RespondWithJSON(w, http.StatusCreated, models.SuccessResponse{
		Success: true,
		Message: "Quiz set created successfully",
		Data: map[string]interface{}{
			"quiz_set_id":       quizSetID,
			"questions_created": insertedCount,
		},
	})
}

func GetQuizSetDetails(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.GetUserFromContext(r)
	if !ok {
		utils.RespondWithError(w, utils.ErrUnauthorized)
		return
	}

	vars := mux.Vars(r)
	quizSetID := vars["id"]

	utils.Logger.Info("GetQuizSetDetails called",
		zap.String("quiz_set_id", quizSetID),
		zap.Int("user_id", claims.UserID),
		zap.String("path", r.URL.Path),
	)

	var qs models.QuizSet
	var description sql.NullString
	err := config.DB.QueryRow(
		`SELECT id, title, description, level, time_limit_minutes, status, contributor_id, created_at, updated_at
		FROM quiz_sets WHERE id = $1 AND contributor_id = $2`,
		quizSetID, claims.UserID,
	).Scan(&qs.ID, &qs.Title, &description, &qs.Level, &qs.TimeLimitMinutes, &qs.Status,
		&qs.ContributorID, &qs.CreatedAt, &qs.UpdatedAt)

	if err == sql.ErrNoRows {
		utils.Logger.Warn("Quiz set not found",
			zap.String("quiz_set_id", quizSetID),
			zap.Int("user_id", claims.UserID),
		)
		utils.RespondWithError(w, utils.ErrNotFound)
		return
	}
	if err != nil {
		utils.Logger.Error("Failed to get quiz set details",
			zap.Error(err),
			zap.String("quiz_set_id", quizSetID),
			zap.Int("user_id", claims.UserID),
		)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	if description.Valid {
		qs.Description = description.String
	}

	rows, err := config.DB.Query(
		`SELECT id, character_id, COALESCE(character_ids, ''), question_text, correct_answer, option_a, option_b, option_c, option_d
		FROM questions WHERE quiz_set_id = $1 ORDER BY id`,
		quizSetID,
	)
	if err != nil {
		utils.Logger.Error("Failed to get quiz set questions",
			zap.Error(err),
			zap.String("quiz_set_id", quizSetID),
		)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	defer rows.Close()

	questions := []models.Question{}
	for rows.Next() {
		var q models.Question
		if err := rows.Scan(&q.ID, &q.CharacterID, &q.CharacterIDs, &q.QuestionText, &q.CorrectAnswer,
			&q.OptionA, &q.OptionB, &q.OptionC, &q.OptionD); err != nil {
			utils.Logger.Error("Failed to scan question",
				zap.Error(err),
				zap.String("quiz_set_id", quizSetID),
			)
			continue
		}
		questions = append(questions, q)
	}

	qs.Questions = questions

	utils.Logger.Info("Quiz set details retrieved",
		zap.String("quiz_set_id", quizSetID),
		zap.Int("question_count", len(questions)),
	)

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Quiz set details retrieved successfully",
		Data:    qs,
	})
}

func DeleteQuizSet(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.GetUserFromContext(r)
	if !ok {
		utils.RespondWithError(w, utils.ErrUnauthorized)
		return
	}

	vars := mux.Vars(r)
	quizSetID := vars["id"]

	utils.Logger.Info("Deleting quiz set",
		zap.String("quiz_set_id", quizSetID),
		zap.Int("user_id", claims.UserID),
	)

	result, err := config.DB.Exec(
		`DELETE FROM quiz_sets WHERE id = $1 AND contributor_id = $2`,
		quizSetID, claims.UserID,
	)

	if err != nil {
		utils.Logger.Error("Failed to delete quiz set",
			zap.Error(err),
			zap.String("quiz_set_id", quizSetID),
			zap.Int("user_id", claims.UserID),
		)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		utils.Logger.Warn("Quiz set not found or not owned by user",
			zap.String("quiz_set_id", quizSetID),
			zap.Int("user_id", claims.UserID),
		)
		utils.RespondWithError(w, utils.ErrNotFound)
		return
	}

	utils.Logger.Info("Quiz set deleted successfully",
		zap.String("quiz_set_id", quizSetID),
		zap.Int("user_id", claims.UserID),
	)

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Quiz set deleted successfully",
	})
}

func SubmitQuizSetForApproval(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.GetUserFromContext(r)
	if !ok {
		utils.RespondWithError(w, utils.ErrUnauthorized)
		return
	}

	vars := mux.Vars(r)
	quizSetID := vars["id"]

	utils.Logger.Info("Submitting quiz set for approval",
		zap.String("quiz_set_id", quizSetID),
		zap.Int("user_id", claims.UserID),
	)

	tx, err := config.DB.Begin()
	if err != nil {
		utils.Logger.Error("Failed to begin transaction for SubmitQuizSet",
			zap.Error(err),
			zap.String("quiz_set_id", quizSetID),
		)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	defer tx.Rollback()

	result, err := tx.Exec(
		`UPDATE quiz_sets SET status = 'pending', updated_at = NOW() 
		WHERE id = $1 AND contributor_id = $2 AND status = 'draft'`,
		quizSetID, claims.UserID,
	)

	if err != nil {
		utils.Logger.Error("Failed to update quiz set status to pending",
			zap.Error(err),
			zap.String("quiz_set_id", quizSetID),
		)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		utils.Logger.Warn("Quiz set not found or already submitted",
			zap.String("quiz_set_id", quizSetID),
			zap.Int("user_id", claims.UserID),
		)
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusBadRequest,
			"Quiz set not found or already submitted",
			"CANNOT_SUBMIT",
		))
		return
	}

	_, err = tx.Exec(
		`UPDATE questions SET status = 'pending', updated_at = NOW() 
		WHERE quiz_set_id = $1`,
		quizSetID,
	)

	if err != nil {
		utils.Logger.Error("Failed to update questions status to pending",
			zap.Error(err),
			zap.String("quiz_set_id", quizSetID),
		)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	if err := tx.Commit(); err != nil {
		utils.Logger.Error("Failed to commit SubmitQuizSet transaction",
			zap.Error(err),
			zap.String("quiz_set_id", quizSetID),
		)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	utils.Logger.Info("Quiz set submitted for approval successfully",
		zap.String("quiz_set_id", quizSetID),
		zap.Int("user_id", claims.UserID),
	)

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Quiz set submitted for approval",
	})
}
