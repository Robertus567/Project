package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"hiragana-katakana-app/config"
	"hiragana-katakana-app/models"
	"hiragana-katakana-app/utils"
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/mux"
)

// GetAllUsers returns all users with PAGINATION, FILTERING, SORTING
// B.2: Added Context with Timeout
func GetAllUsers(w http.ResponseWriter, r *http.Request) {
	// B.2: Create context with 10-second timeout
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	// Parse query parameters
	query := r.URL.Query()

	// Pagination
	page, _ := strconv.Atoi(query.Get("page"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(query.Get("limit"))
	if limit < 1 || limit > 100 {
		limit = 10
	}
	offset := (page - 1) * limit

	// Filtering
	roleFilter := query.Get("role")
	searchQuery := query.Get("search")

	// Sorting
	sortBy := query.Get("sort_by")
	if sortBy == "" {
		sortBy = "created_at"
	}
	sortOrder := query.Get("sort_order")
	if sortOrder != "asc" && sortOrder != "desc" {
		sortOrder = "desc"
	}

	// Build dynamic SQL query
	baseQuery := `SELECT id, username, email, role, created_at, updated_at FROM users WHERE 1=1`
	countQuery := `SELECT COUNT(*) FROM users WHERE 1=1`
	args := []interface{}{}
	argCount := 1

	// Add filters
	if roleFilter != "" {
		baseQuery += fmt.Sprintf(` AND role = $%d`, argCount)
		countQuery += fmt.Sprintf(` AND role = $%d`, argCount)
		args = append(args, roleFilter)
		argCount++
	}

	if searchQuery != "" {
		baseQuery += fmt.Sprintf(` AND (username ILIKE $%d OR email ILIKE $%d)`, argCount, argCount)
		countQuery += fmt.Sprintf(` AND (username ILIKE $%d OR email ILIKE $%d)`, argCount, argCount)
		args = append(args, "%"+searchQuery+"%")
		argCount++
	}

	// Get total count with context
	var totalCount int
	err := config.DB.QueryRowContext(ctx, countQuery, args...).Scan(&totalCount)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusRequestTimeout,
				"Request timeout",
				"TIMEOUT",
			))
			return
		}
		utils.LogError("Count users", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	// Add sorting and pagination
	baseQuery += fmt.Sprintf(` ORDER BY %s %s LIMIT $%d OFFSET $%d`, sortBy, sortOrder, argCount, argCount+1)
	args = append(args, limit, offset)

	rows, err := config.DB.QueryContext(ctx, baseQuery, args...)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusRequestTimeout,
				"Request timeout",
				"TIMEOUT",
			))
			return
		}
		utils.LogError("Get all users query", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	defer rows.Close()

	users := []models.User{}
	for rows.Next() {
		var user models.User
		if err := rows.Scan(&user.ID, &user.Username, &user.Email, &user.Role, &user.CreatedAt, &user.UpdatedAt); err != nil {
			utils.LogError("User scan", err)
			continue
		}
		users = append(users, user)
	}

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Users retrieved successfully",
		Data: map[string]interface{}{
			"users":       users,
			"total":       totalCount,
			"page":        page,
			"limit":       limit,
			"total_pages": (totalCount + limit - 1) / limit,
		},
	})
}

// UpdateUser updates user information (moderator only)
// B.2: Added Context with Timeout
func UpdateUser(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	userID := vars["id"]

	var req models.UpdateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondWithError(w, utils.ErrBadRequest)
		return
	}

	// B.2: Create context with 5-second timeout
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	// Build dynamic update query
	query := `UPDATE users SET updated_at = NOW()`
	args := []interface{}{}
	argCount := 1

	if req.Username != "" {
		query += fmt.Sprintf(`, username = $%d`, argCount)
		args = append(args, req.Username)
		argCount++
	}
	if req.Email != "" {
		query += fmt.Sprintf(`, email = $%d`, argCount)
		args = append(args, req.Email)
		argCount++
	}
	if req.Role != "" {
		if req.Role != "student" && req.Role != "contributor" && req.Role != "moderator" {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusBadRequest,
				"Invalid role",
				"INVALID_ROLE",
			))
			return
		}
		query += fmt.Sprintf(`, role = $%d`, argCount)
		args = append(args, req.Role)
		argCount++
	}

	query += fmt.Sprintf(` WHERE id = $%d`, argCount)
	args = append(args, userID)

	result, err := config.DB.ExecContext(ctx, query, args...)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusRequestTimeout,
				"Request timeout",
				"TIMEOUT",
			))
			return
		}
		utils.LogError("Update user", err)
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
		Message: "User updated successfully",
	})
}

