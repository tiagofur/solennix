package handlers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/tiagofur/solennix-backend/internal/middleware"
	"github.com/tiagofur/solennix-backend/internal/models"
)

// EventPublicLinkRepository defines the operations needed for event public
// (client-facing) links. Matches repository.EventPublicLinkRepo.
type EventPublicLinkRepository interface {
	Create(ctx context.Context, link *models.EventPublicLink) error
	GetActiveByEventID(ctx context.Context, eventID, userID uuid.UUID) (*models.EventPublicLink, error)
	GetByToken(ctx context.Context, token string) (*models.EventPublicLink, error)
	Revoke(ctx context.Context, eventID, userID uuid.UUID) error
}

// EventPublicLinkHandler serves the authenticated CRUD endpoints that
// organizers use to manage the share link, plus the public read-only
// portal that the end client sees (PRD/12 feature A).
type EventPublicLinkHandler struct {
	linkRepo    EventPublicLinkRepository
	eventRepo   FullEventRepository
	clientRepo  ClientRepository
	userRepo    FullUserRepository
	paymentRepo FullPaymentRepository
	frontendURL string

	// Optional portal-view tracking (retention): when set, every successful
	// portal load is counted and the organizer is told their client opened it.
	viewRecorder PortalViewRecorder
	viewNotifier PortalViewNotifier
}

// PortalViewRecorder counts client-portal views and decides (atomically,
// throttled) whether the organizer should be notified. Matches
// repository.EventPublicLinkRepo.RecordView.
type PortalViewRecorder interface {
	RecordView(ctx context.Context, linkID, userID uuid.UUID, grace, throttle time.Duration) (bool, error)
}

// PortalViewNotifier tells the organizer that their client opened the portal.
// Implemented by services.NotificationService.
type PortalViewNotifier interface {
	NotifyPortalViewed(ctx context.Context, organizerID uuid.UUID, event models.Event, clientName string) error
}

const (
	// portalViewGrace ignores views right after the link is created: that is
	// almost always the organizer previewing the link before sharing it.
	portalViewGrace = 2 * time.Minute
	// portalViewThrottle caps organizer notifications to one per link per day.
	portalViewThrottle = 24 * time.Hour
	portalViewTimeout  = 15 * time.Second
)

// NewEventPublicLinkHandler assembles the handler with all repositories it
// needs. The public endpoint joins across events / clients / users /
// payments, so every one of those is an input.
func NewEventPublicLinkHandler(
	linkRepo EventPublicLinkRepository,
	eventRepo FullEventRepository,
	clientRepo ClientRepository,
	userRepo FullUserRepository,
	paymentRepo FullPaymentRepository,
	frontendURL string,
) *EventPublicLinkHandler {
	return &EventPublicLinkHandler{
		linkRepo:    linkRepo,
		eventRepo:   eventRepo,
		clientRepo:  clientRepo,
		userRepo:    userRepo,
		paymentRepo: paymentRepo,
		frontendURL: frontendURL,
	}
}

// WithPortalViewTracking enables client-portal view counting and organizer
// notifications. Either argument may be nil to disable that half.
func (h *EventPublicLinkHandler) WithPortalViewTracking(recorder PortalViewRecorder, notifier PortalViewNotifier) *EventPublicLinkHandler {
	h.viewRecorder = recorder
	h.viewNotifier = notifier
	return h
}

// trackPortalView records the view and, when due, notifies the organizer. It
// runs detached from the request so the client never waits on push/email.
func (h *EventPublicLinkHandler) trackPortalView(link *models.EventPublicLink, event models.Event, clientName string) {
	defer func() {
		if rec := recover(); rec != nil {
			slog.Error("panic while tracking portal view", "panic", rec, "event_id", link.EventID)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), portalViewTimeout)
	defer cancel()

	notify, err := h.viewRecorder.RecordView(ctx, link.ID, link.UserID, portalViewGrace, portalViewThrottle)
	if err != nil {
		slog.Error("Failed to record portal view", "error", err, "event_id", link.EventID)
		return
	}
	if !notify || h.viewNotifier == nil {
		return
	}
	if err := h.viewNotifier.NotifyPortalViewed(ctx, link.UserID, event, clientName); err != nil {
		slog.Error("Failed to notify organizer of portal view", "error", err, "event_id", link.EventID)
	}
}

// --- Authenticated endpoints (scoped under /api/events/{id}/public-link) ---

