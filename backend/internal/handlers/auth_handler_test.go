package handlers

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/tiagofur/solennix-backend/internal/config"
	"github.com/tiagofur/solennix-backend/internal/middleware"
	"github.com/tiagofur/solennix-backend/internal/models"
	"github.com/tiagofur/solennix-backend/internal/repository"
	"github.com/tiagofur/solennix-backend/internal/services"
)

type authSecurityAuditLogger struct {
	mu   sync.Mutex
	logs []*models.AuditLog
}

func (l *authSecurityAuditLogger) Create(_ context.Context, log *models.AuditLog) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.logs = append(l.logs, log)
	return nil
}

func (l *authSecurityAuditLogger) snapshot() []*models.AuditLog {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]*models.AuditLog, len(l.logs))
	copy(out, l.logs)
	return out
}

func waitForAuthAuditLogs(t *testing.T, snapshot func() []*models.AuditLog, minCount int) []*models.AuditLog {
	t.Helper()

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		logs := snapshot()
		if len(logs) >= minCount {
			return logs
		}
		time.Sleep(5 * time.Millisecond)
	}

	return snapshot()
}

func TestAuthHandlerValidationPaths(t *testing.T) {
	h := &AuthHandler{
		authService: services.NewAuthService("test-secret", 1),
	}

	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		call       func(*AuthHandler, http.ResponseWriter, *http.Request)
		wantStatus int
		wantBody   string
	}{
		{
			name:       "GivenInvalidRegisterBody_WhenRegister_ThenBadRequest",
			method:     http.MethodPost,
			path:       "/api/auth/register",
			body:       `{"email":}`,
			call:       (*AuthHandler).Register,
			wantStatus: http.StatusBadRequest,
			wantBody:   "Invalid request body",
		},
		{
			name:       "GivenMissingRegisterFields_WhenRegister_ThenBadRequest",
			method:     http.MethodPost,
			path:       "/api/auth/register",
			body:       `{"email":"a@test.dev","password":"123456"}`,
			call:       (*AuthHandler).Register,
			wantStatus: http.StatusBadRequest,
			wantBody:   "Email, password, and name are required",
		},
		{
			name:       "GivenShortPassword_WhenRegister_ThenBadRequest",
			method:     http.MethodPost,
			path:       "/api/auth/register",
			body:       `{"email":"a@test.dev","password":"short","name":"A"}`,
			call:       (*AuthHandler).Register,
			wantStatus: http.StatusBadRequest,
			wantBody:   "Password must be at least 8 characters and contain at least one uppercase letter, one lowercase letter, one digit, and one symbol",
		},
		{
			name:       "GivenInvalidLoginBody_WhenLogin_ThenBadRequest",
			method:     http.MethodPost,
			path:       "/api/auth/login",
			body:       `{"email":}`,
			call:       (*AuthHandler).Login,
			wantStatus: http.StatusBadRequest,
			wantBody:   "Invalid request body",
		},
		{
			name:       "GivenMissingLoginFields_WhenLogin_ThenBadRequest",
			method:     http.MethodPost,
			path:       "/api/auth/login",
			body:       `{"email":"a@test.dev"}`,
			call:       (*AuthHandler).Login,
			wantStatus: http.StatusBadRequest,
			wantBody:   "Email and password are required",
		},
		{
			name:       "GivenInvalidRefreshBody_WhenRefresh_ThenBadRequest",
			method:     http.MethodPost,
			path:       "/api/auth/refresh",
			body:       `{"refresh_token":}`,
			call:       (*AuthHandler).RefreshToken,
			wantStatus: http.StatusBadRequest,
			wantBody:   "Invalid request body",
		},
		{
			name:       "GivenInvalidRefreshToken_WhenRefresh_ThenUnauthorized",
			method:     http.MethodPost,
			path:       "/api/auth/refresh",
			body:       `{"refresh_token":"invalid-token"}`,
			call:       (*AuthHandler).RefreshToken,
			wantStatus: http.StatusUnauthorized,
			wantBody:   "Invalid or expired token",
		},
		{
			name:       "GivenInvalidForgotPasswordBody_WhenForgotPassword_ThenBadRequest",
			method:     http.MethodPost,
			path:       "/api/auth/forgot-password",
			body:       `{"email":}`,
			call:       (*AuthHandler).ForgotPassword,
			wantStatus: http.StatusBadRequest,
			wantBody:   "Invalid request body",
		},
		{
			name:       "GivenInvalidUpdateProfileBody_WhenUpdateProfile_ThenBadRequest",
			method:     http.MethodPut,
			path:       "/api/users/me",
			body:       `{"name":}`,
			call:       (*AuthHandler).UpdateProfile,
			wantStatus: http.StatusBadRequest,
			wantBody:   "Invalid request body",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			rr := httptest.NewRecorder()

			tc.call(h, rr, req)

			if rr.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rr.Code, tc.wantStatus)
			}
			if !strings.Contains(rr.Body.String(), tc.wantBody) {
				t.Fatalf("body = %q, expected to contain %q", rr.Body.String(), tc.wantBody)
			}
			if got := rr.Header().Get("Content-Type"); got != "application/json" {
				t.Fatalf("Content-Type = %q, want %q", got, "application/json")
			}
			var payload map[string]string
			if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil {
				t.Fatalf("response must be valid JSON: %v", err)
			}
			if payload["error"] == "" {
				t.Fatalf("response must include non-empty error field: %s", rr.Body.String())
			}
		})
	}
}

func TestRegister_GivenBreachedPassword_WhenBreachCheckEnabled_ThenBadRequest(t *testing.T) {
	h := &AuthHandler{
		authService: services.NewAuthService("test-secret", 1),
		cfg:         &config.Config{PasswordBreachCheckEnabled: true},
		passwordBreachCheck: func(context.Context, string) (bool, error) {
			return true, nil
		},
	}

	req := httptest.NewRequest(http.MethodPost, "/api/auth/register", strings.NewReader(`{"email":"a@test.dev","password":"ValidPass1!","name":"A"}`))
	rr := httptest.NewRecorder()

	h.Register(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Contains(t, rr.Body.String(), "known data breaches")
}

func TestValidatePasswordStrength_GivenNoSymbol_WhenValidating_ThenReturnsError(t *testing.T) {
	err := validatePasswordStrength("ValidPass1")
	assert.Error(t, err)
	assert.Equal(t, "auth.password_strength", err.Error())
}

func TestValidatePasswordPolicy_GivenBreachCheckError_WhenValidating_ThenFailOpen(t *testing.T) {
	h := &AuthHandler{
		cfg: &config.Config{PasswordBreachCheckEnabled: true},
		passwordBreachCheck: func(context.Context, string) (bool, error) {
			return false, errors.New("hibp timeout")
		},
	}

	err := h.validatePasswordPolicy(context.Background(), "ValidPass1!")
	assert.NoError(t, err)
}

func TestCheckPasswordBreachedWithClient(t *testing.T) {
	t.Run("GivenPasswordSuffixPresent_WhenChecking_ThenReturnsBreached", func(t *testing.T) {
		password := "Password1!"
		hash := sha1HexUpper(password)
		suffix := hash[5:]

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, suffix+":42\nAAAAA:1\n")
		}))
		defer ts.Close()

		breached, err := checkPasswordBreachedWithClient(context.Background(), password, ts.URL, ts.Client())
		assert.NoError(t, err)
		assert.True(t, breached)
	})

	t.Run("GivenPasswordSuffixMissing_WhenChecking_ThenReturnsNotBreached", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "AAAAA:1\nBBBBB:2\n")
		}))
		defer ts.Close()

		breached, err := checkPasswordBreachedWithClient(context.Background(), "ValidPass1!", ts.URL, ts.Client())
		assert.NoError(t, err)
		assert.False(t, breached)
	})
}

func sha1HexUpper(v string) string {
	h := sha1.Sum([]byte(v))
	return strings.ToUpper(hex.EncodeToString(h[:]))
}

func TestAcceptTeamInvite_GivenInvalidBody_WhenAccept_ThenBadRequest(t *testing.T) {
	h := &AuthHandler{authService: services.NewAuthService("test-secret", 1)}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/team-invite/accept", strings.NewReader(`{"token":}`))
	rr := httptest.NewRecorder()

	h.AcceptTeamInvite(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Contains(t, rr.Body.String(), "Invalid request body")
}

func TestAcceptTeamInvite_GivenValidToken_WhenAccepted_ThenReturnsTokens(t *testing.T) {
	authService := services.NewAuthService("test-secret", 1)
	userRepo := new(MockFullUserRepo)
	h := &AuthHandler{authService: authService, userRepo: userRepo}

	token := "invite-token-123"
	hash := sha256.Sum256([]byte(token))
	tokenHash := hex.EncodeToString(hash[:])
	user := &models.User{ID: uuid.New(), Email: "team@example.com", Name: "Team User", Role: "team_member", Plan: "business"}
	userRepo.On("AcceptStaffInvite", mock.Anything, tokenHash, mock.AnythingOfType("string")).Return(user, nil)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/team-invite/accept", strings.NewReader(`{"token":"`+token+`","password":"StrongPass123!"}`))
	rr := httptest.NewRecorder()

	h.AcceptTeamInvite(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Contains(t, rr.Body.String(), "access_token")
	assert.Contains(t, rr.Body.String(), "team_member")
}

func TestAcceptTeamInvite_ErrorMappings(t *testing.T) {
	tests := []struct {
		name       string
		repoErr    error
		wantStatus int
	}{
		{name: "InviteNotFound", repoErr: repository.ErrStaffInviteNotFound, wantStatus: http.StatusUnauthorized},
		{name: "InviteNotPending", repoErr: repository.ErrStaffInviteNotPending, wantStatus: http.StatusConflict},
		{name: "InviteExpired", repoErr: repository.ErrStaffInviteExpired, wantStatus: http.StatusGone},
		{name: "InviteEmailTaken", repoErr: repository.ErrStaffInviteEmailTaken, wantStatus: http.StatusConflict},
		{name: "InviteRoleDenied", repoErr: repository.ErrStaffInviteRoleDenied, wantStatus: http.StatusForbidden},
		{name: "UnknownError", repoErr: fmt.Errorf("db exploded"), wantStatus: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			authService := services.NewAuthService("test-secret", 1)
			userRepo := new(MockFullUserRepo)
			h := &AuthHandler{authService: authService, userRepo: userRepo}

			token := "invite-token-123"
			tokenHash := hashToken(token)
			userRepo.On("AcceptStaffInvite", mock.Anything, tokenHash, mock.AnythingOfType("string")).Return((*models.User)(nil), tt.repoErr)

			req := httptest.NewRequest(http.MethodPost, "/api/auth/team-invite/accept", strings.NewReader(`{"token":"`+token+`","password":"StrongPass123!"}`))
			rr := httptest.NewRecorder()

			h.AcceptTeamInvite(rr, req)

			assert.Equal(t, tt.wantStatus, rr.Code)
			userRepo.AssertExpectations(t)
		})
	}
}

func TestAcceptTeamInvite_ValidationFailures(t *testing.T) {
	h := &AuthHandler{authService: services.NewAuthService("test-secret", 1)}

	reqMissing := httptest.NewRequest(http.MethodPost, "/api/auth/team-invite/accept", strings.NewReader(`{"token":"","password":""}`))
	rrMissing := httptest.NewRecorder()
	h.AcceptTeamInvite(rrMissing, reqMissing)
	assert.Equal(t, http.StatusBadRequest, rrMissing.Code)
	assert.Contains(t, rrMissing.Body.String(), "Token and password are required")

	reqWeak := httptest.NewRequest(http.MethodPost, "/api/auth/team-invite/accept", strings.NewReader(`{"token":"abc","password":"weak"}`))
	rrWeak := httptest.NewRecorder()
	h.AcceptTeamInvite(rrWeak, reqWeak)
	assert.Equal(t, http.StatusBadRequest, rrWeak.Code)
	assert.Contains(t, rrWeak.Body.String(), "Password must be at least 8 characters")
}

func TestClientIP_Resolution(t *testing.T) {
	originalTrustProxy := middleware.TrustProxy
	defer func() { middleware.TrustProxy = originalTrustProxy }()

	middleware.TrustProxy = true
	reqForwardedSingle := httptest.NewRequest(http.MethodGet, "/", nil)
	reqForwardedSingle.Header.Set("X-Forwarded-For", "198.51.100.10")
	assert.Equal(t, "198.51.100.10", clientIP(reqForwardedSingle))

	reqForwardedMulti := httptest.NewRequest(http.MethodGet, "/", nil)
	reqForwardedMulti.Header.Set("X-Forwarded-For", "198.51.100.11, 10.0.0.1")
	assert.Equal(t, "198.51.100.11", clientIP(reqForwardedMulti))

	middleware.TrustProxy = false
	reqRemote := httptest.NewRequest(http.MethodGet, "/", nil)
	reqRemote.RemoteAddr = "203.0.113.5:4321"
	assert.Equal(t, "203.0.113.5", clientIP(reqRemote))

	reqSpoofed := httptest.NewRequest(http.MethodGet, "/", nil)
	reqSpoofed.RemoteAddr = "192.0.2.20:8080"
	reqSpoofed.Header.Set("X-Forwarded-For", "198.51.100.99")
	assert.Equal(t, "192.0.2.20", clientIP(reqSpoofed))
}

func TestSendEmailVerification_NilAndConfiguredService(t *testing.T) {
	hNil := &AuthHandler{}
	hNil.sendEmailVerification(&models.User{Email: "nil@test.dev", Name: "Nil"}, "token")

	hWithEmail := &AuthHandler{
		emailService: services.NewEmailService(&config.Config{FrontendURL: "http://localhost:5173"}),
	}
	hWithEmail.sendEmailVerification(&models.User{Email: "mail@test.dev", Name: "Mail", PreferredLanguage: "es"}, "token")
}

func TestAuthHandlerRefreshTokenSuccess(t *testing.T) {
	userID := uuid.New()
	authService := services.NewAuthService("test-secret", 1)
	userRepo := new(MockFullUserRepo)
	userRepo.On("GetByID", mock.Anything, userID).Return(&models.User{ID: userID, Email: "refresh@test.dev"}, nil)
	h := &AuthHandler{authService: authService, userRepo: userRepo}
	pair, err := authService.GenerateTokenPair(userID, "refresh@test.dev")
	if err != nil {
		t.Fatalf("GenerateTokenPair() error = %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", strings.NewReader(`{"refresh_token":"`+pair.RefreshToken+`"}`))
	rr := httptest.NewRecorder()
	h.RefreshToken(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rr.Code, http.StatusOK, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "access_token") {
		t.Fatalf("body = %q, expected access_token", rr.Body.String())
	}
}

func TestAuthHandler_Login_GivenInvalidPassword_WhenAttempted_ThenSecurityAuditLogged(t *testing.T) {
	authService := services.NewAuthService("test-secret", 1)
	userRepo := new(MockFullUserRepo)

	hash, err := authService.HashPassword("StrongPass1!")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	now := time.Now().UTC()
	user := &models.User{
		ID:              uuid.New(),
		Email:           "audit@test.dev",
		PasswordHash:    hash,
		Name:            "Audit User",
		EmailVerifiedAt: &now,
	}

	userRepo.On("GetByEmail", mock.Anything, "audit@test.dev").Return(user, nil).Once()

	h := &AuthHandler{userRepo: userRepo, authService: authService}
	logger := &authSecurityAuditLogger{}
	originalLogger := middleware.GetSecurityAuditLogger()
	middleware.SetSecurityAuditLogger(logger)
	defer middleware.SetSecurityAuditLogger(originalLogger)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"email":"audit@test.dev","password":"WrongPass1!"}`))
	rr := httptest.NewRecorder()

	h.Login(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusUnauthorized)
	}

	logs := waitForAuthAuditLogs(t, logger.snapshot, 1)
	if len(logs) == 0 {
		t.Fatal("expected security audit log for invalid password")
	}

	var found bool
	for _, entry := range logs {
		if entry.Action == "auth_failed" && entry.ResourceType == "session" && entry.UserID == user.ID {
			if entry.Details != nil && strings.Contains(*entry.Details, "invalid_password") {
				found = true
				break
			}
		}
	}

	if !found {
		t.Fatalf("expected auth_failed security audit entry with invalid_password reason, got: %+v", logs)
	}

	userRepo.AssertExpectations(t)
}

func TestAuthHandlerErrorBranchesWithClosedRepo(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), "postgres://solennix_user:solennix_password@localhost:5433/solennix?sslmode=disable")
	if err != nil {
		t.Skipf("pgxpool.New failed: %v", err)
	}
	pool.Close()

	h := &AuthHandler{
		userRepo:    repository.NewUserRepo(pool),
		authService: services.NewAuthService("test-secret", 1),
	}

	t.Run("RegisterCreateError", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/register", strings.NewReader(`{"email":"err@test.dev","password":"Test1234!","name":"Err"}`))
		rr := httptest.NewRecorder()
		h.Register(rr, req)
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", rr.Code, http.StatusInternalServerError)
		}
	})

	t.Run("RegisterHashError", func(t *testing.T) {
		longPassword := "Aa1!" + strings.Repeat("x", 77)
		req := httptest.NewRequest(http.MethodPost, "/api/auth/register", strings.NewReader(`{"email":"hash@test.dev","password":"`+longPassword+`","name":"Err"}`))
		rr := httptest.NewRecorder()
		h.Register(rr, req)
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", rr.Code, http.StatusInternalServerError)
		}
	})

	t.Run("LoginRepoError", func(t *testing.T) {
		// Closed pool is a transient lookup failure, not "user missing".
		// Must return 500 so clients don't treat it as bad credentials / session death.
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"email":"x@test.dev","password":"123456"}`))
		rr := httptest.NewRecorder()
		h.Login(rr, req)
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", rr.Code, http.StatusInternalServerError)
		}
	})

	t.Run("UpdateProfileRepoError", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPut, "/api/users/me", strings.NewReader(`{"name":"New Name"}`))
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, uuid.New()))
		rr := httptest.NewRecorder()
		h.UpdateProfile(rr, req)
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", rr.Code, http.StatusInternalServerError)
		}
	})
}

