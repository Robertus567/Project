package handlers

import (
	"context"
	"hiragana-katakana-app/config"
	"hiragana-katakana-app/models"
	"hiragana-katakana-app/utils"
	"net/http"
	"time"
)

// ==========================================
// NOMOR 7: ETL & ANALYTICS ENDPOINTS
// ==========================================

// RunETLProcess triggers full ETL process (Moderator only)
func RunETLProcess(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()

	utils.Logger.Info("Running ETL full load process...")

	results, err := utils.ETLRunFullLoad(ctx, config.DB)
	if err != nil {
		utils.LogError("ETL full load", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	utils.Logger.Info("ETL process completed")

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "ETL process completed",
		Data:    results,
	})
}

// RunETLQuizPerformance loads quiz performance data (Moderator only)
func RunETLQuizPerformance(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	// Get from_date from query parameter (optional)
	fromDate := r.URL.Query().Get("from_date")
	if fromDate == "" {
		// Default: last 7 days
		fromDate = time.Now().AddDate(0, 0, -7).Format("2006-01-02")
	}

	recordsLoaded, err := utils.ETLLoadQuizPerformance(ctx, config.DB, fromDate)
	if err != nil {
		utils.LogError("ETL quiz performance", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Quiz performance data loaded",
		Data: map[string]interface{}{
			"records_loaded": recordsLoaded,
			"from_date":      fromDate,
		},
	})
}

// GetAnalyticsSummary returns analytics data from data warehouse
// Can be accessed by all roles, but students only see their own data
func GetAnalyticsSummary(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	// Get username filter from query
	username := r.URL.Query().Get("username")

	// Students can only see their own data
	// This is handled by Row-Level Security in database

	records, err := utils.GetAnalyticsSummary(ctx, config.DB, username)
	if err != nil {
		utils.LogError("Get analytics summary", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Analytics data retrieved",
		Data:    records,
	})
}

// GetDataWarehouseStats returns statistics from data warehouse (Moderator only)
func GetDataWarehouseStats(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	// Count records in each DWH table
	var userCount, quizSetCount, timeRecords, factRecords int

	config.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM dwh.dim_users`).Scan(&userCount)
	config.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM dwh.dim_quiz_sets`).Scan(&quizSetCount)
	config.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM dwh.dim_time`).Scan(&timeRecords)
	config.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM dwh.fact_quiz_performance`).Scan(&factRecords)

	// Get last ETL run time (if audit table exists)
	var lastETLRun time.Time
	err := config.DB.QueryRowContext(ctx, `
		SELECT MAX(created_at) 
		FROM dwh.fact_quiz_performance
	`).Scan(&lastETLRun)

	if err != nil {
		lastETLRun = time.Time{}
	}

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Data warehouse statistics",
		Data: map[string]interface{}{
			"dim_users":             userCount,
			"dim_quiz_sets":         quizSetCount,
			"dim_time":              timeRecords,
			"fact_quiz_performance": factRecords,
			"last_etl_run":          lastETLRun,
			"total_dimensions":      userCount + quizSetCount + timeRecords,
			"total_facts":           factRecords,
		},
	})
}

// GetStudentAnalytics returns detailed analytics for a student
func GetStudentAnalytics(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	username := r.URL.Query().Get("username")
	if username == "" {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusBadRequest,
			"Username parameter required",
			"MISSING_PARAMETER",
		))
		return
	}

	// Get analytics from DWH
	query := `
		SELECT 
			username,
			role,
			COALESCE(quiz_set_title, 'Unknown') AS quiz_set_title,
			level,
			total_attempts,
			ROUND(avg_percentage::numeric, 2) AS avg_percentage,
			ROUND(best_percentage::numeric, 2) AS best_percentage,
			total_hearts_used,
			ROUND(avg_time_seconds::numeric, 2) AS avg_time_seconds
		FROM dwh.vw_quiz_performance_summary
		WHERE username = $1
		ORDER BY level
	`

	rows, err := config.DB.QueryContext(ctx, query, username)
	if err != nil {
		utils.LogError("Get student analytics", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	defer rows.Close()

	analytics := []map[string]interface{}{}
	for rows.Next() {
		var record utils.AnalyticsRecord
		if err := rows.Scan(
			&record.Username,
			&record.Role,
			&record.QuizSetTitle,
			&record.Level,
			&record.TotalAttempts,
			&record.AvgPercentage,
			&record.BestPercentage,
			&record.TotalHeartsUsed,
			&record.AvgTimeSeconds,
		); err != nil {
			utils.LogError("Scan analytics", err)
			continue
		}

		analytics = append(analytics, map[string]interface{}{
			"username":          record.Username,
			"role":              record.Role,
			"quiz_set_title":    record.QuizSetTitle,
			"level":             record.Level,
			"total_attempts":    record.TotalAttempts,
			"avg_percentage":    record.AvgPercentage,
			"best_percentage":   record.BestPercentage,
			"total_hearts_used": record.TotalHeartsUsed,
			"avg_time_seconds":  record.AvgTimeSeconds,
		})
	}

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Student analytics retrieved",
		Data: map[string]interface{}{
			"username":  username,
			"analytics": analytics,
		},
	})
}