// DeleteUser deletes a user (moderator only)
// B.2: Added Context with Timeout
func DeleteUser(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	userID := vars["id"]

	// B.2: Create context with 5-second timeout
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	result, err := config.DB.ExecContext(ctx, `DELETE FROM users WHERE id = $1`, userID)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusRequestTimeout,
				"Request timeout",
				"TIMEOUT",
			))
			return
		}
		utils.LogError("Delete user", err)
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
		Message: "User deleted successfully",
	})
}

// ResetLeaderboardByLevel resets leaderboard for a specific level
// B.2: Added Context with Timeout
func ResetLeaderboardByLevel(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	level := vars["level"]

	validLevels := map[string]bool{
		"1": true, "2": true, "3": true, "4": true, "5": true,
		"6": true, "7": true, "8": true, "9": true, "10": true,
	}

	if !validLevels[level] {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusBadRequest,
			"Invalid level. Must be 1-10",
			"INVALID_LEVEL",
		))
		return
	}

	// B.2: Create context with 5-second timeout
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	result, err := config.DB.ExecContext(ctx,
		`DELETE FROM quiz_attempts WHERE level = $1`,
		level,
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
		utils.LogError("Reset leaderboard", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	rowsAffected, _ := result.RowsAffected()

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: fmt.Sprintf("Leaderboard for level %s has been reset", level),
		Data: map[string]interface{}{
			"level":           level,
			"entries_deleted": rowsAffected,
		},
	})
}