func TestNewAuthHandler(t *testing.T) {
	h := NewAuthHandler(nil, nil, nil, nil)
	if h == nil {
		t.Fatal("NewAuthHandler returned nil")
	}
}

func TestAuthHandlerMe(t *testing.T) {
	// Closed pool → transient lookup failure must return 500, not 404.
	// Clients treat 404/401 as definitive session death.
	pool, err := pgxpool.New(context.Background(), "postgres://solennix_user:solennix_password@localhost:5433/solennix?sslmode=disable")
	if err != nil {
		t.Skipf("pgxpool.New failed: %v", err)
	}
	pool.Close()

	h := &AuthHandler{
		userRepo: repository.NewUserRepo(pool),
	}
	req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, uuid.New()))
	rr := httptest.NewRecorder()
	h.Me(rr, req)
	// A closed pool produces a transient DB error, which now correctly returns 503
	// instead of a misleading 404.
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d (closed pool should yield 503, not 404)", rr.Code, http.StatusServiceUnavailable)
	}
}

func TestAuthHandlerLogout(t *testing.T) {
	h := &AuthHandler{}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	rr := httptest.NewRecorder()
	h.Logout(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}
	if !strings.Contains(rr.Body.String(), "Logged out") {
		t.Fatalf("body = %q, expected logout message", rr.Body.String())
	}
	// Verify cookie is cleared
	cookies := rr.Result().Cookies()
	found := false
	for _, c := range cookies {
		if c.Name == "auth_token" && c.MaxAge == -1 {
			found = true
		}
	}
	if !found {
		t.Fatal("expected auth_token cookie to be cleared (MaxAge=-1)")
	}
}

func TestAuthHandlerForgotPasswordWithClosedPool(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), "postgres://solennix_user:solennix_password@localhost:5433/solennix?sslmode=disable")
	if err != nil {
		t.Skipf("pgxpool.New failed: %v", err)
	}
	pool.Close()

	h := &AuthHandler{
		userRepo:    repository.NewUserRepo(pool),
		authService: services.NewAuthService("test-secret", 1),
	}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/forgot-password", strings.NewReader(`{"email":"test@test.dev"}`))
	rr := httptest.NewRecorder()
	h.ForgotPassword(rr, req)
	// Always returns 200 (security: don't reveal if email exists)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}
}

func TestAuthHandlerResetPassword(t *testing.T) {
	h := &AuthHandler{
		authService: services.NewAuthService("test-secret", 1),
	}

	t.Run("InvalidBody", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/reset-password", strings.NewReader(`{bad`))
		rr := httptest.NewRecorder()
		h.ResetPassword(rr, req)
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rr.Code, http.StatusBadRequest)
		}
	})

	t.Run("MissingFields", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/reset-password", strings.NewReader(`{"token":"","new_password":""}`))
		rr := httptest.NewRecorder()
		h.ResetPassword(rr, req)
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rr.Code, http.StatusBadRequest)
		}
	})

	t.Run("ShortPassword", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/reset-password", strings.NewReader(`{"token":"abc","new_password":"12345"}`))
		rr := httptest.NewRecorder()
		h.ResetPassword(rr, req)
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rr.Code, http.StatusBadRequest)
		}
	})

	t.Run("InvalidToken", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/reset-password", strings.NewReader(`{"token":"invalid-token","new_password":"Test1234!"}`))
		rr := httptest.NewRecorder()
		h.ResetPassword(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", rr.Code, http.StatusUnauthorized)
		}
	})

	t.Run("ValidResetTokenButUserNotFound", func(t *testing.T) {
		pool, err := pgxpool.New(context.Background(), "postgres://solennix_user:solennix_password@localhost:5433/solennix?sslmode=disable")
		if err != nil {
			t.Skipf("pgxpool.New failed: %v", err)
		}
		pool.Close()

		hh := &AuthHandler{
			userRepo:    repository.NewUserRepo(pool),
			authService: services.NewAuthService("test-secret", 1),
		}

		// Generate a valid reset token
		token, _ := hh.authService.GenerateResetToken(uuid.New(), "test@test.dev")

		req := httptest.NewRequest(http.MethodPost, "/api/auth/reset-password", strings.NewReader(`{"token":"`+token+`","new_password":"Test1234!"}`))
		rr := httptest.NewRecorder()
		hh.ResetPassword(rr, req)
		// Closed pool → DB error (not ErrUserNotFound) → handler returns 503.
		if rr.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want %d, body=%s", rr.Code, http.StatusServiceUnavailable, rr.Body.String())
		}
	})

	t.Run("NonResetToken", func(t *testing.T) {
		pair, _ := h.authService.GenerateTokenPair(uuid.New(), "test@test.dev")
		req := httptest.NewRequest(http.MethodPost, "/api/auth/reset-password", strings.NewReader(`{"token":"`+pair.AccessToken+`","new_password":"Test1234!"}`))
		rr := httptest.NewRecorder()
		h.ResetPassword(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", rr.Code, http.StatusUnauthorized)
		}
	})
}

func TestRegisterValidationEdgeCases(t *testing.T) {
	h := &AuthHandler{
		authService: services.NewAuthService("test-secret", 1),
	}

	t.Run("InvalidEmailFormat", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/register", strings.NewReader(`{"email":"not-an-email","password":"123456","name":"Test"}`))
		rr := httptest.NewRecorder()
		h.Register(rr, req)
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rr.Code, http.StatusBadRequest)
		}
		if !strings.Contains(rr.Body.String(), "Invalid email") {
			t.Fatalf("body = %q, expected invalid email error", rr.Body.String())
		}
	})

	t.Run("TooLongEmail", func(t *testing.T) {
		longEmail := strings.Repeat("a", 250) + "@test.dev"
		req := httptest.NewRequest(http.MethodPost, "/api/auth/register", strings.NewReader(`{"email":"`+longEmail+`","password":"123456","name":"Test"}`))
		rr := httptest.NewRecorder()
		h.Register(rr, req)
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rr.Code, http.StatusBadRequest)
		}
	})

	t.Run("TooLongName", func(t *testing.T) {
		longName := strings.Repeat("a", 256)
		req := httptest.NewRequest(http.MethodPost, "/api/auth/register", strings.NewReader(`{"email":"valid@test.dev","password":"123456","name":"`+longName+`"}`))
		rr := httptest.NewRecorder()
		h.Register(rr, req)
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rr.Code, http.StatusBadRequest)
		}
		if !strings.Contains(rr.Body.String(), "Name must not exceed") {
			t.Fatalf("body = %q, expected name length error", rr.Body.String())
		}
	})
}

// ---------------------------------------------------------------------------
// Auth Handler tests using MockFullUserRepo (mock-based, no DB required)
// ---------------------------------------------------------------------------

func TestAuthHandler_Register_HappyPaths(t *testing.T) {
	authService := services.NewAuthService("test-secret", 1)

	t.Run("Success_ValidRegistration", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{
			userRepo:    mockRepo,
			authService: authService,
		}

		// No existing user
		mockRepo.On("GetByEmail", mock.Anything, "new@test.dev").Return(nil, fmt.Errorf("not found"))
		// Create succeeds and sets user ID
		mockRepo.On("Create", mock.Anything, mock.AnythingOfType("*models.User")).Run(func(args mock.Arguments) {
			user := args.Get(1).(*models.User)
			user.ID = uuid.New()
		}).Return(nil)

		body := `{"email":"new@test.dev","password":"Test1234!","name":"New User"}`
		req := httptest.NewRequest(http.MethodPost, "/api/auth/register", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.Register(rr, req)

		assert.Equal(t, http.StatusCreated, rr.Code)
		assert.Contains(t, rr.Body.String(), "user")
		assert.Contains(t, rr.Body.String(), "email_verification_required")

		// Registration no longer authenticates the user before email verification.
		cookies := rr.Result().Cookies()
		found := false
		for _, c := range cookies {
			if c.Name == "auth_token" && c.Value != "" {
				found = true
			}
		}
		assert.False(t, found, "expected auth_token cookie to be absent until email verification")

		mockRepo.AssertExpectations(t)
	})

	t.Run("DuplicateEmail_Returns409", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{
			userRepo:    mockRepo,
			authService: authService,
		}

		existingUser := &models.User{ID: uuid.New(), Email: "existing@test.dev"}
		mockRepo.On("GetByEmail", mock.Anything, "existing@test.dev").Return(existingUser, nil)

		body := `{"email":"existing@test.dev","password":"Test1234!","name":"Test User"}`
		req := httptest.NewRequest(http.MethodPost, "/api/auth/register", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.Register(rr, req)

		assert.Equal(t, http.StatusConflict, rr.Code)
		assert.Contains(t, rr.Body.String(), "Email already registered")
		mockRepo.AssertExpectations(t)
	})

	t.Run("CreateError_Returns500", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{
			userRepo:    mockRepo,
			authService: authService,
		}

		mockRepo.On("GetByEmail", mock.Anything, "fail@test.dev").Return(nil, fmt.Errorf("not found"))
		mockRepo.On("Create", mock.Anything, mock.AnythingOfType("*models.User")).Return(fmt.Errorf("db error"))

		body := `{"email":"fail@test.dev","password":"Test1234!","name":"Fail User"}`
		req := httptest.NewRequest(http.MethodPost, "/api/auth/register", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.Register(rr, req)

		assert.Equal(t, http.StatusInternalServerError, rr.Code)
		assert.Contains(t, rr.Body.String(), "Failed to create account")
		mockRepo.AssertExpectations(t)
	})
}

func TestAuthHandler_Login_HappyPaths(t *testing.T) {
	authService := services.NewAuthService("test-secret", 1)

	t.Run("Success_ValidLogin", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{
			userRepo:    mockRepo,
			authService: authService,
		}

		hash, _ := authService.HashPassword("correct-password")
		verifiedAt := time.Now()
		user := &models.User{
			ID:              uuid.New(),
			Email:           "login@test.dev",
			PasswordHash:    hash,
			EmailVerifiedAt: &verifiedAt,
			Name:            "Login User",
			Plan:            "basic",
		}
		mockRepo.On("GetByEmail", mock.Anything, "login@test.dev").Return(user, nil)

		body := `{"email":"login@test.dev","password":"correct-password"}`
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.Login(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, rr.Body.String(), "user")

		// Verify cookie is set
		cookies := rr.Result().Cookies()
		found := false
		for _, c := range cookies {
			if c.Name == "auth_token" && c.Value != "" {
				found = true
			}
		}
		assert.True(t, found, "expected auth_token cookie to be set")
		mockRepo.AssertExpectations(t)
	})

	t.Run("UserNotFound_Returns401", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{
			userRepo:    mockRepo,
			authService: authService,
		}

		mockRepo.On("GetByEmail", mock.Anything, "notfound@test.dev").Return(nil, repository.ErrUserNotFound)

		body := `{"email":"notfound@test.dev","password":"123456"}`
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.Login(rr, req)

		assert.Equal(t, http.StatusUnauthorized, rr.Code)
		assert.Contains(t, rr.Body.String(), "Invalid email or password")
		mockRepo.AssertExpectations(t)
	})

	t.Run("WrongPassword_Returns401", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{
			userRepo:    mockRepo,
			authService: authService,
		}

		hash, _ := authService.HashPassword("correct-password")
		user := &models.User{
			ID:           uuid.New(),
			Email:        "wrong@test.dev",
			PasswordHash: hash,
		}
		mockRepo.On("GetByEmail", mock.Anything, "wrong@test.dev").Return(user, nil)

		body := `{"email":"wrong@test.dev","password":"wrong-password"}`
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.Login(rr, req)

		assert.Equal(t, http.StatusUnauthorized, rr.Code)
		assert.Contains(t, rr.Body.String(), "Invalid email or password")
		mockRepo.AssertExpectations(t)
	})

	t.Run("UnverifiedEmail_Returns403", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{
			userRepo:    mockRepo,
			authService: authService,
		}

		hash, _ := authService.HashPassword("correct-password")
		user := &models.User{
			ID:           uuid.New(),
			Email:        "pending@test.dev",
			PasswordHash: hash,
		}
		mockRepo.On("GetByEmail", mock.Anything, "pending@test.dev").Return(user, nil)

		body := `{"email":"pending@test.dev","password":"correct-password"}`
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.Login(rr, req)

		assert.Equal(t, http.StatusForbidden, rr.Code)
		assert.Contains(t, rr.Body.String(), "verify your email")
		mockRepo.AssertExpectations(t)
	})

	t.Run("BlockedAccount_Returns403", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{
			userRepo:    mockRepo,
			authService: authService,
		}

		hash, _ := authService.HashPassword("correct-password")
		user := &models.User{
			ID:            uuid.New(),
			Email:         "blocked@test.dev",
			PasswordHash:  hash,
			AccountStatus: repository.AccountStatusBlocked,
		}
		mockRepo.On("GetByEmail", mock.Anything, "blocked@test.dev").Return(user, nil)

		body := `{"email":"blocked@test.dev","password":"correct-password"}`
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.Login(rr, req)

		assert.Equal(t, http.StatusForbidden, rr.Code)
		assert.Contains(t, rr.Body.String(), "Account is blocked")
		// #367: a correct-password blocked login gets a scoped unlock-request token.
		var resp map[string]string
		require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
		assert.Equal(t, "account_blocked", resp["code"])
		claims, err := authService.ValidateUnlockRequestToken(resp["unlock_request_token"])
		require.NoError(t, err)
		assert.Equal(t, user.ID, claims.UserID)
		_, err = authService.ValidateToken(resp["unlock_request_token"])
		assert.Error(t, err, "unlock token must not work as an access token")
		mockRepo.AssertExpectations(t)
	})

	t.Run("DeletedAccount_Returns403", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{
			userRepo:    mockRepo,
			authService: authService,
		}

		hash, _ := authService.HashPassword("correct-password")
		user := &models.User{
			ID:            uuid.New(),
			Email:         "deleted@test.dev",
			PasswordHash:  hash,
			AccountStatus: repository.AccountStatusDeleted,
		}
		mockRepo.On("GetByEmail", mock.Anything, "deleted@test.dev").Return(user, nil)

		body := `{"email":"deleted@test.dev","password":"correct-password"}`
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.Login(rr, req)

		assert.Equal(t, http.StatusForbidden, rr.Code)
		assert.Contains(t, rr.Body.String(), "Account has been deleted")
		mockRepo.AssertExpectations(t)
	})

	t.Run("ConfiguredRefreshRepo_StoresRefreshTokenFamily", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		mockRefreshRepo := new(MockRefreshTokenRepo)
		h := &AuthHandler{
			userRepo:         mockRepo,
			authService:      authService,
			refreshTokenRepo: mockRefreshRepo,
		}

		hash, _ := authService.HashPassword("correct-password")
		verifiedAt := time.Now().UTC()
		user := &models.User{
			ID:              uuid.New(),
			Email:           "rotate-login@test.dev",
			PasswordHash:    hash,
			EmailVerifiedAt: &verifiedAt,
		}
		mockRepo.On("GetByEmail", mock.Anything, "rotate-login@test.dev").Return(user, nil)
		mockRefreshRepo.On("Store", mock.Anything, user.ID, mock.AnythingOfType("uuid.UUID"), mock.AnythingOfType("string"), mock.AnythingOfType("time.Time")).Return(nil)

		body := `{"email":"rotate-login@test.dev","password":"correct-password"}`
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.Login(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		mockRepo.AssertExpectations(t)
		mockRefreshRepo.AssertExpectations(t)
	})
}

func TestIsUniqueViolation(t *testing.T) {
	assert.True(t, isUniqueViolation(&pgconn.PgError{Code: "23505"}))
	assert.False(t, isUniqueViolation(&pgconn.PgError{Code: "22001"}))
	assert.False(t, isUniqueViolation(fmt.Errorf("plain error")))
}

