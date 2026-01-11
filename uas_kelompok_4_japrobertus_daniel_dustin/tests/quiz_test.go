package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"hiragana-katakana-app/config"
	"hiragana-katakana-app/handlers"
	"hiragana-katakana-app/middleware"
	"hiragana-katakana-app/models"
	"hiragana-katakana-app/utils"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/gorilla/mux"
)

// Helper function to create test user and get token
func createTestUserAndGetToken(username, role string) string {
	registerPayload := models.RegisterRequest{
		Username: username,
		Email:    username + "@test.com",
		Password: "password123",
		Role:     role,
	}
	body, _ := json.Marshal(registerPayload)
	req, _ := http.NewRequest("POST", "/api/auth/register", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	handler := http.HandlerFunc(handlers.Register)
	handler.ServeHTTP(rr, req)

	loginPayload := models.LoginRequest{
		Username: username,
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
	return loginResponse.AccessToken
}

// Helper to add user context to request
func addUserContext(req *http.Request, token string) *http.Request {
	claims, err := utils.ValidateAccessToken(token)
	if err != nil {
		return req
	}
	ctx := context.WithValue(req.Context(), middleware.UserContextKey, claims)
	return req.WithContext(ctx)
}

// D.1: TABLE-DRIVEN TESTS for Get Characters
func TestGetCharacters(t *testing.T) {
	setupTestDB()
	defer teardownTestDB()

	token := createTestUserAndGetToken("testcharuser", "student")

	tests := []struct {
		name           string
		queryParams    string
		expectedStatus int
		expectData     bool
	}{
		// POSITIVE CASES
		{
			name:           "Get All Characters",
			queryParams:    "",
			expectedStatus: http.StatusOK,
			expectData:     true,
		},
		{
			name:           "Get Hiragana Only",
			queryParams:    "?type=hiragana",
			expectedStatus: http.StatusOK,
			expectData:     true,
		},
		{
			name:           "Get Katakana Only",
			queryParams:    "?type=katakana",
			expectedStatus: http.StatusOK,
			expectData:     true,
		},
		{
			name:           "Search by Romaji",
			queryParams:    "?search=ka",
			expectedStatus: http.StatusOK,
			expectData:     true,
		},
		// NEGATIVE CASES (D.3)
		{
			name:           "Invalid Type",
			queryParams:    "?type=invalid",
			expectedStatus: http.StatusBadRequest,
			expectData:     false,
		},
		{
			name:           "Invalid Type - Number",
			queryParams:    "?type=123",
			expectedStatus: http.StatusBadRequest,
			expectData:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url := "/api/student/characters" + tt.queryParams

			req, _ := http.NewRequest("GET", url, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			req = addUserContext(req, token)

			rr := httptest.NewRecorder()
			handler := http.HandlerFunc(handlers.GetCharacters)
			handler.ServeHTTP(rr, req)

			if status := rr.Code; status != tt.expectedStatus {
				t.Errorf("handler returned wrong status code: got %v want %v", status, tt.expectedStatus)
			}

			if tt.expectData {
				var response models.SuccessResponse
				json.Unmarshal(rr.Body.Bytes(), &response)
				if response.Data == nil {
					t.Errorf("Expected data, got nil")
				}
			}
		})
	}
}

// D.1: TABLE-DRIVEN TESTS for Create Question (Contributor)
func TestCreateQuestion(t *testing.T) {
	setupTestDB()
	defer teardownTestDB()

	contributorToken := createTestUserAndGetToken("testcreateqcontrib", "contributor")

	// Get a character ID for testing
	var characterID int
	config.DB.QueryRow("SELECT id FROM characters LIMIT 1").Scan(&characterID)

	tests := []struct {
		name           string
		token          string
		payload        models.CreateQuestionRequest
		expectedStatus int
		expectSuccess  bool
	}{
		// POSITIVE CASE
		{
			name:  "Valid Question Creation",
			token: contributorToken,
			payload: models.CreateQuestionRequest{
				CharacterID:   characterID,
				QuestionText:  "Test Question: What is this character?",
				CorrectAnswer: "a",
				OptionA:       "a",
				OptionB:       "i",
				OptionC:       "u",
				OptionD:       "e",
				Level:         "1",
			},
			expectedStatus: http.StatusCreated,
			expectSuccess:  true,
		},
		// NEGATIVE CASES (D.3)
		{
			name:  "Invalid - Empty Question Text",
			token: contributorToken,
			payload: models.CreateQuestionRequest{
				CharacterID:   characterID,
				QuestionText:  "",
				CorrectAnswer: "a",
				OptionA:       "a",
				OptionB:       "i",
				OptionC:       "u",
				OptionD:       "e",
				Level:         "1",
			},
			expectedStatus: http.StatusBadRequest,
			expectSuccess:  false,
		},
		{
			name:  "Invalid - Empty Correct Answer",
			token: contributorToken,
			payload: models.CreateQuestionRequest{
				CharacterID:   characterID,
				QuestionText:  "Test Question",
				CorrectAnswer: "",
				OptionA:       "a",
				OptionB:       "i",
				OptionC:       "u",
				OptionD:       "e",
				Level:         "1",
			},
			expectedStatus: http.StatusBadRequest,
			expectSuccess:  false,
		},
		{
			name:  "Invalid - Zero Character ID",
			token: contributorToken,
			payload: models.CreateQuestionRequest{
				CharacterID:   0,
				QuestionText:  "Test Question",
				CorrectAnswer: "a",
				OptionA:       "a",
				OptionB:       "i",
				OptionC:       "u",
				OptionD:       "e",
				Level:         "1",
			},
			expectedStatus: http.StatusInternalServerError, // Will fail FK constraint
			expectSuccess:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, _ := json.Marshal(tt.payload)
			req, _ := http.NewRequest("POST", "/api/contributor/questions", bytes.NewBuffer(body))
			req.Header.Set("Authorization", "Bearer "+tt.token)
			req.Header.Set("Content-Type", "application/json")
			req = addUserContext(req, tt.token)

			rr := httptest.NewRecorder()
			handler := http.HandlerFunc(handlers.CreateQuestion)
			handler.ServeHTTP(rr, req)

			if status := rr.Code; status != tt.expectedStatus {
				t.Errorf("handler returned wrong status code: got %v want %v, body: %s",
					status, tt.expectedStatus, rr.Body.String())
			}
		})
	}
}

// D.1: TABLE-DRIVEN TESTS for Get Quiz
func TestGetQuiz(t *testing.T) {
	setupTestDB()
	defer teardownTestDB()

	token := createTestUserAndGetToken("testquizuser", "student")

	// Create test approved questions
	var characterID int
	config.DB.QueryRow("SELECT id FROM characters LIMIT 1").Scan(&characterID)

	// Create quiz set
	var quizSetID int
	config.DB.QueryRow(`
		INSERT INTO quiz_sets (title, description, level, time_limit_minutes, contributor_id, status)
		VALUES ('Test Quiz Set', 'Test Description', '1', 10, 
			(SELECT id FROM users WHERE username = 'admin'), 'approved')
		RETURNING id
	`).Scan(&quizSetID)

	// Create questions
	for i := 0; i < 5; i++ {
		config.DB.Exec(`
			INSERT INTO questions (quiz_set_id, character_id, question_text, correct_answer, option_a, option_b, option_c, option_d, level, status)
			VALUES ($1, $2, $3, 'a', 'a', 'i', 'u', 'e', '1', 'approved')`,
			quizSetID, characterID, "Test Quiz Question "+strconv.Itoa(i))
	}

	tests := []struct {
		name            string
		level           string
		expectedStatus  int
		expectQuestions bool
	}{
		// POSITIVE CASES
		{
			name:            "Get Level 1 Quiz",
			level:           "1",
			expectedStatus:  http.StatusOK,
			expectQuestions: true,
		},
		// NEGATIVE CASES (D.3)
		{
			name:            "Invalid Level - String",
			level:           "invalid",
			expectedStatus:  http.StatusBadRequest,
			expectQuestions: false,
		},
		{
			name:            "Invalid Level - Too High",
			level:           "99",
			expectedStatus:  http.StatusBadRequest,
			expectQuestions: false,
		},
		{
			name:            "Invalid Level - Negative",
			level:           "-1",
			expectedStatus:  http.StatusBadRequest,
			expectQuestions: false,
		},
		{
			name:            "Invalid Level - Zero",
			level:           "0",
			expectedStatus:  http.StatusBadRequest,
			expectQuestions: false,
		},
		{
			name:            "No Questions Available (Level 2)",
			level:           "2",
			expectedStatus:  http.StatusNotFound,
			expectQuestions: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", "/api/student/quiz/"+tt.level, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			req = addUserContext(req, token)

			rr := httptest.NewRecorder()
			router := mux.NewRouter()
			router.HandleFunc("/api/student/quiz/{level}", handlers.GetQuiz).Methods("GET")
			router.ServeHTTP(rr, req)

			if status := rr.Code; status != tt.expectedStatus {
				t.Errorf("handler returned wrong status code: got %v want %v", status, tt.expectedStatus)
			}

			if tt.expectQuestions {
				var response models.SuccessResponse
				json.Unmarshal(rr.Body.Bytes(), &response)
				if response.Data == nil {
					t.Errorf("Expected questions data, got nil")
				}
			}
		})
	}
}

