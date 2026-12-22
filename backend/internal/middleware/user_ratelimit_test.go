package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/tiagofur/solennix-backend/internal/i18n"
	"github.com/tiagofur/solennix-backend/internal/models"
)

// mockPlanResolver returns a fixed plan for any user.
type mockPlanResolver struct {
	plan string
}

type mockSecurityAuditLogger struct {
	mu   sync.Mutex
	logs []*models.AuditLog
}

func (m *mockSecurityAuditLogger) Create(_ context.Context, log *models.AuditLog) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.logs = append(m.logs, log)
	return nil
}

func (m *mockSecurityAuditLogger) snapshot() []*models.AuditLog {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*models.AuditLog, len(m.logs))
	copy(out, m.logs)
	return out
}

func waitForAuditLogs(t *testing.T, snapshot func() []*models.AuditLog, minCount int) []*models.AuditLog {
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

func (m *mockPlanResolver) GetPlan(_ context.Context, _ uuid.UUID) string {
	return m.plan
}

// authenticatedRequest creates a request with a userID in context.
func authenticatedRequest(userID uuid.UUID) *http.Request {
	req := httptest.NewRequest("GET", "/", nil)
	ctx := context.WithValue(req.Context(), UserIDKey, userID)
	return req.WithContext(ctx)
}

func TestUserRateLimit_BasicPlanLimit(t *testing.T) {
	originalInterval := RateLimitCleanupInterval
	RateLimitCleanupInterval = 10 * time.Millisecond
	defer func() { RateLimitCleanupInterval = originalInterval }()

	resolver := &mockPlanResolver{plan: "basic"}
	handler := UserRateLimit(resolver, 1*time.Second)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	userID := uuid.New()

	// Should allow up to 300 requests
	for i := 0; i < 300; i++ {
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, authenticatedRequest(userID))
		if rr.Code != http.StatusOK {
			t.Fatalf("Request %d: expected OK, got %d", i+1, rr.Code)
		}
	}

	// Request 301 should be rate limited
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, authenticatedRequest(userID))
	if rr.Code != http.StatusTooManyRequests {
		t.Errorf("Expected 429, got %d", rr.Code)
	}

	if RateLimitStopFunc != nil {
		RateLimitStopFunc()
	}
}

func TestUserRateLimit_ProPlanLimit(t *testing.T) {
	originalInterval := RateLimitCleanupInterval
	RateLimitCleanupInterval = 10 * time.Millisecond
	defer func() { RateLimitCleanupInterval = originalInterval }()

	resolver := &mockPlanResolver{plan: "pro"}
	handler := UserRateLimit(resolver, 1*time.Second)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	userID := uuid.New()

	// Should allow up to 300 requests
	for i := 0; i < 300; i++ {
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, authenticatedRequest(userID))
		if rr.Code != http.StatusOK {
			t.Fatalf("Request %d: expected OK, got %d", i+1, rr.Code)
		}
	}

	// Request 301 should be rate limited
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, authenticatedRequest(userID))
	if rr.Code != http.StatusTooManyRequests {
		t.Errorf("Expected 429, got %d", rr.Code)
	}

	if RateLimitStopFunc != nil {
		RateLimitStopFunc()
	}
}

func TestUserRateLimit_ExceedingLimitReturns429WithHeaders(t *testing.T) {
	originalInterval := RateLimitCleanupInterval
	RateLimitCleanupInterval = 10 * time.Millisecond
	defer func() { RateLimitCleanupInterval = originalInterval }()

	resolver := &mockPlanResolver{plan: "basic"}
	handler := UserRateLimit(resolver, 1*time.Second)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	userID := uuid.New()

	// Exhaust the limit (basic = 300)
	for i := 0; i < 300; i++ {
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, authenticatedRequest(userID))
	}

	// Next request should be 429
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, authenticatedRequest(userID))

	if rr.Code != http.StatusTooManyRequests {
		t.Errorf("Expected 429, got %d", rr.Code)
	}

	// Verify X-RateLimit headers
	if limit := rr.Header().Get("X-RateLimit-Limit"); limit != "300" {
		t.Errorf("Expected X-RateLimit-Limit=300, got %q", limit)
	}
	if remaining := rr.Header().Get("X-RateLimit-Remaining"); remaining != "0" {
		t.Errorf("Expected X-RateLimit-Remaining=0, got %q", remaining)
	}
	if retryAfter := rr.Header().Get("Retry-After"); retryAfter == "" {
		t.Error("Expected Retry-After header to be set")
	}

	// Verify error message
	if !strings.Contains(rr.Body.String(), "Too many requests") {
		t.Errorf("Expected rate limit error message, got %s", rr.Body.String())
	}

	if RateLimitStopFunc != nil {
		RateLimitStopFunc()
	}
}