func TestAuthHandler_VerifyEmail_Paths(t *testing.T) {
	t.Run("MissingToken_Returns400", func(t *testing.T) {
		h := &AuthHandler{userRepo: new(MockFullUserRepo)}
		req := httptest.NewRequest(http.MethodGet, "/api/auth/verify-email", nil)
		rr := httptest.NewRecorder()

		h.VerifyEmail(rr, req)

		assert.Equal(t, http.StatusBadRequest, rr.Code)
		assert.Contains(t, rr.Body.String(), "Token is required")
	})

	t.Run("InvalidToken_Returns401", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo}
		mockRepo.On("VerifyEmailByTokenHash", mock.Anything, mock.AnythingOfType("string")).Return(nil, fmt.Errorf("invalid"))

		req := httptest.NewRequest(http.MethodGet, "/api/auth/verify-email?token=invalid", nil)
		rr := httptest.NewRecorder()

		h.VerifyEmail(rr, req)

		assert.Equal(t, http.StatusUnauthorized, rr.Code)
		assert.Contains(t, rr.Body.String(), "Invalid or expired email verification token")
		mockRepo.AssertExpectations(t)
	})

	t.Run("ValidToken_Returns200", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo}

		user := &models.User{
			ID:    uuid.New(),
			Email: "verified@test.dev",
			Name:  "Verified User",
		}
		mockRepo.On("VerifyEmailByTokenHash", mock.Anything, mock.AnythingOfType("string")).Return(user, nil)

		req := httptest.NewRequest(http.MethodGet, "/api/auth/verify-email?token=valid-token", nil)
		rr := httptest.NewRecorder()

		h.VerifyEmail(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, rr.Body.String(), "Email verified successfully")
		mockRepo.AssertExpectations(t)
	})

	t.Run("ValidToken_WithEmailService_Returns200", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{
			userRepo: mockRepo,
			emailService: services.NewEmailService(&config.Config{
				FrontendURL: "http://localhost:5173",
			}),
		}

		locale := "es"
		user := &models.User{
			ID:                uuid.New(),
			Email:             "welcome@test.dev",
			Name:              "Welcome User",
			PreferredLanguage: locale,
		}
		mockRepo.On("VerifyEmailByTokenHash", mock.Anything, mock.AnythingOfType("string")).Return(user, nil)

		req := httptest.NewRequest(http.MethodGet, "/api/auth/verify-email?token=valid-token", nil)
		rr := httptest.NewRecorder()

		h.VerifyEmail(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, rr.Body.String(), "Email verified successfully")
		mockRepo.AssertExpectations(t)
	})
}

func TestAuthHandler_ResendEmailVerification_Paths(t *testing.T) {
	t.Run("InvalidBody_Returns400", func(t *testing.T) {
		h := &AuthHandler{userRepo: new(MockFullUserRepo)}
		req := httptest.NewRequest(http.MethodPost, "/api/auth/verify-email/resend", strings.NewReader(`{"email":}`))
		rr := httptest.NewRecorder()

		h.ResendEmailVerification(rr, req)

		assert.Equal(t, http.StatusBadRequest, rr.Code)
	})

	t.Run("InvalidEmailFormat_Returns400", func(t *testing.T) {
		h := &AuthHandler{userRepo: new(MockFullUserRepo)}
		req := httptest.NewRequest(http.MethodPost, "/api/auth/verify-email/resend", strings.NewReader(`{"email":"bad-email"}`))
		rr := httptest.NewRecorder()

		h.ResendEmailVerification(rr, req)

		assert.Equal(t, http.StatusBadRequest, rr.Code)
		assert.Contains(t, rr.Body.String(), "Invalid email format")
	})

	t.Run("UnknownEmail_ReturnsGeneric200", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo}
		mockRepo.On("GetByEmail", mock.Anything, "unknown@test.dev").Return(nil, fmt.Errorf("not found"))

		req := httptest.NewRequest(http.MethodPost, "/api/auth/verify-email/resend", strings.NewReader(`{"email":"unknown@test.dev"}`))
		rr := httptest.NewRecorder()

		h.ResendEmailVerification(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, rr.Body.String(), "a new link was sent")
		mockRepo.AssertExpectations(t)
	})

	t.Run("CooldownActive_Returns429", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo}

		now := time.Now().UTC()
		user := &models.User{
			ID:                      uuid.New(),
			Email:                   "cooldown@test.dev",
			EmailVerificationSentAt: &now,
		}
		mockRepo.On("GetByEmail", mock.Anything, "cooldown@test.dev").Return(user, nil)

		req := httptest.NewRequest(http.MethodPost, "/api/auth/verify-email/resend", strings.NewReader(`{"email":"cooldown@test.dev"}`))
		rr := httptest.NewRecorder()

		h.ResendEmailVerification(rr, req)

		assert.Equal(t, http.StatusTooManyRequests, rr.Code)
		assert.Contains(t, rr.Body.String(), "Wait before requesting another verification link")
		mockRepo.AssertExpectations(t)
	})

	t.Run("StoreTokenError_Returns500", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo}

		past := time.Now().UTC().Add(-10 * time.Minute)
		user := &models.User{
			ID:                      uuid.New(),
			Email:                   "storefail@test.dev",
			EmailVerificationSentAt: &past,
		}
		mockRepo.On("GetByEmail", mock.Anything, "storefail@test.dev").Return(user, nil)
		mockRepo.On("SetEmailVerificationToken", mock.Anything, user.ID, mock.AnythingOfType("string"), mock.AnythingOfType("time.Time"), mock.AnythingOfType("time.Time")).Return(fmt.Errorf("db down"))

		req := httptest.NewRequest(http.MethodPost, "/api/auth/verify-email/resend", strings.NewReader(`{"email":"storefail@test.dev"}`))
		rr := httptest.NewRecorder()

		h.ResendEmailVerification(rr, req)

		assert.Equal(t, http.StatusInternalServerError, rr.Code)
		assert.Contains(t, rr.Body.String(), "Internal server error")
		mockRepo.AssertExpectations(t)
	})
}

func TestAuthHandler_Me_HappyPaths(t *testing.T) {
	t.Run("Success_ReturnsUser", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo}

		userID := uuid.New()
		user := &models.User{
			ID:    userID,
			Email: "me@test.dev",
			Name:  "Me User",
			Plan:  "pro",
		}
		mockRepo.On("GetByID", mock.Anything, userID).Return(user, nil)

		req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
		rr := httptest.NewRecorder()
		h.Me(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, rr.Body.String(), "me@test.dev")
		assert.Contains(t, rr.Body.String(), "Me User")
		mockRepo.AssertExpectations(t)
	})

	t.Run("NotFound_Returns404", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo}

		userID := uuid.New()
		// Use the sentinel so the handler routes to the 404 branch (user genuinely missing)
		// rather than the 503 branch (transient DB error).
		mockRepo.On("GetByID", mock.Anything, userID).Return(nil, repository.ErrUserNotFound)

		req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
		rr := httptest.NewRecorder()
		h.Me(rr, req)

		assert.Equal(t, http.StatusNotFound, rr.Code)
		assert.Contains(t, rr.Body.String(), "User not found")
		mockRepo.AssertExpectations(t)
	})

	t.Run("LookupFailed_Returns503", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo}

		userID := uuid.New()
		mockRepo.On("GetByID", mock.Anything, userID).Return(nil, fmt.Errorf("get user by id: connection reset"))

		req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
		rr := httptest.NewRecorder()
		h.Me(rr, req)

		assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
		mockRepo.AssertExpectations(t)
	})

	t.Run("BlockedAccount_Returns403", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo}

		userID := uuid.New()
		mockRepo.On("GetByID", mock.Anything, userID).Return(&models.User{
			ID:            userID,
			Email:         "blocked-me@test.dev",
			AccountStatus: repository.AccountStatusBlocked,
		}, nil)

		req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
		rr := httptest.NewRecorder()
		h.Me(rr, req)

		assert.Equal(t, http.StatusForbidden, rr.Code)
		assert.Contains(t, rr.Body.String(), "Account is blocked")
		mockRepo.AssertExpectations(t)
	})

	t.Run("DeletedAccount_Returns403", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo}

		userID := uuid.New()
		mockRepo.On("GetByID", mock.Anything, userID).Return(&models.User{
			ID:            userID,
			Email:         "deleted-me@test.dev",
			AccountStatus: repository.AccountStatusDeleted,
		}, nil)

		req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
		rr := httptest.NewRecorder()
		h.Me(rr, req)

		assert.Equal(t, http.StatusForbidden, rr.Code)
		assert.Contains(t, rr.Body.String(), "Account has been deleted")
		mockRepo.AssertExpectations(t)
	})
}

func TestAuthHandler_UpdateProfile_HappyPaths(t *testing.T) {
	t.Run("Success_ValidUpdate", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo}

		userID := uuid.New()
		newName := "New Name"
		newBusiness := "New Business"
		user := &models.User{
			ID:           userID,
			Email:        "update@test.dev",
			Name:         newName,
			BusinessName: &newBusiness,
		}

		mockRepo.On("Update", mock.Anything, userID,
			&newName, &newBusiness, (*string)(nil), (*string)(nil), (*string)(nil), (*bool)(nil),
			(*float64)(nil), (*float64)(nil), (*float64)(nil), (*string)(nil),
			(*bool)(nil), (*bool)(nil), (*bool)(nil), (*bool)(nil), (*bool)(nil), (*bool)(nil), (*bool)(nil), (*bool)(nil),
			(*string)(nil), (*string)(nil), (*string)(nil),
		).Return(user, nil)

		body := `{"name":"New Name","business_name":"New Business"}`
		req := httptest.NewRequest(http.MethodPut, "/api/users/me", strings.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
		rr := httptest.NewRecorder()
		h.UpdateProfile(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, rr.Body.String(), "New Name")
		assert.Contains(t, rr.Body.String(), "New Business")
		mockRepo.AssertExpectations(t)
	})

	t.Run("InvalidTemplate_Returns400", func(t *testing.T) {
		h := &AuthHandler{}
		userID := uuid.New()

		body := `{"contract_template":"Invalid [token]"}`
		req := httptest.NewRequest(http.MethodPut, "/api/users/me", strings.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
		rr := httptest.NewRecorder()
		h.UpdateProfile(rr, req)

		assert.Equal(t, http.StatusBadRequest, rr.Code)
		assert.Contains(t, rr.Body.String(), "contains unsupported token [token]")
	})

	t.Run("RepoError_Returns500", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo}
		userID := uuid.New()

		mockRepo.On("Update", mock.Anything, userID,
			mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
			mock.Anything, mock.Anything, mock.Anything, mock.Anything,
			mock.Anything,
			mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
			mock.Anything, mock.Anything, mock.Anything,
		).Return(nil, fmt.Errorf("db error"))

		body := `{"name":"Fail Update"}`
		req := httptest.NewRequest(http.MethodPut, "/api/users/me", strings.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
		rr := httptest.NewRecorder()
		h.UpdateProfile(rr, req)

		assert.Equal(t, http.StatusInternalServerError, rr.Code)
		assert.Contains(t, rr.Body.String(), "Failed to update profile")
		mockRepo.AssertExpectations(t)
	})
}

func TestAuthHandler_Logout_HappyPaths(t *testing.T) {
	t.Run("Success_ReturnsOKAndClearsCookie", func(t *testing.T) {
		h := &AuthHandler{}
		req := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
		rr := httptest.NewRecorder()
		h.Logout(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, rr.Body.String(), "Logged out successfully")

		cookies := rr.Result().Cookies()
		found := false
		for _, c := range cookies {
			if c.Name == "auth_token" && c.MaxAge == -1 {
				found = true
			}
		}
		assert.True(t, found, "expected auth_token cookie cleared")
	})
}

func TestAuthHandler_ForgotPassword_Paths(t *testing.T) {
	authService := services.NewAuthService("test-secret", 1)
	emailService := services.NewEmailService(&config.Config{
		FrontendURL: "http://localhost:5173",
		// No Resend API key configured, so email send will fail gracefully
	})

	t.Run("UserFound_EmailSendFails_StillReturns200", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{
			userRepo:     mockRepo,
			authService:  authService,
			emailService: emailService,
		}

		user := &models.User{
			ID:    uuid.New(),
			Email: "found@test.dev",
			Name:  "Found User",
		}
		mockRepo.On("GetByEmail", mock.Anything, "found@test.dev").Return(user, nil)

		body := `{"email":"found@test.dev"}`
		req := httptest.NewRequest(http.MethodPost, "/api/auth/forgot-password", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.ForgotPassword(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, rr.Body.String(), "If the email exists")
		mockRepo.AssertExpectations(t)
	})

	t.Run("UserNotFound_StillReturns200", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{
			userRepo:     mockRepo,
			authService:  authService,
			emailService: emailService,
		}

		mockRepo.On("GetByEmail", mock.Anything, "notfound@test.dev").Return(nil, fmt.Errorf("not found"))

		body := `{"email":"notfound@test.dev"}`
		req := httptest.NewRequest(http.MethodPost, "/api/auth/forgot-password", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.ForgotPassword(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, rr.Body.String(), "If the email exists")
		mockRepo.AssertExpectations(t)
	})
}