// GetPendingQuizSets returns quiz sets pending approval with PAGINATION, FILTERING, SEARCH
// B.2: Added Context with Timeout
func GetPendingQuizSets(w http.ResponseWriter, r *http.Request) {
	// B.2: Create context with 10-second timeout
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	// Parse query parameters
	query := r.URL.Query()

	// Pagination
	page, _ := strconv.Atoi(query.Get("page"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(query.Get("limit"))
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	// Filtering
	levelFilter := query.Get("level")
	searchQuery := query.Get("search")

	// Sorting
	sortBy := query.Get("sort_by")
	if sortBy == "" {
		sortBy = "created_at"
	}
	sortOrder := query.Get("sort_order")
	if sortOrder != "asc" && sortOrder != "desc" {
		sortOrder = "asc"
	}

	// Build SQL
	baseQuery := `
		SELECT qs.id, qs.title, qs.description, qs.level, qs.status, qs.contributor_id, 
		qs.created_at, qs.updated_at, u.username, COUNT(q.id) as question_count
		FROM quiz_sets qs
		JOIN users u ON qs.contributor_id = u.id
		LEFT JOIN questions q ON qs.id = q.quiz_set_id
		WHERE qs.status = 'pending'`

	countQuery := `
		SELECT COUNT(DISTINCT qs.id)
		FROM quiz_sets qs
		WHERE qs.status = 'pending'`

	args := []interface{}{}
	argCount := 1

	if levelFilter != "" {
		baseQuery += fmt.Sprintf(` AND qs.level = $%d`, argCount)
		countQuery += fmt.Sprintf(` AND level = $%d`, argCount)
		args = append(args, levelFilter)
		argCount++
	}

	if searchQuery != "" {
		baseQuery += fmt.Sprintf(` AND qs.title ILIKE $%d`, argCount)
		countQuery += fmt.Sprintf(` AND title ILIKE $%d`, argCount)
		args = append(args, "%"+searchQuery+"%")
		argCount++
	}

	// Count total
	var totalCount int
	err := config.DB.QueryRowContext(ctx, countQuery, args...).Scan(&totalCount)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusRequestTimeout,
				"Request timeout",
				"TIMEOUT",
			))
			return
		}
		utils.LogError("Count pending quiz sets", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	baseQuery += ` GROUP BY qs.id, qs.title, qs.description, qs.level, qs.status, qs.contributor_id, qs.created_at, qs.updated_at, u.username`
	baseQuery += fmt.Sprintf(` ORDER BY qs.%s %s LIMIT $%d OFFSET $%d`, sortBy, sortOrder, argCount, argCount+1)
	args = append(args, limit, offset)

	rows, err := config.DB.QueryContext(ctx, baseQuery, args...)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusRequestTimeout,
				"Request timeout",
				"TIMEOUT",
			))
			return
		}
		utils.LogError("Get pending quiz sets", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	defer rows.Close()

	quizSets := []map[string]interface{}{}
	for rows.Next() {
		var qs models.QuizSet
		var username string
		var questionCount int
		if err := rows.Scan(&qs.ID, &qs.Title, &qs.Description, &qs.Level, &qs.Status,
			&qs.ContributorID, &qs.CreatedAt, &qs.UpdatedAt, &username, &questionCount); err != nil {
			utils.LogError("Quiz set scan", err)
			continue
		}

		quizSetData := map[string]interface{}{
			"id":               qs.ID,
			"title":            qs.Title,
			"description":      qs.Description,
			"level":            qs.Level,
			"status":           qs.Status,
			"contributor_id":   qs.ContributorID,
			"contributor_name": username,
			"created_at":       qs.CreatedAt,
			"updated_at":       qs.UpdatedAt,
			"question_count":   questionCount,
		}
		quizSets = append(quizSets, quizSetData)
	}

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Pending quiz sets retrieved successfully",
		Data: map[string]interface{}{
			"quiz_sets":   quizSets,
			"total":       totalCount,
			"page":        page,
			"limit":       limit,
			"total_pages": (totalCount + limit - 1) / limit,
		},
	})
}

// GetPendingQuizSetDetails returns detailed information about a pending quiz set
// B.2: Added Context with Timeout
func GetPendingQuizSetDetails(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	quizSetID := vars["id"]

	// B.2: Create context with 10-second timeout
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	var qs models.QuizSet
	var username string
	err := config.DB.QueryRowContext(ctx,
		`SELECT qs.id, qs.title, qs.description, qs.level, qs.status, qs.contributor_id, 
		qs.created_at, qs.updated_at, u.username
		FROM quiz_sets qs
		JOIN users u ON qs.contributor_id = u.id
		WHERE qs.id = $1`,
		quizSetID,
	).Scan(&qs.ID, &qs.Title, &qs.Description, &qs.Level, &qs.Status,
		&qs.ContributorID, &qs.CreatedAt, &qs.UpdatedAt, &username)

	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusRequestTimeout,
				"Request timeout",
				"TIMEOUT",
			))
			return
		}
		utils.LogError("Get quiz set details", err)
		utils.RespondWithError(w, utils.ErrNotFound)
		return
	}

	rows, err := config.DB.QueryContext(ctx,
		`SELECT id, character_id, question_text, correct_answer, option_a, option_b, option_c, option_d
		FROM questions WHERE quiz_set_id = $1 ORDER BY id`,
		quizSetID,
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
		utils.LogError("Get quiz set questions", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	defer rows.Close()

	questions := []models.Question{}
	for rows.Next() {
		var q models.Question
		if err := rows.Scan(&q.ID, &q.CharacterID, &q.QuestionText, &q.CorrectAnswer,
			&q.OptionA, &q.OptionB, &q.OptionC, &q.OptionD); err != nil {
			utils.LogError("Question scan", err)
			continue
		}
		questions = append(questions, q)
	}

	qs.Questions = questions

	result := map[string]interface{}{
		"quiz_set":         qs,
		"contributor_name": username,
	}

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Quiz set details retrieved successfully",
		Data:    result,
	})
}