func TestUserRateLimit_WindowResetAllowsNewRequests(t *testing.T) {
	originalInterval := RateLimitCleanupInterval
	RateLimitCleanupInterval = 5 * time.Millisecond
	defer func() { RateLimitCleanupInterval = originalInterval }()

	resolver := &mockPlanResolver{plan: "basic"}
	window := 500 * time.Millisecond
	handler := UserRateLimit(resolver, window)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	userID := uuid.New()

	// Exhaust the limit
	for i := 0; i < 300; i++ {
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, authenticatedRequest(userID))
	}

	// Verify limited
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, authenticatedRequest(userID))
	if rr.Code != http.StatusTooManyRequests {
		t.Errorf("Expected 429 before window reset, got %d", rr.Code)
	}

	// Wait for window to expire
	time.Sleep(window + 50*time.Millisecond)

	// Should be allowed again
	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, authenticatedRequest(userID))
	if rr.Code != http.StatusOK {
		t.Errorf("Expected OK after window reset, got %d", rr.Code)
	}

	if RateLimitStopFunc != nil {
		RateLimitStopFunc()
	}
}

func TestUserRateLimit_NoUserIDFallsThrough(t *testing.T) {
	originalInterval := RateLimitCleanupInterval
	RateLimitCleanupInterval = 10 * time.Millisecond
	defer func() { RateLimitCleanupInterval = originalInterval }()

	resolver := &mockPlanResolver{plan: "basic"}
	handler := UserRateLimit(resolver, 1*time.Second)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Request without userID in context
	req := httptest.NewRequest("GET", "/", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("Expected OK for unauthenticated request, got %d", rr.Code)
	}

	if RateLimitStopFunc != nil {
		RateLimitStopFunc()
	}
}

func TestUserRateLimit_RemainingHeaderDecreases(t *testing.T) {
	originalInterval := RateLimitCleanupInterval
	RateLimitCleanupInterval = 10 * time.Millisecond
	defer func() { RateLimitCleanupInterval = originalInterval }()

	resolver := &mockPlanResolver{plan: "basic"}
	handler := UserRateLimit(resolver, 1*time.Second)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	userID := uuid.New()

	// First request: remaining should be 59
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, authenticatedRequest(userID))
	if remaining := rr.Header().Get("X-RateLimit-Remaining"); remaining != "299" {
		t.Errorf("Expected X-RateLimit-Remaining=299 on first request, got %q", remaining)
	}

	// Second request: remaining should be 58
	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, authenticatedRequest(userID))
	if remaining := rr.Header().Get("X-RateLimit-Remaining"); remaining != "298" {
		t.Errorf("Expected X-RateLimit-Remaining=298 on second request, got %q", remaining)
	}

	if RateLimitStopFunc != nil {
		RateLimitStopFunc()
	}
}

func TestUserRateLimit_DifferentUsersIndependent(t *testing.T) {
	originalInterval := RateLimitCleanupInterval
	RateLimitCleanupInterval = 10 * time.Millisecond
	defer func() { RateLimitCleanupInterval = originalInterval }()

	resolver := &mockPlanResolver{plan: "basic"}
	handler := UserRateLimit(resolver, 1*time.Second)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	user1 := uuid.New()
	user2 := uuid.New()

	// Exhaust user1's limit
	for i := 0; i < 300; i++ {
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, authenticatedRequest(user1))
	}

	// user1 should be limited
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, authenticatedRequest(user1))
	if rr.Code != http.StatusTooManyRequests {
		t.Errorf("Expected user1 to be rate limited, got %d", rr.Code)
	}

	// user2 should still be allowed
	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, authenticatedRequest(user2))
	if rr.Code != http.StatusOK {
		t.Errorf("Expected user2 to be OK, got %d", rr.Code)
	}

	if RateLimitStopFunc != nil {
		RateLimitStopFunc()
	}
}