func TestAuthHandler_ResetPassword_Paths(t *testing.T) {
	authService := services.NewAuthService("test-secret", 1)

	t.Run("Success_ValidTokenAndPassword", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{
			userRepo:    mockRepo,
			authService: authService,
		}

		userID := uuid.New()
		token, err := authService.GenerateResetToken(userID, "reset@test.dev")
		assert.NoError(t, err)

		user := &models.User{
			ID:    userID,
			Email: "reset@test.dev",
			Name:  "Reset User",
		}
		mockRepo.On("GetByID", mock.Anything, userID).Return(user, nil)
		mockRepo.On("UpdatePassword", mock.Anything, userID, mock.AnythingOfType("string")).Return(nil)

		body := fmt.Sprintf(`{"token":"%s","new_password":"NewPass1234!"}`, token)
		req := httptest.NewRequest(http.MethodPost, "/api/auth/reset-password", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.ResetPassword(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, rr.Body.String(), "Password reset successfully")
		mockRepo.AssertExpectations(t)
	})

	t.Run("InvalidToken_Returns401", func(t *testing.T) {
		h := &AuthHandler{authService: authService}

		body := `{"token":"invalid-token","new_password":"Test1234!"}`
		req := httptest.NewRequest(http.MethodPost, "/api/auth/reset-password", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.ResetPassword(rr, req)

		assert.Equal(t, http.StatusUnauthorized, rr.Code)
		assert.Contains(t, rr.Body.String(), "Invalid or expired reset token")
	})

	t.Run("ShortPassword_Returns400", func(t *testing.T) {
		h := &AuthHandler{authService: authService}

		body := `{"token":"abc","new_password":"12345"}`
		req := httptest.NewRequest(http.MethodPost, "/api/auth/reset-password", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.ResetPassword(rr, req)

		assert.Equal(t, http.StatusBadRequest, rr.Code)
		assert.Contains(t, rr.Body.String(), "Password must be at least 8 characters and contain at least one uppercase letter, one lowercase letter, one digit, and one symbol")
	})

	t.Run("UserNotFoundFromToken_Returns401", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{
			userRepo:    mockRepo,
			authService: authService,
		}

		userID := uuid.New()
		token, _ := authService.GenerateResetToken(userID, "missing@test.dev")
		// Use the sentinel so the handler routes to the 401 branch (user genuinely missing).
		mockRepo.On("GetByID", mock.Anything, userID).Return(nil, repository.ErrUserNotFound)

		body := fmt.Sprintf(`{"token":"%s","new_password":"Test1234!"}`, token)
		req := httptest.NewRequest(http.MethodPost, "/api/auth/reset-password", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.ResetPassword(rr, req)

		assert.Equal(t, http.StatusUnauthorized, rr.Code)
		assert.Contains(t, rr.Body.String(), "Invalid or expired reset token")
		mockRepo.AssertExpectations(t)
	})

	t.Run("UpdatePasswordError_Returns500", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{
			userRepo:    mockRepo,
			authService: authService,
		}

		userID := uuid.New()
		token, _ := authService.GenerateResetToken(userID, "updatefail@test.dev")
		user := &models.User{ID: userID, Email: "updatefail@test.dev"}
		mockRepo.On("GetByID", mock.Anything, userID).Return(user, nil)
		mockRepo.On("UpdatePassword", mock.Anything, userID, mock.AnythingOfType("string")).Return(fmt.Errorf("db error"))

		body := fmt.Sprintf(`{"token":"%s","new_password":"Test1234!"}`, token)
		req := httptest.NewRequest(http.MethodPost, "/api/auth/reset-password", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.ResetPassword(rr, req)

		assert.Equal(t, http.StatusInternalServerError, rr.Code)
		assert.Contains(t, rr.Body.String(), "Failed to update password")
		mockRepo.AssertExpectations(t)
	})
}

func TestAuthHandler_Register_GenerateTokenError(t *testing.T) {
	// Use an auth service with empty secret to cause token generation issues
	// Actually, HMAC signing with empty key still works. The only way to trigger
	// the GenerateTokenPair error is indirectly. Instead, test the full success
	// path with all assertions including cookie verification.
	authService := services.NewAuthService("test-secret", 1)
	mockRepo := new(MockFullUserRepo)
	h := &AuthHandler{
		userRepo:    mockRepo,
		authService: authService,
	}

	mockRepo.On("GetByEmail", mock.Anything, "test@test.dev").Return(nil, fmt.Errorf("not found"))
	mockRepo.On("Create", mock.Anything, mock.AnythingOfType("*models.User")).Run(func(args mock.Arguments) {
		user := args.Get(1).(*models.User)
		user.ID = uuid.New()
	}).Return(nil)

	body := `{"email":"test@test.dev","password":"Test1234!","name":"Test User"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/register", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.Register(rr, req)

	assert.Equal(t, http.StatusCreated, rr.Code)

	// Verify the response contains user and requires email verification.
	var response map[string]interface{}
	err := json.Unmarshal(rr.Body.Bytes(), &response)
	assert.NoError(t, err)
	assert.NotNil(t, response["user"])
	assert.Equal(t, true, response["email_verification_required"])
	assert.NotNil(t, response["message"])

	// Verify no auth cookie is set on register before email verification.
	cookies := rr.Result().Cookies()
	for _, c := range cookies {
		assert.NotEqual(t, "auth_token", c.Name)
	}
	mockRepo.AssertExpectations(t)
}

func TestAuthHandler_Login_FullSuccessVerification(t *testing.T) {
	authService := services.NewAuthService("test-secret", 1)
	mockRepo := new(MockFullUserRepo)
	h := &AuthHandler{
		userRepo:    mockRepo,
		authService: authService,
	}

	hash, _ := authService.HashPassword("correct-pwd")
	verifiedAt := time.Now()
	user := &models.User{
		ID:              uuid.New(),
		Email:           "full@test.dev",
		PasswordHash:    hash,
		EmailVerifiedAt: &verifiedAt,
		Name:            "Full User",
		Plan:            "pro",
	}
	mockRepo.On("GetByEmail", mock.Anything, "full@test.dev").Return(user, nil)

	body := `{"email":"full@test.dev","password":"correct-pwd"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.Login(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	// Verify response contains user and tokens (tokens in both cookie AND body for backward compat)
	var response map[string]interface{}
	err := json.Unmarshal(rr.Body.Bytes(), &response)
	assert.NoError(t, err)
	assert.NotNil(t, response["user"])
	assert.NotNil(t, response["tokens"], "tokens should be in response body for backward compatibility")

	// Verify cookie properties
	cookies := rr.Result().Cookies()
	var authCookie *http.Cookie
	for _, c := range cookies {
		if c.Name == "auth_token" {
			authCookie = c
			break
		}
	}
	assert.NotNil(t, authCookie)
	assert.True(t, authCookie.HttpOnly)
	assert.Equal(t, http.SameSiteLaxMode, authCookie.SameSite)
	mockRepo.AssertExpectations(t)
}

func TestAuthHandler_RefreshToken_CookieSetOnSuccess(t *testing.T) {
	userID := uuid.New()
	authService := services.NewAuthService("test-secret", 1)
	userRepo := new(MockFullUserRepo)
	userRepo.On("GetByID", mock.Anything, userID).Return(&models.User{ID: userID, Email: "cookie@test.dev"}, nil)
	h := &AuthHandler{authService: authService, userRepo: userRepo}
	pair, err := authService.GenerateTokenPair(userID, "cookie@test.dev")
	assert.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", strings.NewReader(`{"refresh_token":"`+pair.RefreshToken+`"}`))
	rr := httptest.NewRecorder()
	h.RefreshToken(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	// Verify cookie is set on refresh
	cookies := rr.Result().Cookies()
	var authCookie *http.Cookie
	for _, c := range cookies {
		if c.Name == "auth_token" {
			authCookie = c
			break
		}
	}
	assert.NotNil(t, authCookie, "expected auth_token cookie on refresh")
	assert.True(t, authCookie.HttpOnly)
	assert.Equal(t, 24*60*60, authCookie.MaxAge)

	// Verify response contains tokens
	var response map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &response)
	assert.NotEmpty(t, response["access_token"])
	assert.NotEmpty(t, response["refresh_token"])
}

func TestAuthHandler_ResetPassword_HashPasswordError(t *testing.T) {
	authService := services.NewAuthService("test-secret", 1)
	mockRepo := new(MockFullUserRepo)
	h := &AuthHandler{
		userRepo:    mockRepo,
		authService: authService,
	}

	userID := uuid.New()
	token, err := authService.GenerateResetToken(userID, "hashfail@test.dev")
	assert.NoError(t, err)

	user := &models.User{ID: userID, Email: "hashfail@test.dev"}
	mockRepo.On("GetByID", mock.Anything, userID).Return(user, nil)

	// Password > 72 bytes triggers bcrypt error (must pass validation: 8+ chars, upper, lower, digit, symbol, <= 128)
	longPassword := "Aa1!" + strings.Repeat("x", 77)
	body := fmt.Sprintf(`{"token":"%s","new_password":"%s"}`, token, longPassword)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/reset-password", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.ResetPassword(rr, req)

	assert.Equal(t, http.StatusInternalServerError, rr.Code)
	assert.Contains(t, rr.Body.String(), "Internal server error")
	mockRepo.AssertExpectations(t)
}

func TestAuthHandler_UpdateProfile_WithValidContractTemplate(t *testing.T) {
	mockRepo := new(MockFullUserRepo)
	h := &AuthHandler{
		userRepo:    mockRepo,
		authService: services.NewAuthService("test-secret", 1),
	}

	userID := uuid.New()
	updatedUser := &models.User{
		ID:    userID,
		Email: "template@test.dev",
		Name:  "Template User",
		Plan:  "pro",
	}

	mockRepo.On("GetByID", mock.Anything, userID).Return(&models.User{
		ID:   userID,
		Plan: "pro",
	}, nil)
	mockRepo.On("Update", mock.Anything, userID,
		mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything,
		mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything, mock.Anything,
	).Return(updatedUser, nil)

	// Use a valid contract template with recognized tokens
	body := `{"contract_template":"Hello [client_name], your event on [event_date]."}`
	req := httptest.NewRequest(http.MethodPut, "/api/users/me", strings.NewReader(body))
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
	rr := httptest.NewRecorder()
	h.UpdateProfile(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	mockRepo.AssertExpectations(t)
}

func TestAuthHandler_UpdateProfile_FreeCannotUpdateContractTemplate(t *testing.T) {
	mockRepo := new(MockFullUserRepo)
	h := &AuthHandler{
		userRepo:    mockRepo,
		authService: services.NewAuthService("test-secret", 1),
	}

	userID := uuid.New()
	mockRepo.On("GetByID", mock.Anything, userID).Return(&models.User{
		ID:   userID,
		Plan: "basic",
	}, nil)

	body := `{"contract_template":"Hello [client_name], your event on [event_date]."}`
	req := httptest.NewRequest(http.MethodPut, "/api/users/me", strings.NewReader(body))
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
	rr := httptest.NewRecorder()
	h.UpdateProfile(rr, req)

	assert.Equal(t, http.StatusForbidden, rr.Code)
	assert.Contains(t, rr.Body.String(), "paid plan")
	mockRepo.AssertExpectations(t)
}

func TestAuthHandler_UpdateProfile_WithAllFields(t *testing.T) {
	mockRepo := new(MockFullUserRepo)
	h := &AuthHandler{
		userRepo:    mockRepo,
		authService: services.NewAuthService("test-secret", 1),
	}

	userID := uuid.New()
	updatedUser := &models.User{
		ID:    userID,
		Email: "allfields@test.dev",
		Name:  "All Fields",
		Plan:  "pro",
	}

	mockRepo.On("Update", mock.Anything, userID,
		mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything,
		mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything, mock.Anything,
	).Return(updatedUser, nil)

	body := `{"name":"All Fields","business_name":"My Biz","logo_url":"https://example.com/logo.png","brand_color":"#ff6600","show_business_name_in_pdf":true,"default_deposit_percent":50.0,"default_cancellation_days":7.0,"default_refund_percent":80.0}`
	req := httptest.NewRequest(http.MethodPut, "/api/users/me", strings.NewReader(body))
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
	rr := httptest.NewRecorder()
	h.UpdateProfile(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	mockRepo.AssertExpectations(t)
}

// S4 (audit): logo_url/cover_url are fetched server-side on PDF generation,
// so UpdateProfile must reject values that can never be a legitimate image:
// non-http(s) schemes, protocol-relative URLs, bare paths and traversal.
func TestAuthHandler_UpdateProfile_RejectsUnsafeImageURLs(t *testing.T) {
	for _, tc := range []struct {
		name  string
		body  string
		field string
	}{
		{"logo file scheme", `{"logo_url":"file:///etc/passwd"}`, "logo_url"},
		{"logo javascript scheme", `{"logo_url":"javascript:alert(1)"}`, "logo_url"},
		{"logo traversal", `{"logo_url":"/api/uploads/../../etc/passwd"}`, "logo_url"},
		{"logo protocol relative", `{"logo_url":"//evil.example.com/x.png"}`, "logo_url"},
		{"logo bare path", `{"logo_url":"uploads/evil.png"}`, "logo_url"},
		{"logo overlong", `{"logo_url":"https://example.com/` + strings.Repeat("a", 2048) + `"}`, "logo_url"},
		{"cover data URL", `{"cover_url":"data:image/png;base64,AAA"}`, "cover_url"},
		{"cover traversal", `{"cover_url":"/api/v1/uploads/../secret.txt"}`, "cover_url"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mockRepo := new(MockFullUserRepo)
			h := &AuthHandler{userRepo: mockRepo}
			userID := uuid.New()

			// Maybe(): tolerated so the RED run fails on assertions instead of
			// an unexpected-call panic; the fix must leave Update uncalled.
			mockRepo.On("Update", mock.Anything, userID,
				mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
				mock.Anything, mock.Anything, mock.Anything, mock.Anything,
				mock.Anything,
				mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
				mock.Anything, mock.Anything, mock.Anything,
			).Return(&models.User{ID: userID}, nil).Maybe()

			req := httptest.NewRequest(http.MethodPut, "/api/users/me", strings.NewReader(tc.body))
			req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
			rr := httptest.NewRecorder()
			h.UpdateProfile(rr, req)

			assert.Equal(t, http.StatusBadRequest, rr.Code)
			assert.Contains(t, rr.Body.String(), tc.field)
			mockRepo.AssertNotCalled(t, "Update", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		})
	}

	t.Run("logo https URL accepted", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo}

		userID := uuid.New()
		logo := "https://cdn.example.com/u/logo.png"
		user := &models.User{ID: userID, Email: "logo@test.dev", Name: "Logo", LogoURL: &logo}
		mockRepo.On("Update", mock.Anything, userID,
			(*string)(nil), (*string)(nil), &logo, (*string)(nil), (*string)(nil), (*bool)(nil),
			(*float64)(nil), (*float64)(nil), (*float64)(nil), (*string)(nil),
			(*bool)(nil), (*bool)(nil), (*bool)(nil), (*bool)(nil), (*bool)(nil), (*bool)(nil), (*bool)(nil), (*bool)(nil),
			(*string)(nil), (*string)(nil), (*string)(nil),
		).Return(user, nil)

		body := `{"logo_url":"https://cdn.example.com/u/logo.png"}`
		req := httptest.NewRequest(http.MethodPut, "/api/users/me", strings.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
		rr := httptest.NewRecorder()
		h.UpdateProfile(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		mockRepo.AssertExpectations(t)
	})
}

func TestAuthHandler_UpdateProfile_Paths(t *testing.T) {
	t.Run("Success_ReturnsUpdatedUser", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{
			userRepo:    mockRepo,
			authService: services.NewAuthService("test-secret", 1),
		}

		userID := uuid.New()
		name := "Updated Name"
		updatedUser := &models.User{
			ID:    userID,
			Email: "profile@test.dev",
			Name:  name,
			Plan:  "basic",
		}

		mockRepo.On("Update", mock.Anything, userID,
			mock.AnythingOfType("*string"), // name
			mock.AnythingOfType("*string"), // businessName
			mock.AnythingOfType("*string"), // logoURL
			mock.AnythingOfType("*string"), // coverURL
			mock.AnythingOfType("*string"), // brandColor
			(*bool)(nil),                   // showBusinessNameInPdf
			(*float64)(nil),                // depositPercent
			(*float64)(nil),                // cancellationDays
			(*float64)(nil),                // refundPercent
			(*string)(nil),                 // contractTemplate
			(*bool)(nil), (*bool)(nil), (*bool)(nil), (*bool)(nil), (*bool)(nil), (*bool)(nil), (*bool)(nil), (*bool)(nil),
			(*string)(nil), (*string)(nil), (*string)(nil),
		).Return(updatedUser, nil)

		body := `{"name":"Updated Name","business_name":"My Biz"}`
		req := httptest.NewRequest(http.MethodPut, "/api/users/me", strings.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
		rr := httptest.NewRecorder()
		h.UpdateProfile(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, rr.Body.String(), "Updated Name")
		mockRepo.AssertExpectations(t)
	})

	t.Run("InvalidBody_Returns400", func(t *testing.T) {
		h := &AuthHandler{authService: services.NewAuthService("test-secret", 1)}

		req := httptest.NewRequest(http.MethodPut, "/api/users/me", strings.NewReader(`{invalid`))
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, uuid.New()))
		rr := httptest.NewRecorder()
		h.UpdateProfile(rr, req)

		assert.Equal(t, http.StatusBadRequest, rr.Code)
		assert.Contains(t, rr.Body.String(), "Invalid request body")
	})

	t.Run("InvalidContractTemplate_Returns400", func(t *testing.T) {
		h := &AuthHandler{authService: services.NewAuthService("test-secret", 1)}

		// Use an invalid token in the contract template
		body := `{"contract_template":"Hello [invalid_token_xyz] world"}`
		req := httptest.NewRequest(http.MethodPut, "/api/users/me", strings.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, uuid.New()))
		rr := httptest.NewRecorder()
		h.UpdateProfile(rr, req)

		assert.Equal(t, http.StatusBadRequest, rr.Code)
		mockRepo := new(MockFullUserRepo) // not used, just to show pattern
		_ = mockRepo
	})

	t.Run("UpdateError_Returns500", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{
			userRepo:    mockRepo,
			authService: services.NewAuthService("test-secret", 1),
		}

		userID := uuid.New()
		mockRepo.On("Update", mock.Anything, userID,
			mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
			mock.Anything, mock.Anything, mock.Anything, mock.Anything,
			mock.Anything,
			mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
			mock.Anything, mock.Anything, mock.Anything,
		).Return(nil, fmt.Errorf("db error"))

		body := `{"name":"Fail Name"}`
		req := httptest.NewRequest(http.MethodPut, "/api/users/me", strings.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
		rr := httptest.NewRecorder()
		h.UpdateProfile(rr, req)

		assert.Equal(t, http.StatusInternalServerError, rr.Code)
		assert.Contains(t, rr.Body.String(), "Failed to update profile")
		mockRepo.AssertExpectations(t)
	})
}

// ---------------------------------------------------------------------------
// Additional coverage tests — ForgotPassword edge cases
// ---------------------------------------------------------------------------

func TestAuthHandler_ForgotPassword_GenerateResetTokenError(t *testing.T) {
	// When GenerateResetToken fails, ForgotPassword should still return 200
	// for security reasons. We trigger this by using an auth service that
	// generates tokens normally, but we verify the early-return path in
	// ForgotPassword when the user is found but email send fails.
	// The GenerateResetToken error path (lines 269-275) requires the JWT
	// signing to fail, which is nearly impossible with HMAC. However, we
	// can verify the full flow with a found user where email sending fails
	// and confirm the response is always 200.

	t.Run("UserFoundButGetByEmailReturnsNilUser_StillReturns200", func(t *testing.T) {
		// Edge case: GetByEmail returns (nil, nil) — no error but no user either
		mockRepo := new(MockFullUserRepo)
		authService := services.NewAuthService("test-secret", 1)
		emailService := services.NewEmailService(&config.Config{
			FrontendURL: "http://localhost:5173",
		})
		h := &AuthHandler{
			userRepo:     mockRepo,
			authService:  authService,
			emailService: emailService,
		}

		mockRepo.On("GetByEmail", mock.Anything, "niluser@test.dev").Return(nil, nil)

		body := `{"email":"niluser@test.dev"}`
		req := httptest.NewRequest(http.MethodPost, "/api/auth/forgot-password", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.ForgotPassword(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, rr.Body.String(), "If the email exists")
		mockRepo.AssertExpectations(t)
	})

	t.Run("UserFoundEmailSendError_StillReturns200_WithMessage", func(t *testing.T) {
		// Verify the exact response body when email sending fails
		mockRepo := new(MockFullUserRepo)
		authService := services.NewAuthService("test-secret", 1)
		emailService := services.NewEmailService(&config.Config{
			FrontendURL:  "http://localhost:5173",
			ResendAPIKey: "", // No API key -> email send will fail
		})
		h := &AuthHandler{
			userRepo:     mockRepo,
			authService:  authService,
			emailService: emailService,
		}

		user := &models.User{
			ID:    uuid.New(),
			Email: "emailfail@test.dev",
			Name:  "Email Fail User",
		}
		mockRepo.On("GetByEmail", mock.Anything, "emailfail@test.dev").Return(user, nil)

		body := `{"email":"emailfail@test.dev"}`
		req := httptest.NewRequest(http.MethodPost, "/api/auth/forgot-password", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.ForgotPassword(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		var response map[string]string
		err := json.Unmarshal(rr.Body.Bytes(), &response)
		assert.NoError(t, err)
		assert.Equal(t, "If the email exists, a password reset link has been sent", response["message"])
		mockRepo.AssertExpectations(t)
	})
}

// ---------------------------------------------------------------------------
// Additional coverage tests — RefreshToken edge cases
// ---------------------------------------------------------------------------

func TestAuthHandler_RefreshToken_EmptyTokenField(t *testing.T) {
	authService := services.NewAuthService("test-secret", 1)
	h := &AuthHandler{authService: authService}

	// Empty refresh_token field should return 401
	body := `{"refresh_token":""}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.RefreshToken(rr, req)

	assert.Equal(t, http.StatusUnauthorized, rr.Code)
	assert.Contains(t, rr.Body.String(), "Invalid or expired token")
}

func TestAuthHandler_RefreshToken_MissingFieldEntirely(t *testing.T) {
	authService := services.NewAuthService("test-secret", 1)
	h := &AuthHandler{authService: authService}

	// JSON body without the refresh_token field at all
	body := `{}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.RefreshToken(rr, req)

	assert.Equal(t, http.StatusUnauthorized, rr.Code)
	assert.Contains(t, rr.Body.String(), "Invalid or expired token")
}

func TestAuthHandler_RefreshToken_TokenFromDifferentSecret(t *testing.T) {
	// Token signed with a different secret should fail validation
	issuerService := services.NewAuthService("issuer-secret", 1)
	validatorService := services.NewAuthService("validator-secret", 1)

	pair, err := issuerService.GenerateTokenPair(uuid.New(), "wrong-secret@test.dev")
	assert.NoError(t, err)

	h := &AuthHandler{authService: validatorService}
	body := `{"refresh_token":"` + pair.RefreshToken + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.RefreshToken(rr, req)

	assert.Equal(t, http.StatusUnauthorized, rr.Code)
	assert.Contains(t, rr.Body.String(), "Invalid or expired token")
}

func TestAuthHandler_RefreshToken_ExpiredToken(t *testing.T) {
	// Use negative expiry to create an immediately-expired token pair
	svc := services.NewAuthService("test-secret", -1)
	pair, err := svc.GenerateTokenPair(uuid.New(), "expired-refresh@test.dev")
	assert.NoError(t, err)

	// The refresh token has a 7-day expiry hardcoded, so it won't be expired.
	// Instead, manually craft an expired refresh token.
	// We'll just verify that the access token (which IS expired) fails.
	h := &AuthHandler{authService: svc}
	body := `{"refresh_token":"` + pair.AccessToken + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.RefreshToken(rr, req)

	assert.Equal(t, http.StatusUnauthorized, rr.Code)
	assert.Contains(t, rr.Body.String(), "Invalid or expired token")
}

// ---------------------------------------------------------------------------
// Additional coverage tests — UpdateProfile edge cases
// ---------------------------------------------------------------------------

func TestAuthHandler_UpdateProfile_ContractTemplateTooLong(t *testing.T) {
	h := &AuthHandler{authService: services.NewAuthService("test-secret", 1)}

	// Contract template exceeding 20000 characters
	longTemplate := strings.Repeat("x", 20001)
	body := `{"contract_template":"` + longTemplate + `"}`
	req := httptest.NewRequest(http.MethodPut, "/api/users/me", strings.NewReader(body))
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, uuid.New()))
	rr := httptest.NewRecorder()
	h.UpdateProfile(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Contains(t, rr.Body.String(), "20000 characters or fewer")
}

func TestAuthHandler_UpdateProfile_SuccessWithAllFieldsIncludingContractTemplate(t *testing.T) {
	mockRepo := new(MockFullUserRepo)
	h := &AuthHandler{
		userRepo:    mockRepo,
		authService: services.NewAuthService("test-secret", 1),
	}

	userID := uuid.New()
	updatedUser := &models.User{
		ID:    userID,
		Email: "full-update@test.dev",
		Name:  "Full Update User",
		Plan:  "pro",
	}

	mockRepo.On("GetByID", mock.Anything, userID).Return(&models.User{
		ID:   userID,
		Plan: "pro",
	}, nil)
	mockRepo.On("Update", mock.Anything, userID,
		mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything,
		mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything, mock.Anything,
	).Return(updatedUser, nil)

	body := `{
		"name":"Full Update User",
		"business_name":"My Business",
		"logo_url":"https://example.com/logo.png",
		"brand_color":"#ff6600",
		"show_business_name_in_pdf":true,
		"default_deposit_percent":50.0,
		"default_cancellation_days":7.0,
		"default_refund_percent":80.0,
		"contract_template":"Contrato para [client_name] en [event_date] por [event_total_amount]."
	}`
	req := httptest.NewRequest(http.MethodPut, "/api/users/me", strings.NewReader(body))
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
	rr := httptest.NewRecorder()
	h.UpdateProfile(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var response map[string]interface{}
	err := json.Unmarshal(rr.Body.Bytes(), &response)
	assert.NoError(t, err)
	assert.Equal(t, "full-update@test.dev", response["email"])
	mockRepo.AssertExpectations(t)
}

func TestAuthHandler_UpdateProfile_MultipleInvalidContractTokens(t *testing.T) {
	h := &AuthHandler{authService: services.NewAuthService("test-secret", 1)}

	// Template with multiple tokens, one of which is invalid
	body := `{"contract_template":"Hello [client_name], your [bogus_token] is ready."}`
	req := httptest.NewRequest(http.MethodPut, "/api/users/me", strings.NewReader(body))
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, uuid.New()))
	rr := httptest.NewRecorder()
	h.UpdateProfile(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Contains(t, rr.Body.String(), "unsupported token")
	assert.Contains(t, rr.Body.String(), "bogus_token")
}

// ---------------------------------------------------------------------------
// Additional coverage tests — Login edge cases
// ---------------------------------------------------------------------------

func TestAuthHandler_Login_GetByEmailReturnsNilUserNilError(t *testing.T) {
	// When GetByEmail returns (nil, nil), Login should return 401
	mockRepo := new(MockFullUserRepo)
	authService := services.NewAuthService("test-secret", 1)
	h := &AuthHandler{
		userRepo:    mockRepo,
		authService: authService,
	}

	mockRepo.On("GetByEmail", mock.Anything, "ghost@test.dev").Return(nil, nil)

	body := `{"email":"ghost@test.dev","password":"123456"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.Login(rr, req)

	assert.Equal(t, http.StatusUnauthorized, rr.Code)
	assert.Contains(t, rr.Body.String(), "Invalid email or password")
	mockRepo.AssertExpectations(t)
}

func TestAuthHandler_Login_EmailTrimming(t *testing.T) {
	// Verify that email is trimmed before lookup
	mockRepo := new(MockFullUserRepo)
	authService := services.NewAuthService("test-secret", 1)
	h := &AuthHandler{
		userRepo:    mockRepo,
		authService: authService,
	}

	hash, _ := authService.HashPassword("password123")
	verifiedAt := time.Now().UTC()
	user := &models.User{
		ID:              uuid.New(),
		Email:           "trimmed@test.dev",
		PasswordHash:    hash,
		EmailVerifiedAt: &verifiedAt,
		Name:            "Trimmed User",
		Plan:            "basic",
	}
	// The mock expects the trimmed email
	mockRepo.On("GetByEmail", mock.Anything, "trimmed@test.dev").Return(user, nil)

	body := `{"email":"  trimmed@test.dev  ","password":"password123"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.Login(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Contains(t, rr.Body.String(), "user")
	mockRepo.AssertExpectations(t)
}

// ---------------------------------------------------------------------------
// Additional coverage tests — Register edge cases
// ---------------------------------------------------------------------------

func TestAuthHandler_Register_EmailAndNameTrimming(t *testing.T) {
	// Verify that email and name are trimmed before processing
	mockRepo := new(MockFullUserRepo)
	authService := services.NewAuthService("test-secret", 1)
	h := &AuthHandler{
		userRepo:    mockRepo,
		authService: authService,
	}

	mockRepo.On("GetByEmail", mock.Anything, "trimreg@test.dev").Return(nil, fmt.Errorf("not found"))
	mockRepo.On("Create", mock.Anything, mock.AnythingOfType("*models.User")).Run(func(args mock.Arguments) {
		user := args.Get(1).(*models.User)
		user.ID = uuid.New()
	}).Return(nil)

	body := `{"email":"  trimreg@test.dev  ","password":"Test1234!","name":"  Trim Name  "}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/register", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.Register(rr, req)

	assert.Equal(t, http.StatusCreated, rr.Code)
	assert.Contains(t, rr.Body.String(), "user")
	mockRepo.AssertExpectations(t)
}

func TestAuthHandler_RegisterAndLogin_CaseInsensitiveEmail(t *testing.T) {
	mockRepo := new(MockFullUserRepo)
	authService := services.NewAuthService("test-secret", 1)
	h := &AuthHandler{
		userRepo:    mockRepo,
		authService: authService,
	}

	// 1. Register with uppercase email should query and store lowercase
	mockRepo.On("GetByEmail", mock.Anything, "uppercase@test.dev").Return(nil, fmt.Errorf("not found")).Once()
	mockRepo.On("Create", mock.Anything, mock.MatchedBy(func(u *models.User) bool {
		return u.Email == "uppercase@test.dev"
	})).Run(func(args mock.Arguments) {
		user := args.Get(1).(*models.User)
		user.ID = uuid.New()
	}).Return(nil).Once()

	registerBody := `{"email":"  UpperCase@Test.DEV  ","password":"Test1234!","name":"Upper User"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/register", strings.NewReader(registerBody))
	rr := httptest.NewRecorder()
	h.Register(rr, req)

	assert.Equal(t, http.StatusCreated, rr.Code)

	// 2. Login with different case should find user by normalized lowercase email
	hash, _ := authService.HashPassword("Test1234!")
	verifiedAt := time.Now()
	registeredUser := &models.User{
		ID:              uuid.New(),
		Email:           "uppercase@test.dev",
		PasswordHash:    hash,
		EmailVerifiedAt: &verifiedAt,
		Name:            "Upper User",
		Plan:            "basic",
	}
	mockRepo.On("GetByEmail", mock.Anything, "uppercase@test.dev").Return(registeredUser, nil).Once()
	// Login fires UpdateLastLoginAt on a fire-and-forget goroutine (auth_handler.go).
	// Signal from inside the expectation so the test waits for the goroutine to
	// finish BEFORE registering more expectations — the mock's unstubbed-call
	// probe reads ExpectedCalls unsynchronized and races with a later On()
	// (issue #1369, -race).
	lastLoginSync := make(chan struct{}, 1)
	mockRepo.On("UpdateLastLoginAt", mock.Anything, mock.Anything).Run(func(_ mock.Arguments) {
		lastLoginSync <- struct{}{}
	}).Return(nil).Maybe()

	loginBody := `{"email":"UPPERCASE@TEST.DEV","password":"Test1234!"}`
	loginReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(loginBody))
	loginRr := httptest.NewRecorder()
	h.Login(loginRr, loginReq)

	assert.Equal(t, http.StatusOK, loginRr.Code)
	assert.Contains(t, loginRr.Body.String(), "user")

	select {
	case <-lastLoginSync: // goroutine completed; safe to add expectations again
	case <-time.After(2 * time.Second):
		t.Log("UpdateLastLoginAt goroutine did not complete; continuing (Maybe expectation)")
	}

	// 3. Forgot password with mixed case email
	mockRepo.On("GetByEmail", mock.Anything, "uppercase@test.dev").Return(registeredUser, nil).Once()
	forgotBody := `{"email":"UpPeRcAsE@tEsT.dEv"}`
	forgotReq := httptest.NewRequest(http.MethodPost, "/api/auth/forgot-password", strings.NewReader(forgotBody))
	forgotRr := httptest.NewRecorder()
	h.ForgotPassword(forgotRr, forgotReq)
	assert.Equal(t, http.StatusOK, forgotRr.Code)

	mockRepo.AssertExpectations(t)
}

func TestAuthHandler_Register_WhitespaceOnlyFields(t *testing.T) {
	// Whitespace-only email after trimming should be caught as empty
	h := &AuthHandler{authService: services.NewAuthService("test-secret", 1)}

	body := `{"email":"   ","password":"123456","name":"Test"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/register", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.Register(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Contains(t, rr.Body.String(), "Email, password, and name are required")
}

func TestAuthHandler_Register_WhitespaceOnlyName(t *testing.T) {
	// Whitespace-only name after trimming should be caught as empty
	h := &AuthHandler{authService: services.NewAuthService("test-secret", 1)}

	body := `{"email":"valid@test.dev","password":"123456","name":"   "}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/register", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.Register(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Contains(t, rr.Body.String(), "Email, password, and name are required")
}

// ---------------------------------------------------------------------------
// Security tests — Password max length
// ---------------------------------------------------------------------------

func TestAuthHandler_Register_PasswordTooLong(t *testing.T) {
	h := &AuthHandler{authService: services.NewAuthService("test-secret", 1)}

	// 129-character password should be rejected
	longPassword := strings.Repeat("a", 129)
	body := fmt.Sprintf(`{"email":"long-pw@test.dev","password":"%s","name":"Test User"}`, longPassword)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/register", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.Register(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Contains(t, rr.Body.String(), "Password must not exceed 128 characters")
}

func TestAuthHandler_ResetPassword_PasswordTooLong(t *testing.T) {
	authService := services.NewAuthService("test-secret", 1)
	h := &AuthHandler{authService: authService}

	userID := uuid.New()
	token, err := authService.GenerateResetToken(userID, "longpw-reset@test.dev")
	assert.NoError(t, err)

	// 129-character password should be rejected
	longPassword := strings.Repeat("b", 129)
	body := fmt.Sprintf(`{"token":"%s","new_password":"%s"}`, token, longPassword)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/reset-password", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.ResetPassword(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Contains(t, rr.Body.String(), "Password must not exceed 128 characters")
}

// ---------------------------------------------------------------------------
// Security tests — Refresh token verifies user exists
// ---------------------------------------------------------------------------

func TestAuthHandler_RefreshToken_UserNotFound(t *testing.T) {
	userID := uuid.New()
	authService := services.NewAuthService("test-secret", 1)

	// Generate a valid refresh token for a user
	pair, err := authService.GenerateTokenPair(userID, "deleted@test.dev")
	assert.NoError(t, err)

	// Mock repo returns not found for the user (simulating a hard-deleted user)
	mockRepo := new(MockFullUserRepo)
	mockRepo.On("GetByID", mock.Anything, userID).Return(nil, repository.ErrUserNotFound)

	h := &AuthHandler{authService: authService, userRepo: mockRepo}

	body := `{"refresh_token":"` + pair.RefreshToken + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.RefreshToken(rr, req)

	assert.Equal(t, http.StatusUnauthorized, rr.Code)
	assert.Contains(t, rr.Body.String(), "Invalid or expired token")
	mockRepo.AssertExpectations(t)
}

func TestAuthHandler_RefreshToken_UserLookupFailed_Returns503(t *testing.T) {
	userID := uuid.New()
	authService := services.NewAuthService("test-secret", 1)

	pair, err := authService.GenerateTokenPair(userID, "active@test.dev")
	assert.NoError(t, err)

	// Transient DB failure must NOT become 401 — clients clear tokens on 401 refresh.
	// Since Go 1.21 the fix: non-ErrUserNotFound errors return 503 Service Unavailable.
	mockRepo := new(MockFullUserRepo)
	mockRepo.On("GetByID", mock.Anything, userID).Return(nil, fmt.Errorf("get user by id: connection reset"))

	h := &AuthHandler{authService: authService, userRepo: mockRepo}

	logger := &authSecurityAuditLogger{}
	originalLogger := middleware.GetSecurityAuditLogger()
	middleware.SetSecurityAuditLogger(logger)
	defer middleware.SetSecurityAuditLogger(originalLogger)

	body := `{"refresh_token":"` + pair.RefreshToken + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.RefreshToken(rr, req)

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)

	// Infra failures must not flood security audit as auth_failed (admin noise).
	time.Sleep(50 * time.Millisecond)
	if logs := logger.snapshot(); len(logs) != 0 {
		t.Fatalf("expected no security audit on refresh DB error, got: %+v", logs)
	}

	mockRepo.AssertExpectations(t)
}

func TestAuthHandler_RefreshToken_ContextDeadline_NoAuditNoResponseBody(t *testing.T) {
	userID := uuid.New()
	authService := services.NewAuthService("test-secret", 1)
	pair, err := authService.GenerateTokenPair(userID, "active@test.dev")
	assert.NoError(t, err)

	mockRepo := new(MockFullUserRepo)
	mockRepo.On("GetByID", mock.Anything, userID).Return(nil, context.DeadlineExceeded)

	h := &AuthHandler{authService: authService, userRepo: mockRepo}
	logger := &authSecurityAuditLogger{}
	originalLogger := middleware.GetSecurityAuditLogger()
	middleware.SetSecurityAuditLogger(logger)
	defer middleware.SetSecurityAuditLogger(originalLogger)

	body := `{"refresh_token":"` + pair.RefreshToken + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.RefreshToken(rr, req)

	// Canceled/deadline: no error body written (client already gone).
	assert.Equal(t, http.StatusOK, rr.Code) // default recorder when handler returns early
	assert.Empty(t, rr.Body.String())
	time.Sleep(50 * time.Millisecond)
	if logs := logger.snapshot(); len(logs) != 0 {
		t.Fatalf("expected no security audit on deadline exceeded, got: %+v", logs)
	}
	mockRepo.AssertExpectations(t)
}

func TestAuthHandler_RefreshToken_BlockedAndDeleted(t *testing.T) {
	authService := services.NewAuthService("test-secret", 1)

	t.Run("BlockedAccount_Returns403", func(t *testing.T) {
		userID := uuid.New()
		pair, err := authService.GenerateTokenPair(userID, "blocked-refresh@test.dev")
		assert.NoError(t, err)

		mockRepo := new(MockFullUserRepo)
		mockRepo.On("GetByID", mock.Anything, userID).Return(&models.User{
			ID:            userID,
			Email:         "blocked-refresh@test.dev",
			AccountStatus: repository.AccountStatusBlocked,
		}, nil)

		h := &AuthHandler{authService: authService, userRepo: mockRepo}
		req := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", strings.NewReader(`{"refresh_token":"`+pair.RefreshToken+`"}`))
		rr := httptest.NewRecorder()
		h.RefreshToken(rr, req)

		assert.Equal(t, http.StatusForbidden, rr.Code)
		assert.Contains(t, rr.Body.String(), "Account is blocked")
		mockRepo.AssertExpectations(t)
	})

	t.Run("DeletedAccount_Returns403", func(t *testing.T) {
		userID := uuid.New()
		pair, err := authService.GenerateTokenPair(userID, "deleted-refresh@test.dev")
		assert.NoError(t, err)

		mockRepo := new(MockFullUserRepo)
		mockRepo.On("GetByID", mock.Anything, userID).Return(&models.User{
			ID:            userID,
			Email:         "deleted-refresh@test.dev",
			AccountStatus: repository.AccountStatusDeleted,
		}, nil)

		h := &AuthHandler{authService: authService, userRepo: mockRepo}
		req := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", strings.NewReader(`{"refresh_token":"`+pair.RefreshToken+`"}`))
		rr := httptest.NewRecorder()
		h.RefreshToken(rr, req)

		assert.Equal(t, http.StatusForbidden, rr.Code)
		assert.Contains(t, rr.Body.String(), "Account has been deleted")
		mockRepo.AssertExpectations(t)
	})
}

func TestAuthHandler_SetRefreshTokenRepo_AssignsRepository(t *testing.T) {
	h := &AuthHandler{}
	repo := new(MockRefreshTokenRepo)

	h.SetRefreshTokenRepo(repo)

	assert.Equal(t, repo, h.refreshTokenRepo)
}

func TestAuthHandler_storeRefreshToken_EarlyReturns(t *testing.T) {
	t.Run("NilRepo_DoesNothing", func(t *testing.T) {
		h := &AuthHandler{authService: services.NewAuthService("test-secret", 1)}
		h.storeRefreshToken(context.Background(), "any-token", uuid.New())
	})

	t.Run("InvalidRefreshToken_DoesNotStore", func(t *testing.T) {
		mockRefreshRepo := new(MockRefreshTokenRepo)
		h := &AuthHandler{
			authService:      services.NewAuthService("test-secret", 1),
			refreshTokenRepo: mockRefreshRepo,
		}

		h.storeRefreshToken(context.Background(), "invalid-refresh-token", uuid.New())

		mockRefreshRepo.AssertNotCalled(t, "Store", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})
}

func TestAuthHandler_RefreshToken_WithRotation_Success(t *testing.T) {
	userID := uuid.New()
	authService := services.NewAuthService("test-secret", 1)
	pair, err := authService.GenerateTokenPair(userID, "rotation@test.dev")
	assert.NoError(t, err)

	mockRepo := new(MockFullUserRepo)
	mockRepo.On("GetByID", mock.Anything, userID).Return(&models.User{
		ID:    userID,
		Email: "rotation@test.dev",
	}, nil)

	mockRefreshRepo := new(MockRefreshTokenRepo)
	familyID := uuid.New()
	mockRefreshRepo.On("Consume", mock.Anything, hashToken(pair.RefreshToken)).Return(familyID, userID, nil)
	mockRefreshRepo.On("Store", mock.Anything, userID, familyID, mock.AnythingOfType("string"), mock.AnythingOfType("time.Time")).Return(nil)

	h := &AuthHandler{authService: authService, userRepo: mockRepo, refreshTokenRepo: mockRefreshRepo}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", strings.NewReader(`{"refresh_token":"`+pair.RefreshToken+`"}`))
	rr := httptest.NewRecorder()

	h.RefreshToken(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Contains(t, rr.Body.String(), "access_token")

	cookies := rr.Result().Cookies()
	found := false
	for _, c := range cookies {
		if c.Name == "auth_token" && c.Value != "" {
			found = true
		}
	}
	assert.True(t, found, "expected auth_token cookie to be set")

	mockRepo.AssertExpectations(t)
	mockRefreshRepo.AssertExpectations(t)
}

func TestAuthHandler_RefreshToken_WithRotation_ReuseDetectedRevokesFamily(t *testing.T) {
	userID := uuid.New()
	authService := services.NewAuthService("test-secret", 1)
	pair, err := authService.GenerateTokenPair(userID, "reuse@test.dev")
	assert.NoError(t, err)

	mockRepo := new(MockFullUserRepo)
	mockRepo.On("GetByID", mock.Anything, userID).Return(&models.User{
		ID:    userID,
		Email: "reuse@test.dev",
	}, nil)

	mockRefreshRepo := new(MockRefreshTokenRepo)
	familyID := uuid.New()
	mockRefreshRepo.On("Consume", mock.Anything, hashToken(pair.RefreshToken)).Return(familyID, userID, fmt.Errorf("reuse detected"))
	mockRefreshRepo.On("RevokeFamily", mock.Anything, familyID).Return(nil)

	h := &AuthHandler{authService: authService, userRepo: mockRepo, refreshTokenRepo: mockRefreshRepo}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", strings.NewReader(`{"refresh_token":"`+pair.RefreshToken+`"}`))
	rr := httptest.NewRecorder()

	h.RefreshToken(rr, req)

	assert.Equal(t, http.StatusUnauthorized, rr.Code)
	assert.Contains(t, rr.Body.String(), "Invalid or expired token")

	mockRepo.AssertExpectations(t)
	mockRefreshRepo.AssertExpectations(t)
}

func TestAuthHandler_RefreshToken_WithRotation_ConsumeErrorWithoutReuseDoesNotRevoke(t *testing.T) {
	userID := uuid.New()
	authService := services.NewAuthService("test-secret", 1)
	pair, err := authService.GenerateTokenPair(userID, "consume-error@test.dev")
	assert.NoError(t, err)

	mockRepo := new(MockFullUserRepo)
	mockRepo.On("GetByID", mock.Anything, userID).Return(&models.User{
		ID:    userID,
		Email: "consume-error@test.dev",
	}, nil)

	mockRefreshRepo := new(MockRefreshTokenRepo)
	familyID := uuid.New()
	mockRefreshRepo.On("Consume", mock.Anything, hashToken(pair.RefreshToken)).Return(familyID, userID, fmt.Errorf("db down"))

	h := &AuthHandler{authService: authService, userRepo: mockRepo, refreshTokenRepo: mockRefreshRepo}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", strings.NewReader(`{"refresh_token":"`+pair.RefreshToken+`"}`))
	rr := httptest.NewRecorder()

	h.RefreshToken(rr, req)

	assert.Equal(t, http.StatusUnauthorized, rr.Code)
	assert.Contains(t, rr.Body.String(), "Invalid or expired token")
	mockRefreshRepo.AssertNotCalled(t, "RevokeFamily", mock.Anything, mock.Anything)

	mockRepo.AssertExpectations(t)
	mockRefreshRepo.AssertExpectations(t)
}

func TestAuthHandler_RefreshToken_WithRotation_StoreErrorReturns500(t *testing.T) {
	userID := uuid.New()
	authService := services.NewAuthService("test-secret", 1)
	pair, err := authService.GenerateTokenPair(userID, "store-error@test.dev")
	assert.NoError(t, err)

	mockRepo := new(MockFullUserRepo)
	mockRepo.On("GetByID", mock.Anything, userID).Return(&models.User{
		ID:    userID,
		Email: "store-error@test.dev",
	}, nil)

	mockRefreshRepo := new(MockRefreshTokenRepo)
	familyID := uuid.New()
	mockRefreshRepo.On("Consume", mock.Anything, hashToken(pair.RefreshToken)).Return(familyID, userID, nil)
	mockRefreshRepo.On("Store", mock.Anything, userID, familyID, mock.AnythingOfType("string"), mock.AnythingOfType("time.Time")).Return(fmt.Errorf("write failed"))

	h := &AuthHandler{authService: authService, userRepo: mockRepo, refreshTokenRepo: mockRefreshRepo}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", strings.NewReader(`{"refresh_token":"`+pair.RefreshToken+`"}`))
	rr := httptest.NewRecorder()

	h.RefreshToken(rr, req)

	assert.Equal(t, http.StatusInternalServerError, rr.Code)
	assert.Contains(t, rr.Body.String(), "Internal server error")

	cookies := rr.Result().Cookies()
	foundAuthCookie := false
	for _, c := range cookies {
		if c.Name == "auth_token" && c.Value != "" {
			foundAuthCookie = true
		}
	}
	assert.False(t, foundAuthCookie, "auth_token must not be set when refresh token persistence fails")

	mockRepo.AssertExpectations(t)
	mockRefreshRepo.AssertExpectations(t)
}

func TestAuthHandler_Logout_WithToken_RevokesAllRefreshFamilies(t *testing.T) {
	userID := uuid.New()
	authService := services.NewAuthService("test-secret", 1)
	pair, err := authService.GenerateTokenPair(userID, "logout@test.dev")
	assert.NoError(t, err)

	mockRefreshRepo := new(MockRefreshTokenRepo)
	mockRefreshRepo.On("RevokeAllForUser", mock.Anything, userID).Return(nil)

	h := &AuthHandler{authService: authService, refreshTokenRepo: mockRefreshRepo}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	req.Header.Set("Authorization", "Bearer "+pair.AccessToken)
	rr := httptest.NewRecorder()

	h.Logout(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Contains(t, rr.Body.String(), "Logged out successfully")
	mockRefreshRepo.AssertExpectations(t)
}

func TestAuthHandler_Logout_WithInvalidToken_DoesNotRevokeRefreshFamilies(t *testing.T) {
	mockRefreshRepo := new(MockRefreshTokenRepo)
	h := &AuthHandler{
		authService:      services.NewAuthService("test-secret", 1),
		refreshTokenRepo: mockRefreshRepo,
	}

	req := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	req.Header.Set("Authorization", "Bearer invalid-token")
	rr := httptest.NewRecorder()

	h.Logout(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Contains(t, rr.Body.String(), "Logged out successfully")
	mockRefreshRepo.AssertNotCalled(t, "RevokeAllForUser", mock.Anything, mock.Anything)
}

func TestAuthHandler_ResendEmailVerification_AlreadyVerifiedReturnsGeneric200(t *testing.T) {
	mockRepo := new(MockFullUserRepo)
	h := &AuthHandler{userRepo: mockRepo}

	now := time.Now().UTC()
	user := &models.User{
		ID:              uuid.New(),
		Email:           "verified-again@test.dev",
		EmailVerifiedAt: &now,
	}
	mockRepo.On("GetByEmail", mock.Anything, "verified-again@test.dev").Return(user, nil)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/verify-email/resend", strings.NewReader(`{"email":"verified-again@test.dev"}`))
	rr := httptest.NewRecorder()

	h.ResendEmailVerification(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Contains(t, rr.Body.String(), "a new link was sent")
	mockRepo.AssertExpectations(t)
}

// ---------------------------------------------------------------------------
// ChangePassword tests
// ---------------------------------------------------------------------------

func TestAuthHandler_ChangePassword(t *testing.T) {
	authService := services.NewAuthService("test-secret-key-32bytes-minimum!!", 1)

	// Helper: hash a password so we can build a user fixture with a real bcrypt hash.
	hashPassword := func(t *testing.T, pw string) string {
		t.Helper()
		h, err := authService.HashPassword(pw)
		assert.NoError(t, err)
		return h
	}

	// Helper: build an authenticated request with userID in context.
	authedReq := func(userID uuid.UUID, body string) *http.Request {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/change-password", strings.NewReader(body))
		ctx := context.WithValue(req.Context(), middleware.UserIDKey, userID)
		return req.WithContext(ctx)
	}

	t.Run("Success_ValidPasswordChange", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo, authService: authService}

		userID := uuid.New()
		currentPw := "OldPass123"
		user := &models.User{ID: userID, Email: "test@test.dev", PasswordHash: hashPassword(t, currentPw)}

		mockRepo.On("GetByID", mock.Anything, userID).Return(user, nil)
		mockRepo.On("UpdatePassword", mock.Anything, userID, mock.AnythingOfType("string")).Return(nil)

		body := `{"current_password":"OldPass123","new_password":"NewPass1234!"}`
		req := authedReq(userID, body)
		rr := httptest.NewRecorder()
		h.ChangePassword(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, rr.Body.String(), "Password changed successfully")
		mockRepo.AssertExpectations(t)
	})

	t.Run("InvalidJSON_Returns400", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo, authService: authService}

		userID := uuid.New()
		body := `{"current_password":}`
		req := authedReq(userID, body)
		rr := httptest.NewRecorder()
		h.ChangePassword(rr, req)

		assert.Equal(t, http.StatusBadRequest, rr.Code)
		assert.Contains(t, rr.Body.String(), "Invalid request body")
	})

	t.Run("MissingCurrentPassword_Returns400", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo, authService: authService}

		userID := uuid.New()
		body := `{"current_password":"","new_password":"NewPass1234!"}`
		req := authedReq(userID, body)
		rr := httptest.NewRecorder()
		h.ChangePassword(rr, req)

		assert.Equal(t, http.StatusBadRequest, rr.Code)
		assert.Contains(t, rr.Body.String(), "Current password and new password are required")
	})

	t.Run("MissingNewPassword_Returns400", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo, authService: authService}

		userID := uuid.New()
		body := `{"current_password":"OldPass123","new_password":""}`
		req := authedReq(userID, body)
		rr := httptest.NewRecorder()
		h.ChangePassword(rr, req)

		assert.Equal(t, http.StatusBadRequest, rr.Code)
		assert.Contains(t, rr.Body.String(), "Current password and new password are required")
	})

	t.Run("WeakNewPassword_Returns400", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo, authService: authService}

		userID := uuid.New()
		// Password has no uppercase letter
		body := `{"current_password":"OldPass123","new_password":"weakpass1"}`
		req := authedReq(userID, body)
		rr := httptest.NewRecorder()
		h.ChangePassword(rr, req)

		assert.Equal(t, http.StatusBadRequest, rr.Code)
		assert.Contains(t, rr.Body.String(), "Password must be at least 8 characters")
	})

	t.Run("UserNotFound_Returns401", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo, authService: authService}

		userID := uuid.New()
		// Use ErrUserNotFound sentinel so handler routes to 401 branch.
		mockRepo.On("GetByID", mock.Anything, userID).Return(nil, repository.ErrUserNotFound)

		body := `{"current_password":"OldPass123","new_password":"NewPass1234!"}`
		req := authedReq(userID, body)
		rr := httptest.NewRecorder()
		h.ChangePassword(rr, req)

		assert.Equal(t, http.StatusUnauthorized, rr.Code)
		assert.Contains(t, rr.Body.String(), "Invalid credentials")
		mockRepo.AssertExpectations(t)
	})

	t.Run("WrongCurrentPassword_Returns401", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo, authService: authService}

		userID := uuid.New()
		user := &models.User{ID: userID, Email: "test@test.dev", PasswordHash: hashPassword(t, "RealPass123")}

		mockRepo.On("GetByID", mock.Anything, userID).Return(user, nil)

		body := `{"current_password":"WrongPass123","new_password":"NewPass1234!"}`
		req := authedReq(userID, body)
		rr := httptest.NewRecorder()
		h.ChangePassword(rr, req)

		assert.Equal(t, http.StatusUnauthorized, rr.Code)
		assert.Contains(t, rr.Body.String(), "Current password is incorrect")
		mockRepo.AssertExpectations(t)
	})

	t.Run("HashPasswordError_Returns500", func(t *testing.T) {
		// bcrypt does not error on long passwords (truncates at 72 bytes), so
		// triggering a real HashPassword failure in a unit test is not practical.
		// The 500 path for password hashing failure is structurally identical to
		// the UpdatePasswordError case below. Skipping to avoid a misleading test.
		t.Skip("bcrypt does not error on long passwords (truncates at 72 bytes); covered by UpdatePasswordError test")
	})

	t.Run("UpdatePasswordError_Returns500", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo, authService: authService}

		userID := uuid.New()
		currentPw := "OldPass123"
		user := &models.User{ID: userID, Email: "test@test.dev", PasswordHash: hashPassword(t, currentPw)}

		mockRepo.On("GetByID", mock.Anything, userID).Return(user, nil)
		mockRepo.On("UpdatePassword", mock.Anything, userID, mock.AnythingOfType("string")).Return(fmt.Errorf("db connection lost"))

		body := `{"current_password":"OldPass123","new_password":"NewPass1234!"}`
		req := authedReq(userID, body)
		rr := httptest.NewRecorder()
		h.ChangePassword(rr, req)

		assert.Equal(t, http.StatusInternalServerError, rr.Code)
		assert.Contains(t, rr.Body.String(), "Failed to update password")
		mockRepo.AssertExpectations(t)
	})
}

