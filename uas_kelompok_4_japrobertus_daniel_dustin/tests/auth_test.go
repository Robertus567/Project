package tests

import (
	"bytes"
	"encoding/json"
	"hiragana-katakana-app/config"
	"hiragana-katakana-app/handlers"
	"hiragana-katakana-app/middleware"
	"hiragana-katakana-app/models"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gorilla/mux"
)

// Setup test database
func setupTestDB() {
	config.InitDB()
}

// Teardown test database
func teardownTestDB() {
	config.DB.Exec("DELETE FROM refresh_tokens WHERE user_id IN (SELECT id FROM users WHERE username LIKE 'test%')")
	config.DB.Exec("DELETE FROM quiz_attempts WHERE user_id IN (SELECT id FROM users WHERE username LIKE 'test%')")
	config.DB.Exec("DELETE FROM questions WHERE contributor_id IN (SELECT id FROM users WHERE username LIKE 'test%')")
	config.DB.Exec("DELETE FROM quiz_sets WHERE contributor_id IN (SELECT id FROM users WHERE username LIKE 'test%')")
	config.DB.Exec("DELETE FROM student_hearts WHERE user_id IN (SELECT id FROM users WHERE username LIKE 'test%')")
	config.DB.Exec("DELETE FROM student_progress WHERE user_id IN (SELECT id FROM users WHERE username LIKE 'test%')")
	config.DB.Exec("DELETE FROM login_attempts WHERE username LIKE 'test%'")
	config.DB.Exec("DELETE FROM users WHERE username LIKE 'test%'")
}

// D.1: TABLE-DRIVEN TESTS for User Registration
func TestRegister(t *testing.T) {
	setupTestDB()
	defer teardownTestDB()

	tests := []struct {
		name           string
		payload        models.RegisterRequest
		expectedStatus int
		expectSuccess  bool
		errorCode      string
	}{
		// POSITIVE CASES
		{
			name: "Valid Registration - Student",
			payload: models.RegisterRequest{
				Username: "teststudent",
				Email:    "teststudent@test.com",
				Password: "password123",
				Role:     "student",
			},
			expectedStatus: http.StatusCreated,
			expectSuccess:  true,
		},
		{
			name: "Valid Registration - Contributor",
			payload: models.RegisterRequest{
				Username: "testcontributor",
				Email:    "testcontributor@test.com",
				Password: "password123",
				Role:     "contributor",
			},
			expectedStatus: http.StatusCreated,
			expectSuccess:  true,
		},
		// NEGATIVE CASES (D.3)
		{
			name: "Invalid - Empty Username",
			payload: models.RegisterRequest{
				Username: "",
				Email:    "test@test.com",
				Password: "password123",
				Role:     "student",
			},
			expectedStatus: http.StatusBadRequest,
			expectSuccess:  false,
			errorCode:      "VALIDATION_ERROR",
		},
		{
			name: "Invalid - Empty Email",
			payload: models.RegisterRequest{
				Username: "testuser",
				Email:    "",
				Password: "password123",
				Role:     "student",
			},
			expectedStatus: http.StatusBadRequest,
			expectSuccess:  false,
			errorCode:      "VALIDATION_ERROR",
		},
		{
			name: "Invalid - Empty Password",
			payload: models.RegisterRequest{
				Username: "testuser",
				Email:    "test@test.com",
				Password: "",
				Role:     "student",
			},
			expectedStatus: http.StatusBadRequest,
			expectSuccess:  false,
			errorCode:      "VALIDATION_ERROR",
		},
		{
			name: "Invalid - Weak Password (< 8 chars)",
			payload: models.RegisterRequest{
				Username: "testweakpass",
				Email:    "weakpass@test.com",
				Password: "weak",
				Role:     "student",
			},
			expectedStatus: http.StatusBadRequest,
			expectSuccess:  false,
			errorCode:      "WEAK_PASSWORD",
		},
		{
			name: "Invalid - Invalid Role",
			payload: models.RegisterRequest{
				Username: "testinvalid",
				Email:    "testinvalid@test.com",
				Password: "password123",
				Role:     "invalid_role",
			},
			expectedStatus: http.StatusBadRequest,
			expectSuccess:  false,
			errorCode:      "INVALID_ROLE",
		},
		{
			name: "Invalid - Moderator Role (Not Allowed)",
			payload: models.RegisterRequest{
				Username: "testmod",
				Email:    "testmod@test.com",
				Password: "password123",
				Role:     "moderator",
			},
			expectedStatus: http.StatusBadRequest,
			expectSuccess:  false,
			errorCode:      "INVALID_ROLE",
		},
		{
			name: "Duplicate Username",
			payload: models.RegisterRequest{
				Username: "teststudent", // Already exists from first test
				Email:    "another@test.com",
				Password: "password123",
				Role:     "student",
			},
			expectedStatus: http.StatusConflict,
			expectSuccess:  false,
			errorCode:      "USER_EXISTS",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, _ := json.Marshal(tt.payload)
			req, err := http.NewRequest("POST", "/api/auth/register", bytes.NewBuffer(body))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")

			rr := httptest.NewRecorder()
			handler := http.HandlerFunc(handlers.Register)
			handler.ServeHTTP(rr, req)

			if status := rr.Code; status != tt.expectedStatus {
				t.Errorf("handler returned wrong status code: got %v want %v, body: %s",
					status, tt.expectedStatus, rr.Body.String())
			}

			if tt.expectSuccess {
				var response models.SuccessResponse
				json.Unmarshal(rr.Body.Bytes(), &response)
				if !response.Success {
					t.Errorf("Expected success to be true, got false")
				}
			}
		})
	}
}

