package handlers

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"

	"github.com/tiagofur/solennix-backend/internal/config"
	"github.com/tiagofur/solennix-backend/internal/i18n"
	"github.com/tiagofur/solennix-backend/internal/middleware"
	"github.com/tiagofur/solennix-backend/internal/models"
	"github.com/tiagofur/solennix-backend/internal/pdf"
	"github.com/tiagofur/solennix-backend/internal/repository"
	"github.com/tiagofur/solennix-backend/internal/services"
)

var emailRegex = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)

const pwnedPasswordRangeURL = "https://api.pwnedpasswords.com/range"

type passwordBreachCheckFunc func(ctx context.Context, password string) (bool, error)

// validateGoogleTokenFunc is the function type for validating Google ID tokens.
// Using a function field allows tests to inject a mock without external network calls.
type validateGoogleTokenFunc func(ctx context.Context, idToken string, allowedClientIDs []string) (*GoogleIDTokenClaims, error)

// validateAppleTokenFunc is the function type for validating Apple identity tokens.
type validateAppleTokenFunc func(identityToken string, allowedClientIDs []string) (*AppleIDTokenClaims, error)

// clientIP returns the real client IP address.
// It only trusts X-Forwarded-For when middleware.TrustProxy is set, preventing
// IP spoofing in audit logs. Always strips the port from RemoteAddr.
func clientIP(r *http.Request) string {
	if middleware.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			if i := strings.IndexByte(xff, ','); i > 0 {
				return strings.TrimSpace(xff[:i])
			}
			return strings.TrimSpace(xff)
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// dummyHash is a pre-computed bcrypt hash used to normalize timing on login attempts
// with non-existent emails, preventing user enumeration via timing side-channels.
// Cost 12 matches the production bcryptCost in AuthService.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-timing-normalization"), 12)

// Note: Token blacklist cleanup is now handled by the persistent RevokedTokenRepo
// via a background job in main.go. The in-memory init() goroutine is no longer needed.

// hashToken returns the hex-encoded SHA-256 hash of a token string.
func hashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// isResetTokenBlacklisted checks if a reset token has already been used.
// Returns (revoked, err); callers must treat err as a 503.
func isResetTokenBlacklisted(token string) (bool, error) {
	return middleware.GetTokenBlacklist().IsRevoked(context.Background(), hashToken(token))
}

// blacklistResetToken adds a reset token to the blacklist with its expiry time.
func blacklistResetToken(token string, expiry time.Time) {
	_ = middleware.GetTokenBlacklist().Revoke(context.Background(), hashToken(token), expiry)
}

// validatePasswordStrength checks that a password meets minimum complexity requirements:
// at least 8 characters, one uppercase letter, one lowercase letter, one digit, and one symbol.
func validatePasswordStrength(password string) error {
	if len(password) < 8 {
		return fmt.Errorf("auth.password_strength")
	}
	if len(password) > 128 {
		return fmt.Errorf("auth.password_max_length")
	}
	var hasUpper, hasLower, hasDigit, hasSymbol bool
	for _, ch := range password {
		switch {
		case unicode.IsUpper(ch):
			hasUpper = true
		case unicode.IsLower(ch):
			hasLower = true
		case unicode.IsDigit(ch):
			hasDigit = true
		case unicode.IsPunct(ch) || unicode.IsSymbol(ch):
			hasSymbol = true
		}
	}
	if !hasUpper || !hasLower || !hasDigit || !hasSymbol {
		return fmt.Errorf("auth.password_strength")
	}
	return nil
}

func checkPasswordBreachedWithClient(ctx context.Context, password, baseURL string, client *http.Client) (bool, error) {
	hash := sha1.Sum([]byte(password))
	hashHex := strings.ToUpper(hex.EncodeToString(hash[:]))
	prefix := hashHex[:5]
	suffix := hashHex[5:]

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/"+prefix, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Add-Padding", "true")

	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("breach check status: %d", resp.StatusCode)
	}

	scanner := bufio.NewScanner(resp.Body)
	// HIBP range responses can be large; increase scanner buffer beyond default.
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)

	for scanner.Scan() {
		line := scanner.Text()
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		if strings.EqualFold(parts[0], suffix) {
			return true, nil
		}
	}
	if err := scanner.Err(); err != nil {
		return false, err
	}

	return false, nil
}

func writeAuthI18nError(w http.ResponseWriter, r *http.Request, status int, key string) {
	writeError(w, status, i18n.Message(r.Context(), key))
}

// isUniqueViolation checks if a database error is a PostgreSQL unique constraint violation (23505).
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

type AuthHandler struct {
	userRepo            FullUserRepository
	authService         *services.AuthService
	emailService        *services.EmailService
	cfg                 *config.Config
	refreshTokenRepo    RefreshTokenRepository
	passwordBreachCheck passwordBreachCheckFunc
	validateGoogleToken validateGoogleTokenFunc
	validateAppleToken  validateAppleTokenFunc
	funnel              registrationFunnelRecorder
}

func NewAuthHandler(userRepo FullUserRepository, authService *services.AuthService, emailService *services.EmailService, cfg *config.Config) *AuthHandler {
	h := &AuthHandler{
		userRepo:            userRepo,
		authService:         authService,
		emailService:        emailService,
		cfg:                 cfg,
		validateGoogleToken: validateGoogleIDToken,
		validateAppleToken:  validateAppleIDToken,
	}

	if cfg != nil && cfg.PasswordBreachCheckEnabled {
		timeoutSec := cfg.PasswordBreachCheckTimeoutSec
		if timeoutSec <= 0 {
			timeoutSec = 2
		}
		client := &http.Client{Timeout: time.Duration(timeoutSec) * time.Second}
		h.passwordBreachCheck = func(ctx context.Context, password string) (bool, error) {
			return checkPasswordBreachedWithClient(ctx, password, pwnedPasswordRangeURL, client)
		}
	}

	return h
}

func (h *AuthHandler) validatePasswordPolicy(ctx context.Context, password string) error {
	if err := validatePasswordStrength(password); err != nil {
		return err
	}
	if h.passwordBreachCheck == nil {
		return nil
	}

	breached, err := h.passwordBreachCheck(ctx, password)
	if err != nil {
		// Optional breach check: fail open to avoid outages blocking auth flows.
		slog.Warn("password breach check failed", "error", err)
		return nil
	}
	if breached {
		return fmt.Errorf("auth.password_breached")
	}

	return nil
}

// SetRefreshTokenRepo configures refresh token rotation. If not set, old behavior is used.
func (h *AuthHandler) SetRefreshTokenRepo(repo RefreshTokenRepository) {
	h.refreshTokenRepo = repo
}

// SetRegistrationFunnel wires product-analytics registration funnel recording (slice 3).
func (h *AuthHandler) SetRegistrationFunnel(r registrationFunnelRecorder) {
	h.funnel = r
}

// trackFunnel records a registration-funnel step asynchronously (best-effort, never blocks UX).
func (h *AuthHandler) trackFunnel(r *http.Request, step, method string, userID *uuid.UUID) {
	if h == nil || h.funnel == nil || r == nil {
		return
	}
	step = NormalizeFunnelStep(step)
	if step == "" {
		return
	}
	method = NormalizeFunnelMethod(method)
	platform := middleware.ParsePlatform(r)
	ua := r.UserAgent()
	device := ClassifyDeviceClass(ua)
	var countryPtr *string
	if cc := CoarseCountryCode(r); cc != "" {
		countryPtr = &cc
	}
	ip := inboundClientIP(r)
	day := time.Now().UTC().Format("2006-01-02")
	sum := sha256.Sum256([]byte(ip + "|" + ua + "|" + day + "|funnel:" + step))
	hash := hex.EncodeToString(sum[:])
	var uid *uuid.UUID
	if userID != nil && *userID != uuid.Nil {
		id := *userID
		uid = &id
	}
	event := repository.RegistrationFunnelEvent{
		Step:        step,
		Method:      method,
		Platform:    platform,
		VisitorHash: hash,
		UserID:      uid,
		DeviceClass: device,
		CountryCode: countryPtr,
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := h.funnel.Record(ctx, event); err != nil {
			slog.Warn("registration funnel: track failed", "step", step, "error", err)
		}
	}()
}

// setAuthCookie sets the httpOnly auth cookie for the access token.
func setAuthCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     "auth_token",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		SameSite: http.SameSiteLaxMode,
		MaxAge:   24 * 60 * 60, // 24 hours
	})
}

// setRefreshCookie sets the httpOnly refresh token cookie for browser clients.
// Mobile clients still send refresh_token in the JSON body.
func setRefreshCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    token,
		Path:     "/api/auth",
		HttpOnly: true,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		SameSite: http.SameSiteLaxMode,
		MaxAge:   7 * 24 * 60 * 60, // 7 days
	})
}

func clearRefreshCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    "",
		Path:     "/api/auth",
		HttpOnly: true,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

// resolveRefreshToken reads refresh token from JSON body, or falls back to the
// httpOnly refresh_token cookie used by the web client.
func resolveRefreshToken(r *http.Request, bodyToken string) string {
	if strings.TrimSpace(bodyToken) != "" {
		return strings.TrimSpace(bodyToken)
	}
	if c, err := r.Cookie("refresh_token"); err == nil {
		return strings.TrimSpace(c.Value)
	}
	return ""
}

// storeRefreshToken stores a refresh token in the family table if rotation is enabled.
func (h *AuthHandler) storeRefreshToken(ctx context.Context, refreshToken string, userID uuid.UUID) {
	if h.refreshTokenRepo == nil {
		return
	}
	tokenHash := hashToken(refreshToken)
	refreshClaims, err := h.authService.ValidateRefreshToken(refreshToken)
	if err != nil {
		return
	}
	h.refreshTokenRepo.Store(ctx, userID, refreshClaims.FamilyID, tokenHash, time.Now().Add(7*24*time.Hour))
}

// issueSessionCookies writes access + refresh httpOnly cookies for web clients.
func issueSessionCookies(w http.ResponseWriter, r *http.Request, accessToken, refreshToken string) {
	setAuthCookie(w, r, accessToken)
	if refreshToken != "" {
		setRefreshCookie(w, r, refreshToken)
	}
}

// recordSuccessfulLogin updates last_login_at (async) after credential/OAuth success.
// Not used on token refresh. Also emits first_login funnel (unique index dedupes).
func (h *AuthHandler) recordSuccessfulLogin(userID uuid.UUID, method string, r *http.Request) {
	if h.userRepo == nil || userID == uuid.Nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := h.userRepo.UpdateLastLoginAt(ctx, userID); err != nil {
			slog.Warn("auth: failed to update last_login_at", "user_id", userID, "error", err)
		}
	}()
	uid := userID
	h.trackFunnel(r, "first_login", method, &uid)
}

// issueLoginSession sets session cookies and records last_login_at (+ first_login funnel).
func (h *AuthHandler) issueLoginSession(w http.ResponseWriter, r *http.Request, accessToken, refreshToken string, userID uuid.UUID, method string) {
	issueSessionCookies(w, r, accessToken, refreshToken)
	h.recordSuccessfulLogin(userID, method, r)
}