// D.1: TABLE-DRIVEN TESTS for Submit Quiz
func TestSubmitQuiz(t *testing.T) {
	setupTestDB()
	defer teardownTestDB()

	token := createTestUserAndGetToken("testsubmitquizuser", "student")

	// Create test questions
	var questionIDs []int
	var characterID int
	config.DB.QueryRow("SELECT id FROM characters LIMIT 1").Scan(&characterID)

	// Create quiz set
	var quizSetID int
	config.DB.QueryRow(`
		INSERT INTO quiz_sets (title, description, level, time_limit_minutes, contributor_id, status)
		VALUES ('Submit Test Quiz', 'Test', '1', 10, 
			(SELECT id FROM users WHERE username = 'admin'), 'approved')
		RETURNING id
	`).Scan(&quizSetID)

	for i := 0; i < 3; i++ {
		var qID int
		config.DB.QueryRow(`
			INSERT INTO questions (quiz_set_id, character_id, question_text, correct_answer, option_a, option_b, option_c, option_d, level, status)
			VALUES ($1, $2, $3, 'a', 'a', 'i', 'u', 'e', '1', 'approved')
			RETURNING id`,
			quizSetID, characterID, "Test Submit Quiz Question "+strconv.Itoa(i)).Scan(&qID)
		questionIDs = append(questionIDs, qID)
	}

	tests := []struct {
		name           string
		payload        models.SubmitQuizRequest
		expectedStatus int
		expectScore    bool
	}{
		// POSITIVE CASES
		{
			name: "Submit Quiz - All Correct Answers",
			payload: models.SubmitQuizRequest{
				Level: "1",
				Answers: []models.QuizAnswer{
					{QuestionID: questionIDs[0], Answer: "a"},
					{QuestionID: questionIDs[1], Answer: "a"},
					{QuestionID: questionIDs[2], Answer: "a"},
				},
			},
			expectedStatus: http.StatusOK,
			expectScore:    true,
		},
		{
			name: "Submit Quiz - Mixed Answers",
			payload: models.SubmitQuizRequest{
				Level: "1",
				Answers: []models.QuizAnswer{
					{QuestionID: questionIDs[0], Answer: "a"},
					{QuestionID: questionIDs[1], Answer: "i"}, // Wrong
					{QuestionID: questionIDs[2], Answer: "a"},
				},
			},
			expectedStatus: http.StatusOK,
			expectScore:    true,
		},
		{
			name: "Submit Quiz - All Wrong Answers",
			payload: models.SubmitQuizRequest{
				Level: "1",
				Answers: []models.QuizAnswer{
					{QuestionID: questionIDs[0], Answer: "i"},
					{QuestionID: questionIDs[1], Answer: "u"},
					{QuestionID: questionIDs[2], Answer: "e"},
				},
			},
			expectedStatus: http.StatusOK,
			expectScore:    true,
		},
		// NEGATIVE CASES (D.3)
		{
			name: "Invalid - Empty Quiz",
			payload: models.SubmitQuizRequest{
				Level:   "1",
				Answers: []models.QuizAnswer{},
			},
			expectedStatus: http.StatusBadRequest,
			expectScore:    false,
		},
		{
			name: "Invalid - Empty Level",
			payload: models.SubmitQuizRequest{
				Level: "",
				Answers: []models.QuizAnswer{
					{QuestionID: questionIDs[0], Answer: "a"},
				},
			},
			expectedStatus: http.StatusOK, // Will still process but might fail internally
			expectScore:    true,
		},
		{
			name: "Invalid - Non-existent Question ID",
			payload: models.SubmitQuizRequest{
				Level: "1",
				Answers: []models.QuizAnswer{
					{QuestionID: 99999, Answer: "a"},
				},
			},
			expectedStatus: http.StatusOK, // Will process but question won't be found
			expectScore:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, _ := json.Marshal(tt.payload)
			req, _ := http.NewRequest("POST", "/api/student/quiz/submit", bytes.NewBuffer(body))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			req = addUserContext(req, token)

			rr := httptest.NewRecorder()
			handler := http.HandlerFunc(handlers.SubmitQuiz)
			handler.ServeHTTP(rr, req)

			if status := rr.Code; status != tt.expectedStatus {
				t.Errorf("handler returned wrong status code: got %v want %v", status, tt.expectedStatus)
			}

			if tt.expectScore {
				var response models.SuccessResponse
				json.Unmarshal(rr.Body.Bytes(), &response)
				data := response.Data.(map[string]interface{})
				if _, ok := data["score"]; !ok {
					t.Errorf("Expected score in response")
				}
			}
		})
	}
}