// D.1: TABLE-DRIVEN TESTS for User Login
func TestLogin(t *testing.T) {
	setupTestDB()
	defer teardownTestDB()

	// Create test user first
	registerPayload := models.RegisterRequest{
		Username: "testloginuser",
		Email:    "testloginuser@test.com",
		Password: "password123",
		Role:     "student",
	}
	body, _ := json.Marshal(registerPayload)
	req, _ := http.NewRequest("POST", "/api/auth/register", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	handler := http.HandlerFunc(handlers.Register)
	handler.ServeHTTP(rr, req)

	tests := []struct {
		name           string
		payload        models.LoginRequest
		expectedStatus int
		expectToken    bool
	}{
		// POSITIVE CASE
		{
			name: "Valid Login",
			payload: models.LoginRequest{
				Username: "testloginuser",
				Password: "password123",
			},
			expectedStatus: http.StatusOK,
			expectToken:    true,
		},
		// NEGATIVE CASES (D.3)
		{
			name: "Invalid - Wrong Password",
			payload: models.LoginRequest{
				Username: "testloginuser",
				Password: "wrongpassword",
			},
			expectedStatus: http.StatusUnauthorized,
			expectToken:    false,
		},
		{
			name: "Invalid - Non-existent User",
			payload: models.LoginRequest{
				Username: "nonexistent",
				Password: "password123",
			},
			expectedStatus: http.StatusUnauthorized,
			expectToken:    false,
		},
		{
			name: "Invalid - Empty Username",
			payload: models.LoginRequest{
				Username: "",
				Password: "password123",
			},
			expectedStatus: http.StatusUnauthorized,
			expectToken:    false,
		},
		{
			name: "Invalid - Empty Password",
			payload: models.LoginRequest{
				Username: "testloginuser",
				Password: "",
			},
			expectedStatus: http.StatusUnauthorized,
			expectToken:    false,
		},
		{
			name: "Invalid - Both Empty",
			payload: models.LoginRequest{
				Username: "",
				Password: "",
			},
			expectedStatus: http.StatusUnauthorized,
			expectToken:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, _ := json.Marshal(tt.payload)
			req, err := http.NewRequest("POST", "/api/auth/login", bytes.NewBuffer(body))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")

			rr := httptest.NewRecorder()
			handler := http.HandlerFunc(handlers.Login)
			handler.ServeHTTP(rr, req)

			if status := rr.Code; status != tt.expectedStatus {
				t.Errorf("handler returned wrong status code: got %v want %v", status, tt.expectedStatus)
			}

			if tt.expectToken {
				var response models.LoginResponse
				json.Unmarshal(rr.Body.Bytes(), &response)
				if response.AccessToken == "" {
					t.Errorf("Expected access token, got empty string")
				}
				if response.RefreshToken == "" {
					t.Errorf("Expected refresh token, got empty string")
				}
			}
		})
	}
}

