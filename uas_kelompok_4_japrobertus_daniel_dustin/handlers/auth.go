package handlers

import (
	"database/sql"
	"encoding/json"
	"hiragana-katakana-app/config"
	"hiragana-katakana-app/models"
	"hiragana-katakana-app/utils"
	"net/http"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// Register handles user registration
func Register(w http.ResponseWriter, r *http.Request) {
	var req models.RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondWithError(w, utils.ErrBadRequest)
		return
	}

	// Validate input
	if req.Username == "" || req.Email == "" || req.Password == "" {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusBadRequest,
			"Username, email, and password are required",
			"VALIDATION_ERROR",
		))
		return
	}

	// Default role is student if not specified
	if req.Role == "" {
		req.Role = "student"
	}

	// Validate role - ONLY student and contributor allowed for public registration
	if req.Role != "student" && req.Role != "contributor" {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusBadRequest,
			"Invalid role. Must be student or contributor",
			"INVALID_ROLE",
		))
		return
	}

	// Password strength validation
	if len(req.Password) < 8 {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusBadRequest,
			"Password must be at least 8 characters",
			"WEAK_PASSWORD",
		))
		return
	}

	// Hash password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		utils.LogError("Password hashing", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	// Insert user into database
	var userID int
	err = config.DB.QueryRow(
		`INSERT INTO users (username, email, password, role) 
		VALUES ($1, $2, $3, $4) RETURNING id`,
		req.Username, req.Email, string(hashedPassword), req.Role,
	).Scan(&userID)

	if err != nil {
		utils.LogError("User registration", err)
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusConflict,
			"Username or email already exists",
			"USER_EXISTS",
		))
		return
	}

	utils.RespondWithJSON(w, http.StatusCreated, models.SuccessResponse{
		Success: true,
		Message: "User registered successfully",
		Data: map[string]interface{}{
			"user_id":  userID,
			"username": req.Username,
			"role":     req.Role,
		},
	})
}

