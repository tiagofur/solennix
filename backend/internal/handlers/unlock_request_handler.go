package handlers

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/tiagofur/solennix-backend/internal/i18n"
	"github.com/tiagofur/solennix-backend/internal/middleware"
	"github.com/tiagofur/solennix-backend/internal/models"
	"github.com/tiagofur/solennix-backend/internal/repository"
	"github.com/tiagofur/solennix-backend/internal/services"
)

// Unlock request limits (#367).
const (
	UnlockRequestMinReasonChars = 20
	UnlockRequestMaxReasonChars = 2000
	// A blocked user can submit at most this many requests per window, on top
	// of the one-open-request rule and the per-IP route rate limit.
	UnlockRequestMaxPerWindow = 3
	UnlockRequestWindow       = 30 * 24 * time.Hour
	unlockRequestMaxNotes     = 2000
)

type unlockRequestStore interface {
	CountSince(ctx context.Context, userID uuid.UUID, since time.Time) (int, error)
	CreatePending(ctx context.Context, userID uuid.UUID, reason string) (*repository.UnlockRequest, error)
	List(ctx context.Context, status string, limit, offset int) ([]repository.AdminUnlockRequest, error)
	Review(ctx context.Context, id, adminID uuid.UUID, approve bool, notes *string) (*repository.AdminUnlockRequest, error)
}

type unlockRequestUsers interface {
	GetByID(ctx context.Context, id uuid.UUID) (*models.User, error)
}

type unlockRequestTokens interface {
	ValidateUnlockRequestToken(token string) (*services.TokenClaims, error)
}

// unlockRequestNotifier emails the review outcome. Implemented by services.EmailService.
type unlockRequestNotifier interface {
	SendUnlockRequestResultLocalized(email, userName string, approved bool, locale string) error
}

// UnlockRequestHandler lets a blocked user ask for an account review and lets
// admins approve or reject it (#367).
type UnlockRequestHandler struct {
	store    unlockRequestStore
	users    unlockRequestUsers
	tokens   unlockRequestTokens
	notifier unlockRequestNotifier
	now      func() time.Time
}

func NewUnlockRequestHandler(store unlockRequestStore, users unlockRequestUsers, tokens unlockRequestTokens, notifier unlockRequestNotifier) *UnlockRequestHandler {
	return &UnlockRequestHandler{store: store, users: users, tokens: tokens, notifier: notifier, now: time.Now}
}

func writeUnlockError(w http.ResponseWriter, r *http.Request, status int, code, key string) {
	writeJSON(w, status, map[string]string{"error": i18n.Message(r.Context(), key), "code": code})
}

type createUnlockRequestBody struct {
	Token  string `json:"token"`
	Reason string `json:"reason"`
}

// Create handles POST /api/auth/unlock-request.
// Authorized by the unlock_request_token returned on a blocked sign-in.
func (h *UnlockRequestHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body createUnlockRequestBody
	if err := decodeJSON(w, r, &body); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeUnlockError(w, r, http.StatusBadRequest, "invalid_body", "unlock_request.invalid_body")
		return
	}

	claims, err := h.tokens.ValidateUnlockRequestToken(strings.TrimSpace(body.Token))
	if err != nil {
		writeUnlockError(w, r, http.StatusUnauthorized, "invalid_token", "unlock_request.invalid_token")
		return
	}

	reason := strings.TrimSpace(body.Reason)
	if n := utf8.RuneCountInString(reason); n < UnlockRequestMinReasonChars || n > UnlockRequestMaxReasonChars {
		writeUnlockError(w, r, http.StatusBadRequest, "invalid_reason", "unlock_request.invalid_reason")
		return
	}

	user, err := h.users.GetByID(r.Context(), claims.UserID)
	if err != nil {
		if repository.IsUserNotFound(err) {
			writeUnlockError(w, r, http.StatusUnauthorized, "invalid_token", "unlock_request.invalid_token")
			return
		}
		slog.Error("unlock request: user lookup failed", "error", err, "user_id", claims.UserID)
		writeUnlockError(w, r, http.StatusInternalServerError, "internal_error", "auth.internal_server_error")
		return
	}
	if user.AccountStatus != repository.AccountStatusBlocked {
		writeUnlockError(w, r, http.StatusConflict, "account_not_blocked", "unlock_request.not_blocked")
		return
	}

	count, err := h.store.CountSince(r.Context(), user.ID, h.now().Add(-UnlockRequestWindow))
	if err != nil {
		slog.Error("unlock request: count failed", "error", err, "user_id", user.ID)
		writeUnlockError(w, r, http.StatusInternalServerError, "internal_error", "auth.internal_server_error")
		return
	}
	if count >= UnlockRequestMaxPerWindow {
		writeUnlockError(w, r, http.StatusTooManyRequests, "too_many_requests", "unlock_request.too_many")
		return
	}

	created, err := h.store.CreatePending(r.Context(), user.ID, reason)
	if errors.Is(err, repository.ErrUnlockRequestAlreadyPending) {
		writeUnlockError(w, r, http.StatusConflict, "already_pending", "unlock_request.already_pending")
		return
	}
	if err != nil {
		slog.Error("unlock request: create failed", "error", err, "user_id", user.ID)
		writeUnlockError(w, r, http.StatusInternalServerError, "internal_error", "auth.internal_server_error")
		return
	}

	middleware.LogSecurityAuditEvent(user.ID, "unlock_requested", "user", map[string]any{
		"unlock_request_id": created.ID.String(),
	}, clientIP(r), r.UserAgent())

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":         created.ID,
		"status":     created.Status,
		"created_at": created.CreatedAt,
	})
}

