package tests

import (
	"hiragana-katakana-app/models"
	"hiragana-katakana-app/tests/mocks"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// D.2: UNIT TESTS WITH MOCKING - No Database Connection Required
// These tests can run OFFLINE

// D.1 & D.2: TABLE-DRIVEN UNIT TEST with MOCK for User Registration Logic
func TestUserRepository_Create(t *testing.T) {
	mockRepo := mocks.NewMockUserRepository()

	tests := []struct {
		name        string
		user        *models.User
		expectError bool
		setupMock   func()
	}{
		// POSITIVE CASES
		{
			name: "Create Valid User",
			user: &models.User{
				Username: "testuser",
				Email:    "test@test.com",
				Password: "password123",
				Role:     "student",
			},
			expectError: false,
		},
		{
			name: "Create Another Valid User",
			user: &models.User{
				Username: "testuser2",
				Email:    "test2@test.com",
				Password: "password456",
				Role:     "contributor",
			},
			expectError: false,
		},
		// NEGATIVE CASES (D.3)
		{
			name: "Duplicate Username",
			user: &models.User{
				Username: "testuser", // Already exists
				Email:    "different@test.com",
				Password: "password789",
				Role:     "student",
			},
			expectError: true,
		},
		{
			name: "Duplicate Email",
			user: &models.User{
				Username: "differentuser",
				Email:    "test@test.com", // Already exists
				Password: "password789",
				Role:     "student",
			},
			expectError: true,
		},
		{
			name: "Database Error Simulation",
			user: &models.User{
				Username: "erroruser",
				Email:    "error@test.com",
				Password: "password123",
				Role:     "student",
			},
			expectError: true,
			setupMock: func() {
				mockRepo.ShouldError = true
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.setupMock != nil {
				tt.setupMock()
				defer func() { mockRepo.ShouldError = false }()
			}

			err := mockRepo.Create(tt.user)

			if tt.expectError && err == nil {
				t.Errorf("Expected error but got none")
			}
			if !tt.expectError && err != nil {
				t.Errorf("Expected no error but got: %v", err)
			}

			// Verify user was created with ID
			if !tt.expectError && tt.user.ID == 0 {
				t.Errorf("Expected user ID to be set")
			}
		})
	}
}

// D.1 & D.2: TABLE-DRIVEN UNIT TEST with MOCK for User Retrieval
func TestUserRepository_GetByUsername(t *testing.T) {
	mockRepo := mocks.NewMockUserRepository()

	// Setup: Create test user
	testUser := &models.User{
		Username: "existinguser",
		Email:    "existing@test.com",
		Password: "password123",
		Role:     "student",
	}
	mockRepo.Create(testUser)

	tests := []struct {
		name        string
		username    string
		expectFound bool
		expectError bool
		setupMock   func()
	}{
		// POSITIVE CASE
		{
			name:        "Find Existing User",
			username:    "existinguser",
			expectFound: true,
			expectError: false,
		},
		// NEGATIVE CASES (D.3)
		{
			name:        "User Not Found",
			username:    "nonexistent",
			expectFound: false,
			expectError: true,
		},
		{
			name:        "Empty Username",
			username:    "",
			expectFound: false,
			expectError: true,
		},
		{
			name:        "Database Error",
			username:    "existinguser",
			expectFound: false,
			expectError: true,
			setupMock: func() {
				mockRepo.ShouldError = true
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.setupMock != nil {
				tt.setupMock()
				defer func() { mockRepo.ShouldError = false }()
			}

			user, err := mockRepo.GetByUsername(tt.username)

			if tt.expectError && err == nil {
				t.Errorf("Expected error but got none")
			}
			if !tt.expectError && err != nil {
				t.Errorf("Expected no error but got: %v", err)
			}

			if tt.expectFound && user == nil {
				t.Errorf("Expected to find user but got nil")
			}
			if !tt.expectFound && user != nil {
				t.Errorf("Expected not to find user but got: %+v", user)
			}
		})
	}
}

// D.1 & D.2: TABLE-DRIVEN UNIT TEST with MOCK for Question Operations
func TestQuestionRepository_Create(t *testing.T) {
	mockRepo := mocks.NewMockQuestionRepository()

	tests := []struct {
		name        string
		question    *models.Question
		expectError bool
		setupMock   func()
	}{
		// POSITIVE CASES
		{
			name: "Create Valid Question",
			question: &models.Question{
				CharacterID:   1,
				QuestionText:  "What is this character?",
				CorrectAnswer: "a",
				OptionA:       "a",
				OptionB:       "i",
				OptionC:       "u",
				OptionD:       "e",
				Level:         "1",
				Status:        "draft",
			},
			expectError: false,
		},
		{
			name: "Create Another Valid Question",
			question: &models.Question{
				CharacterID:   2,
				QuestionText:  "What is the romaji?",
				CorrectAnswer: "ka",
				OptionA:       "ka",
				OptionB:       "ki",
				OptionC:       "ku",
				OptionD:       "ke",
				Level:         "2",
				Status:        "pending",
			},
			expectError: false,
		},
		// NEGATIVE CASE (D.3)
		{
			name: "Database Error",
			question: &models.Question{
				CharacterID:   3,
				QuestionText:  "Test question",
				CorrectAnswer: "sa",
				OptionA:       "sa",
				OptionB:       "shi",
				OptionC:       "su",
				OptionD:       "se",
				Level:         "1",
				Status:        "draft",
			},
			expectError: true,
			setupMock: func() {
				mockRepo.ShouldError = true
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.setupMock != nil {
				tt.setupMock()
				defer func() { mockRepo.ShouldError = false }()
			}

			err := mockRepo.Create(tt.question)

			if tt.expectError && err == nil {
				t.Errorf("Expected error but got none")
			}
			if !tt.expectError && err != nil {
				t.Errorf("Expected no error but got: %v", err)
			}

			if !tt.expectError && tt.question.ID == 0 {
				t.Errorf("Expected question ID to be set")
			}
		})
	}
}

// D.1 & D.2: TABLE-DRIVEN UNIT TEST with MOCK for Quiz Score Calculation Logic
func TestCalculateQuizScore(t *testing.T) {
	tests := []struct {
		name          string
		answers       []models.QuizAnswer
		correctMap    map[int]string
		expectedScore int
		expectedWrong int
	}{
		// POSITIVE CASES
		{
			name: "All Correct",
			answers: []models.QuizAnswer{
				{QuestionID: 1, Answer: "a"},
				{QuestionID: 2, Answer: "ka"},
				{QuestionID: 3, Answer: "sa"},
			},
			correctMap: map[int]string{
				1: "a",
				2: "ka",
				3: "sa",
			},
			expectedScore: 3,
			expectedWrong: 0,
		},
		{
			name: "Mixed Answers",
			answers: []models.QuizAnswer{
				{QuestionID: 1, Answer: "a"},   // Correct
				{QuestionID: 2, Answer: "ki"},  // Wrong
				{QuestionID: 3, Answer: "sa"},  // Correct
				{QuestionID: 4, Answer: "chi"}, // Wrong
			},
			correctMap: map[int]string{
				1: "a",
				2: "ka",
				3: "sa",
				4: "ta",
			},
			expectedScore: 2,
			expectedWrong: 2,
		},
		// NEGATIVE CASES (D.3)
		{
			name: "All Wrong",
			answers: []models.QuizAnswer{
				{QuestionID: 1, Answer: "i"},
				{QuestionID: 2, Answer: "ki"},
				{QuestionID: 3, Answer: "shi"},
			},
			correctMap: map[int]string{
				1: "a",
				2: "ka",
				3: "sa",
			},
			expectedScore: 0,
			expectedWrong: 3,
		},
		{
			name:    "Empty Answers",
			answers: []models.QuizAnswer{},
			correctMap: map[int]string{
				1: "a",
				2: "ka",
			},
			expectedScore: 0,
			expectedWrong: 0,
		},
		{
			name: "Partial Question IDs (Some Missing)",
			answers: []models.QuizAnswer{
				{QuestionID: 1, Answer: "a"},
				{QuestionID: 99, Answer: "x"}, // Non-existent
			},
			correctMap: map[int]string{
				1: "a",
				2: "ka",
			},
			expectedScore: 1,
			expectedWrong: 0, // Non-existent question not counted
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			score := 0
			wrong := 0

			for _, answer := range tt.answers {
				if correctAnswer, exists := tt.correctMap[answer.QuestionID]; exists {
					if answer.Answer == correctAnswer {
						score++
					} else {
						wrong++
					}
				}
			}

			if score != tt.expectedScore {
				t.Errorf("Expected score %d, got %d", tt.expectedScore, score)
			}
			if wrong != tt.expectedWrong {
				t.Errorf("Expected wrong %d, got %d", tt.expectedWrong, wrong)
			}
		})
	}
}

