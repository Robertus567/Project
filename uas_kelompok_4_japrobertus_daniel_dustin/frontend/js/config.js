// API Base URL Configuration
const API_BASE_URL = 'http://localhost:8080/api';

const API_ENDPOINTS = {
    // Auth
    REGISTER: `${API_BASE_URL}/auth/register`,
    LOGIN: `${API_BASE_URL}/auth/login`,
    REFRESH: `${API_BASE_URL}/auth/refresh`,
    DELETE_QUIZ_SET: (id) => `${API_BASE_URL}/moderator/quiz-sets/${id}/delete`, // atau bisa pakai path yang sama dengan contributor
    
    // Student
    CHARACTERS: `${API_BASE_URL}/student/characters`,
    QUIZ: (level) => `${API_BASE_URL}/student/quiz/${level}`,
    SUBMIT_QUIZ: `${API_BASE_URL}/student/quiz/submit`,
    LEADERBOARD: `${API_BASE_URL}/student/leaderboard`,
    
    // Contributor - Quiz Sets 
    CONTRIBUTOR_QUIZ_SETS: `${API_BASE_URL}/contributor/quiz-sets`,
    CREATE_QUIZ_SET: `${API_BASE_URL}/contributor/quiz-sets`,
    QUIZ_SET_DETAILS: (id) => `${API_BASE_URL}/contributor/quiz-sets/${id}`,
    DELETE_QUIZ_SET: (id) => `${API_BASE_URL}/contributor/quiz-sets/${id}`,
    SUBMIT_QUIZ_SET: (id) => `${API_BASE_URL}/contributor/quiz-sets/${id}/submit`,
    
    // Contributor - Legacy single questions (backward compatibility)
    CONTRIBUTOR_QUESTIONS: `${API_BASE_URL}/contributor/questions`,
    CREATE_QUESTION: `${API_BASE_URL}/contributor/questions`,
    UPDATE_QUESTION: (id) => `${API_BASE_URL}/contributor/questions/${id}`,
    DELETE_QUESTION: (id) => `${API_BASE_URL}/contributor/questions/${id}`,
    SUBMIT_QUESTION: (id) => `${API_BASE_URL}/contributor/questions/submit/${id}`,
    
    // Moderator
    ALL_USERS: `${API_BASE_URL}/moderator/users`,
    UPDATE_USER: (id) => `${API_BASE_URL}/moderator/users/${id}`,
    DELETE_USER: (id) => `${API_BASE_URL}/moderator/users/${id}`,
    
    // Moderator - Quiz Sets
    PENDING_QUIZ_SETS: `${API_BASE_URL}/moderator/quiz-sets/pending`,
    QUIZ_SET_DETAILS_MOD: (id) => `${API_BASE_URL}/moderator/quiz-sets/${id}`,
    APPROVE_QUIZ_SET: (id) => `${API_BASE_URL}/moderator/quiz-sets/${id}/approve`,
    REJECT_QUIZ_SET: (id) => `${API_BASE_URL}/moderator/quiz-sets/${id}/reject`,
    
    // Legacy
    PENDING_QUESTIONS: `${API_BASE_URL}/moderator/questions/pending`,
    APPROVE_QUESTION: (id) => `${API_BASE_URL}/moderator/questions/${id}/approve`,
    REJECT_QUESTION: (id) => `${API_BASE_URL}/moderator/questions/${id}/reject`
};