// CreateOrRotate creates a new active public link for the event, revoking
// any previously active one. Idempotent-ish: repeated calls rotate the
// token (and therefore invalidate any URL already shared with the client).
//
// POST /api/events/{id}/public-link
// Body (optional): {"ttl_days": int?}  — null / absent = never expires.
func (h *EventPublicLinkHandler) CreateOrRotate(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	eventID, ok := h.parseEventID(w, r)
	if !ok {
		return
	}

	// Confirm the event belongs to the organizer before creating a share
	// link. Without this guard, POST /api/events/{any-id}/public-link
	// could leak across tenants.
	if _, err := h.eventRepo.GetByID(r.Context(), eventID, userID); err != nil {
		writeError(w, http.StatusNotFound, "Event not found")
		return
	}

	var req struct {
		TTLDays *int `json:"ttl_days"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		// Body is optional — empty or invalid JSON keeps default TTL.
	}

	var expiresAt *time.Time
	if req.TTLDays != nil {
		if *req.TTLDays < 1 || *req.TTLDays > 730 {
			writeError(w, http.StatusBadRequest, "ttl_days must be between 1 and 730")
			return
		}
		exp := time.Now().UTC().Add(time.Duration(*req.TTLDays) * 24 * time.Hour)
		expiresAt = &exp
	}

	token, err := generateFormToken() // reuse the existing 256-bit hex helper
	if err != nil {
		slog.Error("Failed to generate public link token", "error", err)
		writeError(w, http.StatusInternalServerError, "Failed to generate link")
		return
	}

	link := &models.EventPublicLink{
		EventID:   eventID,
		UserID:    userID,
		Token:     token,
		ExpiresAt: expiresAt,
	}
	if err := h.linkRepo.Create(r.Context(), link); err != nil {
		slog.Error("Failed to create event public link", "error", err)
		writeError(w, http.StatusInternalServerError, "Failed to create public link")
		return
	}

	link.URL = h.buildClientPortalURL(link.Token)
	writeJSON(w, http.StatusCreated, link)
}

// GetActive returns the currently active link for the event, if any.
//
// GET /api/events/{id}/public-link
func (h *EventPublicLinkHandler) GetActive(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	eventID, ok := h.parseEventID(w, r)
	if !ok {
		return
	}

	link, err := h.linkRepo.GetActiveByEventID(r.Context(), eventID, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "No active public link for this event")
			return
		}
		slog.Error("Failed to get active event public link", "error", err)
		writeError(w, http.StatusInternalServerError, "Failed to get public link")
		return
	}

	link.URL = h.buildClientPortalURL(link.Token)
	writeJSON(w, http.StatusOK, link)
}

// Revoke marks the active link for the event as revoked. The already-
// issued URL stops working immediately.
//
// DELETE /api/events/{id}/public-link
func (h *EventPublicLinkHandler) Revoke(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	eventID, ok := h.parseEventID(w, r)
	if !ok {
		return
	}

	if err := h.linkRepo.Revoke(r.Context(), eventID, userID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "No active public link to revoke")
			return
		}
		slog.Error("Failed to revoke event public link", "error", err)
		writeError(w, http.StatusInternalServerError, "Failed to revoke public link")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// --- Public endpoint (no auth) ---

// PublicEventView is the curated read-only shape that the client sees.
// Intentionally lean: zero internal notes, zero margin data, zero other
// events. Everything here is explicitly opt-in; the organizer-side
// "visibleToClient" per-field toggles from PRD/12 will land in a later
// iteration — for v1 we return the safe default subset.
type PublicEventView struct {
	PortalTier   string                   `json:"portal_tier"` // "free" | "pro"
	Capabilities PublicPortalCapabilities `json:"capabilities"`
	Event        PublicEventDetails       `json:"event"`
	Organizer    PublicOrganizerBrand     `json:"organizer"`
	Client       PublicClientInfo         `json:"client"`
	Payment      PublicPaymentSummary     `json:"payment"`
	Milestones   []PublicPortalMilestone  `json:"milestones,omitempty"`
}

type PublicPortalCapabilities struct {
	CanSubmitPayment         bool `json:"can_submit_payment"`
	CanViewSubmissionHistory bool `json:"can_view_submission_history"`
	CanViewRichEventDetails  bool `json:"can_view_rich_event_details"`
	CanViewMilestones        bool `json:"can_view_milestones"`
	CanDownloadReceiptFiles  bool `json:"can_download_receipt_files"`
}

type PublicPortalMilestone struct {
	Label     string `json:"label"`
	Date      string `json:"date,omitempty"`
	Status    string `json:"status,omitempty"`
	Highlight bool   `json:"highlight,omitempty"`
}

type PublicEventDetails struct {
	ID          uuid.UUID `json:"id"`
	ServiceType string    `json:"service_type"`
	EventDate   string    `json:"event_date"`
	StartTime   *string   `json:"start_time,omitempty"`
	EndTime     *string   `json:"end_time,omitempty"`
	Location    *string   `json:"location,omitempty"`
	City        *string   `json:"city,omitempty"`
	NumPeople   int       `json:"num_people"`
	Status      string    `json:"status"`
}

type PublicOrganizerBrand struct {
	BusinessName *string `json:"business_name,omitempty"`
	LogoURL      *string `json:"logo_url,omitempty"`
	BrandColor   *string `json:"brand_color,omitempty"`
}

type PublicClientInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// PublicPaymentSummary shows the client what they owe in aggregate form.
// We do NOT list individual payments in the MVP — just totals — to avoid
// leaking the organizer's cash-flow pattern while still answering the
// "how much do I still owe?" question.
type PublicPaymentSummary struct {
	Total     float64 `json:"total"`
	Paid      float64 `json:"paid"`
	Remaining float64 `json:"remaining"`
	Currency  string  `json:"currency"`
}

// GetPortalData serves the read-only client portal. No auth — the token
// is the proof of access. Responds 404 for unknown tokens and 410 Gone
// for tokens that have been revoked or expired, so the web client can
// distinguish "wrong URL" from "link was disabled by the organizer".
//
// Returns shape-based response:
//   - Gratis: basic event + organizer brand + client name + payment total
//   - Pro/Business: full response including all event details, client info, payment breakdown
//
// GET /api/public/events/{token}
func (h *EventPublicLinkHandler) GetPortalData(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	if token == "" {
		writeError(w, http.StatusBadRequest, "Token is required")
		return
	}

	var safeToken string
	if len(token) > 6 {
		safeToken = token[:6] + "..."
	} else {
		safeToken = token
	}
	slog.Info("Public portal request received", "token_preview", safeToken)

	link, err := h.linkRepo.GetByToken(r.Context(), token)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "Link not found")
			return
		}
		slog.Error("Failed to look up public link", "error", err, "token_preview", safeToken)
		writeError(w, http.StatusInternalServerError, "Failed to load portal")
		return
	}

	slog.Info("Public portal token verified", "event_id", link.EventID, "user_id", link.UserID, "status", link.Status)

	// Distinguish revoked/expired from active so the client UI can render
	// a "this link was disabled" message instead of a generic 404.
	if link.Status != "active" {
		writeError(w, http.StatusGone, "This link is no longer active")
		return
	}
	if link.ExpiresAt != nil && time.Now().After(*link.ExpiresAt) {
		writeError(w, http.StatusGone, "This link has expired")
		return
	}

	event, err := h.eventRepo.GetByID(r.Context(), link.EventID, link.UserID)
	if err != nil {
		// Event was deleted while the link was still active — revoke the
		// orphan defensively and respond as gone. Ignore the revoke error
		// if any; the primary response to the client is what matters.
		_ = h.linkRepo.Revoke(r.Context(), link.EventID, link.UserID)
		writeError(w, http.StatusGone, "The event for this link no longer exists")
		return
	}

	organizer, err := h.userRepo.GetByID(r.Context(), link.UserID)
	if err != nil {
		slog.Error("Failed to load organizer for public portal", "error", err, "user_id", link.UserID)
		writeError(w, http.StatusInternalServerError, "Failed to load organizer")
		return
	}

	// Check if plan is still active (gratis is always active, paid plans check expiry)
	planActive := h.isPlanActive(organizer)

	var clientName string
	if event.ClientID != uuid.Nil {
		client, err := h.clientRepo.GetByID(r.Context(), event.ClientID, link.UserID)
		if err == nil && client != nil {
			clientName = client.Name
		}
	}

	// Aggregate payments — we expose totals only, not individual records.
	payments, err := h.paymentRepo.GetByEventID(r.Context(), link.UserID, link.EventID)
	if err != nil {
		slog.Error("Failed to load payments for public portal", "error", err, "event_id", link.EventID)
		// Non-fatal — fall back to Paid = 0 rather than blocking the whole portal.
		payments = nil
	}
	var paid float64
	for _, p := range payments {
		paid += p.Amount
	}
	remaining := event.TotalAmount - paid
	if remaining < 0 {
		remaining = 0
	}

	// Build response based on plan tier
	view := h.buildPublicEventView(organizer, planActive, event, clientName, paid, remaining)
	writeJSON(w, http.StatusOK, view)

	if h.viewRecorder != nil {
		go h.trackPortalView(link, *event, clientName)
	}
}

// --- helpers ---

func (h *EventPublicLinkHandler) parseEventID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	eventID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid event id")
		return uuid.Nil, false
	}
	return eventID, true
}

func (h *EventPublicLinkHandler) buildClientPortalURL(token string) string {
	return fmt.Sprintf("%s/client/%s", strings.TrimRight(h.frontendURL, "/"), token)
}

func firstTenChars(s string) string {
	if len(s) < 10 {
		return s
	}
	return s[:10]
}

// isPlanActive checks if the organizer's subscription plan is currently active.
// Gratis plans are always active; paid plans check expiry date.
func (h *EventPublicLinkHandler) isPlanActive(organizer *models.User) bool {
	if normalizePlan(organizer.Plan) == "basic" {
		return true
	}
	if organizer.PlanExpiresAt == nil {
		return true // No expiry set, plan is active
	}
	return time.Now().Before(*organizer.PlanExpiresAt)
}

// buildPublicEventView constructs the PublicEventView response based on plan tier.
// Free (gratis or expired): keeps essential self-service (payment summary, submit, history)
// while redacting rich operational details.
// Pro/Business: full branded response with rich details and milestones.
func (h *EventPublicLinkHandler) buildPublicEventView(
	organizer *models.User,
	planActive bool,
	event *models.Event,
	clientName string,
	paid float64,
	remaining float64,
) PublicEventView {
	currency := "MXN"

	// Free (gratis or expired plan): keep payment essentials, redact rich operational fields.
	if normalizePlan(organizer.Plan) == "basic" || !planActive {
		return PublicEventView{
			PortalTier: "free",
			Capabilities: PublicPortalCapabilities{
				CanSubmitPayment:         true,
				CanViewSubmissionHistory: true,
				CanViewRichEventDetails:  false,
				CanViewMilestones:        false,
				CanDownloadReceiptFiles:  false,
			},
			Event: PublicEventDetails{
				ID:        event.ID,
				EventDate: firstTenChars(event.EventDate),
				Status:    event.Status,
				// Redact: ServiceType, StartTime, EndTime, Location, City, NumPeople
			},
			Organizer: PublicOrganizerBrand{},
			Client: PublicClientInfo{
				ID:   event.ClientID.String(),
				Name: clientName,
			},
			Payment: PublicPaymentSummary{
				Total:     event.TotalAmount,
				Paid:      paid,
				Remaining: remaining,
				Currency:  currency,
			},
		}
	}

	// Pro/Business: full shape
	return PublicEventView{
		PortalTier: "pro",
		Capabilities: PublicPortalCapabilities{
			CanSubmitPayment:         true,
			CanViewSubmissionHistory: true,
			CanViewRichEventDetails:  true,
			CanViewMilestones:        true,
			CanDownloadReceiptFiles:  false,
		},
		Event: PublicEventDetails{
			ID:          event.ID,
			ServiceType: event.ServiceType,
			EventDate:   firstTenChars(event.EventDate),
			StartTime:   event.StartTime,
			EndTime:     event.EndTime,
			Location:    event.Location,
			City:        event.City,
			NumPeople:   event.NumPeople,
			Status:      event.Status,
		},
		Organizer: PublicOrganizerBrand{
			BusinessName: organizer.BusinessName,
			LogoURL:      organizer.LogoURL,
			BrandColor:   organizer.BrandColor,
		},
		Client: PublicClientInfo{
			ID:   event.ClientID.String(),
			Name: clientName,
		},
		Payment: PublicPaymentSummary{
			Total:     event.TotalAmount,
			Paid:      paid,
			Remaining: remaining,
			Currency:  currency,
		},
		Milestones: []PublicPortalMilestone{
			{Label: "Confirmación de fecha", Status: "confirmed", Highlight: true},
			{Label: "Evento", Date: firstTenChars(event.EventDate), Status: event.Status, Highlight: true},
		},
	}
}