type registerRequest struct {
	Email             string `json:"email"`
	Password          string `json:"password"`
	Name              string `json:"name"`
	PreferredLanguage string `json:"preferred_language"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type forgotPasswordRequest struct {
	Email string `json:"email"`
}

type resendVerificationRequest struct {
	Email string `json:"email"`
}

type acceptTeamInviteRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

const (
	// 72h (was 24h): many users open the email a day or two later and found
	// an expired link. Matches services.VerificationReminderTokenTTL.
	emailVerificationTokenTTL = 72 * time.Hour
	emailVerificationCooldown = 1 * time.Minute
)

func newEmailVerificationToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func (h *AuthHandler) sendEmailVerification(user *models.User, token string) {
	if h.emailService == nil {
		return
	}
	locale := i18n.NormalizeLocale(user.PreferredLanguage)
	go func() {
		if err := h.emailService.SendEmailVerificationLocalized(user.Email, token, user.Name, locale); err != nil {
			slog.Warn("Failed to send verification email", "email", maskEmail(user.Email), "error", err)
		}
	}()
}

// Register handles POST /api/auth/register
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := decodeJSON(w, r, &req); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeAuthI18nError(w, r, http.StatusBadRequest, "auth.invalid_request_body")
		return
	}

	req.Email = normalizeEmail(req.Email)
	req.Name = strings.TrimSpace(req.Name)

	if req.Email == "" || req.Password == "" || req.Name == "" {
		writeAuthI18nError(w, r, http.StatusBadRequest, "auth.email_password_name_required")
		return
	}

	if !emailRegex.MatchString(req.Email) || len(req.Email) > 255 {
		writeAuthI18nError(w, r, http.StatusBadRequest, "auth.invalid_email_format")
		return
	}

	if len(req.Name) > 255 {
		writeAuthI18nError(w, r, http.StatusBadRequest, "auth.name_too_long")
		return
	}

	if err := h.validatePasswordPolicy(r.Context(), req.Password); err != nil {
		writeAuthI18nError(w, r, http.StatusBadRequest, err.Error())
		return
	}

	// Check if user already exists. We return 409 with a stable error code so
	// clients can show a clear "email already registered" message. Anti-enumeration
	// on /register is theater — the real defense lives in /login (timing
	// normalization) and /forgot-password. Rate limiting + captcha cover abuse here.
	existing, _ := h.userRepo.GetByEmail(r.Context(), req.Email)
	if existing != nil {
		slog.Warn("auth.event", "action", "register_duplicate", "email", maskEmail(req.Email), "ip", clientIP(r))
		writeAuthI18nError(w, r, http.StatusConflict, "auth.email_registered")
		return
	}

	// Hash password
	hash, err := h.authService.HashPassword(req.Password)
	if err != nil {
		slog.Error("Failed to hash password", "error", err)
		writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.internal_server_error")
		return
	}

	// Create user
	user := &models.User{
		Email:                req.Email,
		PasswordHash:         hash,
		Name:                 req.Name,
		Plan:                 "basic",
		RegistrationPlatform: middleware.ParsePlatform(r),
		PreferredLanguage:    i18n.NormalizeLocale(req.PreferredLanguage),
	}

	if err := h.userRepo.Create(r.Context(), user); err != nil {
		slog.Error("Failed to create user", "error", err)
		writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.create_account_failed")
		return
	}
	uid := user.ID
	h.trackFunnel(r, "registered", "email", &uid)

	verificationToken, err := newEmailVerificationToken()
	if err != nil {
		slog.Error("Failed to generate verification token", "error", err)
		writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.internal_server_error")
		return
	}

	now := time.Now().UTC()
	if err := h.userRepo.SetEmailVerificationToken(
		r.Context(),
		user.ID,
		hashToken(verificationToken),
		now,
		now.Add(emailVerificationTokenTTL),
	); err != nil {
		slog.Error("Failed to store verification token", "error", err, "user_id", user.ID)
		writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.internal_server_error")
		return
	}
	h.sendEmailVerification(user, verificationToken)

	slog.Info("auth.event", "action", "register", "user_id", user.ID, "email", maskEmail(user.Email), "ip", clientIP(r))

	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"user":                        user,
		"message":                     i18n.Message(r.Context(), "auth.email_verification_sent"),
		"email_verification_required": true,
	})
}

// Login handles POST /api/auth/login
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeAuthI18nError(w, r, http.StatusBadRequest, "auth.invalid_request_body")
		return
	}

	req.Email = normalizeEmail(req.Email)

	if req.Email == "" || req.Password == "" {
		writeAuthI18nError(w, r, http.StatusBadRequest, "auth.email_password_required")
		return
	}

	// Find user
	user, err := h.userRepo.GetByEmail(r.Context(), req.Email)
	if err != nil || user == nil {
		// Transient DB failures must not look like bad credentials — that confuses
		// operators and can cascade into lockouts when clients retry aggressively.
		if err != nil && !repository.IsUserNotFound(err) {
			slog.Error("auth.event", "action", "login_failed", "email", maskEmail(req.Email), "reason", "user_lookup_failed", "error", err, "ip", clientIP(r))
			writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.internal_server_error")
			return
		}
		// Perform dummy bcrypt comparison to normalize response timing,
		// preventing user enumeration via timing side-channels.
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(req.Password))
		slog.Warn("auth.event", "action", "login_failed", "email", maskEmail(req.Email), "reason", "user_not_found", "ip", clientIP(r))
		writeAuthI18nError(w, r, http.StatusUnauthorized, "auth.invalid_credentials")
		return
	}

	// Check password
	if !h.authService.CheckPassword(req.Password, user.PasswordHash) {
		slog.Warn("auth.event", "action", "login_failed", "email", maskEmail(req.Email), "reason", "invalid_password", "ip", clientIP(r))
		middleware.LogSecurityAuditEvent(user.ID, "auth_failed", "session", map[string]any{
			"reason": "invalid_password",
		}, clientIP(r), r.UserAgent())
		writeAuthI18nError(w, r, http.StatusUnauthorized, "auth.invalid_credentials")
		return
	}

	accountStatus := user.AccountStatus
	if accountStatus == "" {
		accountStatus = repository.AccountStatusActive
	}
	if accountStatus == repository.AccountStatusBlocked {
		if isSelfServiceGraceBlock(user, time.Now()) {
			if err := h.userRepo.CancelPendingDeletion(r.Context(), user.ID); err != nil {
				slog.Error("Failed to cancel pending self-deletion on login", "error", err, "user_id", user.ID)
				writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.internal_server_error")
				return
			}
			user.AccountStatus = repository.AccountStatusActive
			accountStatus = repository.AccountStatusActive
			slog.Info("auth.event", "action", "self_deletion_cancelled_on_login", "user_id", user.ID, "email", maskEmail(user.Email), "ip", clientIP(r))
		} else {
			slog.Warn("auth.event", "action", "login_failed", "email", maskEmail(req.Email), "reason", "account_blocked", "ip", clientIP(r))
			middleware.LogSecurityAuditEvent(user.ID, "auth_failed", "session", map[string]any{
				"reason": "account_blocked",
			}, clientIP(r), r.UserAgent())
			h.writeAccountBlocked(w, r, user)
			return
		}
	}
	if accountStatus == repository.AccountStatusDeleted {
		slog.Warn("auth.event", "action", "login_failed", "email", maskEmail(req.Email), "reason", "account_deleted", "ip", clientIP(r))
		middleware.LogSecurityAuditEvent(user.ID, "auth_failed", "session", map[string]any{
			"reason": "account_deleted",
		}, clientIP(r), r.UserAgent())
		writeAuthI18nError(w, r, http.StatusForbidden, "auth.account_deleted")
		return
	}

	if user.EmailVerifiedAt == nil {
		slog.Warn("auth.event", "action", "login_failed", "email", maskEmail(req.Email), "reason", "email_not_verified", "ip", clientIP(r))
		middleware.LogSecurityAuditEvent(user.ID, "auth_failed", "session", map[string]any{
			"reason": "email_not_verified",
		}, clientIP(r), r.UserAgent())
		writeAuthI18nError(w, r, http.StatusForbidden, "auth.email_not_verified")
		return
	}

	// Generate tokens
	tokens, err := h.authService.GenerateTokenPair(user.ID, user.Email)
	if err != nil {
		slog.Error("Failed to generate tokens", "error", err)
		writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.internal_server_error")
		return
	}

	// Store initial refresh token in family table for rotation
	h.storeRefreshToken(r.Context(), tokens.RefreshToken, user.ID)

	// Set httpOnly cookie for auth token (SECURE)
	h.issueLoginSession(w, r, tokens.AccessToken, tokens.RefreshToken, user.ID, "email")

	slog.Info("auth.event", "action", "login_success", "user_id", user.ID, "email", maskEmail(user.Email), "method", "email", "ip", clientIP(r))
	middleware.LogSecurityAuditEvent(user.ID, "login", "session", map[string]any{
		"method": "email",
	}, clientIP(r), r.UserAgent())

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"user":   user,
		"tokens": tokens,
	})
}

// VerifyEmail handles GET /api/auth/verify-email?token=<token>
func (h *AuthHandler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	if token == "" {
		writeAuthI18nError(w, r, http.StatusBadRequest, "auth.token_required")
		return
	}

	user, err := h.userRepo.VerifyEmailByTokenHash(r.Context(), hashToken(token))
	if err != nil || user == nil {
		writeAuthI18nError(w, r, http.StatusUnauthorized, "auth.email_verification_invalid_or_expired")
		return
	}

	if h.emailService != nil {
		locale := i18n.NormalizeLocale(user.PreferredLanguage)
		go func() {
			if err := h.emailService.SendWelcomeLocalized(user.Email, user.Name, locale); err != nil {
				slog.Warn("Failed to send welcome email", "email", maskEmail(user.Email), "error", err)
			}
		}()
	}

	uid := user.ID
	h.trackFunnel(r, "email_verified", "email", &uid)

	slog.Info("auth.event", "action", "email_verified", "user_id", user.ID, "email", maskEmail(user.Email), "ip", clientIP(r))
	writeJSON(w, http.StatusOK, map[string]any{
		"message": i18n.Message(r.Context(), "auth.email_verified_success"),
	})
}

// ResendEmailVerification handles POST /api/auth/verify-email/resend
func (h *AuthHandler) ResendEmailVerification(w http.ResponseWriter, r *http.Request) {
	var req resendVerificationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeAuthI18nError(w, r, http.StatusBadRequest, "auth.invalid_request_body")
		return
	}

	req.Email = normalizeEmail(req.Email)
	if !emailRegex.MatchString(req.Email) || len(req.Email) > 255 {
		writeAuthI18nError(w, r, http.StatusBadRequest, "auth.invalid_email_format")
		return
	}

	user, err := h.userRepo.GetByEmail(r.Context(), req.Email)
	if err == nil && user != nil {
		if user.EmailVerifiedAt != nil {
			writeJSON(w, http.StatusOK, map[string]string{
				"message": i18n.Message(r.Context(), "auth.email_verification_resent_if_exists"),
			})
			return
		}

		if user.EmailVerificationSentAt != nil && time.Since(*user.EmailVerificationSentAt) < emailVerificationCooldown {
			writeAuthI18nError(w, r, http.StatusTooManyRequests, "auth.email_verification_resend_limited")
			return
		}

		token, err := newEmailVerificationToken()
		if err == nil {
			now := time.Now().UTC()
			err = h.userRepo.SetEmailVerificationToken(r.Context(), user.ID, hashToken(token), now, now.Add(emailVerificationTokenTTL))
			if err == nil {
				h.sendEmailVerification(user, token)
			}
		}
		if err != nil {
			slog.Error("Failed to resend verification email", "error", err, "email", maskEmail(req.Email))
			writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.internal_server_error")
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"message": i18n.Message(r.Context(), "auth.email_verification_resent_if_exists"),
	})
}

// Me handles GET /api/auth/me — returns current user profile
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())

	user, err := h.userRepo.GetByID(r.Context(), userID)
	if err != nil {
		if repository.IsUserNotFound(err) {
			writeAuthI18nError(w, r, http.StatusNotFound, "auth.user_not_found")
			return
		}
		slog.Error("Me: db error querying user", "error", err, "user_id", userID)
		writeAuthI18nError(w, r, http.StatusServiceUnavailable, "auth.service_unavailable")
		return
	}

	accountStatus := user.AccountStatus
	if accountStatus == "" {
		accountStatus = repository.AccountStatusActive
	}
	if accountStatus == repository.AccountStatusBlocked {
		writeAuthI18nError(w, r, http.StatusForbidden, "auth.account_blocked")
		return
	}
	if accountStatus == repository.AccountStatusDeleted {
		writeAuthI18nError(w, r, http.StatusForbidden, "auth.account_deleted")
		return
	}

	writeJSON(w, http.StatusOK, user)
}

// RefreshToken handles POST /api/auth/refresh
func (h *AuthHandler) RefreshToken(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	// Body is optional: web clients send an empty body and rely on the
	// httpOnly refresh_token cookie; mobile clients send JSON refresh_token.
	if err := decodeJSON(w, r, &req); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		// EOF / empty body is fine — fall through to cookie resolution.
		if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
			// Non-empty invalid JSON still rejects; empty body is EOF.
			// json.Decoder returns io.EOF for empty body.
			if !strings.Contains(err.Error(), "EOF") {
				writeAuthI18nError(w, r, http.StatusBadRequest, "auth.invalid_request_body")
				return
			}
		}
	}

	refreshToken := resolveRefreshToken(r, req.RefreshToken)
	if refreshToken == "" {
		slog.Warn("auth.event", "action", "token_refresh_failed", "reason", "missing_refresh_token", "ip", clientIP(r))
		writeAuthI18nError(w, r, http.StatusUnauthorized, "auth.token_invalid_or_expired")
		return
	}

	claims, err := h.authService.ValidateRefreshToken(refreshToken)
	if err != nil {
		slog.Warn("auth.event", "action", "token_refresh_failed", "reason", "invalid_refresh_token", "ip", clientIP(r))
		writeAuthI18nError(w, r, http.StatusUnauthorized, "auth.token_invalid_or_expired")
		return
	}

	// Verify user still exists (prevent deleted/suspended users from refreshing).
	// Critical: do NOT map transient DB/lookup failures to 401 — mobile clients
	// treat 401/403 from /auth/refresh as definitive session death and clear tokens.
	user, err := h.userRepo.GetByID(r.Context(), claims.UserID)
	if err != nil {
		// Client went away or request timed out — not an auth failure; do not audit.
		if errors.Is(r.Context().Err(), context.Canceled) || errors.Is(err, context.Canceled) ||
			errors.Is(r.Context().Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
			slog.Debug("auth.event", "action", "token_refresh_canceled", "user_id", claims.UserID, "error", err)
			return
		}
		if repository.IsUserNotFound(err) {
			// User genuinely does not exist — token is invalid
			slog.Warn("auth.event", "action", "token_refresh_failed", "reason", "user_not_found", "user_id", claims.UserID, "ip", clientIP(r))
			middleware.LogSecurityAuditEvent(claims.UserID, "auth_failed", "session", map[string]any{
				"reason": "refresh_user_not_found",
			}, clientIP(r), r.UserAgent())
			writeAuthI18nError(w, r, http.StatusUnauthorized, "auth.token_invalid_or_expired")
			return
		}
		// Transient DB / infra error — do NOT invalidate the session (503 so clients
		// retry). Do NOT write auth_failed audit: clients retry aggressively and that
		// flooded admin timelines with "Database error (transient)" noise that looks
		// like credential failures. Ops still get slog.Error.
		slog.Error("auth.event", "action", "token_refresh_failed", "reason", "db_error", "user_id", claims.UserID, "error", err, "ip", clientIP(r))
		writeAuthI18nError(w, r, http.StatusServiceUnavailable, "auth.service_unavailable")
		return
	}

	accountStatus := user.AccountStatus
	if accountStatus == "" {
		accountStatus = repository.AccountStatusActive
	}
	if accountStatus == repository.AccountStatusBlocked {
		slog.Warn("auth.event", "action", "token_refresh_failed", "reason", "account_blocked", "user_id", claims.UserID, "ip", clientIP(r))
		middleware.LogSecurityAuditEvent(claims.UserID, "auth_failed", "session", map[string]any{
			"reason": "refresh_account_blocked",
		}, clientIP(r), r.UserAgent())
		writeAuthI18nError(w, r, http.StatusForbidden, "auth.account_blocked")
		return
	}
	if accountStatus == repository.AccountStatusDeleted {
		slog.Warn("auth.event", "action", "token_refresh_failed", "reason", "account_deleted", "user_id", claims.UserID, "ip", clientIP(r))
		middleware.LogSecurityAuditEvent(claims.UserID, "auth_failed", "session", map[string]any{
			"reason": "refresh_account_deleted",
		}, clientIP(r), r.UserAgent())
		writeAuthI18nError(w, r, http.StatusForbidden, "auth.account_deleted")
		return
	}

	// --- ROTATION LOGIC ---
	if h.refreshTokenRepo != nil {
		tokenHash := hashToken(refreshToken)
		familyID, userID, consumeErr := h.refreshTokenRepo.Consume(r.Context(), tokenHash)
		if consumeErr != nil {
			if strings.Contains(consumeErr.Error(), "reuse detected") {
				// COMPROMISE: revoke entire family
				slog.Warn("auth.event", "action", "refresh_token_reuse_detected", "family_id", familyID, "user_id", userID, "ip", clientIP(r))
				middleware.LogSecurityAuditEvent(userID, "auth_failed", "session", map[string]any{
					"reason": "refresh_token_reuse_detected",
				}, clientIP(r), r.UserAgent())
				h.refreshTokenRepo.RevokeFamily(r.Context(), familyID)
			}
			writeAuthI18nError(w, r, http.StatusUnauthorized, "auth.token_invalid_or_expired")
			return
		}

		// Generate new pair with SAME family
		tokens, err := h.authService.GenerateTokenPairWithFamily(claims.UserID, claims.Email, familyID)
		if err != nil {
			slog.Error("Failed to generate tokens", "error", err)
			writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.internal_server_error")
			return
		}

		// Store the new refresh token in the family
		newTokenHash := hashToken(tokens.RefreshToken)
		refreshExpiry := time.Now().Add(7 * 24 * time.Hour)
		if err := h.refreshTokenRepo.Store(r.Context(), claims.UserID, familyID, newTokenHash, refreshExpiry); err != nil {
			slog.Error("Failed to store rotated refresh token", "error", err, "user_id", claims.UserID, "family_id", familyID)
			writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.internal_server_error")
			return
		}

		issueSessionCookies(w, r, tokens.AccessToken, tokens.RefreshToken)
		slog.Info("auth.event", "action", "token_refresh", "user_id", claims.UserID, "family_id", familyID, "ip", clientIP(r))
		writeJSON(w, http.StatusOK, tokens)
		return
	}

	// Fallback: no rotation (backward compatible)
	tokens, err := h.authService.GenerateTokenPair(claims.UserID, claims.Email)
	if err != nil {
		slog.Error("Failed to generate tokens", "error", err)
		writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.internal_server_error")
		return
	}

	issueSessionCookies(w, r, tokens.AccessToken, tokens.RefreshToken)
	slog.Info("auth.event", "action", "token_refresh", "user_id", claims.UserID, "ip", clientIP(r))
	writeJSON(w, http.StatusOK, tokens)
}

// Logout handles POST /api/auth/logout - Clears httpOnly cookie and blacklists access token
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	// Extract and blacklist the access token so it cannot be reused via Authorization header
	var token string
	if cookie, err := r.Cookie("auth_token"); err == nil {
		token = cookie.Value
	}
	if token == "" {
		authHeader := r.Header.Get("Authorization")
		if authHeader != "" {
			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) == 2 && strings.EqualFold(parts[0], "bearer") {
				token = parts[1]
			}
		}
	}
	var logoutUserID *string
	if token != "" {
		// Parse token to get expiry for cleanup, then blacklist it
		claims, err := h.authService.ValidateToken(token)
		if err == nil {
			uid := claims.UserID.String()
			logoutUserID = &uid
			expiry := time.Now().Add(24 * time.Hour) // Default: JWT expiry window
			if claims.ExpiresAt != nil {
				expiry = claims.ExpiresAt.Time
			}
			_ = middleware.GetTokenBlacklist().Revoke(context.Background(), hashToken(token), expiry)

			// Revoke all refresh token families for this user
			if h.refreshTokenRepo != nil {
				h.refreshTokenRepo.RevokeAllForUser(r.Context(), claims.UserID)
			}
		}
	}

	// Clear the auth cookie by setting MaxAge to -1
	http.SetCookie(w, &http.Cookie{
		Name:     "auth_token",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1, // Delete cookie
	})
	clearRefreshCookie(w, r)

	if logoutUserID != nil {
		slog.Info("auth.event", "action", "logout", "user_id", *logoutUserID, "ip", clientIP(r))
	} else {
		slog.Info("auth.event", "action", "logout", "ip", clientIP(r))
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"message": i18n.Message(r.Context(), "auth.logged_out_success"),
	})
}

// ForgotPassword handles POST /api/auth/forgot-password
func (h *AuthHandler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req forgotPasswordRequest
	if err := decodeJSON(w, r, &req); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeAuthI18nError(w, r, http.StatusBadRequest, "auth.invalid_request_body")
		return
	}

	req.Email = normalizeEmail(req.Email)
	slog.Info("auth.event", "action", "password_reset_request", "email", maskEmail(req.Email), "ip", clientIP(r))

	// Always respond success (don't reveal if email exists)
	user, err := h.userRepo.GetByEmail(r.Context(), req.Email)
	if err == nil && user != nil {
		// Generate password reset token (expires in 1 hour)
		token, err := h.authService.GenerateResetToken(user.ID, user.Email)
		if err != nil {
			slog.Error("Failed to generate reset token", "error", err)
			writeJSON(w, http.StatusOK, map[string]string{
				"message": i18n.Message(r.Context(), "auth.forgot_password_if_exists"),
			})
			return
		}

		// Send password reset email with retry (up to 3 attempts)
		if h.emailService != nil {
			const maxRetries = 3
			var sendErr error
			for attempt := 1; attempt <= maxRetries; attempt++ {
				sendErr = h.emailService.SendPasswordResetLocalized(user.Email, token, user.Name, i18n.NormalizeLocale(user.PreferredLanguage))
				if sendErr == nil {
					slog.Info("Password reset email sent", "email", maskEmail(user.Email), "attempt", attempt)
					break
				}
				slog.Warn("Failed to send password reset email", "error", sendErr, "email", maskEmail(user.Email), "attempt", attempt)
				if attempt < maxRetries {
					time.Sleep(1 * time.Second)
				}
			}
			if sendErr != nil {
				slog.Error("All attempts to send password reset email failed", "error", sendErr, "email", maskEmail(user.Email), "attempts", maxRetries)
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"message": i18n.Message(r.Context(), "auth.forgot_password_if_exists"),
	})
}

// AcceptTeamInvite handles POST /api/auth/team-invite/accept.
// It creates a collaborator user account from a pending staff invite token.
func (h *AuthHandler) AcceptTeamInvite(w http.ResponseWriter, r *http.Request) {
	var req acceptTeamInviteRequest
	if err := decodeJSON(w, r, &req); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeAuthI18nError(w, r, http.StatusBadRequest, "auth.invalid_request_body")
		return
	}

	if strings.TrimSpace(req.Token) == "" || strings.TrimSpace(req.Password) == "" {
		writeAuthI18nError(w, r, http.StatusBadRequest, "auth.token_password_required")
		return
	}

	if err := h.validatePasswordPolicy(r.Context(), req.Password); err != nil {
		writeAuthI18nError(w, r, http.StatusBadRequest, err.Error())
		return
	}

	passwordHash, err := h.authService.HashPassword(req.Password)
	if err != nil {
		slog.Error("failed to hash invite password", "error", err)
		writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.internal_server_error")
		return
	}

	tokenSHA := sha256.Sum256([]byte(strings.TrimSpace(req.Token)))
	tokenHash := hex.EncodeToString(tokenSHA[:])

	user, err := h.userRepo.AcceptStaffInvite(r.Context(), tokenHash, passwordHash)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrStaffInviteNotFound):
			writeAuthI18nError(w, r, http.StatusUnauthorized, "auth.invite_token_invalid")
			return
		case errors.Is(err, repository.ErrStaffInviteNotPending):
			writeAuthI18nError(w, r, http.StatusConflict, "auth.invite_already_used")
			return
		case errors.Is(err, repository.ErrStaffInviteExpired):
			writeAuthI18nError(w, r, http.StatusGone, "auth.invite_expired")
			return
		case errors.Is(err, repository.ErrStaffInviteEmailTaken):
			writeAuthI18nError(w, r, http.StatusConflict, "auth.invite_email_taken")
			return
		case errors.Is(err, repository.ErrStaffInviteRoleDenied):
			writeAuthI18nError(w, r, http.StatusForbidden, "auth.invite_accept_failed")
			return
		default:
			slog.Error("failed to accept team invite", "error", err)
			writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.invite_accept_failed")
			return
		}
	}

	tokens, err := h.authService.GenerateTokenPair(user.ID, user.Email)
	if err != nil {
		slog.Error("failed to generate auth tokens for invited user", "error", err, "user_id", user.ID)
		writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.internal_server_error")
		return
	}

	h.storeRefreshToken(r.Context(), tokens.RefreshToken, user.ID)
	h.issueLoginSession(w, r, tokens.AccessToken, tokens.RefreshToken, user.ID, "unknown")

	slog.Info("auth.event", "action", "team_invite_accepted", "user_id", user.ID, "email", maskEmail(user.Email), "ip", clientIP(r))

	// Dual-transport contract: `tokens` stay in the body for native clients
	// (iOS/Android authenticate with bearer tokens and have no cookies).
	// Web MUST ignore them: its session travels via the httpOnly cookies set
	// by issueLoginSession above. Same shape as Login. Do not remove.
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"user":   user,
		"tokens": tokens,
	})
}

type resetPasswordRequest struct {
	Token       string `json:"token"`
	NewPassword string `json:"new_password"`
}

// ResetPassword handles POST /api/auth/reset-password
func (h *AuthHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req resetPasswordRequest
	if err := decodeJSON(w, r, &req); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeAuthI18nError(w, r, http.StatusBadRequest, "auth.invalid_request_body")
		return
	}

	// Validate token and password
	if req.Token == "" || req.NewPassword == "" {
		writeAuthI18nError(w, r, http.StatusBadRequest, "auth.token_new_password_required")
		return
	}

	if err := h.validatePasswordPolicy(r.Context(), req.NewPassword); err != nil {
		writeAuthI18nError(w, r, http.StatusBadRequest, err.Error())
		return
	}

	// Check if token has already been used
	blacklisted, blErr := isResetTokenBlacklisted(req.Token)
	if blErr != nil {
		slog.Error("reset token blacklist check failed", "error", blErr)
		writeAuthI18nError(w, r, http.StatusServiceUnavailable, "auth.service_unavailable")
		return
	}
	if blacklisted {
		writeAuthI18nError(w, r, http.StatusUnauthorized, "auth.reset_token_already_used")
		return
	}

	// Validate reset token (must be valid and have subject="password-reset")
	claims, err := h.authService.ValidateResetToken(req.Token)
	if err != nil {
		writeAuthI18nError(w, r, http.StatusUnauthorized, "auth.reset_token_invalid_or_expired")
		return
	}

	// Get user from token claims
	user, err := h.userRepo.GetByID(r.Context(), claims.UserID)
	if err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			slog.Warn("auth.event", "action", "password_reset_failed", "reason", "user_not_found", "user_id", claims.UserID, "ip", clientIP(r))
			writeAuthI18nError(w, r, http.StatusUnauthorized, "auth.reset_token_invalid_or_expired")
			return
		}
		slog.Error("auth.event", "action", "password_reset_failed", "reason", "db_error", "user_id", claims.UserID, "error", err, "ip", clientIP(r))
		writeAuthI18nError(w, r, http.StatusServiceUnavailable, "auth.service_unavailable")
		return
	}

	// Hash new password
	hash, err := h.authService.HashPassword(req.NewPassword)
	if err != nil {
		slog.Error("Failed to hash password", "error", err)
		writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.internal_server_error")
		return
	}

	// Update password in database
	if err := h.userRepo.UpdatePassword(r.Context(), user.ID, hash); err != nil {
		slog.Error("Failed to update user password", "error", err)
		writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.update_password_failed")
		return
	}

	// Blacklist the token so it cannot be reused
	blacklistResetToken(req.Token, time.Now().Add(1*time.Hour))

	// Revoke all refresh token families on password reset
	if h.refreshTokenRepo != nil {
		h.refreshTokenRepo.RevokeAllForUser(r.Context(), user.ID)
	}

	slog.Info("auth.event", "action", "password_reset", "user_id", user.ID, "ip", clientIP(r))

	writeJSON(w, http.StatusOK, map[string]string{
		"message": i18n.Message(r.Context(), "auth.password_reset_success"),
	})
}

// ChangePassword handles POST /api/auth/change-password (authenticated)
func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())

	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeAuthI18nError(w, r, http.StatusBadRequest, "auth.invalid_request_body")
		return
	}

	if req.CurrentPassword == "" || req.NewPassword == "" {
		writeAuthI18nError(w, r, http.StatusBadRequest, "auth.current_new_password_required")
		return
	}

	if err := h.validatePasswordPolicy(r.Context(), req.NewPassword); err != nil {
		writeAuthI18nError(w, r, http.StatusBadRequest, err.Error())
		return
	}

	// Get user to verify current password
	user, err := h.userRepo.GetByID(r.Context(), userID)
	if err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			slog.Warn("auth.event", "action", "change_password_failed", "reason", "user_not_found", "user_id", userID, "ip", clientIP(r))
			writeAuthI18nError(w, r, http.StatusUnauthorized, "auth.invalid_credentials_generic")
			return
		}
		slog.Error("auth.event", "action", "change_password_failed", "reason", "db_error", "user_id", userID, "error", err, "ip", clientIP(r))
		writeAuthI18nError(w, r, http.StatusServiceUnavailable, "auth.service_unavailable")
		return
	}

	// Verify current password
	if !h.authService.CheckPassword(req.CurrentPassword, user.PasswordHash) {
		slog.Warn("auth.event", "action", "change_password_failed", "reason", "invalid_current_password", "user_id", userID, "ip", clientIP(r))
		writeAuthI18nError(w, r, http.StatusUnauthorized, "auth.current_password_incorrect")
		return
	}

	// Hash new password
	hash, err := h.authService.HashPassword(req.NewPassword)
	if err != nil {
		slog.Error("Failed to hash password", "error", err)
		writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.internal_server_error")
		return
	}

	// Update password
	if err := h.userRepo.UpdatePassword(r.Context(), userID, hash); err != nil {
		slog.Error("Failed to update password", "error", err)
		writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.update_password_failed")
		return
	}

	// Revoke all refresh token families on password change
	if h.refreshTokenRepo != nil {
		h.refreshTokenRepo.RevokeAllForUser(r.Context(), userID)
	}

	slog.Info("auth.event", "action", "password_changed", "user_id", userID, "ip", clientIP(r))
	writeJSON(w, http.StatusOK, map[string]string{
		"message": i18n.Message(r.Context(), "auth.password_changed_success"),
	})
}

// UpdateProfile handles PUT /api/users/me
func (h *AuthHandler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())

	var req struct {
		Name                    *string  `json:"name"`
		BusinessName            *string  `json:"business_name"`
		LogoURL                 *string  `json:"logo_url"`
		CoverURL                *string  `json:"cover_url"`
		BrandColor              *string  `json:"brand_color"`
		ShowBusinessNameInPdf   *bool    `json:"show_business_name_in_pdf"`
		DefaultDepositPercent   *float64 `json:"default_deposit_percent"`
		DefaultCancellationDays *float64 `json:"default_cancellation_days"`
		DefaultRefundPercent    *float64 `json:"default_refund_percent"`
		ContractTemplate        *string  `json:"contract_template"`
		// Notification preferences
		EmailPaymentReceipt      *bool   `json:"email_payment_receipt"`
		EmailEventReminder       *bool   `json:"email_event_reminder"`
		EmailSubscriptionUpdates *bool   `json:"email_subscription_updates"`
		EmailWeeklySummary       *bool   `json:"email_weekly_summary"`
		EmailMarketing           *bool   `json:"email_marketing"`
		PushEnabled              *bool   `json:"push_enabled"`
		PushEventReminder        *bool   `json:"push_event_reminder"`
		PushPaymentReceived      *bool   `json:"push_payment_received"`
		PreferredLanguage        *string `json:"preferred_language"`
		DefaultCurrency          *string `json:"default_currency"`
		DocumentLanguage         *string `json:"document_language"`
	}

	if err := decodeJSON(w, r, &req); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeAuthI18nError(w, r, http.StatusBadRequest, "auth.invalid_request_body")
		return
	}

	// logo_url is fetched server-side on PDF generation: reject values that
	// can never be a legitimate image before they reach storage.
	if req.LogoURL != nil {
		if err := validateProfileImageURL(*req.LogoURL, "logo_url"); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if req.CoverURL != nil {
		if err := validateProfileImageURL(*req.CoverURL, "cover_url"); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	if req.DocumentLanguage != nil && *req.DocumentLanguage != "es" && *req.DocumentLanguage != "en" {
		writeError(w, http.StatusBadRequest, "document_language must be one of: es, en")
		return
	}

	if req.ContractTemplate != nil {
		if err := validateContractTemplate(*req.ContractTemplate); err != nil {
			if validationErr, ok := err.(ValidationError); ok {
				writeError(w, http.StatusBadRequest, validationErr.Error())
				return
			}
			writeAuthI18nError(w, r, http.StatusBadRequest, "auth.contract_template_invalid")
			return
		}

		user, err := h.userRepo.GetByID(r.Context(), userID)
		if err != nil {
			slog.Error("Failed to load user for contract template update", "error", err, "user_id", userID)
			writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.profile_update_failed")
			return
		}
		normalizedPlan := normalizePlan(user.Plan)
		if !pdf.CanUseCustomContractTemplate(normalizedPlan) || !IsPlanActive(user) {
			writeError(w, http.StatusForbidden, "Custom contract templates require a paid plan.")
			return
		}
	}

	user, err := h.userRepo.Update(r.Context(), userID,
		req.Name, req.BusinessName, req.LogoURL, req.CoverURL, req.BrandColor, req.ShowBusinessNameInPdf,
		req.DefaultDepositPercent, req.DefaultCancellationDays, req.DefaultRefundPercent, req.ContractTemplate,
		req.EmailPaymentReceipt, req.EmailEventReminder, req.EmailSubscriptionUpdates,
		req.EmailWeeklySummary, req.EmailMarketing, req.PushEnabled, req.PushEventReminder, req.PushPaymentReceived,
		req.PreferredLanguage, req.DefaultCurrency, req.DocumentLanguage,
	)
	if err != nil {
		slog.Error("Failed to update profile", "error", err)
		writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.profile_update_failed")
		return
	}

	writeJSON(w, http.StatusOK, user)
}

// writeAccountBlocked answers a sign-in by a blocked user who proved they own
// the account (correct password or verified Google/Apple identity). Besides the
// usual 403 it returns a short-lived unlock_request_token so the client can open
// the "request a review" form (#367) without a session. The message stays
// neutral: it never reveals the internal block reason.
func (h *AuthHandler) writeAccountBlocked(w http.ResponseWriter, r *http.Request, user *models.User) {
	body := map[string]string{
		"error": i18n.Message(r.Context(), "auth.account_blocked"),
		"code":  "account_blocked",
	}
	if token, err := h.authService.GenerateUnlockRequestToken(user.ID, user.Email); err != nil {
		slog.Error("auth: failed to issue unlock request token", "error", err, "user_id", user.ID)
	} else {
		body["unlock_request_token"] = token
	}
	writeJSON(w, http.StatusForbidden, body)
}

// isSelfServiceGraceBlock reports whether a blocked user is inside a grace
// period that signing in is meant to cancel: a self-requested deletion
// (UserRepo.DeleteOwnAccount) or an inactivity block
// (UserCleanupRepo.BlockUserForInactivity). Both leave blocked_by NULL. An
// admin block (AdminRepo.BlockUser) records blocked_by and also sets a future
// deletion_eligible_at, but it must hold until an admin lifts it, so it never
// counts as a grace block.
func isSelfServiceGraceBlock(user *models.User, now time.Time) bool {
	return user.BlockedBy == nil &&
		user.DeletionEligibleAt != nil &&
		user.DeletionEligibleAt.After(now)
}

// checkAccountAccess enforces the same account_status gate as Login(): it
// cancels a self-service grace block (see isSelfServiceGraceBlock), blocks "blocked"/"deleted", and writes
// the i18n error response. Returns true if the request may proceed.
func (h *AuthHandler) checkAccountAccess(w http.ResponseWriter, r *http.Request, user *models.User) bool {
	accountStatus := user.AccountStatus
	if accountStatus == "" {
		accountStatus = repository.AccountStatusActive
	}
	if accountStatus == repository.AccountStatusBlocked {
		if isSelfServiceGraceBlock(user, time.Now()) {
			if err := h.userRepo.CancelPendingDeletion(r.Context(), user.ID); err != nil {
				slog.Error("Failed to cancel pending self-deletion on oauth login", "error", err, "user_id", user.ID)
				writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.internal_server_error")
				return false
			}
			user.AccountStatus = repository.AccountStatusActive
			slog.Info("auth.event", "action", "self_deletion_cancelled_on_oauth", "user_id", user.ID, "email", maskEmail(user.Email), "ip", clientIP(r))
			return true
		}
		slog.Warn("auth.event", "action", "oauth_login_failed", "email", maskEmail(user.Email), "reason", "account_blocked", "ip", clientIP(r))
		middleware.LogSecurityAuditEvent(user.ID, "auth_failed", "session", map[string]any{
			"reason": "account_blocked",
		}, clientIP(r), r.UserAgent())
		h.writeAccountBlocked(w, r, user)
		return false
	}
	if accountStatus == repository.AccountStatusDeleted {
		slog.Warn("auth.event", "action", "oauth_login_failed", "email", maskEmail(user.Email), "reason", "account_deleted", "ip", clientIP(r))
		middleware.LogSecurityAuditEvent(user.ID, "auth_failed", "session", map[string]any{
			"reason": "account_deleted",
		}, clientIP(r), r.UserAgent())
		writeAuthI18nError(w, r, http.StatusForbidden, "auth.account_deleted")
		return false
	}
	return true
}

// GoogleSignIn handles POST /api/auth/google
// Validates a Google ID token and returns user + JWT tokens
func (h *AuthHandler) GoogleSignIn(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDToken           string  `json:"id_token"`
		FullName          *string `json:"full_name,omitempty"`
		PreferredLanguage string  `json:"preferred_language"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeAuthI18nError(w, r, http.StatusBadRequest, "auth.invalid_request_body")
		return
	}

	if req.IDToken == "" {
		writeAuthI18nError(w, r, http.StatusBadRequest, "auth.id_token_required")
		return
	}

	// Validate Google ID token (uses injectable func for testability; falls back to real validator)
	googleTokenValidator := h.validateGoogleToken
	if googleTokenValidator == nil {
		googleTokenValidator = validateGoogleIDToken
	}
	claims, err := googleTokenValidator(r.Context(), req.IDToken, h.cfg.GoogleClientIDs)
	if err != nil {
		slog.Warn("Invalid Google ID token", "error", err)
		writeAuthI18nError(w, r, http.StatusUnauthorized, "auth.google_token_invalid")
		return
	}

	googleUserID := claims.Subject
	email := normalizeEmail(claims.Email)
	name := claims.Name
	if req.FullName != nil && *req.FullName != "" {
		name = *req.FullName
	}
	if name == "" {
		name = email // Fallback to email if name is not provided
	}

	// Try to find user by Google ID first
	user, err := h.userRepo.GetByGoogleUserID(r.Context(), googleUserID)
	if err == nil && user != nil {
		// User exists with this Google ID - login
		if !h.checkAccountAccess(w, r, user) {
			return
		}
		tokens, err := h.authService.GenerateTokenPair(user.ID, user.Email)
		if err != nil {
			slog.Error("Failed to generate tokens", "error", err)
			writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.internal_server_error")
			return
		}
		h.storeRefreshToken(r.Context(), tokens.RefreshToken, user.ID)
		h.issueLoginSession(w, r, tokens.AccessToken, tokens.RefreshToken, user.ID, "google")
		slog.Info("auth.event", "action", "google_login", "user_id", user.ID, "email", email, "ip", clientIP(r))
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"user":   user,
			"tokens": tokens,
		})
		return
	}

	// Try to find user by email
	user, err = h.userRepo.GetByEmail(r.Context(), email)
	if err == nil && user != nil {
		// User exists with this email — check if Google is already linked
		if user.GoogleUserID != nil && *user.GoogleUserID == googleUserID {
			// Same Google account already linked (shouldn't reach here, but handle gracefully)
			if !h.checkAccountAccess(w, r, user) {
				return
			}
			tokens, err := h.authService.GenerateTokenPair(user.ID, user.Email)
			if err != nil {
				slog.Error("Failed to generate tokens", "error", err)
				writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.internal_server_error")
				return
			}
			h.storeRefreshToken(r.Context(), tokens.RefreshToken, user.ID)
			h.issueLoginSession(w, r, tokens.AccessToken, tokens.RefreshToken, user.ID, "google")
			slog.Info("auth.event", "action", "google_login", "user_id", user.ID, "email", email, "ip", clientIP(r))
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"user":   user,
				"tokens": tokens,
			})
			return
		}
		// Account exists but Google is NOT linked — auto-link since Google verified the email
		if !h.checkAccountAccess(w, r, user) {
			return
		}
		if err := h.userRepo.LinkGoogleAccount(r.Context(), user.ID, googleUserID); err != nil {
			slog.Error("Failed to link Google account", "error", err, "user_id", user.ID)
			writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.google_link_failed")
			return
		}
		tokens, err := h.authService.GenerateTokenPair(user.ID, user.Email)
		if err != nil {
			slog.Error("Failed to generate tokens", "error", err)
			writeError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		h.storeRefreshToken(r.Context(), tokens.RefreshToken, user.ID)
		h.issueLoginSession(w, r, tokens.AccessToken, tokens.RefreshToken, user.ID, "google")
		slog.Info("auth.event", "action", "google_link_and_login", "user_id", user.ID, "email", email, "ip", clientIP(r))
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"user":   user,
			"tokens": tokens,
		})
		return
	}

	// Create new user with Google account
	newUser := &models.User{
		Email:                email,
		Name:                 name,
		Plan:                 "basic",
		GoogleUserID:         &googleUserID,
		RegistrationPlatform: middleware.ParsePlatform(r),
		PreferredLanguage:    i18n.NormalizeLocale(req.PreferredLanguage),
	}
	if err := h.userRepo.CreateWithOAuth(r.Context(), newUser); err != nil {
		// Handle race condition: unique constraint violation means another request created the user
		if isUniqueViolation(err) {
			slog.Warn("Race condition in Google OAuth: user already created, retrying lookup", "email", email)
			existingUser, lookupErr := h.userRepo.GetByEmail(r.Context(), email)
			if lookupErr != nil || existingUser == nil {
				slog.Error("Failed to find user after unique constraint violation", "email", email, "error", lookupErr)
				writeError(w, http.StatusInternalServerError, "Failed to create account")
				return
			}
			// Check if the existing user has this Google account linked
			if existingUser.GoogleUserID != nil && *existingUser.GoogleUserID == googleUserID {
				if !h.checkAccountAccess(w, r, existingUser) {
					return
				}
				tokens, tokenErr := h.authService.GenerateTokenPair(existingUser.ID, existingUser.Email)
				if tokenErr != nil {
					slog.Error("Failed to generate tokens", "error", tokenErr)
					writeError(w, http.StatusInternalServerError, "Internal server error")
					return
				}
				h.storeRefreshToken(r.Context(), tokens.RefreshToken, existingUser.ID)
				h.issueLoginSession(w, r, tokens.AccessToken, tokens.RefreshToken, existingUser.ID, "google")
				writeJSON(w, http.StatusOK, map[string]interface{}{
					"user":   existingUser,
					"tokens": tokens,
				})
				return
			}
			// Existing user doesn't have Google linked — auto-link
			if !h.checkAccountAccess(w, r, existingUser) {
				return
			}
			if linkErr := h.userRepo.LinkGoogleAccount(r.Context(), existingUser.ID, googleUserID); linkErr != nil {
				slog.Error("Failed to link Google account on race recovery", "error", linkErr)
				writeError(w, http.StatusInternalServerError, "Failed to link Google account")
				return
			}
			tokens, tokenErr := h.authService.GenerateTokenPair(existingUser.ID, existingUser.Email)
			if tokenErr != nil {
				slog.Error("Failed to generate tokens", "error", tokenErr)
				writeError(w, http.StatusInternalServerError, "Internal server error")
				return
			}
			h.storeRefreshToken(r.Context(), tokens.RefreshToken, existingUser.ID)
			h.issueLoginSession(w, r, tokens.AccessToken, tokens.RefreshToken, existingUser.ID, "google")
			slog.Info("auth.event", "action", "google_link_and_login_race", "user_id", existingUser.ID, "email", email, "ip", clientIP(r))
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"user":   existingUser,
				"tokens": tokens,
			})
			return
		}
		slog.Error("Failed to create user", "error", err)
		writeError(w, http.StatusInternalServerError, "Failed to create account")
		return
	}
	uid := newUser.ID
	h.trackFunnel(r, "registered", "google", &uid)

	tokens, err := h.authService.GenerateTokenPair(newUser.ID, newUser.Email)
	if err != nil {
		slog.Error("Failed to generate tokens", "error", err)
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}

	h.storeRefreshToken(r.Context(), tokens.RefreshToken, newUser.ID)
	h.issueLoginSession(w, r, tokens.AccessToken, tokens.RefreshToken, newUser.ID, "google")
	slog.Info("auth.event", "action", "google_register", "user_id", newUser.ID, "email", newUser.Email, "ip", clientIP(r))

	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"user":   newUser,
		"tokens": tokens,
	})
}

