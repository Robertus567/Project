// Check authentication on page load
function checkAuth() {
    if (!isAuthenticated()) {
        if (!window.location.href.includes('index.html') && 
            !window.location.href.includes('register.html') &&
            !window.location.href.endsWith('/')) {
            window.location.href = 'index.html';
        }
    }
}

// Handle login
async function handleLogin(event) {
    event.preventDefault();
    
    const username = document.getElementById('username').value;
    const password = document.getElementById('password').value;
    const messageDiv = document.getElementById('message');

    try {
        hideMessage('message');
        const response = await login(username, password);
        
        if (response.access_token) {
            saveAuthData(response.access_token, response.refresh_token, response.user);
            showMessage('message', 'Login berhasil! Redirecting...', false);
            
            setTimeout(() => {
                redirectToDashboard(response.user.role);
            }, 1000);
        }
    } catch (error) {
        showMessage('message', error.message || 'Login gagal', true);
    }
}

// Handle registration
async function handleRegister(event) {
    event.preventDefault();
    
    const username = document.getElementById('username').value;
    const email = document.getElementById('email').value;
    const password = document.getElementById('password').value;
    const role = document.getElementById('role').value;

    try {
        hideMessage('message');
        const response = await register(username, email, password, role);
        
        if (response.success) {
            showMessage('message', 'Registrasi berhasil! Redirect ke login...', false);
            setTimeout(() => {
                window.location.href = 'index.html';
            }, 2000);
        }
    } catch (error) {
        showMessage('message', error.message || 'Registrasi gagal', true);
    }
}

// Initialize auth check on protected pages
document.addEventListener('DOMContentLoaded', () => {
    checkAuth();
});