// ApproveQuizSet approves a pending quiz set (WITH TRANSACTION)
// B.2: Added Context with Timeout
func ApproveQuizSet(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	quizSetID := vars["id"]

	// B.2: Create context with 10-second timeout
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	// Start transaction
	tx, err := config.DB.BeginTx(ctx, nil)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusRequestTimeout,
				"Request timeout",
				"TIMEOUT",
			))
			return
		}
		utils.LogError("Begin transaction", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	defer tx.Rollback()

	// Update quiz set
	result, err := tx.ExecContext(ctx,
		`UPDATE quiz_sets SET status = 'approved', updated_at = NOW() 
		WHERE id = $1 AND status = 'pending'`,
		quizSetID,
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
		utils.LogError("Approve quiz set", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusBadRequest,
			"Quiz set not found or not pending",
			"CANNOT_APPROVE",
		))
		return
	}

	// Update all questions
	_, err = tx.ExecContext(ctx,
		`UPDATE questions SET status = 'approved', updated_at = NOW() 
		WHERE quiz_set_id = $1`,
		quizSetID,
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
		utils.LogError("Update questions status", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	if err := tx.Commit(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusRequestTimeout,
				"Request timeout",
				"TIMEOUT",
			))
			return
		}
		utils.LogError("Commit transaction", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Quiz set approved successfully",
	})
}

// RejectQuizSet rejects a pending quiz set (WITH TRANSACTION)
// B.2: Added Context with Timeout
func RejectQuizSet(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	quizSetID := vars["id"]

	// B.2: Create context with 10-second timeout
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	tx, err := config.DB.BeginTx(ctx, nil)
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusRequestTimeout,
				"Request timeout",
				"TIMEOUT",
			))
			return
		}
		utils.LogError("Begin transaction", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx,
		`UPDATE quiz_sets SET status = 'rejected', updated_at = NOW() 
		WHERE id = $1 AND status = 'pending'`,
		quizSetID,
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
		utils.LogError("Reject quiz set", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusBadRequest,
			"Quiz set not found or not pending",
			"CANNOT_REJECT",
		))
		return
	}

	_, err = tx.ExecContext(ctx,
		`UPDATE questions SET status = 'rejected', updated_at = NOW() 
		WHERE quiz_set_id = $1`,
		quizSetID,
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
		utils.LogError("Update questions status", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	if err := tx.Commit(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusRequestTimeout,
				"Request timeout",
				"TIMEOUT",
			))
			return
		}
		utils.LogError("Commit transaction", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Quiz set rejected successfully",
	})
}

// Legacy endpoints
func GetPendingQuestions(w http.ResponseWriter, r *http.Request) {
	GetPendingQuizSets(w, r)
}

func ApproveQuestion(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	questionID := vars["id"]

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	var quizSetID int
	err := config.DB.QueryRowContext(ctx,
		`SELECT quiz_set_id FROM questions WHERE id = $1`,
		questionID,
	).Scan(&quizSetID)

	if err != nil {
		utils.LogError("Get question quiz set", err)
		utils.RespondWithError(w, utils.ErrNotFound)
		return
	}

	vars["id"] = strconv.Itoa(quizSetID)
	ApproveQuizSet(w, r)
}

func RejectQuestion(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	questionID := vars["id"]

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	var quizSetID int
	err := config.DB.QueryRowContext(ctx,
		`SELECT quiz_set_id FROM questions WHERE id = $1`,
		questionID,
	).Scan(&quizSetID)

	if err != nil {
		utils.LogError("Get question quiz set", err)
		utils.RespondWithError(w, utils.ErrNotFound)
		return
	}

	vars["id"] = strconv.Itoa(quizSetID)
	RejectQuizSet(w, r)
}