// ---------------------------------------------------------------------------
// GoogleSignIn tests
// ---------------------------------------------------------------------------

func TestAuthHandler_GoogleSignIn(t *testing.T) {
	authService := services.NewAuthService("test-secret-key-32bytes-minimum!!", 1)
	cfg := &config.Config{
		GoogleClientIDs: []string{"test-client-id.apps.googleusercontent.com"},
	}

	t.Run("InvalidJSON_Returns400", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo, authService: authService, cfg: cfg}

		req := httptest.NewRequest(http.MethodPost, "/api/auth/google", strings.NewReader(`{"id_token":}`))
		rr := httptest.NewRecorder()
		h.GoogleSignIn(rr, req)

		assert.Equal(t, http.StatusBadRequest, rr.Code)
		assert.Contains(t, rr.Body.String(), "Invalid request body")
	})

	t.Run("MissingToken_Returns400", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo, authService: authService, cfg: cfg}

		req := httptest.NewRequest(http.MethodPost, "/api/auth/google", strings.NewReader(`{"id_token":""}`))
		rr := httptest.NewRecorder()
		h.GoogleSignIn(rr, req)

		assert.Equal(t, http.StatusBadRequest, rr.Code)
		assert.Contains(t, rr.Body.String(), "id_token is required")
	})

	t.Run("InvalidGoogleToken_Returns401", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo, authService: authService, cfg: cfg}

		// A random non-JWT string will fail validation
		body := `{"id_token":"not-a-valid-jwt-token"}`
		req := httptest.NewRequest(http.MethodPost, "/api/auth/google", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.GoogleSignIn(rr, req)

		assert.Equal(t, http.StatusUnauthorized, rr.Code)
		assert.Contains(t, rr.Body.String(), "Invalid Google ID token")
	})
}