// GoogleIDTokenClaims represents the claims from a Google ID token
type GoogleIDTokenClaims struct {
	Subject string `json:"sub"`
	Email   string `json:"email"`
	Name    string `json:"name"`
}

// googleJWKS caches Google's public keys for JWT signature verification
var (
	googleJWKSCache    []googleJWK
	googleJWKSCacheMu  sync.RWMutex
	googleJWKSCachedAt time.Time
	googleJWKSCacheTTL = 24 * time.Hour
)

type googleJWK struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
}

type googleJWKSResponse struct {
	Keys []googleJWK `json:"keys"`
}

// fetchGooglePublicKeys fetches Google's JWKS (with caching)
func fetchGooglePublicKeys() ([]googleJWK, error) {
	googleJWKSCacheMu.RLock()
	if len(googleJWKSCache) > 0 && time.Since(googleJWKSCachedAt) < googleJWKSCacheTTL {
		keys := googleJWKSCache
		googleJWKSCacheMu.RUnlock()
		return keys, nil
	}
	googleJWKSCacheMu.RUnlock()

	googleJWKSCacheMu.Lock()
	defer googleJWKSCacheMu.Unlock()

	// Double-check after acquiring write lock
	if len(googleJWKSCache) > 0 && time.Since(googleJWKSCachedAt) < googleJWKSCacheTTL {
		return googleJWKSCache, nil
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get("https://www.googleapis.com/oauth2/v3/certs")
	if err != nil {
		if len(googleJWKSCache) > 0 {
			slog.Warn("Google JWKS fetch failed, using stale cached keys", "error", err, "cached_at", googleJWKSCachedAt)
			return googleJWKSCache, nil
		}
		return nil, fmt.Errorf("failed to fetch Google JWKS and no cached keys available: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		if len(googleJWKSCache) > 0 {
			slog.Warn("Google JWKS endpoint returned non-200, using stale cached keys", "status", resp.StatusCode, "cached_at", googleJWKSCachedAt)
			return googleJWKSCache, nil
		}
		return nil, fmt.Errorf("Google JWKS endpoint returned status %d and no cached keys available", resp.StatusCode)
	}

	var jwks googleJWKSResponse
	if err := json.NewDecoder(resp.Body).Decode(&jwks); err != nil {
		if len(googleJWKSCache) > 0 {
			slog.Warn("Failed to decode Google JWKS response, using stale cached keys", "error", err, "cached_at", googleJWKSCachedAt)
			return googleJWKSCache, nil
		}
		return nil, fmt.Errorf("failed to decode Google JWKS and no cached keys available: %w", err)
	}

	googleJWKSCache = jwks.Keys
	googleJWKSCachedAt = time.Now()
	return jwks.Keys, nil
}

// googleJWKToRSAPublicKey converts a Google JWK to an *rsa.PublicKey
func googleJWKToRSAPublicKey(jwk googleJWK) (*rsa.PublicKey, error) {
	nBytes, err := base64.RawURLEncoding.DecodeString(jwk.N)
	if err != nil {
		return nil, fmt.Errorf("failed to decode modulus: %w", err)
	}

	eBytes, err := base64.RawURLEncoding.DecodeString(jwk.E)
	if err != nil {
		return nil, fmt.Errorf("failed to decode exponent: %w", err)
	}

	n := new(big.Int).SetBytes(nBytes)
	e := 0
	for _, b := range eBytes {
		e = e<<8 + int(b)
	}

	return &rsa.PublicKey{N: n, E: e}, nil
}

// validateGoogleIDToken validates a Google ID token offline using JWKS.
// allowedClientIDs are the Google OAuth client IDs for this app (iOS, Android, Web).
// If empty, audience verification is skipped (development mode).
func validateGoogleIDToken(_ context.Context, idToken string, allowedClientIDs []string) (*GoogleIDTokenClaims, error) {
	// Fetch Google's public keys (uses 24h cache, falls back to stale cache if fetch fails)
	keys, err := fetchGooglePublicKeys()
	if err != nil {
		return nil, fmt.Errorf("failed to obtain Google public keys for signature verification: %w", err)
	}

	// Build parser options
	parserOpts := []jwt.ParserOption{
		jwt.WithValidMethods([]string{"RS256"}),
	}

	// Audience verification is mandatory — reject if client IDs are not configured
	if len(allowedClientIDs) == 0 {
		slog.Error("Google Client IDs not configured — rejecting token (set GOOGLE_CLIENT_IDS env var)")
		return nil, fmt.Errorf("server misconfiguration: Google audience verification not configured")
	}

	parser := jwt.NewParser(parserOpts...)

	var googleClaims struct {
		jwt.RegisteredClaims
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
	}

	token, err := parser.ParseWithClaims(idToken, &googleClaims, func(token *jwt.Token) (interface{}, error) {
		kid, ok := token.Header["kid"].(string)
		if !ok {
			return nil, fmt.Errorf("missing kid in token header")
		}

		for _, key := range keys {
			if key.Kid == kid {
				return googleJWKToRSAPublicKey(key)
			}
		}
		return nil, fmt.Errorf("no matching key found for kid: %s", kid)
	})

	if err != nil {
		return nil, fmt.Errorf("token verification failed: %w", err)
	}

	if !token.Valid {
		return nil, fmt.Errorf("invalid token")
	}

	// Verify issuer
	iss, _ := googleClaims.GetIssuer()
	if iss != "https://accounts.google.com" && iss != "accounts.google.com" {
		return nil, fmt.Errorf("invalid token issuer: %s", iss)
	}

	// Verify email is verified
	if !googleClaims.EmailVerified {
		return nil, fmt.Errorf("email not verified")
	}

	// Verify audience (client ID) — prevents tokens from other apps being accepted
	if len(allowedClientIDs) > 0 {
		aud, _ := googleClaims.GetAudience()
		audValid := false
		for _, tokenAud := range aud {
			for _, allowed := range allowedClientIDs {
				if tokenAud == allowed {
					audValid = true
					break
				}
			}
			if audValid {
				break
			}
		}
		if !audValid {
			return nil, fmt.Errorf("invalid token audience: %v", aud)
		}
	}

	// Verify expiration
	exp, _ := googleClaims.GetExpirationTime()
	if exp != nil && exp.Before(time.Now()) {
		return nil, fmt.Errorf("token has expired")
	}

	return &GoogleIDTokenClaims{
		Subject: googleClaims.Subject,
		Email:   googleClaims.Email,
		Name:    googleClaims.Name,
	}, nil
}

// AppleSignIn handles POST /api/auth/apple
// Validates an Apple identity token and returns user + JWT tokens
func (h *AuthHandler) AppleSignIn(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IdentityToken     string  `json:"identity_token"`
		AuthorizationCode string  `json:"authorization_code"`
		FullName          *string `json:"full_name,omitempty"`
		PreferredLanguage string  `json:"preferred_language"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.IdentityToken == "" {
		writeError(w, http.StatusBadRequest, "identity_token is required")
		return
	}

	// Validate Apple identity token (uses injectable func for testability; falls back to real validator)
	appleTokenValidator := h.validateAppleToken
	if appleTokenValidator == nil {
		appleTokenValidator = validateAppleIDToken
	}
	claims, err := appleTokenValidator(req.IdentityToken, h.cfg.AppleClientIDs)
	if err != nil {
		slog.Warn("Invalid Apple identity token", "error", err)
		writeError(w, http.StatusUnauthorized, "Invalid Apple identity token")
		return
	}

	appleUserID := claims.Subject
	// Email is trusted only when it comes from the signed id_token with
	// email_verified=true; a client-supplied email must never identify an
	// account (account takeover via attacker-owned Apple tokens).
	email := trustedAppleEmail(claims)

	name := ""
	if req.FullName != nil && *req.FullName != "" {
		name = *req.FullName
	}
	if name == "" && email != "" {
		name = strings.Split(email, "@")[0] // Fallback to email prefix
	}
	if name == "" {
		name = "Usuario Apple"
	}

	// Helper to detect Apple Private Relay emails
	isPrivateRelay := func(e string) bool {
		return strings.HasSuffix(e, "@privaterelay.appleid.com")
	}

	// Try to find user by Apple ID first
	user, err := h.userRepo.GetByAppleUserID(r.Context(), appleUserID)
	if err == nil && user != nil {
		// User exists with this Apple ID - login
		if !h.checkAccountAccess(w, r, user) {
			return
		}
		tokens, err := h.authService.GenerateTokenPair(user.ID, user.Email)
		if err != nil {
			slog.Error("Failed to generate tokens", "error", err)
			writeError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		h.storeRefreshToken(r.Context(), tokens.RefreshToken, user.ID)
		h.issueLoginSession(w, r, tokens.AccessToken, tokens.RefreshToken, user.ID, "apple")
		slog.Info("auth.event", "action", "apple_login", "user_id", user.ID, "email", user.Email, "ip", clientIP(r))
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"user":                   user,
			"tokens":                 tokens,
			"email_is_private_relay": isPrivateRelay(user.Email),
		})
		return
	}

	// Try to find user by email (if email is available)
	if email != "" {
		user, err = h.userRepo.GetByEmail(r.Context(), email)
		if err == nil && user != nil {
			// User exists with this email — check if Apple is already linked
			if user.AppleUserID != nil && *user.AppleUserID == appleUserID {
				// Same Apple account already linked (shouldn't reach here, but handle gracefully)
				if !h.checkAccountAccess(w, r, user) {
					return
				}
				tokens, err := h.authService.GenerateTokenPair(user.ID, user.Email)
				if err != nil {
					slog.Error("Failed to generate tokens", "error", err)
					writeError(w, http.StatusInternalServerError, "Internal server error")
					return
				}
				h.storeRefreshToken(r.Context(), tokens.RefreshToken, user.ID)
				h.issueLoginSession(w, r, tokens.AccessToken, tokens.RefreshToken, user.ID, "apple")
				slog.Info("auth.event", "action", "apple_login", "user_id", user.ID, "email", email, "ip", clientIP(r))
				writeJSON(w, http.StatusOK, map[string]interface{}{
					"user":                   user,
					"tokens":                 tokens,
					"email_is_private_relay": isPrivateRelay(user.Email),
				})
				return
			}
			// Account exists but Apple is NOT linked — auto-link since Apple verified the email
			if !h.checkAccountAccess(w, r, user) {
				return
			}
			if err := h.userRepo.LinkAppleAccount(r.Context(), user.ID, appleUserID); err != nil {
				slog.Error("Failed to link Apple account", "error", err, "user_id", user.ID)
				writeError(w, http.StatusInternalServerError, "Failed to link Apple account")
				return
			}
			tokens, err := h.authService.GenerateTokenPair(user.ID, user.Email)
			if err != nil {
				slog.Error("Failed to generate tokens", "error", err)
				writeError(w, http.StatusInternalServerError, "Internal server error")
				return
			}
			h.storeRefreshToken(r.Context(), tokens.RefreshToken, user.ID)
			h.issueLoginSession(w, r, tokens.AccessToken, tokens.RefreshToken, user.ID, "apple")
			slog.Info("auth.event", "action", "apple_link", "user_id", user.ID, "email", email, "ip", clientIP(r))
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"user":                   user,
				"tokens":                 tokens,
				"email_is_private_relay": isPrivateRelay(user.Email),
			})
			return
		}
	}

	// Create new user
	if email == "" {
		writeError(w, http.StatusBadRequest, "Apple did not provide a verified email address")
		return
	}

	newUser := &models.User{
		Email:                email,
		Name:                 name,
		Plan:                 "basic",
		AppleUserID:          &appleUserID,
		RegistrationPlatform: middleware.ParsePlatform(r),
		PreferredLanguage:    i18n.NormalizeLocale(req.PreferredLanguage),
	}

	if err := h.userRepo.CreateWithOAuth(r.Context(), newUser); err != nil {
		slog.Error("Failed to create user from Apple", "error", err)
		writeError(w, http.StatusInternalServerError, "Failed to create account")
		return
	}
	uid := newUser.ID
	h.trackFunnel(r, "registered", "apple", &uid)

	tokens, err := h.authService.GenerateTokenPair(newUser.ID, newUser.Email)
	if err != nil {
		slog.Error("Failed to generate tokens", "error", err)
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	h.storeRefreshToken(r.Context(), tokens.RefreshToken, newUser.ID)
	h.issueLoginSession(w, r, tokens.AccessToken, tokens.RefreshToken, newUser.ID, "apple")

	slog.Info("auth.event", "action", "apple_register", "user_id", newUser.ID, "email", newUser.Email, "ip", clientIP(r))
	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"user":                   newUser,
		"tokens":                 tokens,
		"email_is_private_relay": isPrivateRelay(newUser.Email),
	})
}

// AppleInit handles GET /api/auth/apple/init
// Redirects the user to Apple's authorization page
func (h *AuthHandler) AppleInit(w http.ResponseWriter, r *http.Request) {
	if h.cfg.AppleTeamID == "" || h.cfg.AppleKeyID == "" || h.cfg.AppleRedirectURI == "" {
		slog.Error("Apple Sign-In not configured for REST flow")
		writeError(w, http.StatusInternalServerError, "Apple Sign-In misconfiguration")
		return
	}

	clientID := ""
	for _, id := range h.cfg.AppleClientIDs {
		if strings.HasSuffix(id, ".web") {
			clientID = id
			break
		}
	}
	if clientID == "" && len(h.cfg.AppleClientIDs) > 0 {
		clientID = h.cfg.AppleClientIDs[0]
	}

	if clientID == "" {
		slog.Error("No Apple Client ID configured")
		writeError(w, http.StatusInternalServerError, "Apple Sign-In misconfiguration")
		return
	}

	// Generate a cryptographically random state to prevent CSRF.
	stateBytes := make([]byte, 32)
	if _, err := rand.Read(stateBytes); err != nil {
		slog.Error("Failed to generate Apple OAuth state", "error", err)
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	state := hex.EncodeToString(stateBytes)

	// Apple uses form_post (cross-site POST), so the cookie must be SameSite=None
	// or the browser will block it on the callback. Secure must be true when
	// SameSite=None is set; for local dev this is relaxed to match setAuthCookie.
	secure := r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
	http.SetCookie(w, &http.Cookie{
		Name:     "apple_oauth_state",
		Value:    state,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteNoneMode,
		MaxAge:   600, // 10 minutes — long enough for the user to complete the flow
	})

	v := url.Values{}
	v.Set("client_id", clientID)
	v.Set("redirect_uri", h.cfg.AppleRedirectURI)
	v.Set("response_type", "code")
	v.Set("scope", "name email")
	v.Set("response_mode", "form_post")
	v.Set("state", state)

	authURL := "https://appleid.apple.com/auth/authorize?" + v.Encode()
	http.Redirect(w, r, authURL, http.StatusFound)
}

// AppleCallback handles POST /api/auth/apple/callback
func (h *AuthHandler) AppleCallback(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeError(w, http.StatusBadRequest, "Failed to parse form")
		return
	}

	// Validate OAuth state to prevent CSRF.
	// Apple sends the state back as a form field (form_post mode).
	formState := r.FormValue("state")
	cookie, cookieErr := r.Cookie("apple_oauth_state")
	if formState == "" || cookieErr != nil || subtle.ConstantTimeCompare([]byte(formState), []byte(cookie.Value)) != 1 {
		writeError(w, http.StatusBadRequest, "invalid oauth state")
		return
	}
	// Consume the state cookie — it must not be reused.
	http.SetCookie(w, &http.Cookie{
		Name:     "apple_oauth_state",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		SameSite: http.SameSiteNoneMode,
		MaxAge:   -1,
	})

	code := r.FormValue("code")
	if code == "" {
		writeError(w, http.StatusBadRequest, "Missing authorization code")
		return
	}

	userJSON := r.FormValue("user")
	var appleUser struct {
		Name struct {
			FirstName string `json:"firstName"`
			LastName  string `json:"lastName"`
		} `json:"name"`
	}
	if userJSON != "" {
		_ = json.Unmarshal([]byte(userJSON), &appleUser)
	}

	clientID := ""
	for _, id := range h.cfg.AppleClientIDs {
		if strings.HasSuffix(id, ".web") {
			clientID = id
			break
		}
	}
	if clientID == "" && len(h.cfg.AppleClientIDs) > 0 {
		clientID = h.cfg.AppleClientIDs[0]
	}

	clientSecret, err := h.generateAppleClientSecret(clientID)
	if err != nil {
		slog.Error("Failed to generate Apple client secret", "error", err)
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}

	v := url.Values{}
	v.Set("client_id", clientID)
	v.Set("client_secret", clientSecret)
	v.Set("code", code)
	v.Set("grant_type", "authorization_code")
	v.Set("redirect_uri", h.cfg.AppleRedirectURI)

	appleTokenClient := &http.Client{Timeout: 10 * time.Second}
	resp, err := appleTokenClient.PostForm("https://appleid.apple.com/auth/token", v)
	if err != nil {
		slog.Error("Failed to call Apple token endpoint", "error", err)
		writeError(w, http.StatusInternalServerError, "Failed to exchange Apple code")
		return
	}
	defer resp.Body.Close()

	var tokenResp struct {
		IDToken string `json:"id_token"`
		Error   string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to decode Apple token response")
		return
	}

	if tokenResp.Error != "" {
		slog.Error("Apple token error", "error", tokenResp.Error)
		writeError(w, http.StatusUnauthorized, "Apple authentication failed: "+tokenResp.Error)
		return
	}

	claims, err := validateAppleIDToken(tokenResp.IDToken, h.cfg.AppleClientIDs)
	if err != nil {
		slog.Warn("Invalid Apple identity token from callback", "error", err)
		writeError(w, http.StatusUnauthorized, "Invalid Apple identity token")
		return
	}

	appleUserID := claims.Subject
	// The form-posted "user" object is browser-controlled and forgeable; only
	// the verified email inside the signed id_token may identify the account.
	email := trustedAppleEmail(claims)

	fullName := ""
	if appleUser.Name.FirstName != "" || appleUser.Name.LastName != "" {
		fullName = strings.TrimSpace(appleUser.Name.FirstName + " " + appleUser.Name.LastName)
	}
	if fullName == "" && email != "" {
		fullName = strings.Split(email, "@")[0]
	}

	user, err := h.userRepo.GetByAppleUserID(r.Context(), appleUserID)
	if err == nil && user != nil {
		if !h.checkAccountAccess(w, r, user) {
			return
		}
		tokens, tokenErr := h.authService.GenerateTokenPair(user.ID, user.Email)
		if tokenErr != nil {
			slog.Error("Failed to generate tokens", "error", tokenErr)
			writeError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		h.storeRefreshToken(r.Context(), tokens.RefreshToken, user.ID)
		h.issueLoginSession(w, r, tokens.AccessToken, tokens.RefreshToken, user.ID, "apple")
		http.Redirect(w, r, h.cfg.FrontendURL+"/dashboard", http.StatusFound)
		return
	}

	if email != "" {
		user, err = h.userRepo.GetByEmail(r.Context(), email)
		if err == nil && user != nil {
			if !h.checkAccountAccess(w, r, user) {
				return
			}
			_ = h.userRepo.LinkAppleAccount(r.Context(), user.ID, appleUserID)
			tokens, tokenErr := h.authService.GenerateTokenPair(user.ID, user.Email)
			if tokenErr != nil {
				slog.Error("Failed to generate tokens", "error", tokenErr)
				writeError(w, http.StatusInternalServerError, "Internal server error")
				return
			}
			h.storeRefreshToken(r.Context(), tokens.RefreshToken, user.ID)
			h.issueLoginSession(w, r, tokens.AccessToken, tokens.RefreshToken, user.ID, "apple")
			http.Redirect(w, r, h.cfg.FrontendURL+"/dashboard", http.StatusFound)
			return
		}
	}

	if email == "" {
		writeError(w, http.StatusBadRequest, "Apple did not provide a verified email address")
		return
	}
	newUser := &models.User{
		Email:                email,
		Name:                 fullName,
		Plan:                 "basic",
		AppleUserID:          &appleUserID,
		RegistrationPlatform: middleware.ParsePlatform(r),
	}
	if err := h.userRepo.CreateWithOAuth(r.Context(), newUser); err != nil {
		slog.Error("Failed to create user from Apple", "error", err)
		writeError(w, http.StatusInternalServerError, "Failed to create account")
		return
	}
	uid := newUser.ID
	h.trackFunnel(r, "registered", "apple", &uid)

	tokens, tokenErr := h.authService.GenerateTokenPair(newUser.ID, newUser.Email)
	if tokenErr != nil {
		slog.Error("Failed to generate tokens", "error", tokenErr)
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	h.storeRefreshToken(r.Context(), tokens.RefreshToken, newUser.ID)
	h.issueLoginSession(w, r, tokens.AccessToken, tokens.RefreshToken, newUser.ID, "apple")
	http.Redirect(w, r, h.cfg.FrontendURL+"/dashboard", http.StatusFound)
}

func (h *AuthHandler) generateAppleClientSecret(clientID string) (string, error) {
	if h.cfg.AppleTeamID == "" || h.cfg.AppleKeyID == "" || h.cfg.ApplePrivateKey == "" {
		return "", fmt.Errorf("missing Apple configuration for client_secret generation")
	}

	keyBytes := []byte(h.cfg.ApplePrivateKey)
	if !strings.Contains(h.cfg.ApplePrivateKey, "-----BEGIN") {
		decoded, err := base64.StdEncoding.DecodeString(h.cfg.ApplePrivateKey)
		if err == nil {
			keyBytes = decoded
		}
	}

	privKey, err := jwt.ParseECPrivateKeyFromPEM(keyBytes)
	if err != nil {
		return "", fmt.Errorf("failed to parse Apple private key: %w", err)
	}

	token := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{
		"iss": h.cfg.AppleTeamID,
		"iat": time.Now().Unix(),
		"exp": time.Now().Add(5 * time.Minute).Unix(),
		"aud": "https://appleid.apple.com",
		"sub": clientID,
	})
	token.Header["kid"] = h.cfg.AppleKeyID

	return token.SignedString(privKey)
}

// AppleIDTokenClaims represents the claims from an Apple identity token
type AppleIDTokenClaims struct {
	Subject       string `json:"sub"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
}

// parseAppleEmailVerified normalizes Apple's email_verified claim, which can
// arrive as a JSON bool or as the strings "true"/"false" depending on the
// token version. Anything unrecognized fails closed (false).
func parseAppleEmailVerified(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return strings.EqualFold(t, "true")
	default:
		return false
	}
}

