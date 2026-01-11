package utils

import (
	"context"
	"database/sql"
	"fmt"
)

// ==========================================
// NOMOR 6: RBAC Database-Level Integration
// ==========================================

// SetDatabaseUserContext sets PostgreSQL user context for Row-Level Security
// Call this after JWT validation in middleware
func SetDatabaseUserContext(ctx context.Context, db *sql.DB, userID int, role string) error {
	query := `SELECT set_current_user_context($1, $2)`

	_, err := db.ExecContext(ctx, query, userID, role)
	if err != nil {
		return fmt.Errorf("failed to set user context: %w", err)
	}

	LogDebug(fmt.Sprintf("Database context set: user_id=%d, role=%s", userID, role))
	return nil
}

// ResetDatabaseUserContext resets PostgreSQL role after request
func ResetDatabaseUserContext(ctx context.Context, db *sql.DB) error {
	query := `SELECT reset_user_context()`

	_, err := db.ExecContext(ctx, query)
	if err != nil {
		return fmt.Errorf("failed to reset user context: %w", err)
	}

	return nil
}

// WithDatabaseRBAC wraps database operations with RBAC context
// Usage: err := WithDatabaseRBAC(ctx, db, userID, role, func(tx *sql.Tx) error { ... })
func WithDatabaseRBAC(ctx context.Context, db *sql.DB, userID int, role string, fn func(*sql.Tx) error) error {
	// Start transaction
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Set user context
	_, err = tx.ExecContext(ctx, `SELECT set_current_user_context($1, $2)`, userID, role)
	if err != nil {
		return fmt.Errorf("failed to set user context: %w", err)
	}

	// Execute function
	if err := fn(tx); err != nil {
		return err
	}

	// Reset context before commit
	_, err = tx.ExecContext(ctx, `SELECT reset_user_context()`)
	if err != nil {
		return fmt.Errorf("failed to reset context: %w", err)
	}

	// Commit transaction
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

// ==========================================
// NOMOR 7: ETL Helper Functions
// ==========================================

// ETLRunFullLoad triggers full ETL process to data warehouse
func ETLRunFullLoad(ctx context.Context, db *sql.DB) ([]ETLResult, error) {
	query := `SELECT * FROM etl_run_full_load()`

	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("ETL full load failed: %w", err)
	}
	defer rows.Close()

	var results []ETLResult
	for rows.Next() {
		var r ETLResult
		var errorMsg sql.NullString

		if err := rows.Scan(&r.Process, &r.RecordsLoaded, &r.Status, &errorMsg); err != nil {
			return nil, fmt.Errorf("failed to scan ETL result: %w", err)
		}

		if errorMsg.Valid {
			r.ErrorMessage = errorMsg.String
		}

		results = append(results, r)
	}

	return results, nil
}

// ETLLoadQuizPerformance loads quiz performance data for specific date range
func ETLLoadQuizPerformance(ctx context.Context, db *sql.DB, fromDate string) (int, error) {
	query := `SELECT etl_load_quiz_performance($1::DATE)`

	var recordsLoaded int
	err := db.QueryRowContext(ctx, query, fromDate).Scan(&recordsLoaded)
	if err != nil {
		return 0, fmt.Errorf("ETL load quiz performance failed: %w", err)
	}

	LogInfo(fmt.Sprintf("ETL: Loaded %d quiz performance records from %s", recordsLoaded, fromDate))
	return recordsLoaded, nil
}

// ETLLoadUsers loads users to data warehouse
func ETLLoadUsers(ctx context.Context, db *sql.DB) (int, error) {
	query := `SELECT etl_load_users()`

	var recordsLoaded int
	err := db.QueryRowContext(ctx, query).Scan(&recordsLoaded)
	if err != nil {
		return 0, fmt.Errorf("ETL load users failed: %w", err)
	}

	LogInfo(fmt.Sprintf("ETL: Loaded %d users to DWH", recordsLoaded))
	return recordsLoaded, nil
}

// ETLLoadQuizSets loads quiz sets to data warehouse
func ETLLoadQuizSets(ctx context.Context, db *sql.DB) (int, error) {
	query := `SELECT etl_load_quiz_sets()`

	var recordsLoaded int
	err := db.QueryRowContext(ctx, query).Scan(&recordsLoaded)
	if err != nil {
		return 0, fmt.Errorf("ETL load quiz sets failed: %w", err)
	}

	LogInfo(fmt.Sprintf("ETL: Loaded %d quiz sets to DWH", recordsLoaded))
	return recordsLoaded, nil
}

// GetAnalyticsSummary retrieves analytics data from data warehouse
func GetAnalyticsSummary(ctx context.Context, db *sql.DB, username string) ([]AnalyticsRecord, error) {
	query := `
		SELECT username, role, quiz_set_title, level, 
		       total_attempts, avg_percentage, best_percentage, 
		       total_hearts_used, avg_time_seconds
		FROM dwh.vw_quiz_performance_summary
	`

	args := []interface{}{}
	if username != "" {
		query += ` WHERE username = $1`
		args = append(args, username)
	}

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to get analytics: %w", err)
	}
	defer rows.Close()

	var records []AnalyticsRecord
	for rows.Next() {
		var r AnalyticsRecord
		var quizSetTitle sql.NullString
		var avgTime sql.NullFloat64

		if err := rows.Scan(
			&r.Username, &r.Role, &quizSetTitle, &r.Level,
			&r.TotalAttempts, &r.AvgPercentage, &r.BestPercentage,
			&r.TotalHeartsUsed, &avgTime,
		); err != nil {
			return nil, fmt.Errorf("failed to scan analytics: %w", err)
		}

		if quizSetTitle.Valid {
			r.QuizSetTitle = quizSetTitle.String
		}
		if avgTime.Valid {
			r.AvgTimeSeconds = avgTime.Float64
		}

		records = append(records, r)
	}

	return records, nil
}

// ==========================================
// Supporting Types
// ==========================================

// ETLResult represents result of ETL process
type ETLResult struct {
	Process       string `json:"process"`
	RecordsLoaded int    `json:"records_loaded"`
	Status        string `json:"status"`
	ErrorMessage  string `json:"error_message,omitempty"`
}

// AnalyticsRecord represents analytics data from DWH
type AnalyticsRecord struct {
	Username        string  `json:"username"`
	Role            string  `json:"role"`
	QuizSetTitle    string  `json:"quiz_set_title"`
	Level           string  `json:"level"`
	TotalAttempts   int     `json:"total_attempts"`
	AvgPercentage   float64 `json:"avg_percentage"`
	BestPercentage  float64 `json:"best_percentage"`
	TotalHeartsUsed int     `json:"total_hearts_used"`
	AvgTimeSeconds  float64 `json:"avg_time_seconds"`
}