func TestUserRateLimit_ConcurrentInitializationRegistersAllStopFuncs(t *testing.T) {
	originalInterval := RateLimitCleanupInterval
	RateLimitCleanupInterval = 10 * time.Millisecond
	defer func() { RateLimitCleanupInterval = originalInterval }()

	if RateLimitStopFunc != nil {
		RateLimitStopFunc()
	}

	resolver := &mockPlanResolver{plan: "basic"}
	const workers = 32

	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			_ = UserRateLimit(resolver, 100*time.Millisecond)
		}()
	}
	wg.Wait()

	stopFuncsMu.Lock()
	got := len(allStopFuncs)
	stopFuncsMu.Unlock()
	if got != workers {
		t.Fatalf("registered stop funcs = %d, want %d", got, workers)
	}

	if RateLimitStopFunc != nil {
		RateLimitStopFunc()
	}
}

// B3: UserRateLimit Retry-After must be a parseable integer (seconds) per RFC 7231.
func TestUserRateLimit_RetryAfterIsInteger(t *testing.T) {
	originalInterval := RateLimitCleanupInterval
	RateLimitCleanupInterval = 10 * time.Millisecond
	defer func() { RateLimitCleanupInterval = originalInterval }()

	resolver := &mockPlanResolver{plan: "basic"}
	handler := UserRateLimit(resolver, time.Second)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	userID := uuid.New()
	// Exhaust the basic limit (300 requests).
	for i := 0; i < 300; i++ {
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, authenticatedRequest(userID))
	}

	// This one should be rate-limited.
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, authenticatedRequest(userID))
	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", rr.Code)
	}

	header := rr.Header().Get("Retry-After")
	if header == "" {
		t.Fatal("Retry-After header missing")
	}
	secs, err := strconv.Atoi(header)
	if err != nil {
		t.Fatalf("Retry-After %q is not an integer: %v", header, err)
	}
	if secs < 1 {
		t.Fatalf("Retry-After must be >= 1, got %d", secs)
	}

	if RateLimitStopFunc != nil {
		RateLimitStopFunc()
	}
}

func TestUserRateLimit_Given429_WhenLimited_ThenSecurityAuditLogged(t *testing.T) {
	originalInterval := RateLimitCleanupInterval
	RateLimitCleanupInterval = 10 * time.Millisecond
	defer func() { RateLimitCleanupInterval = originalInterval }()

	logger := &mockSecurityAuditLogger{}
	originalLogger := GetSecurityAuditLogger()
	SetSecurityAuditLogger(logger)
	defer SetSecurityAuditLogger(originalLogger)

	resolver := &mockPlanResolver{plan: "basic"}
	handler := UserRateLimit(resolver, 1*time.Second)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	userID := uuid.New()
	for i := 0; i < 305; i++ {
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, authenticatedRequest(userID))
	}

	logs := waitForAuditLogs(t, logger.snapshot, 1)
	if len(logs) != 1 {
		t.Fatalf("expected exactly one security audit log per window, got %d", len(logs))
	}
	if logs[0].Action != "rate_limited" {
		t.Fatalf("action = %q, want %q", logs[0].Action, "rate_limited")
	}
	if logs[0].ResourceType != "api_request" {
		t.Fatalf("resource_type = %q, want %q", logs[0].ResourceType, "api_request")
	}
	if logs[0].UserID != userID {
		t.Fatalf("user_id = %v, want %v", logs[0].UserID, userID)
	}

	if RateLimitStopFunc != nil {
		RateLimitStopFunc()
	}
}

// The per-user limit is an anti-abuse guard: its message must be localized and
// must never read as a paywall.
func TestUserRateLimit_MessageIsLocalizedAndDoesNotMentionPlan(t *testing.T) {
	for locale, want := range map[string]string{
		"es": "Demasiadas solicitudes",
		"en": "Too many requests",
	} {
		t.Run(locale, func(t *testing.T) {
			handler := UserRateLimit(&mockPlanResolver{plan: "basic"}, time.Minute)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			}))
			defer RateLimitStopFunc()

			req := authenticatedRequest(uuid.New())
			req = req.WithContext(i18n.WithLocale(req.Context(), locale))
			for i := 0; i < PlanLimits["basic"]; i++ {
				handler.ServeHTTP(httptest.NewRecorder(), req)
			}
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			if rr.Code != http.StatusTooManyRequests {
				t.Fatalf("Expected 429, got %d", rr.Code)
			}
			body := rr.Body.String()
			if !strings.Contains(body, want) {
				t.Errorf("Expected %q in body, got %s", want, body)
			}
			for _, word := range []string{"plan", "upgrade", "actualiza"} {
				if strings.Contains(strings.ToLower(body), word) {
					t.Errorf("Rate limit message must not mention %q, got %s", word, body)
				}
			}
		})
	}
}