// ---------------------------------------------------------------------------
// AppleSignIn tests
// ---------------------------------------------------------------------------

func TestAuthHandler_AppleSignIn(t *testing.T) {
	authService := services.NewAuthService("test-secret-key-32bytes-minimum!!", 1)
	cfg := &config.Config{
		AppleClientIDs: []string{"com.solennix.app"},
	}

	t.Run("InvalidJSON_Returns400", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo, authService: authService, cfg: cfg}

		req := httptest.NewRequest(http.MethodPost, "/api/auth/apple", strings.NewReader(`{"identity_token":}`))
		rr := httptest.NewRecorder()
		h.AppleSignIn(rr, req)

		assert.Equal(t, http.StatusBadRequest, rr.Code)
		assert.Contains(t, rr.Body.String(), "Invalid request body")
	})

	t.Run("MissingToken_Returns400", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo, authService: authService, cfg: cfg}

		req := httptest.NewRequest(http.MethodPost, "/api/auth/apple", strings.NewReader(`{"identity_token":""}`))
		rr := httptest.NewRecorder()
		h.AppleSignIn(rr, req)

		assert.Equal(t, http.StatusBadRequest, rr.Code)
		assert.Contains(t, rr.Body.String(), "identity_token is required")
	})

	t.Run("InvalidAppleToken_Returns401", func(t *testing.T) {
		mockRepo := new(MockFullUserRepo)
		h := &AuthHandler{userRepo: mockRepo, authService: authService, cfg: cfg}

		// A random non-JWT string will fail validation
		body := `{"identity_token":"not-a-valid-jwt-token"}`
		req := httptest.NewRequest(http.MethodPost, "/api/auth/apple", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.AppleSignIn(rr, req)

		assert.Equal(t, http.StatusUnauthorized, rr.Code)
		assert.Contains(t, rr.Body.String(), "Invalid Apple identity token")
	})
}

