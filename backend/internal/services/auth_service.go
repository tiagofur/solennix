package services

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type AuthService struct {
	jwtSecret      []byte
	jwtExpiryHours int
}

type TokenClaims struct {
	UserID   uuid.UUID `json:"user_id"`
	Email    string    `json:"email"`
	FamilyID uuid.UUID `json:"family_id,omitempty"` // For refresh token rotation
	jwt.RegisteredClaims
}

type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresAt    int64  `json:"expires_at"`
}

// bcryptCost is the work factor used when hashing passwords.
// Cost 12 provides ~300ms on modern hardware, balancing security and UX.
const bcryptCost = 12

func NewAuthService(jwtSecret string, jwtExpiryHours int) *AuthService {
	return &AuthService{
		jwtSecret:      []byte(jwtSecret),
		jwtExpiryHours: jwtExpiryHours,
	}
}

// HashPassword creates a bcrypt hash of the password.
func (s *AuthService) HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return "", fmt.Errorf("failed to hash password: %w", err)
	}
	return string(hash), nil
}

// CheckPassword compares a password with a bcrypt hash.
func (s *AuthService) CheckPassword(password, hash string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// GenerateTokenPair creates an access token and a refresh token with a new family.
func (s *AuthService) GenerateTokenPair(userID uuid.UUID, email string) (*TokenPair, error) {
	return s.GenerateTokenPairWithFamily(userID, email, uuid.New())
}

// GenerateTokenPairWithFamily creates an access token and a refresh token with a specific family ID.
// The familyID is embedded in the refresh token for rotation tracking.
func (s *AuthService) GenerateTokenPairWithFamily(userID uuid.UUID, email string, familyID uuid.UUID) (*TokenPair, error) {
	now := time.Now()
	expiresAt := now.Add(time.Duration(s.jwtExpiryHours) * time.Hour)

	claims := TokenClaims{
		UserID: userID,
		Email:  email,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(now),
			Issuer:    "solennix-backend",
			Subject:   "access",
		},
	}

	accessToken := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	accessTokenString, err := accessToken.SignedString(s.jwtSecret)
	if err != nil {
		return nil, fmt.Errorf("failed to sign access token: %w", err)
	}

	// Refresh token lasts 7 days and includes familyID for rotation
	refreshClaims := TokenClaims{
		UserID:   userID,
		Email:    email,
		FamilyID: familyID,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(7 * 24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(now),
			Issuer:    "solennix-backend",
			Subject:   "refresh",
		},
	}
	refreshToken := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims)
	refreshTokenString, err := refreshToken.SignedString(s.jwtSecret)
	if err != nil {
		return nil, fmt.Errorf("failed to sign refresh token: %w", err)
	}

	return &TokenPair{
		AccessToken:  accessTokenString,
		RefreshToken: refreshTokenString,
		ExpiresAt:    expiresAt.Unix(),
	}, nil
}

// GenerateResetToken creates a short-lived token (1 hour) for password reset
func (s *AuthService) GenerateResetToken(userID uuid.UUID, email string) (string, error) {
	now := time.Now()
	expiresAt := now.Add(1 * time.Hour) // Reset tokens expire in 1 hour

	claims := TokenClaims{
		UserID: userID,
		Email:  email,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(now),
			Issuer:    "solennix-backend",
			Subject:   "password-reset", // Identify as reset token
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(s.jwtSecret)
	if err != nil {
		return "", fmt.Errorf("failed to sign reset token: %w", err)
	}

	return tokenString, nil
}

// UnlockRequestTokenSubject marks the short-lived token a blocked user gets on
// a correct-password login (#367). It only authorizes POST
// /auth/unlock-request and is rejected as an access token by ValidateToken.
const UnlockRequestTokenSubject = "unlock-request"

// UnlockRequestTokenTTL bounds how long a blocked user has to submit the form.
const UnlockRequestTokenTTL = 30 * time.Minute

// GenerateUnlockRequestToken issues the unlock-request token for userID.
func (s *AuthService) GenerateUnlockRequestToken(userID uuid.UUID, email string) (string, error) {
	now := time.Now()
	claims := TokenClaims{
		UserID: userID,
		Email:  email,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(UnlockRequestTokenTTL)),
			IssuedAt:  jwt.NewNumericDate(now),
			Issuer:    "solennix-backend",
			Subject:   UnlockRequestTokenSubject,
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.jwtSecret)
	if err != nil {
		return "", fmt.Errorf("failed to sign unlock request token: %w", err)
	}
	return token, nil
}

// ValidateUnlockRequestToken accepts only unlock-request tokens.
func (s *AuthService) ValidateUnlockRequestToken(tokenString string) (*TokenClaims, error) {
	claims, err := s.parseToken(tokenString)
	if err != nil {
		return nil, err
	}
	if claims.Subject != UnlockRequestTokenSubject {
		return nil, fmt.Errorf("token is not an unlock request token")
	}
	return claims, nil
}

// parseToken parses and validates a JWT token signature, returning its claims.
// Does NOT check the Subject claim — callers must verify token type.
func (s *AuthService) parseToken(tokenString string) (*TokenClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &TokenClaims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return s.jwtSecret, nil
	})

	if err != nil {
		return nil, fmt.Errorf("invalid token: %w", err)
	}

	claims, ok := token.Claims.(*TokenClaims)
	if !ok || !token.Valid {
		return nil, fmt.Errorf("invalid token claims")
	}

	return claims, nil
}

// ValidateToken validates an access token (Subject must be "access" or empty for backward compatibility).
func (s *AuthService) ValidateToken(tokenString string) (*TokenClaims, error) {
	claims, err := s.parseToken(tokenString)
	if err != nil {
		return nil, err
	}

	// Reject refresh and password-reset tokens from being used as access tokens
	if claims.Subject == "refresh" || claims.Subject == "password-reset" || claims.Subject == UnlockRequestTokenSubject {
		return nil, fmt.Errorf("invalid token type")
	}

	return claims, nil
}

// ValidateRefreshToken validates a refresh token specifically (Subject must be "refresh").
func (s *AuthService) ValidateRefreshToken(tokenString string) (*TokenClaims, error) {
	claims, err := s.parseToken(tokenString)
	if err != nil {
		return nil, err
	}

	if claims.Subject != "refresh" {
		return nil, fmt.Errorf("token is not a refresh token")
	}

	return claims, nil
}

// ValidateResetToken validates a password reset token specifically
func (s *AuthService) ValidateResetToken(tokenString string) (*TokenClaims, error) {
	claims, err := s.parseToken(tokenString)
	if err != nil {
		return nil, err
	}

	// Verify it's a reset token
	if claims.Subject != "password-reset" {
		return nil, fmt.Errorf("token is not a password reset token")
	}

	return claims, nil
}