// trustedAppleEmail returns the id_token email only when Apple attests it as
// verified. Request-supplied emails must never be used for account matching:
// an attacker holding a valid token for their own Apple ID could otherwise
// name any victim address and link into their account.
func trustedAppleEmail(claims *AppleIDTokenClaims) string {
	if claims == nil {
		return ""
	}
	email := normalizeEmail(claims.Email)
	if email == "" || !claims.EmailVerified {
		return ""
	}
	return email
}

// appleJWKS caches Apple's public keys for JWT signature verification
var (
	appleJWKSCache    []appleJWK
	appleJWKSCacheMu  sync.RWMutex
	appleJWKSCachedAt time.Time
	appleJWKSCacheTTL = 24 * time.Hour
)

type appleJWK struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
}

type appleJWKSResponse struct {
	Keys []appleJWK `json:"keys"`
}

// fetchApplePublicKeys fetches Apple's JWKS (with caching)
func fetchApplePublicKeys() ([]appleJWK, error) {
	appleJWKSCacheMu.RLock()
	if len(appleJWKSCache) > 0 && time.Since(appleJWKSCachedAt) < appleJWKSCacheTTL {
		keys := appleJWKSCache
		appleJWKSCacheMu.RUnlock()
		return keys, nil
	}
	appleJWKSCacheMu.RUnlock()

	appleJWKSCacheMu.Lock()
	defer appleJWKSCacheMu.Unlock()

	// Double-check after acquiring write lock
	if len(appleJWKSCache) > 0 && time.Since(appleJWKSCachedAt) < appleJWKSCacheTTL {
		return appleJWKSCache, nil
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get("https://appleid.apple.com/auth/keys")
	if err != nil {
		// Fetch failed — fall back to stale cache if available
		if len(appleJWKSCache) > 0 {
			slog.Warn("Apple JWKS fetch failed, using stale cached keys", "error", err, "cached_at", appleJWKSCachedAt)
			return appleJWKSCache, nil
		}
		return nil, fmt.Errorf("failed to fetch Apple JWKS and no cached keys available: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		// Non-200 response — fall back to stale cache if available
		if len(appleJWKSCache) > 0 {
			slog.Warn("Apple JWKS endpoint returned non-200, using stale cached keys", "status", resp.StatusCode, "cached_at", appleJWKSCachedAt)
			return appleJWKSCache, nil
		}
		return nil, fmt.Errorf("Apple JWKS endpoint returned status %d and no cached keys available", resp.StatusCode)
	}

	var jwks appleJWKSResponse
	if err := json.NewDecoder(resp.Body).Decode(&jwks); err != nil {
		// Decode failed — fall back to stale cache if available
		if len(appleJWKSCache) > 0 {
			slog.Warn("Failed to decode Apple JWKS response, using stale cached keys", "error", err, "cached_at", appleJWKSCachedAt)
			return appleJWKSCache, nil
		}
		return nil, fmt.Errorf("failed to decode Apple JWKS and no cached keys available: %w", err)
	}

	appleJWKSCache = jwks.Keys
	appleJWKSCachedAt = time.Now()
	return jwks.Keys, nil
}

// jwkToRSAPublicKey converts a JWK to an *rsa.PublicKey
func jwkToRSAPublicKey(jwk appleJWK) (*rsa.PublicKey, error) {
	nBytes, err := base64.RawURLEncoding.DecodeString(jwk.N)
	if err != nil {
		return nil, fmt.Errorf("failed to decode modulus: %w", err)
	}

	eBytes, err := base64.RawURLEncoding.DecodeString(jwk.E)
	if err != nil {
		return nil, fmt.Errorf("failed to decode exponent: %w", err)
	}

	n := new(big.Int).SetBytes(nBytes)
	e := 0
	for _, b := range eBytes {
		e = e<<8 + int(b)
	}

	return &rsa.PublicKey{N: n, E: e}, nil
}

// validateAppleIDToken validates an Apple identity token by verifying its JWT
// signature against Apple's public keys and checking standard claims.
// appleClientIDs are used for audience verification; if empty, aud check fails.
func validateAppleIDToken(identityToken string, appleClientIDs []string) (*AppleIDTokenClaims, error) {
	// Fetch Apple's public keys (uses 24h cache, falls back to stale cache if fetch fails)
	keys, err := fetchApplePublicKeys()
	if err != nil {
		return nil, fmt.Errorf("failed to obtain Apple public keys for signature verification: %w", err)
	}

	// Audience verification is mandatory — reject if no client IDs are configured
	if len(appleClientIDs) == 0 {
		slog.Error("Apple Client IDs not configured — rejecting token (set APPLE_CLIENT_IDS env var)")
		return nil, fmt.Errorf("server misconfiguration: Apple audience verification not configured")
	}

	// Parse the JWT header to find the kid
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{"RS256"}),
		jwt.WithIssuer("https://appleid.apple.com"),
	)

	var appleClaims struct {
		jwt.RegisteredClaims
		Email         string `json:"email"`
		EmailVerified any    `json:"email_verified"`
	}

	token, err := parser.ParseWithClaims(identityToken, &appleClaims, func(token *jwt.Token) (interface{}, error) {
		kid, ok := token.Header["kid"].(string)
		if !ok {
			return nil, fmt.Errorf("missing kid in token header")
		}

		for _, key := range keys {
			if key.Kid == kid {
				return jwkToRSAPublicKey(key)
			}
		}
		return nil, fmt.Errorf("no matching key found for kid: %s", kid)
	})

	if err != nil {
		return nil, fmt.Errorf("token verification failed: %w", err)
	}

	if !token.Valid {
		return nil, fmt.Errorf("invalid token")
	}

	// Verify audience (client ID) — prevents tokens from other apps being accepted
	aud, _ := appleClaims.GetAudience()
	audValid := false
	for _, tokenAud := range aud {
		for _, allowed := range appleClientIDs {
			if tokenAud == allowed {
				audValid = true
				break
			}
		}
		if audValid {
			break
		}
	}
	if !audValid {
		return nil, fmt.Errorf("invalid token audience: %v", aud)
	}

	return &AppleIDTokenClaims{
		Subject:       appleClaims.Subject,
		Email:         appleClaims.Email,
		EmailVerified: parseAppleEmailVerified(appleClaims.EmailVerified),
	}, nil
}

// DeleteOwnAccount handles DELETE /api/users/me — triggers 90-day grace period for self-deletion.
func (h *AuthHandler) DeleteOwnAccount(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())

	// Revoke all refresh tokens family for this user
	if h.refreshTokenRepo != nil {
		h.refreshTokenRepo.RevokeAllForUser(r.Context(), userID)
	}

	// Trigger 90-day grace soft-deletion
	if err := h.userRepo.DeleteOwnAccount(r.Context(), userID); err != nil {
		slog.Error("Failed to initiate self-deletion", "error", err, "user_id", userID)
		writeAuthI18nError(w, r, http.StatusInternalServerError, "auth.internal_server_error")
		return
	}

	// Clear the auth cookie
	http.SetCookie(w, &http.Cookie{
		Name:     "auth_token",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})

	slog.Info("auth.event", "action", "self_deletion_initiated", "user_id", userID, "ip", clientIP(r))

	writeJSON(w, http.StatusOK, map[string]string{
		"message": i18n.Message(r.Context(), "auth.self_deletion_initiated"),
	})
}
