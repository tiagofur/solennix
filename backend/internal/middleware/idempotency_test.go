package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/tiagofur/solennix-backend/internal/repository"
)

type findFunc func(ctx context.Context) (*repository.IdempotentResult, error)

func (f findFunc) Find(ctx context.Context, _ uuid.UUID, _ string) (*repository.IdempotentResult, error) {
	return f(ctx)
}

func runIdempotency(ctx context.Context, store IdempotencyStore, key, body string, next http.HandlerFunc) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/v1/clients", strings.NewReader(body))
	req.Header.Set("X-Idempotency-Key", key)
	rr := httptest.NewRecorder()
	Idempotency(store)(next).ServeHTTP(rr, req)
	return rr
}

// The apps discard a queued change after a 4xx, so not knowing whether the record
// exists must be a 5xx, and nothing may be created.
func TestIdempotency_StoreFailureIsRetryable(t *testing.T) {
	store := findFunc(func(context.Context) (*repository.IdempotentResult, error) { return nil, errors.New("db down") })
	rr := runIdempotency(context.Background(), store, "k", `{}`, func(http.ResponseWriter, *http.Request) {
		t.Error("the handler ran")
	})
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rr.Code)
	}
}

// A copy that fails because the original finished meanwhile answers like the
// original, even if its own context expired while waiting.
func TestIdempotency_FailureCausedByTheOriginalIsReplayed(t *testing.T) {
	var saved *repository.IdempotentResult
	store := findFunc(func(ctx context.Context) (*repository.IdempotentResult, error) { return saved, ctx.Err() })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rr := runIdempotency(ctx, store, "k", `{}`, func(w http.ResponseWriter, r *http.Request) {
		saved = &repository.IdempotentResult{RequestHash: hashIdempotentRequest(r, []byte(`{}`)), ResponseBody: "original"}
		cancel()
		writeAuthError(w, http.StatusForbidden, "plan limit")
	})
	if rr.Code != http.StatusCreated || rr.Body.String() != "original" {
		t.Fatalf("got %d %q, want the original answer", rr.Code, rr.Body.String())
	}
}

func TestIdempotency_RejectsInvalidRequests(t *testing.T) {
	store := findFunc(func(context.Context) (*repository.IdempotentResult, error) { return nil, nil })
	tests := []struct {
		name, key, body string
		want            int
	}{
		{"longest key", strings.Repeat("k", 255), `{}`, http.StatusOK},
		{"key too long", strings.Repeat("k", 256), `{}`, http.StatusBadRequest},
		{"key with spaces", "a b", `{}`, http.StatusBadRequest},
		{"key not ASCII", "ñ", `{}`, http.StatusBadRequest},
		{"body too large", "k", strings.Repeat(" ", 1<<20+1), http.StatusRequestEntityTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rr := runIdempotency(context.Background(), store, tt.key, tt.body, func(http.ResponseWriter, *http.Request) {})
			if rr.Code != tt.want {
				t.Fatalf("status = %d, want %d", rr.Code, tt.want)
			}
		})
	}
}
