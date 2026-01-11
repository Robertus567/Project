package mocks

import (
	"database/sql"
	"errors"
	"hiragana-katakana-app/models"
	"time"
)

// D.2: MOCK REPOSITORY for Unit Testing (No Real DB Connection)
// This allows tests to run OFFLINE without actual database

// MockUserRepository simulates database operations for users
type MockUserRepository struct {
	Users       map[int]*models.User
	NextID      int
	ShouldError bool
}

func NewMockUserRepository() *MockUserRepository {
	return &MockUserRepository{
		Users:  make(map[int]*models.User),
		NextID: 1,
	}
}

func (m *MockUserRepository) Create(user *models.User) error {
	if m.ShouldError {
		return errors.New("mock database error")
	}

	// Check for duplicate username/email
	for _, u := range m.Users {
		if u.Username == user.Username {
			return errors.New("username already exists")
		}
		if u.Email == user.Email {
			return errors.New("email already exists")
		}
	}

	user.ID = m.NextID
	user.CreatedAt = time.Now()
	user.UpdatedAt = time.Now()
	m.Users[m.NextID] = user
	m.NextID++
	return nil
}

func (m *MockUserRepository) GetByUsername(username string) (*models.User, error) {
	if m.ShouldError {
		return nil, errors.New("mock database error")
	}

	for _, user := range m.Users {
		if user.Username == username {
			return user, nil
		}
	}
	return nil, sql.ErrNoRows
}

func (m *MockUserRepository) GetByID(id int) (*models.User, error) {
	if m.ShouldError {
		return nil, errors.New("mock database error")
	}

	user, exists := m.Users[id]
	if !exists {
		return nil, sql.ErrNoRows
	}
	return user, nil
}

func (m *MockUserRepository) Update(user *models.User) error {
	if m.ShouldError {
		return errors.New("mock database error")
	}

	if _, exists := m.Users[user.ID]; !exists {
		return sql.ErrNoRows
	}

	user.UpdatedAt = time.Now()
	m.Users[user.ID] = user
	return nil
}

func (m *MockUserRepository) Delete(id int) error {
	if m.ShouldError {
		return errors.New("mock database error")
	}

	if _, exists := m.Users[id]; !exists {
		return sql.ErrNoRows
	}

	delete(m.Users, id)
	return nil
}

func (m *MockUserRepository) GetAll() ([]*models.User, error) {
	if m.ShouldError {
		return nil, errors.New("mock database error")
	}

	users := make([]*models.User, 0, len(m.Users))
	for _, user := range m.Users {
		users = append(users, user)
	}
	return users, nil
}

// MockQuestionRepository simulates database operations for questions
type MockQuestionRepository struct {
	Questions   map[int]*models.Question
	NextID      int
	ShouldError bool
}

func NewMockQuestionRepository() *MockQuestionRepository {
	return &MockQuestionRepository{
		Questions: make(map[int]*models.Question),
		NextID:    1,
	}
}

func (m *MockQuestionRepository) Create(question *models.Question) error {
	if m.ShouldError {
		return errors.New("mock database error")
	}

	question.ID = m.NextID
	question.CreatedAt = time.Now()
	question.UpdatedAt = time.Now()
	m.Questions[m.NextID] = question
	m.NextID++
	return nil
}

func (m *MockQuestionRepository) GetByID(id int) (*models.Question, error) {
	if m.ShouldError {
		return nil, errors.New("mock database error")
	}

	question, exists := m.Questions[id]
	if !exists {
		return nil, sql.ErrNoRows
	}
	return question, nil
}

func (m *MockQuestionRepository) GetByLevel(level string) ([]*models.Question, error) {
	if m.ShouldError {
		return nil, errors.New("mock database error")
	}

	questions := make([]*models.Question, 0)
	for _, q := range m.Questions {
		if q.Level == level && q.Status == "approved" {
			questions = append(questions, q)
		}
	}
	return questions, nil
}