// Login handles user login with rate limiting
func Login(w http.ResponseWriter, r *http.Request) {
	var req models.LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondWithError(w, utils.ErrBadRequest)
		return
	}

	// Get IP address for rate limiting
	ipAddress := r.RemoteAddr
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		ipAddress = forwarded
	}

	// Check rate limiting - max 5 failed attempts in last 15 minutes
	var failedAttempts int
	config.DB.QueryRow(
		`SELECT COUNT(*) FROM login_attempts 
		WHERE username = $1 AND success = false AND attempted_at > NOW() - INTERVAL '15 minutes'`,
		req.Username,
	).Scan(&failedAttempts)

	if failedAttempts >= 5 {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusTooManyRequests,
			"Too many failed login attempts. Please try again later.",
			"RATE_LIMITED",
		))
		return
	}

	// Get user from database
	var user models.User
	err := config.DB.QueryRow(
		`SELECT id, username, email, password, role, created_at, updated_at 
		FROM users WHERE username = $1`,
		req.Username,
	).Scan(&user.ID, &user.Username, &user.Email, &user.Password, &user.Role, &user.CreatedAt, &user.UpdatedAt)

	if err == sql.ErrNoRows {
		// Log failed attempt
		config.DB.Exec(
			`INSERT INTO login_attempts (username, ip_address, success) VALUES ($1, $2, false)`,
			req.Username, ipAddress,
		)

		utils.RespondWithError(w, utils.NewAppError(
			http.StatusUnauthorized,
			"Invalid username or password",
			"INVALID_CREDENTIALS",
		))
		return
	}

	if err != nil {
		utils.LogError("Login query", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	// Verify password
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		// Log failed attempt
		config.DB.Exec(
			`INSERT INTO login_attempts (username, ip_address, success) VALUES ($1, $2, false)`,
			req.Username, ipAddress,
		)

		utils.RespondWithError(w, utils.NewAppError(
			http.StatusUnauthorized,
			"Invalid username or password",
			"INVALID_CREDENTIALS",
		))
		return
	}

	// Log successful attempt
	config.DB.Exec(
		`INSERT INTO login_attempts (username, ip_address, success) VALUES ($1, $2, true)`,
		req.Username, ipAddress,
	)

	// Clean old failed attempts
	go func() {
		config.DB.Exec(
			`DELETE FROM login_attempts WHERE username = $1 AND success = false`,
			req.Username,
		)
	}()

	// Generate access token
	accessToken, err := utils.GenerateAccessToken(user.ID, user.Username, user.Role)
	if err != nil {
		utils.LogError("Access token generation", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	// Generate refresh token
	refreshToken, err := utils.GenerateRefreshToken()
	if err != nil {
		utils.LogError("Refresh token generation", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	// Save refresh token to database
	_, err = config.DB.Exec(
		`INSERT INTO refresh_tokens (user_id, token, expires_at) VALUES ($1, $2, $3)`,
		user.ID, refreshToken, utils.GetRefreshTokenExpiry(),
	)
	if err != nil {
		utils.LogError("Refresh token save", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	// Clear password from response
	user.Password = ""

	utils.RespondWithJSON(w, http.StatusOK, models.LoginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		User:         user,
	})
}

// RefreshToken handles token refresh
func RefreshToken(w http.ResponseWriter, r *http.Request) {
	var req models.RefreshTokenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondWithError(w, utils.ErrBadRequest)
		return
	}

	// Validate refresh token
	var userID int
	var username, role string
	var expiresAt time.Time
	err := config.DB.QueryRow(
		`SELECT u.id, u.username, u.role, rt.expires_at
		FROM users u 
		JOIN refresh_tokens rt ON u.id = rt.user_id 
		WHERE rt.token = $1`,
		req.RefreshToken,
	).Scan(&userID, &username, &role, &expiresAt)

	if err == sql.ErrNoRows {
		utils.RespondWithError(w, utils.NewAppError(
			http.StatusUnauthorized,
			"Invalid or expired refresh token",
			"INVALID_REFRESH_TOKEN",
		))
		return
	}

	if err != nil {
		utils.LogError("Refresh token validation", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	// Check if token is expired
	if time.Now().After(expiresAt) {
		// Delete expired token
		config.DB.Exec(`DELETE FROM refresh_tokens WHERE token = $1`, req.RefreshToken)

		utils.RespondWithError(w, utils.NewAppError(
			http.StatusUnauthorized,
			"Refresh token expired",
			"TOKEN_EXPIRED",
		))
		return
	}

	// Generate new access token
	accessToken, err := utils.GenerateAccessToken(userID, username, role)
	if err != nil {
		utils.LogError("Access token generation", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	// Optionally rotate refresh token (recommended for security)
	newRefreshToken, err := utils.GenerateRefreshToken()
	if err != nil {
		utils.LogError("Refresh token generation", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	// Update refresh token in database
	_, err = config.DB.Exec(
		`UPDATE refresh_tokens SET token = $1, expires_at = $2 WHERE token = $3`,
		newRefreshToken, utils.GetRefreshTokenExpiry(), req.RefreshToken,
	)
	if err != nil {
		utils.LogError("Refresh token update", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, map[string]string{
		"access_token":  accessToken,
		"refresh_token": newRefreshToken,
	})
}

// Logout handles user logout by invalidating refresh token
func Logout(w http.ResponseWriter, r *http.Request) {
	var req models.RefreshTokenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.RespondWithError(w, utils.ErrBadRequest)
		return
	}

	// Delete refresh token
	_, err := config.DB.Exec(`DELETE FROM refresh_tokens WHERE token = $1`, req.RefreshToken)
	if err != nil {
		utils.LogError("Logout", err)
		utils.RespondWithError(w, utils.ErrInternalServer)
		return
	}

	utils.RespondWithJSON(w, http.StatusOK, models.SuccessResponse{
		Success: true,
		Message: "Logged out successfully",
	})
}