// D.1: TABLE-DRIVEN TESTS for Leaderboard
func TestGetLeaderboard(t *testing.T) {
	setupTestDB()
	defer teardownTestDB()

	// Create test users and quiz attempts
	for i := 1; i <= 3; i++ {
		username := "testleader" + strconv.Itoa(i)
		createTestUserAndGetToken(username, "student")

		// Get user ID
		var userID int
		config.DB.QueryRow("SELECT id FROM users WHERE username = $1", username).Scan(&userID)

		// Create quiz attempts
		config.DB.Exec(
			"INSERT INTO quiz_attempts (user_id, level, score, total_questions) VALUES ($1, '1', $2, 10)",
			userID, i*3,
		)
	}

	token := createTestUserAndGetToken("testleaderviewer", "student")

	tests := []struct {
		name           string
		queryParams    string
		expectedStatus int
		expectData     bool
	}{
		// POSITIVE CASES
		{
			name:           "Get All Leaderboard",
			queryParams:    "",
			expectedStatus: http.StatusOK,
			expectData:     true,
		},
		{
			name:           "Get Leaderboard - Level 1",
			queryParams:    "?level=1",
			expectedStatus: http.StatusOK,
			expectData:     true,
		},
		// NEGATIVE CASES (D.3)
		{
			name:           "Invalid Level Filter",
			queryParams:    "?level=invalid",
			expectedStatus: http.StatusBadRequest,
			expectData:     false,
		},
		{
			name:           "Invalid Level - Too High",
			queryParams:    "?level=99",
			expectedStatus: http.StatusBadRequest,
			expectData:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", "/api/student/leaderboard"+tt.queryParams, nil)
			req.Header.Set("Authorization", "Bearer "+token)
			req = addUserContext(req, token)

			rr := httptest.NewRecorder()
			handler := http.HandlerFunc(handlers.GetLeaderboard)
			handler.ServeHTTP(rr, req)

			if status := rr.Code; status != tt.expectedStatus {
				t.Errorf("handler returned wrong status code: got %v want %v", status, tt.expectedStatus)
			}

			if tt.expectData {
				var response models.SuccessResponse
				json.Unmarshal(rr.Body.Bytes(), &response)

				if response.Data == nil {
					t.Errorf("Expected leaderboard data, got nil")
				}
			}
		})
	}
}
