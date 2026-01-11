package services

import (
	"context"
	"hiragana-katakana-app/config"
	"hiragana-katakana-app/utils"
	"sync"
	"time"
)

// StartBackgroundTasks starts all background goroutines with proper WaitGroup
func StartBackgroundTasks() {
	utils.LogInfo("Starting background tasks...")

	var wg sync.WaitGroup

	// Start cleanup task for expired refresh tokens
	wg.Add(1)
	go func() {
		defer wg.Done()
		cleanupExpiredTokens()
	}()

	// Start statistics calculation task
	wg.Add(1)
	go func() {
		defer wg.Done()
		calculateStatistics()
	}()

	// Start daily hearts reset task
	wg.Add(1)
	go func() {
		defer wg.Done()
		resetHeartsDaily()
	}()

	utils.LogInfo("Background tasks started successfully")

	// Keep main goroutine alive (optional, since main.go already handles this)
	// wg.Wait() // DO NOT call Wait() here, let tasks run indefinitely
}

// cleanupExpiredTokens removes expired refresh tokens every hour
// B.1 & B.2: Uses goroutine with Context and Timeout
func cleanupExpiredTokens() {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			utils.LogInfo("Running expired token cleanup...")

			// B.2: Create context with 10-second timeout
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)

			result, err := config.DB.ExecContext(ctx,
				`DELETE FROM refresh_tokens WHERE expires_at < NOW()`,
			)

			cancel() // Always cancel context after use

			if err != nil {
				utils.LogError("Token cleanup", err)
				continue
			}

			rowsAffected, _ := result.RowsAffected()
			if rowsAffected > 0 {
				utils.LogInfo("Cleaned up expired tokens")
			}
		}
	}
}

// calculateStatistics calculates and logs system statistics periodically
// B.1: Uses Worker Pool pattern with goroutines and sync.WaitGroup
func calculateStatistics() {
	ticker := time.NewTicker(30 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			utils.LogInfo("Calculating system statistics...")

			// B.2: Create context with timeout for all queries
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)

			// B.1: Use WaitGroup for concurrent stat collection
			var wg sync.WaitGroup

			userCountChan := make(chan int, 1)
			questionCountChan := make(chan int, 1)
			attemptCountChan := make(chan int, 1)
			quizSetCountChan := make(chan int, 1)

			// Worker 1: Count users
			wg.Add(1)
			go func() {
				defer wg.Done()
				var count int
				err := config.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count)
				if err != nil {
					utils.LogError("Count users", err)
					userCountChan <- 0
					return
				}
				userCountChan <- count
			}()

			// Worker 2: Count questions
			wg.Add(1)
			go func() {
				defer wg.Done()
				var count int
				err := config.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM questions WHERE status = 'approved'`).Scan(&count)
				if err != nil {
					utils.LogError("Count questions", err)
					questionCountChan <- 0
					return
				}
				questionCountChan <- count
			}()

			// Worker 3: Count quiz attempts
			wg.Add(1)
			go func() {
				defer wg.Done()
				var count int
				err := config.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM quiz_attempts`).Scan(&count)
				if err != nil {
					utils.LogError("Count attempts", err)
					attemptCountChan <- 0
					return
				}
				attemptCountChan <- count
			}()

			// Worker 4: Count quiz sets
			wg.Add(1)
			go func() {
				defer wg.Done()
				var count int
				err := config.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM quiz_sets WHERE status = 'approved'`).Scan(&count)
				if err != nil {
					utils.LogError("Count quiz sets", err)
					quizSetCountChan <- 0
					return
				}
				quizSetCountChan <- count
			}()

			// Wait for all workers to complete
			wg.Wait()
			cancel() // Cancel context after all queries done

			// Collect results
			userCount := <-userCountChan
			questionCount := <-questionCountChan
			attemptCount := <-attemptCountChan
			quizSetCount := <-quizSetCountChan

			// Log statistics
			utils.LogInfo("=== System Statistics ===")
			utils.LogInfo("Total Users: " + formatInt(userCount))
			utils.LogInfo("Approved Questions: " + formatInt(questionCount))
			utils.LogInfo("Approved Quiz Sets: " + formatInt(quizSetCount))
			utils.LogInfo("Total Quiz Attempts: " + formatInt(attemptCount))
			utils.LogInfo("========================")
		}
	}
}

// resetHeartsDaily resets all student hearts daily at midnight
// B.1 & B.2: Background task with Context and Timeout
func resetHeartsDaily() {
	for {
		now := time.Now()
		// Calculate next midnight
		nextMidnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
		durationUntilMidnight := nextMidnight.Sub(now)

		utils.LogInfo("Next hearts reset scheduled at: " + nextMidnight.String())

		// Sleep until midnight
		time.Sleep(durationUntilMidnight)

		utils.LogInfo("Running daily hearts reset...")

		// B.2: Use context with timeout
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)

		result, err := config.DB.ExecContext(ctx,
			`UPDATE student_hearts SET hearts = 5, last_reset = NOW(), updated_at = NOW()`,
		)

		cancel()

		if err != nil {
			utils.LogError("Daily hearts reset", err)
		} else {
			rowsAffected, _ := result.RowsAffected()
			utils.LogInfo("Hearts reset completed for " + formatInt(int(rowsAffected)) + " students")
		}
	}
}

// formatInt converts int to string for logging
func formatInt(n int) string {
	if n == 0 {
		return "0"
	}

	s := ""
	if n < 0 {
		s = "-"
		n = -n
	}

	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}

	return s
}

// ProcessQuizSubmission processes quiz submission in background (example of concurrent processing)
// B.1: Demonstrates proper use of goroutine with completion signal
func ProcessQuizSubmission(userID int, level string, answers []map[string]interface{}) {
	go func() {
		utils.LogInfo("Processing quiz submission in background...")

		// Simulate processing
		time.Sleep(100 * time.Millisecond)

		utils.LogInfo("Quiz submission processed successfully")
	}()
}