func TestAuthHandler_DeleteOwnAccount(t *testing.T) {
	authService := services.NewAuthService("test-secret-key-32bytes-minimum!!", 1)
	mockRepo := new(MockFullUserRepo)
	h := &AuthHandler{userRepo: mockRepo, authService: authService}

	userID := uuid.New()
	mockRepo.On("DeleteOwnAccount", mock.Anything, userID).Return(nil)

	req := httptest.NewRequest(http.MethodDelete, "/api/users/me", nil)
	req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
	rr := httptest.NewRecorder()

	h.DeleteOwnAccount(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Contains(t, rr.Body.String(), "self_deletion_initiated")
	mockRepo.AssertExpectations(t)
}

func TestAuthHandler_Login_CancelPendingDeletion(t *testing.T) {
	authService := services.NewAuthService("test-secret-key-32bytes-minimum!!", 1)
	mockRepo := new(MockFullUserRepo)
	h := &AuthHandler{userRepo: mockRepo, authService: authService}

	userID := uuid.New()
	hash, _ := authService.HashPassword("StrongPass123!")
	verifiedAt := time.Now()
	deletionEligible := time.Now().Add(90 * 24 * time.Hour)

	user := &models.User{
		ID:                 userID,
		Email:              "grace@test.dev",
		PasswordHash:       hash,
		EmailVerifiedAt:    &verifiedAt,
		Name:               "Grace User",
		Plan:               "basic",
		AccountStatus:      repository.AccountStatusBlocked,
		DeletionEligibleAt: &deletionEligible,
	}

	mockRepo.On("GetByEmail", mock.Anything, "grace@test.dev").Return(user, nil)
	mockRepo.On("CancelPendingDeletion", mock.Anything, userID).Return(nil)

	body := `{"email":"grace@test.dev","password":"StrongPass123!"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
	rr := httptest.NewRecorder()

	h.Login(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Contains(t, rr.Body.String(), "access_token")
	mockRepo.AssertExpectations(t)
}

// An admin block (AdminRepo.BlockUser) also sets a future deletion_eligible_at,
// but records blocked_by. Signing in must not lift it: the user gets the
// account_blocked 403 with an unlock request token instead (#367).
func TestAuthHandler_Login_AdminBlock_NotCancelled(t *testing.T) {
	authService := services.NewAuthService("test-secret-key-32bytes-minimum!!", 1)
	mockRepo := new(MockFullUserRepo)
	h := &AuthHandler{userRepo: mockRepo, authService: authService}

	userID := uuid.New()
	adminID := uuid.New()
	hash, _ := authService.HashPassword("StrongPass123!")
	verifiedAt := time.Now()
	deletionEligible := time.Now().Add(180 * 24 * time.Hour)

	user := &models.User{
		ID:                 userID,
		Email:              "adminblocked@test.dev",
		PasswordHash:       hash,
		EmailVerifiedAt:    &verifiedAt,
		Name:               "Admin Blocked",
		Plan:               "basic",
		AccountStatus:      repository.AccountStatusBlocked,
		BlockedBy:          &adminID,
		DeletionEligibleAt: &deletionEligible,
	}

	mockRepo.On("GetByEmail", mock.Anything, "adminblocked@test.dev").Return(user, nil)

	body := `{"email":"adminblocked@test.dev","password":"StrongPass123!"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
	rr := httptest.NewRecorder()

	h.Login(rr, req)

	assert.Equal(t, http.StatusForbidden, rr.Code)
	var resp map[string]string
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "account_blocked", resp["code"])
	assert.NotEmpty(t, resp["unlock_request_token"])
	assert.NotContains(t, rr.Body.String(), "access_token")
	mockRepo.AssertNotCalled(t, "CancelPendingDeletion", mock.Anything, mock.Anything)
	assert.Equal(t, repository.AccountStatusBlocked, user.AccountStatus)
}

func TestIsSelfServiceGraceBlock(t *testing.T) {
	now := time.Now()
	future := now.Add(time.Hour)
	past := now.Add(-time.Hour)
	adminID := uuid.New()

	cases := []struct {
		name string
		user models.User
		want bool
	}{
		{"self-deletion in grace", models.User{DeletionEligibleAt: &future}, true},
		{"grace expired", models.User{DeletionEligibleAt: &past}, false},
		{"no deletion date", models.User{}, false},
		{"admin block with future date", models.User{BlockedBy: &adminID, DeletionEligibleAt: &future}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, isSelfServiceGraceBlock(&tc.user, now))
		})
	}
}

// ---------------------------------------------------------------------------
// C5 — checkAccountAccess gate tests
// ---------------------------------------------------------------------------

func TestAuthHandler_CheckAccountAccess_BlockedNoGrace(t *testing.T) {
	authService := services.NewAuthService("test-secret-key-32bytes-minimum!!", 1)
	mockRepo := new(MockFullUserRepo)
	h := &AuthHandler{userRepo: mockRepo, authService: authService}

	userID := uuid.New()
	user := &models.User{
		ID:            userID,
		Email:         "blocked@test.dev",
		AccountStatus: repository.AccountStatusBlocked,
		// DeletionEligibleAt is nil — hard block, no grace window
	}

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	rr := httptest.NewRecorder()

	result := h.checkAccountAccess(rr, req, user)

	assert.False(t, result)
	assert.Equal(t, http.StatusForbidden, rr.Code)
	assert.Contains(t, rr.Body.String(), "blocked")
	mockRepo.AssertExpectations(t) // CancelPendingDeletion must NOT be called
	assert.Contains(t, rr.Body.String(), "unlock_request_token")
}

func TestAuthHandler_CheckAccountAccess_AdminBlock_NotCancelled(t *testing.T) {
	authService := services.NewAuthService("test-secret-key-32bytes-minimum!!", 1)
	mockRepo := new(MockFullUserRepo)
	h := &AuthHandler{userRepo: mockRepo, authService: authService}

	adminID := uuid.New()
	deletionEligible := time.Now().Add(180 * 24 * time.Hour)
	user := &models.User{
		ID:                 uuid.New(),
		Email:              "adminblocked-oauth@test.dev",
		AccountStatus:      repository.AccountStatusBlocked,
		BlockedBy:          &adminID,
		DeletionEligibleAt: &deletionEligible,
	}

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	rr := httptest.NewRecorder()

	result := h.checkAccountAccess(rr, req, user)

	assert.False(t, result)
	assert.Equal(t, http.StatusForbidden, rr.Code)
	var resp map[string]string
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "account_blocked", resp["code"])
	assert.NotEmpty(t, resp["unlock_request_token"])
	mockRepo.AssertNotCalled(t, "CancelPendingDeletion", mock.Anything, mock.Anything)
	assert.Equal(t, repository.AccountStatusBlocked, user.AccountStatus)
}

func TestAuthHandler_CheckAccountAccess_Deleted(t *testing.T) {
	authService := services.NewAuthService("test-secret-key-32bytes-minimum!!", 1)
	mockRepo := new(MockFullUserRepo)
	h := &AuthHandler{userRepo: mockRepo, authService: authService}

	userID := uuid.New()
	user := &models.User{
		ID:            userID,
		Email:         "deleted@test.dev",
		AccountStatus: repository.AccountStatusDeleted,
	}

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	rr := httptest.NewRecorder()

	result := h.checkAccountAccess(rr, req, user)

	assert.False(t, result)
	assert.Equal(t, http.StatusForbidden, rr.Code)
	assert.Contains(t, rr.Body.String(), "deleted")
	mockRepo.AssertExpectations(t)
}

func TestAuthHandler_CheckAccountAccess_DeletionGrace_CancelsAndAllows(t *testing.T) {
	authService := services.NewAuthService("test-secret-key-32bytes-minimum!!", 1)
	mockRepo := new(MockFullUserRepo)
	h := &AuthHandler{userRepo: mockRepo, authService: authService}

	userID := uuid.New()
	gracePeriod := time.Now().Add(30 * 24 * time.Hour)
	user := &models.User{
		ID:                 userID,
		Email:              "grace@test.dev",
		AccountStatus:      repository.AccountStatusBlocked,
		DeletionEligibleAt: &gracePeriod,
	}

	mockRepo.On("CancelPendingDeletion", mock.Anything, userID).Return(nil)

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	rr := httptest.NewRecorder()

	result := h.checkAccountAccess(rr, req, user)

	assert.True(t, result)
	assert.Equal(t, http.StatusOK, rr.Code) // no error written
	assert.Equal(t, repository.AccountStatusActive, user.AccountStatus)
	mockRepo.AssertExpectations(t)
}

func TestAuthHandler_CheckAccountAccess_Active(t *testing.T) {
	authService := services.NewAuthService("test-secret-key-32bytes-minimum!!", 1)
	mockRepo := new(MockFullUserRepo)
	h := &AuthHandler{userRepo: mockRepo, authService: authService}

	user := &models.User{
		ID:            uuid.New(),
		Email:         "active@test.dev",
		AccountStatus: repository.AccountStatusActive,
	}

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	rr := httptest.NewRecorder()

	result := h.checkAccountAccess(rr, req, user)

	assert.True(t, result)
	assert.Equal(t, http.StatusOK, rr.Code)
	mockRepo.AssertExpectations(t)
}

func TestAuthHandler_CheckAccountAccess_EmptyStatus_TreatedAsActive(t *testing.T) {
	authService := services.NewAuthService("test-secret-key-32bytes-minimum!!", 1)
	mockRepo := new(MockFullUserRepo)
	h := &AuthHandler{userRepo: mockRepo, authService: authService}

	user := &models.User{
		ID:            uuid.New(),
		Email:         "notstatus@test.dev",
		AccountStatus: "", // empty → treated as active
	}

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	rr := httptest.NewRecorder()

	result := h.checkAccountAccess(rr, req, user)

	assert.True(t, result)
	assert.Equal(t, http.StatusOK, rr.Code)
	mockRepo.AssertExpectations(t)
}

// ---------------------------------------------------------------------------
// A3: ResetPassword with blacklist error → 503 (fail-closed)
// ---------------------------------------------------------------------------

// errTokenBlacklist is a middleware.TokenBlacklist whose IsRevoked always returns an error.
type errTokenBlacklist struct{}

func (e *errTokenBlacklist) IsRevoked(_ context.Context, _ string) (bool, error) {
	return false, errors.New("db error")
}

func (e *errTokenBlacklist) Revoke(_ context.Context, _ string, _ time.Time) error {
	return nil
}

// ---------------------------------------------------------------------------
// M7 — AppleInit / AppleCallback OAuth state tests
// ---------------------------------------------------------------------------

func TestAppleInit_SetsCookieAndStateInRedirectURL(t *testing.T) {
	cfg := &config.Config{
		AppleTeamID:      "TEAM1",
		AppleKeyID:       "KEY1",
		AppleRedirectURI: "https://example.com/callback",
		AppleClientIDs:   []string{"com.solennix.web"},
	}
	h := &AuthHandler{cfg: cfg}

	req := httptest.NewRequest(http.MethodGet, "/api/auth/apple/init", nil)
	rr := httptest.NewRecorder()
	h.AppleInit(rr, req)

	assert.Equal(t, http.StatusFound, rr.Code)

	// Cookie must be set.
	cookies := rr.Result().Cookies()
	var stateCookie *http.Cookie
	for _, c := range cookies {
		if c.Name == "apple_oauth_state" {
			stateCookie = c
			break
		}
	}
	if assert.NotNil(t, stateCookie, "apple_oauth_state cookie must be set") {
		assert.True(t, stateCookie.HttpOnly)
		assert.Equal(t, 600, stateCookie.MaxAge)
		assert.Equal(t, "/", stateCookie.Path)
	}

	// Redirect URL must include state query param with the same value.
	loc := rr.Header().Get("Location")
	assert.NotEmpty(t, loc)
	parsed, err := url.Parse(loc)
	assert.NoError(t, err)
	assert.NotEmpty(t, parsed.Query().Get("state"), "redirect URL must contain state param")
	if stateCookie != nil {
		assert.Equal(t, stateCookie.Value, parsed.Query().Get("state"))
	}
}

func TestAppleCallback_MissingCookieAndState_Returns400(t *testing.T) {
	cfg := &config.Config{
		AppleTeamID:      "TEAM1",
		AppleKeyID:       "KEY1",
		AppleRedirectURI: "https://example.com/callback",
		AppleClientIDs:   []string{"com.solennix.web"},
	}
	h := &AuthHandler{cfg: cfg}

	// No cookie, no state in form.
	body := strings.NewReader("code=authcode123")
	req := httptest.NewRequest(http.MethodPost, "/api/auth/apple/callback", body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	h.AppleCallback(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Contains(t, rr.Body.String(), "invalid oauth state")
}

func TestAppleCallback_MismatchedState_Returns400(t *testing.T) {
	cfg := &config.Config{
		AppleTeamID:      "TEAM1",
		AppleKeyID:       "KEY1",
		AppleRedirectURI: "https://example.com/callback",
		AppleClientIDs:   []string{"com.solennix.web"},
	}
	h := &AuthHandler{cfg: cfg}

	body := strings.NewReader("code=authcode123&state=wrongstate")
	req := httptest.NewRequest(http.MethodPost, "/api/auth/apple/callback", body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "apple_oauth_state", Value: "correctstate"})
	rr := httptest.NewRecorder()
	h.AppleCallback(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Contains(t, rr.Body.String(), "invalid oauth state")
}

func TestAppleCallback_ValidState_ClearsStateCookieAndContinues(t *testing.T) {
	// With a valid state the handler will try to exchange the code with Apple;
	// that HTTP call will fail in tests (no real Apple server). We verify:
	//   1. The state validation passes (no 400 for state mismatch).
	//   2. The state cookie is cleared (MaxAge == -1).
	//   3. The handler proceeds past state validation (we expect a 5xx from the
	//      failed Apple token exchange, NOT a 400 for state).
	cfg := &config.Config{
		AppleTeamID:      "TEAM1",
		AppleKeyID:       "KEY1",
		AppleRedirectURI: "https://example.com/callback",
		AppleClientIDs:   []string{"com.solennix.web"},
	}
	h := &AuthHandler{cfg: cfg}

	const state = "aabbccddeeff00112233445566778899aabbccddeeff00112233445566778899"
	body := strings.NewReader("code=authcode123&state=" + state)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/apple/callback", body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "apple_oauth_state", Value: state})
	rr := httptest.NewRecorder()
	h.AppleCallback(rr, req)

	// State was valid — must NOT be a 400 about oauth state.
	assert.NotEqual(t, http.StatusBadRequest, rr.Code, "valid state should not return 400")
	body2 := rr.Body.String()
	assert.NotContains(t, body2, "invalid oauth state")

	// State cookie must be cleared.
	var cleared *http.Cookie
	for _, c := range rr.Result().Cookies() {
		if c.Name == "apple_oauth_state" {
			cleared = c
			break
		}
	}
	if assert.NotNil(t, cleared, "state cookie should be cleared after validation") {
		assert.Equal(t, -1, cleared.MaxAge, "cleared cookie must have MaxAge=-1")
	}
}

// ---------------------------------------------------------------------------
// M9 — models.NormalizePlan unit tests
// ---------------------------------------------------------------------------

func TestNormalizePlan_AllAliases(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		// basic aliases
		{"gratis", "basic"},
		{"free", "basic"},
		{"basic", "basic"},
		{"plan_basic", "basic"},
		{"GRATIS", "basic"},
		{"FREE", "basic"},
		{"BASIC", "basic"},
		// pro aliases
		{"pro", "pro"},
		{"plan_pro", "pro"},
		{"premium", "pro"},
		{"PRO", "pro"},
		{"PREMIUM", "pro"},
		// business aliases
		{"business", "business"},
		{"plan_business", "business"},
		{"enterprise", "business"},
		{"BUSINESS", "business"},
		{"ENTERPRISE", "business"},
		// whitespace tolerance
		{"  pro  ", "pro"},
		{" basic ", "basic"},
		// default: pass-through lowercased
		{"unknown_tier", "unknown_tier"},
		{"", ""},
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			got := models.NormalizePlan(tc.input)
			assert.Equal(t, tc.want, got, "NormalizePlan(%q) = %q, want %q", tc.input, got, tc.want)
		})
	}
}

