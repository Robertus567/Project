package utils

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"go.uber.org/zap"
)

const logsDir = "./logs"

// RequestLogger middleware untuk log setiap request ke file TXT
func RequestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Catat waktu mulai
		startTime := time.Now()

		// Buat response recorder untuk capture status code
		recorder := &responseRecorder{
			ResponseWriter: w,
			statusCode:     http.StatusOK, // Default 200
		}

		// Proses request berikutnya
		next.ServeHTTP(recorder, r)

		// Hitung durasi eksekusi
		duration := time.Since(startTime)

		// Log request ke file TXT
		logRequestToFile(r, recorder.statusCode, duration)
	})
}

// responseRecorder untuk capture status code
type responseRecorder struct {
	http.ResponseWriter
	statusCode int
}

// WriteHeader override untuk capture status code
func (r *responseRecorder) WriteHeader(statusCode int) {
	r.statusCode = statusCode
	r.ResponseWriter.WriteHeader(statusCode)
}

// logRequestToFile mencatat detail request ke file TXT
func logRequestToFile(r *http.Request, statusCode int, duration time.Duration) {
	// Buat folder logs jika belum ada
	if err := os.MkdirAll(logsDir, os.ModePerm); err != nil {
		Logger.Error("❌ Failed to create logs directory", zap.Error(err))
		return
	}

	// Generate nama file berdasarkan tanggal: DD-MM-YYYY.txt
	now := time.Now()
	filename := now.Format("02-01-2006") + ".txt"
	filePath := filepath.Join(logsDir, filename)

	// Buka file (append mode) atau buat baru jika belum ada
	file, err := os.OpenFile(filePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		Logger.Error("❌ Failed to open log file", zap.Error(err))
		return
	}
	defer file.Close()

	// Tentukan status text
	statusText := http.StatusText(statusCode)
	statusType := "SUCCESS"
	if statusCode >= 400 {
		statusType = "ERROR"
	}

	// Format log entry
	timestamp := now.Format("2006-01-02 15:04:05")
	logEntry := fmt.Sprintf(
		"[%s] %s | Method: %s | Path: %s | Status: %d %s (%s) | Duration: %v | IP: %s\n",
		timestamp,
		statusType,
		r.Method,
		r.URL.Path,
		statusCode,
		statusText,
		statusType,
		duration.Round(time.Millisecond),
		r.RemoteAddr,
	)

	// Tulis ke file
	if _, err := file.WriteString(logEntry); err != nil {
		Logger.Error("❌ Failed to write log entry", zap.Error(err))
		return
	}

	// Log ke console juga (opsional)
	Logger.Info("📝 Request logged",
		zap.String("method", r.Method),
		zap.String("path", r.URL.Path),
		zap.Int("status", statusCode),
		zap.Duration("duration", duration),
	)
}