// List handles GET /api/admin/unlock-requests?status=pending_review&limit=50&offset=0.
func (h *UnlockRequestHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	status := q.Get("status")
	if status == "" {
		status = repository.UnlockRequestStatusPendingReview
	}
	if !repository.IsUnlockRequestStatus(status) {
		writeError(w, http.StatusBadRequest, "Invalid status")
		return
	}
	limit, offset := 50, 0
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			writeError(w, http.StatusBadRequest, "limit must be between 1 and 100")
			return
		}
		limit = n
	}
	if raw := q.Get("offset"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			writeError(w, http.StatusBadRequest, "offset must be >= 0")
			return
		}
		offset = n
	}

	items, err := h.store.List(r.Context(), status, limit, offset)
	if err != nil {
		slog.Error("admin: failed to list unlock requests", "error", err)
		writeError(w, http.StatusInternalServerError, "Failed to list unlock requests")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

type reviewUnlockRequestBody struct {
	Notes string `json:"notes"`
}

// Approve handles POST /api/admin/unlock-requests/{id}/approve.
func (h *UnlockRequestHandler) Approve(w http.ResponseWriter, r *http.Request) {
	h.review(w, r, true)
}

// Reject handles POST /api/admin/unlock-requests/{id}/reject.
func (h *UnlockRequestHandler) Reject(w http.ResponseWriter, r *http.Request) {
	h.review(w, r, false)
}

func (h *UnlockRequestHandler) review(w http.ResponseWriter, r *http.Request, approve bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid unlock request ID")
		return
	}

	var body reviewUnlockRequestBody
	if r.ContentLength != 0 {
		if err := decodeJSON(w, r, &body); err != nil {
			if isRequestBodyTooLarge(err) {
				return
			}
			writeError(w, http.StatusBadRequest, "Invalid request body")
			return
		}
	}
	var notes *string
	if trimmed := strings.TrimSpace(body.Notes); trimmed != "" {
		if utf8.RuneCountInString(trimmed) > unlockRequestMaxNotes {
			writeError(w, http.StatusBadRequest, "Notes are too long")
			return
		}
		notes = &trimmed
	}

	adminID := middleware.GetUserID(r.Context())
	reviewed, err := h.store.Review(r.Context(), id, adminID, approve, notes)
	switch {
	case errors.Is(err, repository.ErrUnlockRequestNotFound):
		writeError(w, http.StatusNotFound, "Unlock request not found")
		return
	case errors.Is(err, repository.ErrUnlockRequestNotPending):
		writeError(w, http.StatusConflict, "Unlock request was already reviewed")
		return
	case err != nil:
		slog.Error("admin: failed to review unlock request", "error", err, "unlock_request_id", id, "admin_id", adminID)
		writeError(w, http.StatusInternalServerError, "Failed to review unlock request")
		return
	}

	action := "unlock_rejected"
	if approve {
		action = "unlock_approved"
	}
	middleware.LogSecurityAuditEvent(adminID, action, "user", map[string]any{
		"target_user_id":    reviewed.UserID.String(),
		"unlock_request_id": reviewed.ID.String(),
	}, clientIP(r), r.UserAgent())

	if h.notifier != nil {
		if err := h.notifier.SendUnlockRequestResultLocalized(reviewed.UserEmail, reviewed.UserName, approve, reviewed.UserPreferredLang); err != nil {
			// The decision is saved; a failed email must not undo or hide it.
			slog.Warn("admin: unlock request decision email failed", "error", err, "unlock_request_id", id)
		}
	}

	writeJSON(w, http.StatusOK, reviewed)
}