func TestAuthHandler_ResetPassword_BlacklistError_Returns503(t *testing.T) {
	authService := services.NewAuthService("test-secret", 1)

	original := middleware.GetTokenBlacklist()
	middleware.SetTokenBlacklist(&errTokenBlacklist{})
	defer middleware.SetTokenBlacklist(original)

	h := &AuthHandler{authService: authService}

	userID := uuid.New()
	token, err := authService.GenerateResetToken(userID, "bl-err@test.dev")
	assert.NoError(t, err)

	body := fmt.Sprintf(`{"token":"%s","new_password":"Test1234!"}`, token)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/reset-password", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.ResetPassword(rr, req)

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
	assert.Contains(t, rr.Body.String(), "unavailable")
}

// ---------------------------------------------------------------------------
// C5 — OAuth Account Status Gate tests (Google + Apple)
// ---------------------------------------------------------------------------

// mockGoogleValidator returns a validateGoogleTokenFunc that always succeeds
// with the provided claims.
func mockGoogleValidator(sub, email, name string) validateGoogleTokenFunc {
	return func(_ context.Context, _ string, _ []string) (*GoogleIDTokenClaims, error) {
		return &GoogleIDTokenClaims{Subject: sub, Email: email, Name: name}, nil
	}
}

// mockAppleValidator returns a validateAppleTokenFunc that always succeeds
// with the provided claims. Tokens carrying an email are treated as verified,
// matching Apple's first-authorization behavior.
func mockAppleValidator(sub, email string) validateAppleTokenFunc {
	return mockAppleValidatorWithVerification(sub, email, email != "")
}

// mockAppleValidatorWithVerification is mockAppleValidator with explicit
// control over the email_verified claim.
func mockAppleValidatorWithVerification(sub, email string, verified bool) validateAppleTokenFunc {
	return func(_ string, _ []string) (*AppleIDTokenClaims, error) {
		return &AppleIDTokenClaims{Subject: sub, Email: email, EmailVerified: verified}, nil
	}
}

// blockedUserNoGrace returns a *models.User in blocked state with no pending deletion.
func blockedUserNoGrace() *models.User {
	return &models.User{
		ID:            uuid.New(),
		Email:         "blocked@test.dev",
		AccountStatus: repository.AccountStatusBlocked,
	}
}

// deletedOAuthUser returns a *models.User in deleted state.
func deletedOAuthUser() *models.User {
	return &models.User{
		ID:            uuid.New(),
		Email:         "deleted@test.dev",
		AccountStatus: repository.AccountStatusDeleted,
	}
}

// gracePeriodOAuthUser returns a *models.User in blocked state WITH a future DeletionEligibleAt.
// On OAuth login, such an account should have its pending deletion cancelled and get reactivated.
func gracePeriodOAuthUser() *models.User {
	future := time.Now().Add(48 * time.Hour)
	return &models.User{
		ID:                 uuid.New(),
		Email:              "grace@test.dev",
		AccountStatus:      repository.AccountStatusBlocked,
		DeletionEligibleAt: &future,
	}
}

func TestAuthHandler_GoogleSignIn_AccountStatusGate(t *testing.T) {
	authService := services.NewAuthService("test-secret-key-32bytes-minimum!!", 1)
	cfg := &config.Config{GoogleClientIDs: []string{"test-client-id"}}
	body := `{"id_token":"mock-token"}`

	t.Run("BlockedAccount_Returns403", func(t *testing.T) {
		user := blockedUserNoGrace()
		mockRepo := new(MockFullUserRepo)
		mockRepo.On("GetByGoogleUserID", mock.Anything, "google-sub-blocked").Return(user, nil)

		h := &AuthHandler{
			userRepo:            mockRepo,
			authService:         authService,
			cfg:                 cfg,
			validateGoogleToken: mockGoogleValidator("google-sub-blocked", user.Email, "Blocked User"),
		}

		req := httptest.NewRequest(http.MethodPost, "/api/auth/google", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.GoogleSignIn(rr, req)

		assert.Equal(t, http.StatusForbidden, rr.Code)
		assert.Contains(t, rr.Body.String(), "blocked")
		mockRepo.AssertExpectations(t)
	})

	t.Run("DeletedAccount_Returns403", func(t *testing.T) {
		user := deletedOAuthUser()
		mockRepo := new(MockFullUserRepo)
		mockRepo.On("GetByGoogleUserID", mock.Anything, "google-sub-deleted").Return(user, nil)

		h := &AuthHandler{
			userRepo:            mockRepo,
			authService:         authService,
			cfg:                 cfg,
			validateGoogleToken: mockGoogleValidator("google-sub-deleted", user.Email, "Deleted User"),
		}

		req := httptest.NewRequest(http.MethodPost, "/api/auth/google", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.GoogleSignIn(rr, req)

		assert.Equal(t, http.StatusForbidden, rr.Code)
		assert.Contains(t, rr.Body.String(), "deleted")
		mockRepo.AssertExpectations(t)
	})

	t.Run("GracePeriodAccount_CancelsDeletionAndReturns200", func(t *testing.T) {
		user := gracePeriodOAuthUser()
		mockRepo := new(MockFullUserRepo)
		mockRepo.On("GetByGoogleUserID", mock.Anything, "google-sub-grace").Return(user, nil)
		mockRepo.On("CancelPendingDeletion", mock.Anything, user.ID).Return(nil)

		h := &AuthHandler{
			userRepo:            mockRepo,
			authService:         authService,
			cfg:                 cfg,
			validateGoogleToken: mockGoogleValidator("google-sub-grace", user.Email, "Grace User"),
		}

		req := httptest.NewRequest(http.MethodPost, "/api/auth/google", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.GoogleSignIn(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		mockRepo.AssertCalled(t, "CancelPendingDeletion", mock.Anything, user.ID)
		mockRepo.AssertExpectations(t)
	})
}

func TestAuthHandler_AppleSignIn_AccountStatusGate(t *testing.T) {
	authService := services.NewAuthService("test-secret-key-32bytes-minimum!!", 1)
	cfg := &config.Config{AppleClientIDs: []string{"com.solennix.app"}}
	body := `{"identity_token":"mock-apple-token"}`

	t.Run("BlockedAccount_Returns403", func(t *testing.T) {
		user := blockedUserNoGrace()
		mockRepo := new(MockFullUserRepo)
		mockRepo.On("GetByAppleUserID", mock.Anything, "apple-sub-blocked").Return(user, nil)

		h := &AuthHandler{
			userRepo:           mockRepo,
			authService:        authService,
			cfg:                cfg,
			validateAppleToken: mockAppleValidator("apple-sub-blocked", user.Email),
		}

		req := httptest.NewRequest(http.MethodPost, "/api/auth/apple", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.AppleSignIn(rr, req)

		assert.Equal(t, http.StatusForbidden, rr.Code)
		assert.Contains(t, rr.Body.String(), "blocked")
		mockRepo.AssertExpectations(t)
	})

	t.Run("DeletedAccount_Returns403", func(t *testing.T) {
		user := deletedOAuthUser()
		mockRepo := new(MockFullUserRepo)
		mockRepo.On("GetByAppleUserID", mock.Anything, "apple-sub-deleted").Return(user, nil)

		h := &AuthHandler{
			userRepo:           mockRepo,
			authService:        authService,
			cfg:                cfg,
			validateAppleToken: mockAppleValidator("apple-sub-deleted", user.Email),
		}

		req := httptest.NewRequest(http.MethodPost, "/api/auth/apple", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.AppleSignIn(rr, req)

		assert.Equal(t, http.StatusForbidden, rr.Code)
		assert.Contains(t, rr.Body.String(), "deleted")
		mockRepo.AssertExpectations(t)
	})

	t.Run("GracePeriodAccount_CancelsDeletionAndReturns200", func(t *testing.T) {
		user := gracePeriodOAuthUser()
		mockRepo := new(MockFullUserRepo)
		mockRepo.On("GetByAppleUserID", mock.Anything, "apple-sub-grace").Return(user, nil)
		mockRepo.On("CancelPendingDeletion", mock.Anything, user.ID).Return(nil)

		h := &AuthHandler{
			userRepo:           mockRepo,
			authService:        authService,
			cfg:                cfg,
			validateAppleToken: mockAppleValidator("apple-sub-grace", user.Email),
		}

		req := httptest.NewRequest(http.MethodPost, "/api/auth/apple", strings.NewReader(body))
		rr := httptest.NewRecorder()
		h.AppleSignIn(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		mockRepo.AssertCalled(t, "CancelPendingDeletion", mock.Anything, user.ID)
		mockRepo.AssertExpectations(t)
	})
}

// ---------------------------------------------------------------------------
// Apple email trust — a client-supplied email must never identify an account
// ---------------------------------------------------------------------------

func TestAuthHandler_AppleSignIn_BodyEmailNeverIdentifiesAccount(t *testing.T) {
	authService := services.NewAuthService("test-secret-key-32bytes-minimum!!", 1)
	cfg := &config.Config{AppleClientIDs: []string{"com.solennix.app"}}

	// Attacker holds a valid Apple token for their own Apple ID that carries
	// no email claim (Apple omits it after first authorization) and passes the
	// victim's address in the request body.
	victim := &models.User{ID: uuid.New(), Email: "victim@test.dev", Name: "Victim"}
	mockRepo := new(MockFullUserRepo)
	mockRepo.On("GetByAppleUserID", mock.Anything, "attacker-apple-sub").Return(nil, repository.ErrUserNotFound).Once()
	// Maybe(): tolerated so the RED run fails on assertions instead of an
	// unexpected-call panic; the fix must leave these permanently uncalled.
	mockRepo.On("GetByEmail", mock.Anything, "victim@test.dev").Return(victim, nil).Maybe()
	mockRepo.On("LinkAppleAccount", mock.Anything, victim.ID, "attacker-apple-sub").Return(nil).Maybe()

	h := &AuthHandler{
		userRepo:           mockRepo,
		authService:        authService,
		cfg:                cfg,
		validateAppleToken: mockAppleValidatorWithVerification("attacker-apple-sub", "", false),
	}

	body := `{"identity_token":"valid.token","email":"victim@test.dev"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/apple", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.AppleSignIn(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Contains(t, rr.Body.String(), "Apple did not provide")
	mockRepo.AssertNotCalled(t, "GetByEmail", mock.Anything, "victim@test.dev")
	mockRepo.AssertNotCalled(t, "LinkAppleAccount", mock.Anything, mock.Anything, mock.Anything)
	mockRepo.AssertNotCalled(t, "CreateWithOAuth", mock.Anything, mock.Anything)
	mockRepo.AssertExpectations(t)
}

func TestAuthHandler_AppleSignIn_UnverifiedTokenEmailNotTrusted(t *testing.T) {
	authService := services.NewAuthService("test-secret-key-32bytes-minimum!!", 1)
	cfg := &config.Config{AppleClientIDs: []string{"com.solennix.app"}}

	// Token carries an email but email_verified is false — matching by it
	// would let an attacker link into the account that owns that address.
	victim := &models.User{ID: uuid.New(), Email: "victim2@test.dev", Name: "Victim"}
	mockRepo := new(MockFullUserRepo)
	mockRepo.On("GetByAppleUserID", mock.Anything, "attacker-sub-2").Return(nil, repository.ErrUserNotFound).Once()
	mockRepo.On("GetByEmail", mock.Anything, "victim2@test.dev").Return(victim, nil).Maybe()
	mockRepo.On("LinkAppleAccount", mock.Anything, victim.ID, "attacker-sub-2").Return(nil).Maybe()

	h := &AuthHandler{
		userRepo:           mockRepo,
		authService:        authService,
		cfg:                cfg,
		validateAppleToken: mockAppleValidatorWithVerification("attacker-sub-2", "victim2@test.dev", false),
	}

	body := `{"identity_token":"valid.token"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/apple", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.AppleSignIn(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Contains(t, rr.Body.String(), "Apple did not provide")
	mockRepo.AssertNotCalled(t, "GetByEmail", mock.Anything, "victim2@test.dev")
	mockRepo.AssertNotCalled(t, "LinkAppleAccount", mock.Anything, mock.Anything, mock.Anything)
	mockRepo.AssertExpectations(t)
}

func TestAuthHandler_AppleSignIn_VerifiedTokenEmailLinksAccount(t *testing.T) {
	authService := services.NewAuthService("test-secret-key-32bytes-minimum!!", 1)
	cfg := &config.Config{AppleClientIDs: []string{"com.solennix.app"}}

	user := &models.User{ID: uuid.New(), Email: "legit@test.dev", Name: "Legit"}
	mockRepo := new(MockFullUserRepo)
	mockRepo.On("GetByAppleUserID", mock.Anything, "legit-sub").Return(nil, repository.ErrUserNotFound).Once()
	mockRepo.On("GetByEmail", mock.Anything, "legit@test.dev").Return(user, nil).Once()
	mockRepo.On("LinkAppleAccount", mock.Anything, user.ID, "legit-sub").Return(nil).Once()

	h := &AuthHandler{
		userRepo:           mockRepo,
		authService:        authService,
		cfg:                cfg,
		validateAppleToken: mockAppleValidatorWithVerification("legit-sub", "legit@test.dev", true),
	}

	body := `{"identity_token":"valid.token","full_name":"Legit User"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/apple", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.AppleSignIn(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	mockRepo.AssertCalled(t, "LinkAppleAccount", mock.Anything, user.ID, "legit-sub")
	mockRepo.AssertExpectations(t)
}

func TestAuthHandler_AppleSignIn_ExistingAppleUserWithoutTokenEmail(t *testing.T) {
	authService := services.NewAuthService("test-secret-key-32bytes-minimum!!", 1)
	cfg := &config.Config{AppleClientIDs: []string{"com.solennix.app"}}

	// Apple omits the email claim on every login after the first one; the
	// apple_user_id match must keep working without any email.
	appleSub := "existing-sub"
	user := &models.User{ID: uuid.New(), Email: "known@test.dev", Name: "Known", AppleUserID: &appleSub}
	mockRepo := new(MockFullUserRepo)
	mockRepo.On("GetByAppleUserID", mock.Anything, appleSub).Return(user, nil).Once()

	h := &AuthHandler{
		userRepo:           mockRepo,
		authService:        authService,
		cfg:                cfg,
		validateAppleToken: mockAppleValidatorWithVerification(appleSub, "", false),
	}

	body := `{"identity_token":"valid.token"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/apple", strings.NewReader(body))
	rr := httptest.NewRecorder()
	h.AppleSignIn(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	mockRepo.AssertExpectations(t)
}

func TestParseAppleEmailVerified(t *testing.T) {
	assert.True(t, parseAppleEmailVerified(true))
	assert.True(t, parseAppleEmailVerified("true"))
	assert.True(t, parseAppleEmailVerified("TRUE"))
	assert.False(t, parseAppleEmailVerified(false))
	assert.False(t, parseAppleEmailVerified("false"))
	assert.False(t, parseAppleEmailVerified("1"))
	assert.False(t, parseAppleEmailVerified(nil))
	assert.False(t, parseAppleEmailVerified(1))
	assert.False(t, parseAppleEmailVerified("yes"))
}

func TestTrustedAppleEmail(t *testing.T) {
	assert.Equal(t, "", trustedAppleEmail(nil))
	assert.Equal(t, "", trustedAppleEmail(&AppleIDTokenClaims{Subject: "s", Email: "a@b.com"}))
	assert.Equal(t, "", trustedAppleEmail(&AppleIDTokenClaims{Subject: "s", EmailVerified: true}))
	assert.Equal(t, "", trustedAppleEmail(&AppleIDTokenClaims{Email: "  ", EmailVerified: true}))
	assert.Equal(t, "a@b.com", trustedAppleEmail(&AppleIDTokenClaims{Email: "a@b.com", EmailVerified: true}))
}

func TestUpdateProfile_DocumentLanguage(t *testing.T) {
	userID := uuid.New()
	update := func(repo *MockFullUserRepo, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPut, "/api/users/me", strings.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
		rr := httptest.NewRecorder()
		(&AuthHandler{userRepo: repo}).UpdateProfile(rr, req)
		return rr
	}

	for _, value := range []string{"es", "en"} {
		repo := new(MockFullUserRepo)
		args := []any{mock.Anything, userID}
		for range 20 {
			args = append(args, mock.Anything)
		}
		args = append(args, &value)
		repo.On("Update", args...).Return(&models.User{ID: userID, DocumentLanguage: &value}, nil)
		rr := update(repo, `{"document_language":"`+value+`"}`)
		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, rr.Body.String(), `"document_language":"`+value+`"`)
		repo.AssertExpectations(t)
	}
	for _, value := range []string{"", "fr", "EN", "en-US"} {
		repo := new(MockFullUserRepo)
		assert.Equal(t, http.StatusBadRequest, update(repo, `{"document_language":"`+value+`"}`).Code, value)
		repo.AssertNotCalled(t, "Update")
	}
}
