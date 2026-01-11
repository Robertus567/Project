package handlers

import (
	"database/sql"
	"fmt"
	"hiragana-katakana-app/config"
	"hiragana-katakana-app/models"
	"hiragana-katakana-app/utils"
	"net/http"
)

// GetCharacters returns all Hiragana and Katakana characters with FILTERING and SEARCH (NEW - A.1)
func GetCharacters(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	// Filters
	charType := query.Get("type")      // hiragana, katakana
	searchQuery := query.Get("search") // search by romaji

	baseQuery := `SELECT id, character, romaji, type, created_at FROM characters WHERE 1=1`
	args := []interface{}{}
	argCount := 1

	// Type filter
	if charType != "" {
		if charType != "hiragana" && charType != "katakana" {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusBadRequest,
				"Invalid type. Must be 'hiragana' or 'katakana'",
				"INVALID_TYPE",
			))
			return
		}
		baseQuery += fmt.Sprintf(` AND type = $%d`, argCount)
		args = append(args, charType)
		argCount++
	}

	// Search filter (by romaji)
	if searchQuery != "" {
		baseQuery += fmt.Sprintf(` AND romaji ILIKE $%d`, argCount)
		args = append(args, "%"+searchQuery+"%")
		argCount++
	}

	baseQuery += ` ORDER BY id`

	rows, err := config.DB.Query(baseQuery, args...)
	if err != nil {
		utils.LogError("Get characters query", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	defer rows.Close()

	var characters []models.Character
	for rows.Next() {
		var char models.Character
		if err := rows.Scan(&char.ID, &char.Character, &char.Romaji, &char.Type, &char.CreatedAt); err != nil {
			utils.LogError("Character scan", err)
			continue
		}
		characters = append(characters, char)
	}

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Characters retrieved successfully",
		Data:    characters,
	})
}

// GetQuizSetsInfo returns info about approved quiz sets for each level (for students)
func GetQuizSetsInfo(w http.ResponseWriter, r *http.Request) {
	rows, err := config.DB.Query(
		`SELECT DISTINCT level, title, description 
		FROM quiz_sets 
		WHERE status = 'approved' 
		ORDER BY level`,
	)
	if err != nil {
		utils.LogError("Get quiz sets info query", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	defer rows.Close()

	quizSetsInfo := make(map[string]map[string]string)

	for rows.Next() {
		var level, title string
		var description sql.NullString

		if err := rows.Scan(&level, &title, &description); err != nil {
			utils.LogError("Quiz set info scan", err)
			continue
		}

		desc := "-"
		if description.Valid && description.String != "" {
			desc = description.String
		}

		quizSetsInfo[level] = map[string]string{
			"title":       title,
			"description": desc,
		}
	}

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Quiz sets info retrieved successfully",
		Data:    quizSetsInfo,
	})
}
