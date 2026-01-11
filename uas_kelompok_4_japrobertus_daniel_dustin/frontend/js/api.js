// Generic API call function
async function apiCall(url, options = {}) {
    try {
        const token = getAccessToken();
        const headers = {
            'Content-Type': 'application/json',
            ...options.headers
        };
        
        if (token && !options.skipAuth) {
            headers['Authorization'] = `Bearer ${token}`;
        }

        const response = await fetch(url, {
            ...options,
            headers
        });

        const data = await response.json();

        if (!response.ok) {
            throw new Error(data.message || 'Request failed');
        }

        return data;
    } catch (error) {
        console.error('API Error:', error);
        throw error;
    }
}

// Auth API
async function register(username, email, password, role) {
    return await apiCall(API_ENDPOINTS.REGISTER, {
        method: 'POST',
        body: JSON.stringify({ username, email, password, role }),
        skipAuth: true
    });
}

async function login(username, password) {
    return await apiCall(API_ENDPOINTS.LOGIN, {
        method: 'POST',
        body: JSON.stringify({ username, password }),
        skipAuth: true
    });
}

// Student API
async function getCharacters(type = '') {
    const url = type ? `${API_ENDPOINTS.CHARACTERS}?type=${type}` : API_ENDPOINTS.CHARACTERS;
    return await apiCall(url);
}

async function getQuiz(level) {
    return await apiCall(API_ENDPOINTS.QUIZ(level));
}

async function submitQuiz(level, answers) {
    return await apiCall(API_ENDPOINTS.SUBMIT_QUIZ, {
        method: 'POST',
        body: JSON.stringify({ level, answers })
    });
}

async function getLeaderboard() {
    return await apiCall(API_ENDPOINTS.LEADERBOARD);
}

// Contributor API
async function getContributorQuestions() {
    return await apiCall(API_ENDPOINTS.CONTRIBUTOR_QUESTIONS);
}

async function createQuestion(questionData) {
    return await apiCall(API_ENDPOINTS.CREATE_QUESTION, {
        method: 'POST',
        body: JSON.stringify(questionData)
    });
}

async function updateQuestion(id, questionData) {
    return await apiCall(API_ENDPOINTS.UPDATE_QUESTION(id), {
        method: 'PUT',
        body: JSON.stringify(questionData)
    });
}

async function deleteQuestion(id) {
    return await apiCall(API_ENDPOINTS.DELETE_QUESTION(id), {
        method: 'DELETE'
    });
}

async function submitQuestionForApproval(id) {
    return await apiCall(API_ENDPOINTS.SUBMIT_QUESTION(id), {
        method: 'POST'
    });
}

// Moderator API
async function getAllUsers() {
    return await apiCall(API_ENDPOINTS.ALL_USERS);
}

async function updateUser(id, userData) {
    return await apiCall(API_ENDPOINTS.UPDATE_USER(id), {
        method: 'PUT',
        body: JSON.stringify(userData)
    });
}

async function deleteUser(id) {
    return await apiCall(API_ENDPOINTS.DELETE_USER(id), {
        method: 'DELETE'
    });
}

async function getPendingQuestions() {
    return await apiCall(API_ENDPOINTS.PENDING_QUESTIONS);
}

async function approveQuestion(id) {
    return await apiCall(API_ENDPOINTS.APPROVE_QUESTION(id), {
        method: 'POST'
    });
}

async function rejectQuestion(id) {
    return await apiCall(API_ENDPOINTS.REJECT_QUESTION(id), {
        method: 'POST'
    });
}