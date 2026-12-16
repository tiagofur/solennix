package handlers

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/tiagofur/solennix-backend/internal/services"
)

// LifecycleUnsubscriber turns lifecycle (onboarding / re-engagement) emails
// off for a user. Implemented by services.LifecycleEmailService.
type LifecycleUnsubscriber interface {
	UnsubscribeLifecycle(ctx context.Context, userID uuid.UUID) error
}

// EmailUnsubscribeHandler serves the one-click unsubscribe link carried by
// lifecycle emails. Public: the HMAC token (see
// services.LifecycleUnsubscribeToken) proves the link came from our email.
type EmailUnsubscribeHandler struct {
	unsubscriber LifecycleUnsubscriber
	secret       string
}

func NewEmailUnsubscribeHandler(unsubscriber LifecycleUnsubscriber, secret string) *EmailUnsubscribeHandler {
	return &EmailUnsubscribeHandler{unsubscriber: unsubscriber, secret: secret}
}

type emailUnsubscribeRequest struct {
	UserID string `json:"u"`
	Token  string `json:"t"`
}

// Unsubscribe handles POST /api/v1/public/email/unsubscribe.
// Body: {"u": "<user uuid>", "t": "<token>"}. Idempotent.
func (h *EmailUnsubscribeHandler) Unsubscribe(w http.ResponseWriter, r *http.Request) {
	var req emailUnsubscribeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		if !isRequestBodyTooLarge(err) {
			writeError(w, http.StatusBadRequest, "Invalid request body")
		}
		return
	}
	userID, err := uuid.Parse(req.UserID)
	if err != nil || req.Token == "" || !services.VerifyLifecycleUnsubscribeToken(h.secret, userID, req.Token) {
		writeError(w, http.StatusBadRequest, "Invalid unsubscribe link")
		return
	}
	if err := h.unsubscriber.UnsubscribeLifecycle(r.Context(), userID); err != nil {
		slog.Error("Failed to unsubscribe lifecycle emails", "user_id", userID, "error", err)
		writeError(w, http.StatusInternalServerError, "Failed to update email preferences")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"unsubscribed": true})
}