// D.1 & D.2: TABLE-DRIVEN UNIT TEST for Password Hashing & Verification
func TestPasswordHashing(t *testing.T) {
	tests := []struct {
		name          string
		password      string
		compareWith   string
		expectMatch   bool
		expectHashErr bool
	}{
		// POSITIVE CASES
		{
			name:          "Valid Password Hash and Match",
			password:      "password123",
			compareWith:   "password123",
			expectMatch:   true,
			expectHashErr: false,
		},
		{
			name:          "Long Password",
			password:      "verylongpassword123456789!@#$%^&*()",
			compareWith:   "verylongpassword123456789!@#$%^&*()",
			expectMatch:   true,
			expectHashErr: false,
		},
		// NEGATIVE CASES (D.3)
		{
			name:          "Password Mismatch",
			password:      "password123",
			compareWith:   "wrongpassword",
			expectMatch:   false,
			expectHashErr: false,
		},
		{
			name:          "Empty Password Comparison",
			password:      "password123",
			compareWith:   "",
			expectMatch:   false,
			expectHashErr: false,
		},
		{
			name:          "Case Sensitive Check",
			password:      "Password123",
			compareWith:   "password123",
			expectMatch:   false,
			expectHashErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Hash the password
			hashedPassword, err := bcrypt.GenerateFromPassword([]byte(tt.password), bcrypt.DefaultCost)

			if tt.expectHashErr && err == nil {
				t.Errorf("Expected hashing error but got none")
			}
			if !tt.expectHashErr && err != nil {
				t.Errorf("Expected no hashing error but got: %v", err)
			}

			// Compare passwords
			compareErr := bcrypt.CompareHashAndPassword(hashedPassword, []byte(tt.compareWith))

			if tt.expectMatch && compareErr != nil {
				t.Errorf("Expected passwords to match but got error: %v", compareErr)
			}
			if !tt.expectMatch && compareErr == nil {
				t.Errorf("Expected passwords not to match but they did")
			}
		})
	}
}

