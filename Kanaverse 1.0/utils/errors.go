package utils

import (
	"encoding/json"
	"net/http"
	"os"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// C.4: Global Zap logger for structured JSON logging
var Logger *zap.Logger

// C.4: Initialize structured logger (Zap)
func init() {
	logLevel := os.Getenv("LOG_LEVEL")
	if logLevel == "" {
		logLevel = "info"
	}

	level := zapcore.InfoLevel
	switch logLevel {
	case "debug":
		level = zapcore.DebugLevel
	case "warn":
		level = zapcore.WarnLevel
	case "error":
		level = zapcore.ErrorLevel
	}

	config := zap.Config{
		Level:            zap.NewAtomicLevelAt(level),
		Encoding:         "json", // C.4: JSON format for structured logging
		OutputPaths:      []string{"stdout"},
		ErrorOutputPaths: []string{"stderr"},
		EncoderConfig: zapcore.EncoderConfig{
			TimeKey:        "timestamp",
			LevelKey:       "level",
			NameKey:        "logger",
			CallerKey:      "caller",
			MessageKey:     "message",
			StacktraceKey:  "stacktrace",
			LineEnding:     zapcore.DefaultLineEnding,
			EncodeLevel:    zapcore.LowercaseLevelEncoder,
			EncodeTime:     zapcore.ISO8601TimeEncoder,
			EncodeDuration: zapcore.SecondsDurationEncoder,
			EncodeCaller:   zapcore.ShortCallerEncoder,
		},
	}

	var err error
	Logger, err = config.Build()
	if err != nil {
		panic("Failed to initialize logger: " + err.Error())
	}
}

// AppError represents a structured application error
type AppError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Error   string `json:"error"`
}

// Common error types
var (
	ErrUnauthorized = AppError{
		Code:    http.StatusUnauthorized,
		Message: "Unauthorized access",
		Error:   "UNAUTHORIZED",
	}
	ErrForbidden = AppError{
		Code:    http.StatusForbidden,
		Message: "Access forbidden",
		Error:   "FORBIDDEN",
	}
	ErrBadRequest = AppError{
		Code:    http.StatusBadRequest,
		Message: "Invalid request",
		Error:   "BAD_REQUEST",
	}
	ErrNotFound = AppError{
		Code:    http.StatusNotFound,
		Message: "Resource not found",
		Error:   "NOT_FOUND",
	}
	ErrInternalServer = AppError{
		Code:    http.StatusInternalServerError,
		Message: "Internal server error",
		Error:   "INTERNAL_ERROR",
	}
	ErrConflict = AppError{
		Code:    http.StatusConflict,
		Message: "Resource conflict",
		Error:   "CONFLICT",
	}
)

// NewAppError creates a new application error
func NewAppError(code int, message, error string) AppError {
	return AppError{
		Code:    code,
		Message: message,
		Error:   error,
	}
}

// C.4: RespondWithError sends error response with structured logging
func RespondWithError(w http.ResponseWriter, appErr AppError) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(appErr.Code)

	if err := json.NewEncoder(w).Encode(appErr); err != nil {
		// C.4: Structured error log
		Logger.Error("Failed to encode error response",
			zap.Error(err),
			zap.Int("status_code", appErr.Code),
		)
	}

	// C.4: Structured error logging with Zap
	Logger.Error("API Error",
		zap.Int("status_code", appErr.Code),
		zap.String("error_code", appErr.Error),
		zap.String("message", appErr.Message),
	)
}

// RespondWithJSON sends JSON response to client
func RespondWithJSON(w http.ResponseWriter, code int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)

	if err := json.NewEncoder(w).Encode(payload); err != nil {
		// C.4: Structured error log
		Logger.Error("Failed to encode JSON response",
			zap.Error(err),
			zap.Int("status_code", code),
		)
		RespondWithError(w, ErrInternalServer)
	}
}

// C.4: LogError logs error with context using Zap (structured)
func LogError(context string, err error) {
	if err != nil {
		Logger.Error(context,
			zap.Error(err),
			zap.String("context", context),
		)
	}
}

// C.4: LogInfo logs informational message using Zap (structured)
func LogInfo(message string) {
	Logger.Info(message)
}

// C.4: LogWarning logs warning message using Zap (structured)
func LogWarning(message string) {
	Logger.Warn(message)
}

// C.4: LogDebug logs debug message using Zap (structured)
func LogDebug(message string) {
	Logger.Debug(message)
}
