package middleware

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/tiagofur/solennix-backend/internal/i18n"
	"github.com/tiagofur/solennix-backend/internal/repository"
)

const (
	idempotencyKeyHeader      = "X-Idempotency-Key"
	idempotencyReplayedHeader = "Idempotency-Replayed"
	maxIdempotencyKeyLength   = 255
	maxIdempotentBodySize     = 1 << 20 // Same limit as the JSON handlers.
)

// IdempotencyStore finds the stored answer of a key; nil when it was not used.
type IdempotencyStore interface {
	Find(ctx context.Context, userID uuid.UUID, key string) (*repository.IdempotentResult, error)
}

// Idempotency answers a repeated create request with the original answer instead
// of creating the record again. Requests without X-Idempotency-Key pass through.
//
// Use it only on routes that create one record and answer 201 with it, and whose
// insert stores the result (repository.SaveIdempotentResultTx). That write, in the
// same transaction as the record, is what guarantees a single record; this
// middleware only reads it. It needs Auth to run first.
func Idempotency(store IdempotencyStore) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := r.Header.Get(idempotencyKeyHeader)
			if key == "" {
				next.ServeHTTP(w, r)
				return
			}
			if !validIdempotencyKey(key) {
				writeAuthError(w, http.StatusBadRequest, i18n.Message(r.Context(), "idempotency.invalid_key"))
				return
			}

			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxIdempotentBodySize))
			if err != nil {
				var tooLarge *http.MaxBytesError
				if errors.As(err, &tooLarge) {
					writeAuthError(w, http.StatusRequestEntityTooLarge, "Request body too large")
					return
				}
				writeAuthError(w, http.StatusBadRequest, i18n.Message(r.Context(), "common.invalid_request_body"))
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))

			claim := repository.IdempotencyClaim{
				UserID:      GetUserID(r.Context()),
				Key:         key,
				RequestHash: hashIdempotentRequest(r, body),
			}
			if answerFromStore(r.Context(), w, store, claim) {
				return
			}

			buffered := &bufferedResponse{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(buffered, r.WithContext(repository.WithIdempotencyClaim(r.Context(), claim)))

			// The request can fail because a copy of it created the record in the
			// meantime. The request context may have expired while waiting for it.
			if buffered.status >= http.StatusMultipleChoices {
				ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
				defer cancel()
				if answerFromStore(ctx, w, store, claim) {
					return
				}
			}
			buffered.flush()
		})
	}
}

// answerFromStore writes the answer when the key was already used, or when that
// cannot be known. It reports whether it wrote one.
func answerFromStore(ctx context.Context, w http.ResponseWriter, store IdempotencyStore, claim repository.IdempotencyClaim) bool {
	stored, err := store.Find(ctx, claim.UserID, claim.Key)
	if err != nil {
		slog.Error("Failed to read idempotency key", "error", err, "user_id", claim.UserID)
		// A 5xx keeps the change in the apps' queues; a 4xx would discard it.
		writeAuthError(w, http.StatusServiceUnavailable, i18n.Message(ctx, "auth.service_unavailable"))
		return true
	}
	if stored == nil {
		return false
	}
	if !bytes.Equal(stored.RequestHash, claim.RequestHash) {
		writeAuthError(w, http.StatusUnprocessableEntity, i18n.Message(ctx, "idempotency.key_reused"))
		return true
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set(idempotencyReplayedHeader, "true")
	w.WriteHeader(http.StatusCreated)
	_, _ = io.WriteString(w, stored.ResponseBody)
	return true
}

func validIdempotencyKey(key string) bool {
	if len(key) > maxIdempotencyKeyLength {
		return false
	}
	return !strings.ContainsFunc(key, func(c rune) bool { return c < '!' || c > '~' })
}

// hashIdempotentRequest identifies what the request asks for. Two JSON bodies that
// differ only in spaces or field order are the same request, and so are /api and /api/v1.
func hashIdempotentRequest(r *http.Request, body []byte) []byte {
	if json.Valid(body) {
		decoder := json.NewDecoder(bytes.NewReader(body))
		decoder.UseNumber()
		var value any
		if err := decoder.Decode(&value); err == nil {
			if canonical, err := json.Marshal(value); err == nil {
				body = canonical
			}
		}
	}
	hash := sha256.New()
	_, _ = io.WriteString(hash, r.Method+" "+strings.Trim(trimAPIBasePrefix(r.URL.Path), "/")+"\n")
	_, _ = hash.Write(body)
	return hash.Sum(nil)
}

// bufferedResponse holds the status and body back until flush.
type bufferedResponse struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (b *bufferedResponse) WriteHeader(status int)      { b.status = status }
func (b *bufferedResponse) Write(p []byte) (int, error) { return b.body.Write(p) }

func (b *bufferedResponse) flush() {
	b.ResponseWriter.WriteHeader(b.status)
	_, _ = b.ResponseWriter.Write(b.body.Bytes())
}
