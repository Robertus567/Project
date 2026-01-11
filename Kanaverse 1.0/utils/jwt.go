package utils

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var (
	jwtSecret       []byte
	accessTokenTTL  time.Duration
	refreshTokenTTL time.Duration
)

// C.3: Initialize JWT configuration from environment variables
func init() {
	// Get JWT secret from environment
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		LogWarning("JWT_SECRET was set in environment")
		secret = "default-jwt-secret-change-this-immediately"
	}
	jwtSecret = []byte(secret)

	// Get access token TTL from environment
	accessTTLStr := os.Getenv("JWT_ACCESS_TOKEN_TTL")
	if accessTTLStr == "" {
		accessTokenTTL = 15 * time.Minute // Default
	} else {
		duration, err := time.ParseDuration(accessTTLStr)
		if err != nil {
			LogWarning("Invalid JWT_ACCESS_TOKEN_TTL, using default 15m")
			accessTokenTTL = 15 * time.Minute
		} else {
			accessTokenTTL = duration
		}
	}

	// Get refresh token TTL from environment
	refreshTTLStr := os.Getenv("JWT_REFRESH_TOKEN_TTL")
	if refreshTTLStr == "" {
		refreshTokenTTL = 7 * 24 * time.Hour // Default 7 days
	} else {
		duration, err := time.ParseDuration(refreshTTLStr)
		if err != nil {
			LogWarning("Invalid JWT_REFRESH_TOKEN_TTL, using default 168h")
			refreshTokenTTL = 7 * 24 * time.Hour
		} else {
			refreshTokenTTL = duration
		}
	}
}

type Claims struct {
	UserID   int    `json:"user_id"`
	Username string `json:"username"`
	Role     string `json:"role"`
	jwt.RegisteredClaims
}

// GenerateAccessToken generates JWT access token
func GenerateAccessToken(userID int, username, role string) (string, error) {
	claims := Claims{
		UserID:   userID,
		Username: username,
		Role:     role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(accessTokenTTL)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(jwtSecret)
}

// GenerateRefreshToken generates random refresh token
func GenerateRefreshToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(b), nil
}

// ValidateAccessToken validates and parses JWT access token
func ValidateAccessToken(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("invalid signing method")
		}
		return jwtSecret, nil
	})

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*Claims); ok && token.Valid {
		return claims, nil
	}

	return nil, errors.New("invalid token")
}

// GetRefreshTokenExpiry returns refresh token expiry time
func GetRefreshTokenExpiry() time.Time {
	return time.Now().Add(refreshTokenTTL)
}