func (m *MockQuestionRepository) Update(question *models.Question) error {
	if m.ShouldError {
		return errors.New("mock database error")
	}

	if _, exists := m.Questions[question.ID]; !exists {
		return sql.ErrNoRows
	}

	question.UpdatedAt = time.Now()
	m.Questions[question.ID] = question
	return nil
}

func (m *MockQuestionRepository) Delete(id int) error {
	if m.ShouldError {
		return errors.New("mock database error")
	}

	if _, exists := m.Questions[id]; !exists {
		return sql.ErrNoRows
	}

	delete(m.Questions, id)
	return nil
}

// MockQuizAttemptRepository simulates database operations for quiz attempts
type MockQuizAttemptRepository struct {
	Attempts    map[int]*models.QuizAttempt
	NextID      int
	ShouldError bool
}

func NewMockQuizAttemptRepository() *MockQuizAttemptRepository {
	return &MockQuizAttemptRepository{
		Attempts: make(map[int]*models.QuizAttempt),
		NextID:   1,
	}
}

func (m *MockQuizAttemptRepository) Create(attempt *models.QuizAttempt) error {
	if m.ShouldError {
		return errors.New("mock database error")
	}

	attempt.ID = m.NextID
	attempt.CompletedAt = time.Now()
	m.Attempts[m.NextID] = attempt
	m.NextID++
	return nil
}

func (m *MockQuizAttemptRepository) GetByUserID(userID int) ([]*models.QuizAttempt, error) {
	if m.ShouldError {
		return nil, errors.New("mock database error")
	}

	attempts := make([]*models.QuizAttempt, 0)
	for _, a := range m.Attempts {
		if a.UserID == userID {
			attempts = append(attempts, a)
		}
	}
	return attempts, nil
}

func (m *MockQuizAttemptRepository) GetLeaderboard(level string) ([]*models.LeaderboardEntry, error) {
	if m.ShouldError {
		return nil, errors.New("mock database error")
	}

	// Simplified leaderboard logic for mock
	leaderboard := make([]*models.LeaderboardEntry, 0)
	return leaderboard, nil
}

// MockRefreshTokenRepository simulates database operations for refresh tokens
type MockRefreshTokenRepository struct {
	Tokens      map[string]*RefreshTokenRecord
	ShouldError bool
}

type RefreshTokenRecord struct {
	UserID    int
	Token     string
	ExpiresAt time.Time
}

func NewMockRefreshTokenRepository() *MockRefreshTokenRepository {
	return &MockRefreshTokenRepository{
		Tokens: make(map[string]*RefreshTokenRecord),
	}
}

func (m *MockRefreshTokenRepository) Save(userID int, token string, expiresAt time.Time) error {
	if m.ShouldError {
		return errors.New("mock database error")
	}

	m.Tokens[token] = &RefreshTokenRecord{
		UserID:    userID,
		Token:     token,
		ExpiresAt: expiresAt,
	}
	return nil
}

func (m *MockRefreshTokenRepository) Get(token string) (*RefreshTokenRecord, error) {
	if m.ShouldError {
		return nil, errors.New("mock database error")
	}

	record, exists := m.Tokens[token]
	if !exists {
		return nil, sql.ErrNoRows
	}
	return record, nil
}

func (m *MockRefreshTokenRepository) Delete(token string) error {
	if m.ShouldError {
		return errors.New("mock database error")
	}

	if _, exists := m.Tokens[token]; !exists {
		return sql.ErrNoRows
	}

	delete(m.Tokens, token)
	return nil
}

func (m *MockRefreshTokenRepository) DeleteExpired() error {
	if m.ShouldError {
		return errors.New("mock database error")
	}

	now := time.Now()
	for token, record := range m.Tokens {
		if record.ExpiresAt.Before(now) {
			delete(m.Tokens, token)
		}
	}
	return nil
}
