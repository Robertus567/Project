package handlers

import (
	"hiragana-katakana-app/config"
	"hiragana-katakana-app/models"
	"hiragana-katakana-app/utils"
	"net/http"
)

// GetLeaderboard returns leaderboard grouped by level with filtering support (NEW - A.1)
func GetLeaderboard(w http.ResponseWriter, r *http.Request) {
	// Query parameter for filtering specific level (optional)
	levelFilter := r.URL.Query().Get("level")

	// Base query with Window function for best attempt per user per level
	baseQuery := `
		WITH ranked_attempts AS (
			SELECT 
				u.username,
				qa.level,
				qa.score,
				qa.total_questions,
				ROUND((qa.score::numeric / qa.total_questions::numeric * 100), 2) as accuracy,
				qa.completed_at,
				ROW_NUMBER() OVER (
					PARTITION BY qa.level, u.id 
					ORDER BY qa.score DESC, qa.completed_at ASC
				) as rn
			FROM users u
			JOIN quiz_attempts qa ON u.id = qa.user_id`

	// Add level filter if provided
	args := []interface{}{}
	if levelFilter != "" {
		validLevels := map[string]bool{
			"1": true, "2": true, "3": true, "4": true, "5": true,
			"6": true, "7": true, "8": true, "9": true, "10": true,
		}
		if !validLevels[levelFilter] {
			utils.RespondWithError(w, utils.NewAppError(
				http.StatusBadRequest,
				"Invalid level. Must be 1-10",
				"INVALID_LEVEL",
			))
			return
		}
		baseQuery += ` WHERE qa.level = $1`
		args = append(args, levelFilter)
	}

	baseQuery += `
		)
		SELECT 
			username,
			level,
			score,
			total_questions,
			accuracy,
			completed_at
		FROM ranked_attempts
		WHERE rn = 1
		ORDER BY level, score DESC, completed_at ASC`

	rows, err := config.DB.Query(baseQuery, args...)
	if err != nil {
		utils.LogError("Get leaderboard query", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	defer rows.Close()

	// Group by level
	leaderboardByLevel := make(map[string][]map[string]interface{})

	for rows.Next() {
		var username, level string
		var score, totalQuestions int
		var accuracy float64
		var completedAt interface{}

		if err := rows.Scan(&username, &level, &score, &totalQuestions, &accuracy, &completedAt); err != nil {
			utils.LogError("Leaderboard entry scan", err)
			continue
		}

		entry := map[string]interface{}{
			"username":        username,
			"score":           score,
			"total_questions": totalQuestions,
			"accuracy":        accuracy,
			"completed_at":    completedAt,
		}

		leaderboardByLevel[level] = append(leaderboardByLevel[level], entry)
	}

	// Ensure all levels have at least empty array (if no filter)
	if levelFilter == "" {
		levels := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"}
		for _, level := range levels {
			if leaderboardByLevel[level] == nil {
				leaderboardByLevel[level] = []map[string]interface{}{}
			}
		}
	}

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Leaderboard retrieved successfully",
		Data:    leaderboardByLevel,
	})
}