// D.1: TABLE-DRIVEN TESTS for Token Refresh
func TestRefreshToken(t *testing.T) {
	setupTestDB()
	defer teardownTestDB()

	// Create user and login to get refresh token
	registerPayload := models.RegisterRequest{
		Username: "testrefreshuser",
		Email:    "testrefreshuser@test.com",
		Password: "password123",
		Role:     "student",
	}
	body, _ := json.Marshal(registerPayload)
	req, _ := http.NewRequest("POST", "/api/auth/register", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	handler := http.HandlerFunc(handlers.Register)
	handler.ServeHTTP(rr, req)

	// Login
	loginPayload := models.LoginRequest{
		Username: "testrefreshuser",
		Password: "password123",
	}
	body, _ = json.Marshal(loginPayload)
	req, _ = http.NewRequest("POST", "/api/auth/login", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	handler = http.HandlerFunc(handlers.Login)
	handler.ServeHTTP(rr, req)

	var loginResponse models.LoginResponse
	json.Unmarshal(rr.Body.Bytes(), &loginResponse)

	tests := []struct {
		name           string
		refreshToken   string
		expectedStatus int
		expectToken    bool
	}{
		// POSITIVE CASE
		{
			name:           "Valid Refresh Token",
			refreshToken:   loginResponse.RefreshToken,
			expectedStatus: http.StatusOK,
			expectToken:    true,
		},
		// NEGATIVE CASES (D.3)
		{
			name:           "Invalid Refresh Token",
			refreshToken:   "invalid_token_12345",
			expectedStatus: http.StatusUnauthorized,
			expectToken:    false,
		},
		{
			name:           "Empty Refresh Token",
			refreshToken:   "",
			expectedStatus: http.StatusUnauthorized,
			expectToken:    false,
		},
		{
			name:           "Malformed Token",
			refreshToken:   "malformed-token-abc",
			expectedStatus: http.StatusUnauthorized,
			expectToken:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			refreshPayload := models.RefreshTokenRequest{
				RefreshToken: tt.refreshToken,
			}
			body, _ := json.Marshal(refreshPayload)
			req, err := http.NewRequest("POST", "/api/auth/refresh", bytes.NewBuffer(body))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")

			rr := httptest.NewRecorder()
			handler := http.HandlerFunc(handlers.RefreshToken)
			handler.ServeHTTP(rr, req)

			if status := rr.Code; status != tt.expectedStatus {
				t.Errorf("handler returned wrong status code: got %v want %v", status, tt.expectedStatus)
			}

			if tt.expectToken {
				var response map[string]string
				json.Unmarshal(rr.Body.Bytes(), &response)
				if response["access_token"] == "" {
					t.Errorf("Expected new access token, got empty string")
				}
			}
		})
	}
}

// D.1: TABLE-DRIVEN TESTS for RBAC - Role-Based Access Control
func TestRoleBasedAccess(t *testing.T) {
	setupTestDB()
	defer teardownTestDB()

	// Create users with different roles
	roles := []string{"student", "contributor"}
	tokens := make(map[string]string)

	for _, role := range roles {
		registerPayload := models.RegisterRequest{
			Username: "test" + role + "rbac",
			Email:    "test" + role + "rbac@test.com",
			Password: "password123",
			Role:     role,
		}
		body, _ := json.Marshal(registerPayload)
		req, _ := http.NewRequest("POST", "/api/auth/register", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		handler := http.HandlerFunc(handlers.Register)
		handler.ServeHTTP(rr, req)

		// Login
		loginPayload := models.LoginRequest{
			Username: "test" + role + "rbac",
			Password: "password123",
		}
		body, _ = json.Marshal(loginPayload)
		req, _ = http.NewRequest("POST", "/api/auth/login", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		rr = httptest.NewRecorder()
		handler = http.HandlerFunc(handlers.Login)
		handler.ServeHTTP(rr, req)

		var loginResponse models.LoginResponse
		json.Unmarshal(rr.Body.Bytes(), &loginResponse)
		tokens[role] = loginResponse.AccessToken
	}

	tests := []struct {
		name           string
		endpoint       string
		role           string
		expectedStatus int
	}{
		// POSITIVE CASES
		{
			name:           "Student Access - Own Endpoint",
			endpoint:       "/api/student/characters",
			role:           "student",
			expectedStatus: http.StatusOK,
		},
		{
			name:           "Contributor Access - Student Endpoint",
			endpoint:       "/api/student/characters",
			role:           "contributor",
			expectedStatus: http.StatusOK,
		},
		// NEGATIVE CASES (D.3)
		{
			name:           "Student Access - Contributor Endpoint (Forbidden)",
			endpoint:       "/api/contributor/questions",
			role:           "student",
			expectedStatus: http.StatusForbidden,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", tt.endpoint, nil)
			req.Header.Set("Authorization", "Bearer "+tokens[tt.role])

			rr := httptest.NewRecorder()
			router := mux.NewRouter()

			studentRouter := router.PathPrefix("/api/student").Subrouter()
			studentRouter.Use(middleware.AuthMiddleware, middleware.RoleMiddleware("student", "contributor", "moderator"))
			studentRouter.HandleFunc("/characters", handlers.GetCharacters).Methods("GET")

			contributorRouter := router.PathPrefix("/api/contributor").Subrouter()
			contributorRouter.Use(middleware.AuthMiddleware, middleware.RoleMiddleware("contributor", "moderator"))
			contributorRouter.HandleFunc("/questions", handlers.GetContributorQuestions).Methods("GET")

			router.ServeHTTP(rr, req)

			if status := rr.Code; status != tt.expectedStatus {
				t.Errorf("handler returned wrong status code: got %v want %v", status, tt.expectedStatus)
			}
		})
	}
}
