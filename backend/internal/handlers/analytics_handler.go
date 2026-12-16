package handlers

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/tiagofur/solennix-backend/internal/middleware"
	"github.com/tiagofur/solennix-backend/internal/repository"
)

// analyticsStore records product events and builds the activation report.
// Implemented by repository.AnalyticsRepo.
type analyticsStore interface {
	RecordProductEvent(ctx context.Context, userID uuid.UUID, name, platform string) error
	GetActivationReport(ctx context.Context, weeks int, now time.Time) (*repository.ActivationReport, error)
}

// AnalyticsHandler serves first-party activation analytics: a product-event
// beacon for client-only actions and the admin activation report.
type AnalyticsHandler struct {
	store analyticsStore
	now   func() time.Time
}

func NewAnalyticsHandler(store analyticsStore) *AnalyticsHandler {
	return &AnalyticsHandler{store: store, now: time.Now}
}

type recordProductEventRequest struct {
	Name string `json:"name"`
}

// RecordEvent handles POST /api/analytics/events — always 204.
// Unknown names are ignored so a newer client never breaks on an older server
// and a failed beacon never surfaces to the user.
func (h *AnalyticsHandler) RecordEvent(w http.ResponseWriter, r *http.Request) {
	var req recordProductEventRequest
	if r.Body != nil {
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req)
	}
	name := strings.TrimSpace(req.Name)
	if repository.IsProductEventName(name) {
		userID := middleware.GetUserID(r.Context())
		if err := h.store.RecordProductEvent(r.Context(), userID, name, middleware.ParsePlatform(r)); err != nil {
			slog.Warn("analytics: failed to record product event", "name", name, "error", err)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// GetActivation handles GET /api/admin/analytics/activation?weeks=8.
func (h *AnalyticsHandler) GetActivation(w http.ResponseWriter, r *http.Request) {
	weeks := 8
	if raw := r.URL.Query().Get("weeks"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > repository.MaxActivationCohortWeeks {
			writeError(w, http.StatusBadRequest, "weeks must be between 1 and 12")
			return
		}
		weeks = n
	}
	report, err := h.store.GetActivationReport(r.Context(), weeks, h.now())
	if err != nil {
		slog.Error("admin: failed to build activation report", "error", err)
		writeError(w, http.StatusInternalServerError, "Failed to build activation report")
		return
	}
	writeJSON(w, http.StatusOK, report)
}