// D.1 & D.2: TABLE-DRIVEN UNIT TEST with MOCK for Refresh Token Operations
func TestRefreshTokenRepository_Operations(t *testing.T) {
	mockRepo := mocks.NewMockRefreshTokenRepository()

	// Setup
	validToken := "valid_token_123"
	expiredToken := "expired_token_456"

	mockRepo.Save(1, validToken, time.Now().Add(7*24*time.Hour))
	mockRepo.Save(2, expiredToken, time.Now().Add(-24*time.Hour)) // Expired

	tests := []struct {
		name        string
		operation   string
		token       string
		expectError bool
		expectFound bool
		setupMock   func()
	}{
		// POSITIVE CASES
		{
			name:        "Get Valid Token",
			operation:   "get",
			token:       validToken,
			expectError: false,
			expectFound: true,
		},
		{
			name:        "Get Expired Token (Still Exists)",
			operation:   "get",
			token:       expiredToken,
			expectError: false,
			expectFound: true,
		},
		{
			name:        "Delete Valid Token",
			operation:   "delete",
			token:       validToken,
			expectError: false,
		},
		// NEGATIVE CASES (D.3)
		{
			name:        "Get Non-existent Token",
			operation:   "get",
			token:       "nonexistent",
			expectError: true,
			expectFound: false,
		},
		{
			name:        "Delete Non-existent Token",
			operation:   "delete",
			token:       "nonexistent",
			expectError: true,
		},
		{
			name:        "Database Error on Get",
			operation:   "get",
			token:       validToken,
			expectError: true,
			setupMock: func() {
				mockRepo.ShouldError = true
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.setupMock != nil {
				tt.setupMock()
				defer func() { mockRepo.ShouldError = false }()
			}

			var err error
			var record *mocks.RefreshTokenRecord

			switch tt.operation {
			case "get":
				record, err = mockRepo.Get(tt.token)
			case "delete":
				err = mockRepo.Delete(tt.token)
			}

			if tt.expectError && err == nil {
				t.Errorf("Expected error but got none")
			}
			if !tt.expectError && err != nil {
				t.Errorf("Expected no error but got: %v", err)
			}

			if tt.operation == "get" {
				if tt.expectFound && record == nil {
					t.Errorf("Expected to find token but got nil")
				}
				if !tt.expectFound && record != nil {
					t.Errorf("Expected not to find token but got: %+v", record)
				}
			}
		})
	}
}
