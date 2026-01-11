package models

import "time"

// User represents a user in the system
type User struct {
	ID        int       `json:"id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	Password  string    `json:"-"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// RegisterRequest for user registration
type RegisterRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Role     string `json:"role"` // student, contributor only (moderator excluded)
}

// LoginRequest for user login
type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// LoginResponse after successful login
type LoginResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	User         User   `json:"user"`
}

// RefreshTokenRequest for token refresh
type RefreshTokenRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// Character represents Hiragana or Katakana character
type Character struct {
	ID        int       `json:"id"`
	Character string    `json:"character"`
	Romaji    string    `json:"romaji"`
	Type      string    `json:"type"` // hiragana or katakana
	CreatedAt time.Time `json:"created_at"`
}

// Question represents a quiz question
type Question struct {
	ID            int       `json:"id"`
	QuizSetID     *int      `json:"quiz_set_id,omitempty"`
	CharacterID   int       `json:"character_id"`            // For backward compatibility
	CharacterIDs  string    `json:"character_ids,omitempty"` // NEW: Comma-separated character IDs
	QuestionText  string    `json:"question_text"`
	CorrectAnswer string    `json:"correct_answer"`
	OptionA       string    `json:"option_a"`
	OptionB       string    `json:"option_b"`
	OptionC       string    `json:"option_c"`
	OptionD       string    `json:"option_d"`
	Level         string    `json:"level"` // 1-10
	Status        string    `json:"status"`
	ContributorID *int      `json:"contributor_id,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// QuizSet represents a collection of questions created together
type QuizSet struct {
	ID               int        `json:"id"`
	Title            string     `json:"title"`
	Description      string     `json:"description,omitempty"`
	Level            string     `json:"level"`              // 1-10
	TimeLimitMinutes int        `json:"time_limit_minutes"` // NEW: Time limit in minutes
	Status           string     `json:"status"`
	ContributorID    int        `json:"contributor_id"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
	Questions        []Question `json:"questions,omitempty"`
}

// CreateQuizSetRequest for creating new quiz set with multiple questions
type CreateQuizSetRequest struct {
	Title            string                       `json:"title"`
	Description      string                       `json:"description,omitempty"`
	Level            string                       `json:"level"`              // 1-10
	TimeLimitMinutes int                          `json:"time_limit_minutes"` // NEW: Time limit
	Questions        []CreateQuestionInSetRequest `json:"questions"`
}

// CreateQuestionInSetRequest for questions within a quiz set
type CreateQuestionInSetRequest struct {
	CharacterID   int    `json:"character_id"`            // For backward compatibility
	CharacterIDs  string `json:"character_ids,omitempty"` // NEW: Comma-separated IDs
	QuestionText  string `json:"question_text"`
	CorrectAnswer string `json:"correct_answer"`
	OptionA       string `json:"option_a"`
	OptionB       string `json:"option_b"`
	OptionC       string `json:"option_c"`
	OptionD       string `json:"option_d"`
}

// Legacy - keep for backward compatibility
type CreateQuestionRequest struct {
	CharacterID   int    `json:"character_id"`
	QuestionText  string `json:"question_text"`
	CorrectAnswer string `json:"correct_answer"`
	OptionA       string `json:"option_a"`
	OptionB       string `json:"option_b"`
	OptionC       string `json:"option_c"`
	OptionD       string `json:"option_d"`
	Level         string `json:"level"` // 1-10
}

// QuizAttempt represents a quiz attempt by a user
type QuizAttempt struct {
	ID             int       `json:"id"`
	UserID         int       `json:"user_id"`
	Level          string    `json:"level"` // 1-10
	Score          int       `json:"score"`
	TotalQuestions int       `json:"total_questions"`
	CompletedAt    time.Time `json:"completed_at"`
}

// SubmitQuizRequest for submitting quiz answers
type SubmitQuizRequest struct {
	Level   string       `json:"level"` // 1-10
	Answers []QuizAnswer `json:"answers"`
}

// QuizAnswer represents a single answer in quiz submission
type QuizAnswer struct {
	QuestionID int    `json:"question_id"`
	Answer     string `json:"answer"`
}

// LeaderboardEntry represents a leaderboard entry
type LeaderboardEntry struct {
	Username      string  `json:"username"`
	TotalScore    int     `json:"total_score"`
	TotalAttempts int     `json:"total_attempts"`
	AverageScore  float64 `json:"average_score"`
}

// UpdateUserRequest for updating user data
type UpdateUserRequest struct {
	Username string `json:"username,omitempty"`
	Email    string `json:"email,omitempty"`
	Role     string `json:"role,omitempty"`
}

// ErrorResponse for API errors
type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
	Code    int    `json:"code"`
}

// SuccessResponse for API success
type SuccessResponse struct {
	Success bool        `json:"success"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// NEW: StudentHearts represents student heart system
type StudentHearts struct {
	UserID    int       `json:"user_id"`
	Hearts    int       `json:"hearts"`
	LastReset time.Time `json:"last_reset"`
	UpdatedAt time.Time `json:"updated_at"`
}

// NEW: StudentProgress represents student level progress
type StudentProgress struct {
	UserID         int        `json:"user_id"`
	Level          string     `json:"level"`
	BestScore      int        `json:"best_score"`
	TotalQuestions int        `json:"total_questions"`
	Percentage     float64    `json:"percentage"`
	Completed      bool       `json:"completed"` // true if percentage >= 60
	CompletedAt    *time.Time `json:"completed_at,omitempty"`
}
