package handlers

import (
	"database/sql"
	"fmt"
	"hiragana-katakana-app/config"
	"hiragana-katakana-app/middleware"
	"hiragana-katakana-app/models"
	"hiragana-katakana-app/utils"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gorilla/mux"
)

const (
	maxUploadSize = 5 * 1024 * 1024 // 5MB
	uploadPath    = "./uploads"
)

var allowedMimeTypes = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/gif":  true,
	"image/webp": true,
}

// UploadUserAvatar handles user avatar upload (UPDATED - Auto delete old avatar)
func UploadUserAvatar(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.GetUserFromContext(r)
	if !ok {
		utils.RespondWithError(w, utils.ErrUnauthorized)
		return
	}

	// Get old avatar to delete
	var oldAvatarURL sql.NullString
	config.DB.QueryRow(
		`SELECT avatar_url FROM users WHERE id = $1`,
		claims.UserID,
	).Scan(&oldAvatarURL)

	// Validate file size
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)
	if err := r.ParseMultipartForm(maxUploadSize); err != nil {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusBadRequest,
			"File too large. Maximum size is 5MB",
			"FILE_TOO_LARGE",
		))
		return
	}

	file, handler, err := r.FormFile("avatar")
	if err != nil {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusBadRequest,
			"Failed to read file",
			"FILE_READ_ERROR",
		))
		return
	}
	defer file.Close()

	// Validate MIME type
	buffer := make([]byte, 512)
	if _, err := file.Read(buffer); err != nil {
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	mimeType := http.DetectContentType(buffer)

	if !allowedMimeTypes[mimeType] {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusBadRequest,
			"Invalid file type. Allowed: JPEG, PNG, GIF, WEBP",
			"INVALID_FILE_TYPE",
		))
		return
	}

	file.Seek(0, 0)

	if err := os.MkdirAll(uploadPath, os.ModePerm); err != nil {
		utils.LogError("Create upload directory", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	// Generate unique filename
	ext := filepath.Ext(handler.Filename)
	filename := fmt.Sprintf("avatar_%d_%d%s", claims.UserID, utils.GenerateTimestamp(), ext)
	filePath := filepath.Join(uploadPath, filename) // FIXED: Renamed from filepath to filePath

	dst, err := os.Create(filePath)
	if err != nil {
		utils.LogError("Create file", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	defer dst.Close()

	if _, err := io.Copy(dst, file); err != nil {
		utils.LogError("Copy file", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	// Update user avatar in database
	_, err = config.DB.Exec(
		`UPDATE users SET avatar_url = $1, updated_at = NOW() WHERE id = $2`,
		filename, claims.UserID,
	)
	if err != nil {
		utils.LogError("Update avatar URL", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	// Delete old avatar file if exists
	if oldAvatarURL.Valid && oldAvatarURL.String != "" {
		oldFilePath := filepath.Join(uploadPath, oldAvatarURL.String)
		if err := os.Remove(oldFilePath); err != nil {
			utils.LogWarning(fmt.Sprintf("Failed to delete old avatar: %v", err))
		}
	}

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Avatar uploaded successfully",
		Data: map[string]interface{}{
			"avatar_url": "/api/files/avatar/" + filename,
			"filename":   filename,
			"size":       handler.Size,
			"mime_type":  mimeType,
		},
	})
}

// DownloadUserAvatar serves user avatar file
func DownloadUserAvatar(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	filename := vars["filename"]

	// Prevent path traversal attacks
	filename = filepath.Base(filename)
	filePath := filepath.Join(uploadPath, filename) // FIXED: Renamed from filepath to filePath

	// Check if file exists
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		utils.RespondWithError(w, utils.ErrNotFound)
		return
	}

	// Detect MIME type
	file, err := os.Open(filePath)
	if err != nil {
		utils.LogError("Open file", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	defer file.Close()

	buffer := make([]byte, 512)
	if _, err := file.Read(buffer); err != nil {
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	mimeType := http.DetectContentType(buffer)
	file.Seek(0, 0)

	// Set headers
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=\"%s\"", filename))

	// Serve file
	http.ServeFile(w, r, filePath)
}

// DeleteUserAvatar deletes user's avatar
func DeleteUserAvatar(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.GetUserFromContext(r)
	if !ok {
		utils.RespondWithError(w, utils.ErrUnauthorized)
		return
	}

	// Get current avatar URL
	var avatarURL sql.NullString
	err := config.DB.QueryRow(
		`SELECT avatar_url FROM users WHERE id = $1`,
		claims.UserID,
	).Scan(&avatarURL)

	if err != nil {
		utils.LogError("Get avatar URL", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	if !avatarURL.Valid || avatarURL.String == "" {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusNotFound,
			"No avatar to delete",
			"NO_AVATAR",
		))
		return
	}

	// Delete file from filesystem
	filePath := filepath.Join(uploadPath, avatarURL.String) // FIXED: Renamed from filepath to filePath
	if err := os.Remove(filePath); err != nil {
		utils.LogWarning(fmt.Sprintf("Failed to delete file: %v", err))
	}

	// Remove avatar URL from database
	_, err = config.DB.Exec(
		`UPDATE users SET avatar_url = NULL, updated_at = NOW() WHERE id = $1`,
		claims.UserID,
	)
	if err != nil {
		utils.LogError("Delete avatar URL", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Avatar deleted successfully",
	})
}

// UploadQuestionImage handles question image upload
func UploadQuestionImage(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.GetUserFromContext(r)
	if !ok {
		utils.RespondWithError(w, utils.ErrUnauthorized)
		return
	}

	vars := mux.Vars(r)
	questionID := vars["id"]

	// Verify question ownership
	var contributorID int
	err := config.DB.QueryRow(
		`SELECT contributor_id FROM questions WHERE id = $1`,
		questionID,
	).Scan(&contributorID)

	if err == sql.ErrNoRows {
		utils.RespondWithError(w, utils.ErrNotFound)
		return
	}
	if err != nil {
		utils.LogError("Get question", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	if contributorID != claims.UserID {
		utils.RespondWithError(w, utils.ErrForbidden)
		return
	}

	// Validate file size
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)
	if err := r.ParseMultipartForm(maxUploadSize); err != nil {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusBadRequest,
			"File too large. Maximum size is 5MB",
			"FILE_TOO_LARGE",
		))
		return
	}

	file, handler, err := r.FormFile("image")
	if err != nil {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusBadRequest,
			"Failed to read file",
			"FILE_READ_ERROR",
		))
		return
	}
	defer file.Close()

	// Validate MIME type
	buffer := make([]byte, 512)
	if _, err := file.Read(buffer); err != nil {
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	mimeType := http.DetectContentType(buffer)

	if !allowedMimeTypes[mimeType] {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusBadRequest,
			"Invalid file type. Allowed: JPEG, PNG, GIF, WEBP",
			"INVALID_FILE_TYPE",
		))
		return
	}

	file.Seek(0, 0)

	if err := os.MkdirAll(uploadPath, os.ModePerm); err != nil {
		utils.LogError("Create upload directory", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	ext := filepath.Ext(handler.Filename)
	filename := fmt.Sprintf("question_%s_%d%s", questionID, utils.GenerateTimestamp(), ext)
	filePath := filepath.Join(uploadPath, filename) // FIXED: Renamed from filepath to filePath

	dst, err := os.Create(filePath)
	if err != nil {
		utils.LogError("Create file", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	defer dst.Close()

	if _, err := io.Copy(dst, file); err != nil {
		utils.LogError("Copy file", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	// Update question image URL
	_, err = config.DB.Exec(
		`UPDATE questions SET image_url = $1, updated_at = NOW() WHERE id = $2`,
		filename, questionID,
	)
	if err != nil {
		utils.LogError("Update question image URL", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Question image uploaded successfully",
		Data: map[string]interface{}{
			"image_url": "/api/files/question/" + filename,
			"filename":  filename,
			"size":      handler.Size,
			"mime_type": mimeType,
		},
	})
}

// ServeQuestionImage serves question image file
func ServeQuestionImage(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	filename := vars["filename"]

	filename = filepath.Base(filename)

	// Check for path traversal
	if strings.Contains(filename, "..") || strings.Contains(filename, "/") || strings.Contains(filename, "\\") {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusBadRequest,
			"Invalid filename",
			"INVALID_FILENAME",
		))
		return
	}

	filePath := filepath.Join(uploadPath, filename) // FIXED: Renamed from filepath to filePath

	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		utils.RespondWithError(w, utils.ErrNotFound)
		return
	}

	file, err := os.Open(filePath)
	if err != nil {
		utils.LogError("Open file", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	defer file.Close()

	buffer := make([]byte, 512)
	if _, err := file.Read(buffer); err != nil {
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}
	mimeType := http.DetectContentType(buffer)
	file.Seek(0, 0)

	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=\"%s\"", filename))
	w.Header().Set("Cache-Control", "public, max-age=86400") // Cache for 1 day

	http.ServeFile(w, r, filePath)
}

// GetCurrentUserAvatar returns current user's avatar URL
func GetCurrentUserAvatar(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.GetUserFromContext(r)
	if !ok {
		utils.RespondWithError(w, utils.ErrUnauthorized)
		return
	}

	var avatarURL sql.NullString
	err := config.DB.QueryRow(
		`SELECT avatar_url FROM users WHERE id = $1`,
		claims.UserID,
	).Scan(&avatarURL)

	if err != nil {
		utils.LogError("Get avatar URL", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	avatarData := map[string]interface{}{
		"has_avatar": avatarURL.Valid && avatarURL.String != "",
		"avatar_url": nil,
	}

	if avatarURL.Valid && avatarURL.String != "" {
		avatarData["avatar_url"] = "/api/files/avatar/" + avatarURL.String
	}

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Avatar info retrieved",
		Data:    avatarData,
	})
}
