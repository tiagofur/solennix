package handlers

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tiagofur/solennix-backend/internal/bizday"
	"github.com/tiagofur/solennix-backend/internal/financial"
	"github.com/tiagofur/solennix-backend/internal/i18n"
	"github.com/tiagofur/solennix-backend/internal/middleware"
	"github.com/tiagofur/solennix-backend/internal/models"
	"github.com/tiagofur/solennix-backend/internal/pdf"
	"github.com/tiagofur/solennix-backend/internal/planlimit"
	"github.com/tiagofur/solennix-backend/internal/repository"
	"github.com/tiagofur/solennix-backend/internal/services"
)

// NotificationSender is an optional interface for sending push notifications.
// When nil, notifications are silently skipped (e.g., in tests).
type NotificationSender interface {
	SendPaymentReceived(ctx context.Context, userID uuid.UUID, eventID uuid.UUID, amount float64) error
	SendEventConfirmed(ctx context.Context, userID uuid.UUID, event models.Event) error
}

type CRUDHandler struct {
	clientRepo      ClientRepository
	eventRepo       FullEventRepository
	productRepo     ProductRepository
	inventoryRepo   InventoryRepository
	paymentRepo     FullPaymentRepository
	userRepo        FullUserRepository
	unavailRepo     UnavailableDateRepository
	pool            *pgxpool.Pool          // optional; required for transactional payment ops
	staffTeamRepo   StaffTeamRepository    // optional, may be nil (Ola 3)
	notifier        NotificationSender     // optional, may be nil
	emailService    *services.EmailService // optional, may be nil
	liveActivitySvc LiveActivityNotifier   // optional, may be nil
	eventTZ         *time.Location         // organizer timezone for Live Activity scheduling (APP_TIMEZONE)
}

// LiveActivityNotifier is the subset of services.LiveActivityService the handler needs.
// Defined here to keep the handler decoupled from the concrete service.
type LiveActivityNotifier interface {
	PushUpdate(ctx context.Context, eventID uuid.UUID, state services.LiveActivityContentState) error
}

func NewCRUDHandler(
	clientRepo ClientRepository,
	eventRepo FullEventRepository,
	productRepo ProductRepository,
	inventoryRepo InventoryRepository,
	paymentRepo FullPaymentRepository,
	userRepo FullUserRepository,
	unavailRepo UnavailableDateRepository,
) *CRUDHandler {
	return &CRUDHandler{
		clientRepo:    clientRepo,
		eventRepo:     eventRepo,
		productRepo:   productRepo,
		inventoryRepo: inventoryRepo,
		paymentRepo:   paymentRepo,
		userRepo:      userRepo,
		unavailRepo:   unavailRepo,
	}
}

// SetPool configures the pgxpool needed for transactional payment operations
// (CreatePayment, UpdatePayment, DeletePayment). When nil, those handlers fall
// back to non-transactional behaviour (backward-compatible with tests).
func (h *CRUDHandler) SetPool(p *pgxpool.Pool) {
	h.pool = p
}

// SetNotifier configures an optional push notification sender.
func (h *CRUDHandler) SetNotifier(n NotificationSender) {
	h.notifier = n
}

// SetEmailService configures an optional email service.
func (h *CRUDHandler) SetEmailService(e *services.EmailService) {
	h.emailService = e
}

// SetLiveActivityNotifier configures an optional Live Activity push notifier.
func (h *CRUDHandler) SetLiveActivityNotifier(s LiveActivityNotifier) {
	h.liveActivitySvc = s
}

// SetEventTimezone configures the timezone used to parse event start times for
// Live Activity push scheduling. Falls back to UTC when unset.
func (h *CRUDHandler) SetEventTimezone(loc *time.Location) {
	h.eventTZ = loc
}

// SetStaffTeamRepo configures an optional staff team repository used to verify
// tenant ownership of `staff_team_id` on product Create/Update (Ola 3).
// When nil, products accept any staff_team_id the client sends — rely on the
// FK constraint alone. Prefer wiring this in production.
func (h *CRUDHandler) SetStaffTeamRepo(s StaffTeamRepository) {
	h.staffTeamRepo = s
}

func writeCRUDI18nError(w http.ResponseWriter, r *http.Request, status int, key string, args ...any) {
	writeError(w, status, i18n.Message(r.Context(), key, args...))
}

// ===================
// CLIENTS
// ===================

var clientSortAllowlist = map[string]string{
	"name":         "name",
	"created_at":   "created_at",
	"total_events": "total_events",
	"total_spent":  "total_spent",
}

func (h *CRUDHandler) ListClients(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())

	params := parsePaginationParams(r, clientSortAllowlist, "name")
	if params != nil {
		offset := (params.Page - 1) * params.Limit
		search := r.URL.Query().Get("search")
		if search == "" {
			search = r.URL.Query().Get("q")
		}
		clients, total, err := h.clientRepo.GetAllPaginated(r.Context(), userID, offset, params.Limit, params.Sort, params.Order, search)
		if err != nil {
			writeCRUDI18nError(w, r, http.StatusInternalServerError, "crud.fetch_clients_failed")
			return
		}
		if clients == nil {
			clients = []models.Client{}
		}
		writePaginatedJSON(w, http.StatusOK, clients, total, params)
		return
	}

	clients, err := h.clientRepo.GetAll(r.Context(), userID)
	if err != nil {
		writeCRUDI18nError(w, r, http.StatusInternalServerError, "crud.fetch_clients_failed")
		return
	}
	writeJSON(w, http.StatusOK, clients)
}

func (h *CRUDHandler) GetClient(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeCRUDI18nError(w, r, http.StatusBadRequest, "crud.invalid_client_id")
		return
	}
	client, err := h.clientRepo.GetByID(r.Context(), id, userID)
	if err != nil {
		writeRecordI18nError(w, r, err, "crud.client_not_found", "crud.fetch_client_failed")
		return
	}
	writeJSON(w, http.StatusOK, client)
}

func (h *CRUDHandler) CreateClient(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	var client models.Client
	if err := decodeJSON(w, r, &client); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeCRUDI18nError(w, r, http.StatusBadRequest, "common.invalid_request_body")
		return
	}

	// Validate business rules
	if err := ValidateClient(&client); err != nil {
		writeError(w, http.StatusBadRequest, validationErrorMessage(r.Context(), err))
		return
	}

	// Check limits
	user, err := h.userRepo.GetByID(r.Context(), userID)
	if err != nil {
		writeCRUDI18nError(w, r, http.StatusInternalServerError, "crud.fetch_user_limits_failed")
		return
	}

	client.UserID = userID

	if normalizePlan(user.Plan) == "basic" {
		limit := planlimit.BasicClientLimit
		countSQL := planlimit.ClientCountSQL
		err := withPlanLimit(r.Context(), h.pool, userID, planlimit.ResourceClients, limit, countSQL,
			func(ctx context.Context, tx pgx.Tx) error {
				if err := tx.QueryRow(ctx,
					`INSERT INTO clients (user_id, name, phone, email, address, city, notes, photo_url)
					VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
					RETURNING id, total_events, total_spent, created_at, updated_at`,
					client.UserID, client.Name, client.Phone, client.Email,
					client.Address, client.City, client.Notes, client.PhotoURL,
				).Scan(&client.ID, &client.TotalEvents, &client.TotalSpent, &client.CreatedAt, &client.UpdatedAt); err != nil {
					return err
				}
				return repository.SaveIdempotentResultTx(ctx, tx, &client)
			},
		)
		if err == errPoolNil {
			// Fallback: pool not available (unit tests with mocks).
			count, cErr := h.clientRepo.CountByUserID(r.Context(), userID)
			if cErr != nil {
				writeCRUDI18nError(w, r, http.StatusInternalServerError, "crud.verify_client_limits_failed")
				return
			}
			if count >= limit {
				writePlanLimitError(w, r, "clients", count, limit)
				return
			}
			if cErr := h.clientRepo.Create(r.Context(), &client); cErr != nil {
				writeCRUDI18nError(w, r, http.StatusInternalServerError, "crud.create_client_failed")
				return
			}
		} else if errors.Is(err, ErrPlanLimitReached) {
			writePlanLimitError(w, r, "clients", limit, limit)
			return
		} else if err != nil {
			writeCRUDI18nError(w, r, http.StatusInternalServerError, "crud.create_client_failed")
			return
		}
	} else {
		if err := h.clientRepo.Create(r.Context(), &client); err != nil {
			writeCRUDI18nError(w, r, http.StatusInternalServerError, "crud.create_client_failed")
			return
		}
	}

	writeJSON(w, http.StatusCreated, client)
}

func (h *CRUDHandler) UpdateClient(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeCRUDI18nError(w, r, http.StatusBadRequest, "crud.invalid_client_id")
		return
	}
	var client models.Client
	if err := decodeJSON(w, r, &client); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeCRUDI18nError(w, r, http.StatusBadRequest, "common.invalid_request_body")
		return
	}

	// Validate business rules
	if err := ValidateClient(&client); err != nil {
		writeError(w, http.StatusBadRequest, validationErrorMessage(r.Context(), err))
		return
	}

	client.ID = id
	client.UserID = userID
	if err := h.clientRepo.Update(r.Context(), &client); err != nil {
		writeRecordI18nError(w, r, err, "crud.client_not_found", "crud.update_client_failed")
		return
	}
	writeJSON(w, http.StatusOK, client)
}

func (h *CRUDHandler) DeleteClient(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeCRUDI18nError(w, r, http.StatusBadRequest, "crud.invalid_client_id")
		return
	}
	if err := h.clientRepo.Delete(r.Context(), id, userID); err != nil {
		writeRecordI18nError(w, r, err, "crud.client_not_found", "crud.delete_client_failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ===================
// EVENTS
// ===================

// eventSortUpcoming is not a column: it lists today's and future events first
// and has no direction, so ListEvents routes it to its own query.
const eventSortUpcoming = "upcoming"

var eventSortAllowlist = map[string]string{
	eventSortUpcoming: eventSortUpcoming,
	"event_date":      "e.event_date",
	"created_at":      "e.created_at",
	"total_amount":    "e.total_amount",
	"status":          "e.status",
	"num_people":      "e.num_people",
}

func (h *CRUDHandler) ListEvents(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	start := r.URL.Query().Get("start")
	end := r.URL.Query().Get("end")

	// Backward-compat aliases for iOS clients (issue #904). The canonical
	// params are "start"/"end"; "start_date"/"end_date" are accepted as a
	// safety net during the iOS migration (#799) and logged for deprecation.
	if start == "" {
		if v := r.URL.Query().Get("start_date"); v != "" {
			slog.Warn("events: deprecated query param 'start_date' used; use 'start'", "user_id", userID)
			start = v
		}
	}
	if end == "" {
		if v := r.URL.Query().Get("end_date"); v != "" {
			slog.Warn("events: deprecated query param 'end_date' used; use 'end'", "user_id", userID)
			end = v
		}
	}
	clientID := r.URL.Query().Get("client_id")

	// Filtered queries don't support pagination (they return subsets already)
	if clientID != "" {
		cid, err := uuid.Parse(clientID)
		if err != nil {
			writeCRUDI18nError(w, r, http.StatusBadRequest, "crud.invalid_client_id_param")
			return
		}
		events, err := h.eventRepo.GetByClientID(r.Context(), userID, cid)
		if err != nil {
			writeCRUDI18nError(w, r, http.StatusInternalServerError, "crud.fetch_events_failed")
			return
		}
		writeJSON(w, http.StatusOK, events)
		return
	}

	if start != "" && end != "" {
		startDate, err := normalizeDateParam(start)
		if err != nil {
			writeCRUDI18nError(w, r, http.StatusBadRequest, "crud.invalid_start_date")
			return
		}
		endDate, err := normalizeDateParam(end)
		if err != nil {
			writeCRUDI18nError(w, r, http.StatusBadRequest, "crud.invalid_end_date")
			return
		}
		events, err := h.eventRepo.GetByDateRange(r.Context(), userID, startDate, endDate)
		if err != nil {
			writeCRUDI18nError(w, r, http.StatusInternalServerError, "crud.fetch_events_failed")
			return
		}
		writeJSON(w, http.StatusOK, events)
		return
	}

	// Unfiltered list: supports pagination
	params := parsePaginationParams(r, eventSortAllowlist, "e.event_date")
	if params != nil {
		offset := (params.Page - 1) * params.Limit
		var events []models.Event
		var total int
		var err error
		if params.Sort == eventSortUpcoming {
			// The client sends its own calendar day; the business day is the fallback.
			today, dateErr := normalizeDateParam(r.URL.Query().Get("today"))
			if dateErr != nil {
				writeCRUDI18nError(w, r, http.StatusBadRequest, "crud.invalid_today")
				return
			}
			if today == "" {
				today = bizday.Today()
			}
			events, total, err = h.eventRepo.GetUpcomingFirstPaginated(r.Context(), userID, offset, params.Limit, today)
		} else {
			events, total, err = h.eventRepo.GetAllPaginated(r.Context(), userID, offset, params.Limit, params.Sort, params.Order)
		}
		if err != nil {
			writeCRUDI18nError(w, r, http.StatusInternalServerError, "crud.fetch_events_failed")
			return
		}
		if events == nil {
			events = []models.Event{}
		}
		writePaginatedJSON(w, http.StatusOK, events, total, params)
		return
	}

	events, err := h.eventRepo.GetAll(r.Context(), userID)
	if err != nil {
		writeCRUDI18nError(w, r, http.StatusInternalServerError, "crud.fetch_events_failed")
		return
	}
	writeJSON(w, http.StatusOK, events)
}

func (h *CRUDHandler) GetUpcomingEvents(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	limit := 5
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	// Cap limit to prevent abuse
	if limit > 50 {
		limit = 50
	}
	events, err := h.eventRepo.GetUpcoming(r.Context(), userID, limit)
	if err != nil {
		writeCRUDI18nError(w, r, http.StatusInternalServerError, "crud.fetch_upcoming_events_failed")
		return
	}
	writeJSON(w, http.StatusOK, events)
}

// SearchEvents performs an advanced search on events with combinable filters.
// GET /api/events/search?q=text&status=confirmed&from=2026-01-01&to=2026-12-31&client_id=uuid
func (h *CRUDHandler) SearchEvents(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	q := r.URL.Query()

	filters := repository.EventSearchFilters{
		Query:    q.Get("q"),
		Status:   q.Get("status"),
		FromDate: q.Get("from"),
		ToDate:   q.Get("to"),
		Offset:   0,
		Limit:    50,
	}

	// Parse pagination params (optional, defaults above)
	if offsetStr := q.Get("offset"); offsetStr != "" {
		if offset, err := strconv.Atoi(offsetStr); err == nil && offset >= 0 {
			filters.Offset = offset
		}
	}
	if limitStr := q.Get("limit"); limitStr != "" {
		if limit, err := strconv.Atoi(limitStr); err == nil && limit > 0 && limit <= 100 {
			filters.Limit = limit
		}
	}

	// Validate status if provided
	if filters.Status != "" {
		validStatuses := map[string]bool{
			"quoted": true, "confirmed": true,
			"completed": true, "cancelled": true,
		}
		if !validStatuses[filters.Status] {
			writeCRUDI18nError(w, r, http.StatusBadRequest, "crud.invalid_status_value")
			return
		}
	}

	// Parse client_id if provided
	if cidStr := q.Get("client_id"); cidStr != "" {
		cid, err := uuid.Parse(cidStr)
		if err != nil {
			writeCRUDI18nError(w, r, http.StatusBadRequest, "crud.invalid_client_id_param")
			return
		}
		filters.ClientID = &cid
	}

	// Validate date formats if provided
	if filters.FromDate != "" {
		if _, err := time.Parse("2006-01-02", filters.FromDate); err != nil {
			writeCRUDI18nError(w, r, http.StatusBadRequest, "crud.invalid_from_date_format")
			return
		}
	}
	if filters.ToDate != "" {
		if _, err := time.Parse("2006-01-02", filters.ToDate); err != nil {
			writeCRUDI18nError(w, r, http.StatusBadRequest, "crud.invalid_to_date_format")
			return
		}
	}

	// At least one filter must be provided
	if filters.Query == "" && filters.Status == "" && filters.FromDate == "" && filters.ToDate == "" && filters.ClientID == nil {
		writeCRUDI18nError(w, r, http.StatusBadRequest, "crud.search_filters_required")
		return
	}

	events, err := h.eventRepo.SearchEventsAdvanced(r.Context(), userID, filters)
	if err != nil {
		slog.Error("Advanced event search failed", "error", err, "user_id", userID)
		writeCRUDI18nError(w, r, http.StatusInternalServerError, "crud.search_events_failed")
		return
	}

	writeJSON(w, http.StatusOK, events)
}

func (h *CRUDHandler) GetEvent(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeCRUDI18nError(w, r, http.StatusBadRequest, "crud.invalid_event_id")
		return
	}
	event, err := h.eventRepo.GetByID(r.Context(), id, userID)
	if err != nil {
		writeRecordI18nError(w, r, err, "crud.event_not_found", "crud.fetch_event_failed")
		return
	}
	writeJSON(w, http.StatusOK, event)
}

// GetCalendarExport handles GET /api/events/ical
// Returns a .ics file (RFC 5545) for the authenticated user's events within
// the given date range. Defaults to the current calendar month.
//
// Query params:
//
//	start  YYYY-MM-DD  (default: first day of current month)
//	end    YYYY-MM-DD  (default: last day of current month)
//	status (optional)  quoted | confirmed | completed | cancelled
func (h *CRUDHandler) GetCalendarExport(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())

	now := time.Now()
	startStr := r.URL.Query().Get("start")
	endStr := r.URL.Query().Get("end")
	if startStr == "" {
		startStr = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).Format("2006-01-02")
	}
	if endStr == "" {
		endStr = time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, now.Location()).Format("2006-01-02")
	}

	startDate, err := normalizeDateParam(startStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid start date")
		return
	}
	endDate, err := normalizeDateParam(endStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid end date")
		return
	}

	statusFilter := r.URL.Query().Get("status")
	if statusFilter != "" {
		validStatuses := map[string]bool{
			"quoted": true, "confirmed": true,
			"completed": true, "cancelled": true,
		}
		if !validStatuses[statusFilter] {
			writeError(w, http.StatusBadRequest, "Invalid status value")
			return
		}
	}

	events, err := h.eventRepo.GetByDateRange(r.Context(), userID, startDate, endDate)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch events")
		return
	}

	dtstamp := time.Now().UTC().Format("20060102T150405Z")

	var buf strings.Builder
	buf.WriteString("BEGIN:VCALENDAR\r\n")
	buf.WriteString("VERSION:2.0\r\n")
	buf.WriteString("PRODID:-//Solennix//Solennix Calendar//ES\r\n")
	buf.WriteString("CALSCALE:GREGORIAN\r\n")
	buf.WriteString("METHOD:PUBLISH\r\n")
	buf.WriteString("X-WR-CALNAME:Solennix\r\n")

	for _, event := range events {
		if statusFilter != "" && event.Status != statusFilter {
			continue
		}

		summary := icalEscape(event.ServiceType)
		if event.Client != nil && event.Client.Name != "" {
			summary = icalEscape(event.Client.Name) + " — " + icalEscape(event.ServiceType)
		}

		dateCompact := strings.ReplaceAll(event.EventDate, "-", "")
		var dtstart, dtend string
		if event.StartTime != nil && *event.StartTime != "" {
			stimeStr := strings.ReplaceAll(*event.StartTime, ":", "")
			if len(stimeStr) > 6 {
				stimeStr = stimeStr[:6]
			} else if len(stimeStr) == 4 {
				stimeStr += "00"
			}
			dtstart = "DTSTART:" + dateCompact + "T" + stimeStr
			if event.EndTime != nil && *event.EndTime != "" {
				etimeStr := strings.ReplaceAll(*event.EndTime, ":", "")
				if len(etimeStr) > 6 {
					etimeStr = etimeStr[:6]
				} else if len(etimeStr) == 4 {
					etimeStr += "00"
				}
				dtend = "DTEND:" + dateCompact + "T" + etimeStr
			} else {
				dtend = dtstart
			}
		} else {
			dtstart = "DTSTART;VALUE=DATE:" + dateCompact
			t, _ := time.Parse("2006-01-02", event.EventDate)
			nextDay := t.AddDate(0, 0, 1).Format("20060102")
			dtend = "DTEND;VALUE=DATE:" + nextDay
		}

		desc := fmt.Sprintf("Estado: %s\\nPersonas: %d\\nTotal: $%.0f MXN",
			event.Status, event.NumPeople, event.TotalAmount)
		if event.Notes != nil && *event.Notes != "" {
			desc += "\\nNotas: " + icalEscape(*event.Notes)
		}

		icalStatus := "TENTATIVE"
		switch event.Status {
		case "confirmed", "completed":
			icalStatus = "CONFIRMED"
		case "cancelled":
			icalStatus = "CANCELLED"
		}

		buf.WriteString("BEGIN:VEVENT\r\n")
		buf.WriteString("UID:" + event.ID.String() + "@solennix.app\r\n")
		buf.WriteString("DTSTAMP:" + dtstamp + "\r\n")
		buf.WriteString(dtstart + "\r\n")
		buf.WriteString(dtend + "\r\n")
		buf.WriteString("SUMMARY:" + summary + "\r\n")
		buf.WriteString("DESCRIPTION:" + desc + "\r\n")
		if event.Location != nil && *event.Location != "" {
			buf.WriteString("LOCATION:" + icalEscape(*event.Location) + "\r\n")
		}
		buf.WriteString("STATUS:" + icalStatus + "\r\n")
		buf.WriteString("END:VEVENT\r\n")
	}

	buf.WriteString("END:VCALENDAR\r\n")

	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="solennix.ics"`)
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, buf.String())
}

// icalEscape escapes special characters in iCal text values (RFC 5545 §3.3.11).
func icalEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, ";", `\;`)
	s = strings.ReplaceAll(s, ",", `\,`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	s = strings.ReplaceAll(s, "\r", "")
	return s
}

// sanitizeCSVCell neutralizes CSV formula injection (CWE-1236) by prepending a single quote
// if the string begins with =, +, -, @, tab, or carriage return.
func sanitizeCSVCell(val string) string {
	trimmed := strings.TrimSpace(val)
	if len(trimmed) > 0 {
		switch trimmed[0] {
		case '=', '+', '-', '@', '\t', '\r':
			return "'" + val
		}
	}
	return val
}

// ExportAccountingCSV exports accounting and financial data in Excel-friendly CSV.
// GET /api/reports/accounting/export or GET /api/events/accounting/export
// Gated to paid plans (Pro or Business).
func (h *CRUDHandler) ExportAccountingCSV(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())

	// Plan gate: paid tier required and must not be expired
	user, err := h.userRepo.GetByID(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load user")
		return
	}
	if normalizePlan(user.Plan) == "basic" || !IsPlanActive(user) {
		writeError(w, http.StatusForbidden, "Accounting export requires an active paid plan (Pro or Business)")
		return
	}

	start := r.URL.Query().Get("start_date")
	if start == "" {
		start = r.URL.Query().Get("start")
	}
	end := r.URL.Query().Get("end_date")
	if end == "" {
		end = r.URL.Query().Get("end")
	}

	var events []models.Event
	if (start != "" && end == "") || (start == "" && end != "") {
		writeError(w, http.StatusBadRequest, "Both start_date and end_date are required when filtering by date range")
		return
	}

	if start != "" && end != "" {
		startDate, err := normalizeDateParam(start)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Invalid start date")
			return
		}
		endDate, err := normalizeDateParam(end)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Invalid end date")
			return
		}
		if startDate > endDate {
			writeError(w, http.StatusBadRequest, "start_date must be before or equal to end_date")
			return
		}
		events, err = h.eventRepo.GetByDateRange(r.Context(), userID, startDate, endDate)
		if err != nil {
			slog.Error("failed to get events for accounting export", "error", err, "user_id", userID)
			writeError(w, http.StatusInternalServerError, "Failed to load events")
			return
		}
	} else {
		events, err = h.eventRepo.GetAll(r.Context(), userID)
		if err != nil {
			slog.Error("failed to get all events for accounting export", "error", err, "user_id", userID)
			writeError(w, http.StatusInternalServerError, "Failed to load events")
			return
		}
	}

	filename := fmt.Sprintf("solennix_contabilidad_%s.csv", time.Now().Format("2006-01-02"))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))

	// Write UTF-8 BOM so Excel opens accented characters cleanly without manual import
	w.Write([]byte("\xEF\xBB\xBF"))

	csvWriter := csv.NewWriter(w)

	// CSV Header
	_ = csvWriter.Write([]string{
		"Fecha",
		"ID Evento",
		"Servicio",
		"Cliente",
		"Teléfono",
		"Invitados",
		"Total Contratado",
		"Total Cobrado",
		"Saldo Pendiente",
		"Costo Personal",
		"Moneda",
		"Estado Pago",
		"Estado Evento",
		"Factura Requerida",
	})

	for _, e := range events {
		totalPaid, pErr := h.paymentRepo.SumByEventID(r.Context(), userID, e.ID)
		if pErr != nil {
			slog.Warn("export: failed to sum payments for event", "error", pErr, "event_id", e.ID)
			totalPaid = 0
		}
		pending := e.TotalAmount - totalPaid
		if pending < 0 {
			pending = 0
		}

		staffCost := 0.0
		staffList, sErr := h.eventRepo.GetStaff(r.Context(), e.ID)
		if sErr != nil {
			slog.Warn("export: failed to get staff for event", "error", sErr, "event_id", e.ID)
		} else {
			for _, s := range staffList {
				if s.Status != nil && (*s.Status == "cancelled" || *s.Status == "declined") {
					continue
				}
				if s.FeeAmount != nil && *s.FeeAmount > 0 {
					staffCost += *s.FeeAmount
				}
			}
		}

		paymentStatus := "Pendiente"
		if totalPaid >= e.TotalAmount-0.01 && e.TotalAmount > 0 {
			paymentStatus = "Pagado"
		} else if totalPaid > 0 {
			paymentStatus = "Parcial"
		}

		invoiceReq := "No"
		if e.RequiresInvoice {
			invoiceReq = "Sí"
		}

		clientName := ""
		clientPhone := ""
		if e.Client != nil {
			clientName = e.Client.Name
			clientPhone = e.Client.Phone
		}

		currency := e.Currency
		if currency == "" {
			currency = "MXN"
		}

		_ = csvWriter.Write([]string{
			e.EventDate,
			e.ID.String(),
			sanitizeCSVCell(e.ServiceType),
			sanitizeCSVCell(clientName),
			sanitizeCSVCell(clientPhone),
			strconv.Itoa(e.NumPeople),
			fmt.Sprintf("%.2f", e.TotalAmount),
			fmt.Sprintf("%.2f", totalPaid),
			fmt.Sprintf("%.2f", pending),
			fmt.Sprintf("%.2f", staffCost),
			sanitizeCSVCell(currency),
			paymentStatus,
			sanitizeCSVCell(e.Status),
			invoiceReq,
		})
	}

	csvWriter.Flush()
}

func (h *CRUDHandler) CreateEvent(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	var event models.Event
	if err := decodeJSON(w, r, &event); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Validate business rules
	if err := ValidateEvent(&event); err != nil {
		writeError(w, http.StatusBadRequest, validationErrorMessage(r.Context(), err))
		return
	}

	// Validate event_date format
	if event.EventDate == "" {
		writeError(w, http.StatusBadRequest, "event_date is required")
		return
	}
	startReqStr := strings.Split(event.EventDate, "T")[0]
	if _, err := time.Parse("2006-01-02", startReqStr); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid event_date format, expected YYYY-MM-DD")
		return
	}
	endReqStr := startReqStr

	unavailableDates, err := h.unavailRepo.GetByDateRange(r.Context(), userID, startReqStr, endReqStr)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to verify unavailable dates")
		return
	}
	if len(unavailableDates) > 0 {
		writeError(w, http.StatusBadRequest, "Date range overlaps with unavailable dates")
		return
	}

	if _, err := h.clientRepo.GetByID(r.Context(), event.ClientID, userID); err != nil {
		writeRecordI18nError(w, r, err, "crud.client_not_found", "crud.fetch_client_failed")
		return
	}

	// 1. Check user plan and limits
	user, err := h.userRepo.GetByID(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch user limits")
		return
	}

	event.UserID = userID
	if event.Currency == "" {
		event.Currency = user.DefaultCurrency
	}
	if event.Currency == "" {
		event.Currency = "MXN"
	}

	// Prepare time fields the same way EventRepo.Create does.
	var evStartTime, evEndTime *string
	if event.StartTime != nil && *event.StartTime != "" {
		evStartTime = event.StartTime
	}
	if event.EndTime != nil && *event.EndTime != "" {
		evEndTime = event.EndTime
	}
	if event.DiscountType == "" {
		event.DiscountType = "percent"
	}

	if normalizePlan(user.Plan) == "basic" {
		limit := planlimit.BasicEventLimit
		countSQL := planlimit.EventCountSQL
		err := withPlanLimit(r.Context(), h.pool, userID, planlimit.ResourceEvents, limit, countSQL,
			func(ctx context.Context, tx pgx.Tx) error {
				if err := tx.QueryRow(ctx,
					`INSERT INTO events (user_id, client_id, event_date, start_time, end_time,
					service_type, num_people, status, discount, discount_type, requires_invoice,
					tax_rate, tax_amount, total_amount, location, city,
					deposit_percent, cancellation_days, refund_percent, notes, photos, currency)
					VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22)
					RETURNING id, created_at, updated_at`,
					event.UserID, event.ClientID, event.EventDate, evStartTime, evEndTime,
					event.ServiceType, event.NumPeople, event.Status, event.Discount, event.DiscountType, event.RequiresInvoice,
					event.TaxRate, event.TaxAmount, event.TotalAmount, event.Location, event.City,
					event.DepositPercent, event.CancellationDays, event.RefundPercent, event.Notes, event.Photos, event.Currency,
				).Scan(&event.ID, &event.CreatedAt, &event.UpdatedAt); err != nil {
					return err
				}
				return repository.SaveIdempotentResultTx(ctx, tx, &event)
			},
		)
		if err == errPoolNil {
			// Fallback: pool not available (unit tests with mocks).
			count, cErr := h.eventRepo.CountCurrentMonth(r.Context(), userID)
			if cErr != nil {
				writeError(w, http.StatusInternalServerError, "Failed to verify event limits")
				return
			}
			if count >= limit {
				writePlanLimitError(w, r, "events", count, limit)
				return
			}
			if cErr := h.eventRepo.Create(r.Context(), &event); cErr != nil {
				writeError(w, http.StatusInternalServerError, "Failed to create event")
				return
			}
		} else if errors.Is(err, ErrPlanLimitReached) {
			writePlanLimitError(w, r, "events", limit, limit)
			return
		} else if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to create event")
			return
		}
	} else {
		if err := h.eventRepo.Create(r.Context(), &event); err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to create event")
			return
		}
	}

	// Update client stats, even if the client disconnected: when it sends the
	// request again it gets the stored answer and this line does not run.
	statsCtx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Second)
	defer cancel()
	if err := h.eventRepo.UpdateClientStats(statsCtx, event.ClientID); err != nil {
		slog.Warn("Failed to update client stats", "client_id", event.ClientID, "error", err)
	}
	writeJSON(w, http.StatusCreated, event)
}

func (h *CRUDHandler) UpdateEvent(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid event ID")
		return
	}

	// Get existing to know old client_id
	existing, err := h.eventRepo.GetByID(r.Context(), id, userID)
	if err != nil {
		writeRecordError(w, r, err, "Event not found", "Failed to fetch event")
		return
	}

	oldClientID := existing.ClientID
	oldStatus := existing.Status
	oldEventDate := existing.EventDate

	// Decode into existing event to handle partial updates. Buffer the body so
	// we can also detect whether total_amount was explicitly provided (A7 only
	// validates the total when the client actually sends it — otherwise an
	// unrelated partial update, e.g. a date change, must not be blocked by a
	// pre-existing total/line-item discrepancy).
	bodyBytes, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	var providedFields map[string]json.RawMessage
	if err := json.Unmarshal(bodyBytes, &providedFields); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	_, totalAmountProvided := providedFields["total_amount"]
	if err := json.Unmarshal(bodyBytes, existing); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	// Ensure ID and UserID are not changed
	existing.ID = id
	existing.UserID = userID

	// Validate business rules
	if err := ValidateEvent(existing); err != nil {
		writeError(w, http.StatusBadRequest, validationErrorMessage(r.Context(), err))
		return
	}

	// Block status change to "completed" if event has pending balance
	if existing.Status == "completed" && oldStatus != "completed" {
		paymentRepo := repository.NewPaymentRepo(h.pool)
		paid, err := paymentRepo.SumByEventID(r.Context(), userID, id)
		if err != nil {
			slog.Warn("Failed to verify payment status for completion", "event_id", id, "error", err)
			writeError(w, http.StatusInternalServerError, "Failed to verify payment status")
			return
		}
		const tolerance = 0.01
		if paid < existing.TotalAmount-tolerance {
			remaining := roundCents(existing.TotalAmount - paid)
			writeEventCompletionBlockedError(w, r, remaining, existing.Currency)
			return
		}
	}

	// Validate unavailable dates (only if date changed)
	startReqStr := strings.Split(existing.EventDate, "T")[0]
	if _, err := time.Parse("2006-01-02", startReqStr); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid event_date format, expected YYYY-MM-DD")
		return
	}

	// Only check unavailable dates if the event date actually changed
	oldDateStr := strings.Split(oldEventDate, "T")[0]
	if startReqStr != oldDateStr {
		endReqStr := startReqStr
		unavailableDates, err := h.unavailRepo.GetByDateRange(r.Context(), userID, startReqStr, endReqStr)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to verify unavailable dates")
			return
		}
		if len(unavailableDates) > 0 {
			writeError(w, http.StatusBadRequest, "Date range overlaps with unavailable dates")
			return
		}
	}

	// A7: when the client explicitly sends total_amount and the event already
	// has line items, validate it against the server-side computation to prevent
	// total manipulation (e.g. total_amount=1 to auto-confirm with a tiny deposit).
	products, prodErr := h.eventRepo.GetProducts(r.Context(), id)
	extras, extErr := h.eventRepo.GetExtras(r.Context(), id)
	if totalAmountProvided && prodErr == nil && extErr == nil && (len(products) > 0 || len(extras) > 0) {
		fs := pdf.ComputeFinancialSummaryFromItems(*existing, products, extras, 0)
		serverTotal := fs.TotalAmount
		if math.Abs(existing.TotalAmount-serverTotal) > 0.01 {
			writeError(w, http.StatusBadRequest, fmt.Sprintf(
				"total_amount mismatch: client sent %.2f but server computed %.2f from line items",
				existing.TotalAmount, serverTotal,
			))
			return
		}
	}

	// Atomic update: event row + client stats (old and new client) +, on the
	// transition to 'confirmed', the idempotent stock deduction — all in one
	// transaction so a failed deduction rolls the status back instead of
	// silently overstating inventory (S6).
	stockTransition := existing.Status == "confirmed" && oldStatus != "confirmed"
	if err := h.eventRepo.UpdateEventWithSideEffects(r.Context(), existing, oldClientID, stockTransition); err != nil {
		slog.Error("Failed to update event", "event_id", id, "error", err)
		writeError(w, http.StatusInternalServerError, "Failed to update event")
		return
	}

	// Send push notification for event confirmation (fire-and-forget)
	if stockTransition {
		if h.notifier != nil {
			go func() {
				_ = h.notifier.SendEventConfirmed(context.Background(), userID, *existing)
			}()
		}
	}

	// Push Live Activity update on any status change (fire-and-forget).
	// Reaches running iOS Activities so the Dynamic Island reflects the new state
	// even if the change came from another device or team member.
	if h.liveActivitySvc != nil && existing.Status != oldStatus {
		eventStart := parseEventStartTime(h.eventTZ, existing.EventDate, existing.StartTime)
		state := services.DeriveContentStateFromStatus(existing.Status, eventStart)
		go func() {
			if err := h.liveActivitySvc.PushUpdate(context.Background(), id, state); err != nil {
				slog.Warn("Failed to push live activity update", "event_id", id, "error", err)
			}
		}()
	}

	writeJSON(w, http.StatusOK, existing)
}

// parseEventStartTime combines event_date (YYYY-MM-DD or RFC3339) with optional
// start_time (HH:MM[:SS]) into a single Time in the organizer timezone.
// Falls back to "now" if parsing fails.
func parseEventStartTime(loc *time.Location, eventDate string, startTime *string) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	dateStr := strings.Split(eventDate, "T")[0]
	timeStr := "09:00"
	if startTime != nil && *startTime != "" {
		timeStr = *startTime
		if len(timeStr) > 5 {
			timeStr = timeStr[:5]
		}
	}
	if t, err := time.ParseInLocation("2006-01-02 15:04", dateStr+" "+timeStr, loc); err == nil {
		return t
	}
	return time.Now().In(loc)
}

func (h *CRUDHandler) DeleteEvent(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid event ID")
		return
	}
	// Get event to know client_id for stats update
	event, err := h.eventRepo.GetByID(r.Context(), id, userID)
	if err != nil {
		writeRecordError(w, r, err, "Event not found", "Failed to fetch event")
		return
	}
	if err := h.eventRepo.Delete(r.Context(), id, userID); err != nil {
		writeRecordError(w, r, err, "Event not found", "Failed to delete event")
		return
	}
	if err := h.eventRepo.UpdateClientStats(r.Context(), event.ClientID); err != nil {
		slog.Warn("Failed to update client stats", "client_id", event.ClientID, "error", err)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *CRUDHandler) GetEventProducts(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	eventID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid event ID")
		return
	}
	// Verify event belongs to user
	if _, err := h.eventRepo.GetByID(r.Context(), eventID, userID); err != nil {
		writeRecordError(w, r, err, "Event not found", "Failed to fetch event")
		return
	}
	products, err := h.eventRepo.GetProducts(r.Context(), eventID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch event products")
		return
	}
	writeJSON(w, http.StatusOK, products)
}

func (h *CRUDHandler) GetEventExtras(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	eventID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid event ID")
		return
	}
	// Verify event belongs to user
	if _, err := h.eventRepo.GetByID(r.Context(), eventID, userID); err != nil {
		writeRecordError(w, r, err, "Event not found", "Failed to fetch event")
		return
	}
	extras, err := h.eventRepo.GetExtras(r.Context(), eventID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch event extras")
		return
	}
	writeJSON(w, http.StatusOK, extras)
}

// GetEventFinancials handles GET /api/events/{id}/financials.
// Returns the canonical revenue, cost, and margin breakdown for an event.
func (h *CRUDHandler) GetEventFinancials(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	eventID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid event ID")
		return
	}

	event, err := h.eventRepo.GetByID(r.Context(), eventID, userID)
	if err != nil {
		writeRecordError(w, r, err, "Event not found", "Failed to fetch event")
		return
	}

	products, err := h.eventRepo.GetProducts(r.Context(), eventID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch event products")
		return
	}
	extras, err := h.eventRepo.GetExtras(r.Context(), eventID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch event extras")
		return
	}
	supplies, err := h.eventRepo.GetSupplies(r.Context(), eventID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch event supplies")
		return
	}
	staff, err := h.eventRepo.GetStaff(r.Context(), eventID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch event staff")
		return
	}

	productIDs := make([]uuid.UUID, 0, len(products))
	seen := make(map[uuid.UUID]bool, len(products))
	for _, p := range products {
		if seen[p.ProductID] {
			continue
		}
		seen[p.ProductID] = true
		productIDs = append(productIDs, p.ProductID)
	}

	unitCosts := make(map[string]float64, len(productIDs))
	if len(productIDs) > 0 {
		ingredients, err := h.productRepo.GetIngredientsForProducts(r.Context(), productIDs)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to fetch product ingredients")
			return
		}
		byProduct := make(map[uuid.UUID][]models.ProductIngredient, len(productIDs))
		for _, ing := range ingredients {
			byProduct[ing.ProductID] = append(byProduct[ing.ProductID], ing)
		}
		for _, id := range productIDs {
			unitCosts[id.String()] = financial.ProductUnitCost(byProduct[id])
		}
	}

	result := financial.ComputeEventFinancials(*event, products, extras, supplies, staff, unitCosts)
	writeJSON(w, http.StatusOK, result)
}

func (h *CRUDHandler) UpdateEventItems(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	eventID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid event ID")
		return
	}
	// Verify event belongs to user
	if _, err := h.eventRepo.GetByID(r.Context(), eventID, userID); err != nil {
		writeRecordError(w, r, err, "Event not found", "Failed to fetch event")
		return
	}

	var req struct {
		Products  []models.EventProduct    `json:"products"`
		Extras    []models.EventExtra      `json:"extras"`
		Equipment *[]models.EventEquipment `json:"equipment,omitempty"`
		Supplies  *[]models.EventSupply    `json:"supplies,omitempty"`
		Staff     *[]models.EventStaff     `json:"staff,omitempty"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Validate all products
	for i, product := range req.Products {
		if err := ValidateEventProduct(&product); err != nil {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("products[%d]: %s", i, validationErrorMessage(r.Context(), err)))
			return
		}
	}

	// Validate all extras
	for i, extra := range req.Extras {
		if err := ValidateEventExtra(&extra); err != nil {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("extras[%d]: %s", i, validationErrorMessage(r.Context(), err)))
			return
		}
	}

	// Validate all equipment (if provided)
	if req.Equipment != nil {
		for i, eq := range *req.Equipment {
			if err := ValidateEventEquipment(&eq); err != nil {
				writeError(w, http.StatusBadRequest, fmt.Sprintf("equipment[%d]: %s", i, validationErrorMessage(r.Context(), err)))
				return
			}
		}
	}

	// Validate all supplies (if provided)
	if req.Supplies != nil {
		for i, s := range *req.Supplies {
			if err := ValidateEventSupply(&s); err != nil {
				writeError(w, http.StatusBadRequest, fmt.Sprintf("supplies[%d]: %s", i, validationErrorMessage(r.Context(), err)))
				return
			}
		}
	}

	// Validate all staff assignments (if provided)
	if req.Staff != nil {
		for i, s := range *req.Staff {
			if err := ValidateEventStaff(&s); err != nil {
				writeError(w, http.StatusBadRequest, fmt.Sprintf("staff[%d]: %s", i, validationErrorMessage(r.Context(), err)))
				return
			}
		}
	}

	if err := h.eventRepo.UpdateEventItems(r.Context(), eventID, req.Products, req.Extras, req.Equipment, req.Supplies, req.Staff); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			slog.Error("update event items failed", "code", pgErr.Code, "detail", pgErr.Detail, "message", pgErr.Message)
			switch pgErr.Code {
			case "22P02", "23503", "23514":
				writeError(w, http.StatusBadRequest, fmt.Sprintf("Invalid event items: %s", pgErr.Message))
				return
			case "42703", "42P10", "42P01":
				writeError(w, http.StatusBadRequest, "Event staff schema is outdated. Run latest database migrations")
				return
			}
			if strings.HasPrefix(pgErr.Code, "22") || strings.HasPrefix(pgErr.Code, "23") || strings.HasPrefix(pgErr.Code, "42") {
				writeError(w, http.StatusBadRequest, fmt.Sprintf("Invalid event items: %s", pgErr.Message))
				return
			}
		}
		writeError(w, http.StatusInternalServerError, "Failed to update event items")
		return
	}

	// Phase 2 (Personal/Colaboradores): fire-and-forget email notifications to
	// newly assigned staff members who opted in. Gated to Pro+ plans. The
	// pending query filters by notification_sent_at IS NULL, and the UPSERT
	// in the repo preserves that timestamp across re-saves, so a repeat save
	// of the same assignments will NOT re-notify.
	if req.Staff != nil && len(*req.Staff) > 0 && h.emailService != nil {
		go h.notifyAssignedStaff(userID, eventID)
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// notifyAssignedStaff runs in a background goroutine after UpdateEventItems
// commits. It sends the Phase 2 assignment email to any staff with pending
// notifications on this event. Silent on errors (logged, not returned) —
// never blocks the user's save.
func (h *CRUDHandler) notifyAssignedStaff(userID, eventID uuid.UUID) {
	ctx := context.Background()

	// Gate: only Pro+ plans trigger the email. Basic skips entirely.
	user, err := h.userRepo.GetByID(ctx, userID)
	if err != nil {
		slog.Error("staff notifs: failed to load organizer", "error", err, "user_id", userID)
		return
	}
	if normalizePlan(user.Plan) == "basic" {
		return
	}

	event, err := h.eventRepo.GetByID(ctx, eventID, userID)
	if err != nil {
		slog.Error("staff notifs: failed to load event", "error", err, "event_id", eventID)
		return
	}

	pending, err := h.eventRepo.GetStaffPendingNotifications(ctx, eventID)
	if err != nil {
		slog.Error("staff notifs: failed to query pending", "error", err, "event_id", eventID)
		return
	}
	if len(pending) == 0 {
		return
	}

	orgName := user.Name
	if user.BusinessName != nil && *user.BusinessName != "" {
		orgName = *user.BusinessName
	}

	for _, p := range pending {
		role := ""
		if p.RoleOverride != nil && *p.RoleOverride != "" {
			role = *p.RoleOverride
		} else if p.RoleLabel != nil {
			role = *p.RoleLabel
		}
		fee := ""
		if p.FeeAmount != nil && *p.FeeAmount > 0 {
			fee = fmt.Sprintf("$%.2f MXN", *p.FeeAmount)
		}

		sendErr := h.emailService.SendCollaboratorAssignedLocalized(
			p.StaffEmail, p.StaffName, orgName, event.ServiceType, event.EventDate, role, fee, i18n.NormalizeLocale(user.PreferredLanguage),
		)
		result := "sent"
		if sendErr != nil {
			result = "failed:" + sendErr.Error()
			slog.Error("staff notifs: email send failed",
				"error", sendErr, "event_staff_id", p.EventStaffID, "staff_id", p.StaffID)
		}
		// Mark result even on failure to avoid retry-storm. The organizer can
		// force a retry by removing and re-adding the staff to the event.
		if mkErr := h.eventRepo.MarkStaffNotificationResult(ctx, p.EventStaffID, result); mkErr != nil {
			slog.Error("staff notifs: failed to mark result", "error", mkErr, "event_staff_id", p.EventStaffID)
		}
	}
}

func (h *CRUDHandler) GetEventStaff(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	eventID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid event ID")
		return
	}
	if _, err := h.eventRepo.GetByID(r.Context(), eventID, userID); err != nil {
		writeRecordError(w, r, err, "Event not found", "Failed to fetch event")
		return
	}
	staff, err := h.eventRepo.GetStaff(r.Context(), eventID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch event staff")
		return
	}
	writeJSON(w, http.StatusOK, staff)
}

func (h *CRUDHandler) GetEventStaffSummary(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	eventID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid event ID")
		return
	}
	if _, err := h.eventRepo.GetByID(r.Context(), eventID, userID); err != nil {
		writeRecordError(w, r, err, "Event not found", "Failed to fetch event")
		return
	}
	staff, err := h.eventRepo.GetStaff(r.Context(), eventID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch event staff")
		return
	}
	summary := models.ComputeAttendanceSummary(staff)
	writeJSON(w, http.StatusOK, summary)
}

func (h *CRUDHandler) GetEventEquipment(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	eventID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid event ID")
		return
	}
	if _, err := h.eventRepo.GetByID(r.Context(), eventID, userID); err != nil {
		writeRecordError(w, r, err, "Event not found", "Failed to fetch event")
		return
	}
	equipment, err := h.eventRepo.GetEquipment(r.Context(), eventID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch event equipment")
		return
	}
	writeJSON(w, http.StatusOK, equipment)
}

func (h *CRUDHandler) CheckEquipmentConflicts(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	var req struct {
		EventDate      string   `json:"event_date"`
		StartTime      *string  `json:"start_time,omitempty"`
		EndTime        *string  `json:"end_time,omitempty"`
		InventoryIDs   []string `json:"inventory_ids"`
		ExcludeEventID *string  `json:"exclude_event_id,omitempty"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.EventDate == "" || len(req.InventoryIDs) == 0 {
		writeJSON(w, http.StatusOK, []models.EquipmentConflict{})
		return
	}

	var inventoryUUIDs []uuid.UUID
	for _, idStr := range req.InventoryIDs {
		id, err := uuid.Parse(idStr)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Invalid inventory ID: "+idStr)
			return
		}
		inventoryUUIDs = append(inventoryUUIDs, id)
	}

	var excludeID *uuid.UUID
	if req.ExcludeEventID != nil && *req.ExcludeEventID != "" {
		parsed, err := uuid.Parse(*req.ExcludeEventID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Invalid exclude_event_id")
			return
		}
		excludeID = &parsed
	}

	conflicts, err := h.eventRepo.CheckEquipmentConflicts(r.Context(), userID,
		req.EventDate, req.StartTime, req.EndTime, inventoryUUIDs, excludeID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to check equipment conflicts")
		return
	}
	if conflicts == nil {
		conflicts = []models.EquipmentConflict{}
	}
	writeJSON(w, http.StatusOK, conflicts)
}

// GetEquipmentAvailabilityGET handles GET /api/equipment/availability?date=YYYY-MM-DD&inventory_ids=...
func (h *CRUDHandler) GetEquipmentAvailabilityGET(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	date := r.URL.Query().Get("date")
	inventoryIDsStr := r.URL.Query().Get("inventory_ids")
	excludeEventIDStr := r.URL.Query().Get("exclude_event_id")

	if date == "" || inventoryIDsStr == "" {
		writeError(w, http.StatusBadRequest, "date and inventory_ids are required")
		return
	}

	// Parse inventory IDs
	var inventoryUUIDs []uuid.UUID
	for _, idStr := range splitCSV(inventoryIDsStr) {
		id, err := uuid.Parse(idStr)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Invalid inventory ID: "+idStr)
			return
		}
		inventoryUUIDs = append(inventoryUUIDs, id)
	}

	// Parse exclude event ID (optional)
	var excludeEventID *uuid.UUID
	if excludeEventIDStr != "" {
		id, err := uuid.Parse(excludeEventIDStr)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Invalid exclude_event_id")
			return
		}
		excludeEventID = &id
	}

	availability, err := h.eventRepo.GetEquipmentAvailability(r.Context(), userID, date, inventoryUUIDs, excludeEventID)
	if err != nil {
		slog.Error("Get equipment availability failed", "error", err, "user_id", userID)
		writeError(w, http.StatusInternalServerError, "Failed to get equipment availability")
		return
	}

	writeJSON(w, http.StatusOK, availability)
}

// CheckEquipmentConflictsGET handles GET requests with query params (for mobile apps)
func (h *CRUDHandler) CheckEquipmentConflictsGET(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	eventDate := r.URL.Query().Get("event_date")
	inventoryIDsStr := r.URL.Query().Get("inventory_ids")
	excludeEventIDStr := r.URL.Query().Get("exclude_event_id")
	startTime := r.URL.Query().Get("start_time")
	endTime := r.URL.Query().Get("end_time")

	if eventDate == "" || inventoryIDsStr == "" {
		writeJSON(w, http.StatusOK, []models.EquipmentConflict{})
		return
	}

	var inventoryUUIDs []uuid.UUID
	for _, idStr := range splitCSV(inventoryIDsStr) {
		id, err := uuid.Parse(idStr)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Invalid inventory ID: "+idStr)
			return
		}
		inventoryUUIDs = append(inventoryUUIDs, id)
	}

	var excludeID *uuid.UUID
	if excludeEventIDStr != "" {
		parsed, err := uuid.Parse(excludeEventIDStr)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Invalid exclude_event_id")
			return
		}
		excludeID = &parsed
	}

	var startTimePtr, endTimePtr *string
	if startTime != "" {
		startTimePtr = &startTime
	}
	if endTime != "" {
		endTimePtr = &endTime
	}

	conflicts, err := h.eventRepo.CheckEquipmentConflicts(r.Context(), userID,
		eventDate, startTimePtr, endTimePtr, inventoryUUIDs, excludeID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to check equipment conflicts")
		return
	}
	if conflicts == nil {
		conflicts = []models.EquipmentConflict{}
	}
	writeJSON(w, http.StatusOK, conflicts)
}

func (h *CRUDHandler) GetEquipmentSuggestions(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	var req struct {
		Products []struct {
			ProductID string  `json:"product_id"`
			Quantity  float64 `json:"quantity"`
		} `json:"products"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if len(req.Products) == 0 {
		writeJSON(w, http.StatusOK, []models.EquipmentSuggestion{})
		return
	}

	var productQtys []repository.ProductQuantity
	for _, p := range req.Products {
		id, err := uuid.Parse(p.ProductID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Invalid product ID: "+p.ProductID)
			return
		}
		qty := p.Quantity
		if qty <= 0 {
			qty = 1
		}
		productQtys = append(productQtys, repository.ProductQuantity{ID: id, Quantity: qty})
	}

	suggestions, err := h.eventRepo.GetEquipmentSuggestionsFromProducts(r.Context(), userID, productQtys)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch equipment suggestions")
		return
	}
	if suggestions == nil {
		suggestions = []models.EquipmentSuggestion{}
	}
	writeJSON(w, http.StatusOK, suggestions)
}

// GetEquipmentSuggestionsGET handles GET requests with query params (for mobile apps)
func (h *CRUDHandler) GetEquipmentSuggestionsGET(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	productIDsStr := r.URL.Query().Get("product_ids")

	if productIDsStr == "" {
		writeJSON(w, http.StatusOK, []models.EquipmentSuggestion{})
		return
	}

	var productQtys []repository.ProductQuantity
	for _, idStr := range splitCSV(productIDsStr) {
		id, err := uuid.Parse(idStr)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Invalid product ID: "+idStr)
			return
		}
		productQtys = append(productQtys, repository.ProductQuantity{ID: id, Quantity: 1})
	}

	suggestions, err := h.eventRepo.GetEquipmentSuggestionsFromProducts(r.Context(), userID, productQtys)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch equipment suggestions")
		return
	}
	if suggestions == nil {
		suggestions = []models.EquipmentSuggestion{}
	}
	writeJSON(w, http.StatusOK, suggestions)
}

func (h *CRUDHandler) GetEventSupplies(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	eventID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid event ID")
		return
	}
	if _, err := h.eventRepo.GetByID(r.Context(), eventID, userID); err != nil {
		writeRecordError(w, r, err, "Event not found", "Failed to fetch event")
		return
	}
	supplies, err := h.eventRepo.GetSupplies(r.Context(), eventID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch event supplies")
		return
	}
	if supplies == nil {
		supplies = []models.EventSupply{}
	}
	writeJSON(w, http.StatusOK, supplies)
}

func (h *CRUDHandler) GetSupplySuggestions(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	var req struct {
		Products []struct {
			ProductID string  `json:"product_id"`
			Quantity  float64 `json:"quantity"`
		} `json:"products"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if len(req.Products) == 0 {
		writeJSON(w, http.StatusOK, []models.SupplySuggestion{})
		return
	}

	var productQtys []repository.ProductQuantity
	for _, p := range req.Products {
		id, err := uuid.Parse(p.ProductID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Invalid product ID: "+p.ProductID)
			return
		}
		productQtys = append(productQtys, repository.ProductQuantity{ID: id, Quantity: p.Quantity})
	}

	suggestions, err := h.eventRepo.GetSupplySuggestionsFromProducts(r.Context(), userID, productQtys)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch supply suggestions")
		return
	}
	if suggestions == nil {
		suggestions = []models.SupplySuggestion{}
	}
	writeJSON(w, http.StatusOK, suggestions)
}

// GetSupplySuggestionsGET handles GET requests with query params (for mobile apps)
func (h *CRUDHandler) GetSupplySuggestionsGET(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	productIDsStr := r.URL.Query().Get("product_ids")

	if productIDsStr == "" {
		writeJSON(w, http.StatusOK, []models.SupplySuggestion{})
		return
	}

	var productQtys []repository.ProductQuantity
	for _, idStr := range splitCSV(productIDsStr) {
		id, err := uuid.Parse(idStr)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Invalid product ID: "+idStr)
			return
		}
		productQtys = append(productQtys, repository.ProductQuantity{ID: id, Quantity: 1})
	}

	suggestions, err := h.eventRepo.GetSupplySuggestionsFromProducts(r.Context(), userID, productQtys)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch supply suggestions")
		return
	}
	if suggestions == nil {
		suggestions = []models.SupplySuggestion{}
	}
	writeJSON(w, http.StatusOK, suggestions)
}

// ===================
// EVENT PHOTOS
// ===================

// GetEventPhotos handles GET /api/events/{id}/photos
func (h *CRUDHandler) GetEventPhotos(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	eventID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid event ID")
		return
	}

	event, err := h.eventRepo.GetByID(r.Context(), eventID, userID)
	if err != nil {
		writeRecordError(w, r, err, "Event not found", "Failed to fetch event")
		return
	}

	photos := parseEventPhotos(event.Photos)
	writeJSON(w, http.StatusOK, photos)
}

// AddEventPhoto handles POST /api/events/{id}/photos
func (h *CRUDHandler) AddEventPhoto(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	eventID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid event ID")
		return
	}

	event, err := h.eventRepo.GetByID(r.Context(), eventID, userID)
	if err != nil {
		writeRecordError(w, r, err, "Event not found", "Failed to fetch event")
		return
	}

	var req struct {
		URL          string  `json:"url"`
		ThumbnailURL *string `json:"thumbnail_url,omitempty"`
		Caption      *string `json:"caption,omitempty"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.URL == "" {
		writeError(w, http.StatusBadRequest, "url is required")
		return
	}

	isValidPhotoURL := func(rawURL string) bool {
		if rawURL == "" {
			return false
		}
		if strings.HasPrefix(rawURL, "/") {
			return true
		}
		u, err := url.Parse(rawURL)
		if err != nil {
			return false
		}
		return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
	}

	if !isValidPhotoURL(req.URL) {
		writeError(w, http.StatusBadRequest, "invalid photo URL")
		return
	}

	if req.ThumbnailURL != nil && *req.ThumbnailURL != "" {
		if !isValidPhotoURL(*req.ThumbnailURL) {
			writeError(w, http.StatusBadRequest, "invalid thumbnail URL")
			return
		}
	}

	photos := parseEventPhotos(event.Photos)

	newPhoto := models.EventPhoto{
		ID:           uuid.New(),
		URL:          req.URL,
		ThumbnailURL: req.ThumbnailURL,
		Caption:      req.Caption,
		CreatedAt:    time.Now(),
	}
	photos = append(photos, newPhoto)

	photosJSON, err := json.Marshal(photos)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to serialize photos")
		return
	}
	photosStr := string(photosJSON)
	event.Photos = &photosStr

	if err := h.eventRepo.Update(r.Context(), event); err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to add photo")
		return
	}

	writeJSON(w, http.StatusCreated, newPhoto)
}

// DeleteEventPhoto handles DELETE /api/events/{id}/photos/{photoId}
func (h *CRUDHandler) DeleteEventPhoto(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	eventID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid event ID")
		return
	}
	photoID, err := uuid.Parse(chi.URLParam(r, "photoId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid photo ID")
		return
	}

	event, err := h.eventRepo.GetByID(r.Context(), eventID, userID)
	if err != nil {
		writeRecordError(w, r, err, "Event not found", "Failed to fetch event")
		return
	}

	photos := parseEventPhotos(event.Photos)

	// Find and remove the photo
	found := false
	newPhotos := make([]models.EventPhoto, 0, len(photos))
	for _, p := range photos {
		if p.ID == photoID {
			found = true
			continue
		}
		newPhotos = append(newPhotos, p)
	}

	if !found {
		writeError(w, http.StatusNotFound, "Photo not found")
		return
	}

	photosJSON, err := json.Marshal(newPhotos)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to serialize photos")
		return
	}
	photosStr := string(photosJSON)
	event.Photos = &photosStr

	if err := h.eventRepo.Update(r.Context(), event); err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to delete photo")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// parseEventPhotos parses the photos JSON string into a slice of EventPhoto.
//
// It tolerates two on-disk shapes for events.photos:
//   - the canonical shape, an array of EventPhoto objects; and
//   - a legacy shape written by older iOS builds, a JSON array of bare URL
//     strings (e.g. `["/api/uploads/.../a.jpg"]`). Those rows otherwise make
//     GetEventPhotos return [] silently, so event photos uploaded from iOS
//     never render on web/Android. Each legacy URL is lifted into a synthetic
//     EventPhoto so no data migration is required (#1067).
func parseEventPhotos(photosJSON *string) []models.EventPhoto {
	if photosJSON == nil || *photosJSON == "" || *photosJSON == "null" {
		return []models.EventPhoto{}
	}

	var photos []models.EventPhoto
	if err := json.Unmarshal([]byte(*photosJSON), &photos); err == nil {
		return photos
	}

	// Fallback: legacy iOS shape — a JSON array of bare URL strings.
	var urls []string
	if err := json.Unmarshal([]byte(*photosJSON), &urls); err != nil {
		slog.Warn("Failed to parse event photos JSON", "error", err)
		return []models.EventPhoto{}
	}
	photos = make([]models.EventPhoto, 0, len(urls))
	for _, u := range urls {
		photos = append(photos, models.EventPhoto{
			ID:  uuid.New(),
			URL: u,
		})
	}
	return photos
}

// ===================
// PRODUCTS
// ===================

var productSortAllowlist = map[string]string{
	"name":       "name",
	"created_at": "created_at",
	"base_price": "base_price",
	"category":   "category",
}

func (h *CRUDHandler) ListProducts(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())

	params := parsePaginationParams(r, productSortAllowlist, "name")
	if params != nil {
		offset := (params.Page - 1) * params.Limit
		products, total, err := h.productRepo.GetAllPaginated(r.Context(), userID, offset, params.Limit, params.Sort, params.Order)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to fetch products")
			return
		}
		if products == nil {
			products = []models.Product{}
		}
		writePaginatedJSON(w, http.StatusOK, products, total, params)
		return
	}

	products, err := h.productRepo.GetAll(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch products")
		return
	}
	writeJSON(w, http.StatusOK, products)
}

func (h *CRUDHandler) GetProduct(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid product ID")
		return
	}
	product, err := h.productRepo.GetByID(r.Context(), id, userID)
	if err != nil {
		writeRecordError(w, r, err, "Product not found", "Failed to fetch product")
		return
	}
	writeJSON(w, http.StatusOK, product)
}

func (h *CRUDHandler) CreateProduct(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	var product models.Product
	if err := decodeJSON(w, r, &product); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Validate business rules
	if err := ValidateProduct(&product); err != nil {
		writeError(w, http.StatusBadRequest, validationErrorMessage(r.Context(), err))
		return
	}

	// Check limits
	user, err := h.userRepo.GetByID(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch user limits")
		return
	}

	product.UserID = userID

	// Tenant check on staff_team_id — prevent a client from attaching another
	// user's team. The FK alone can't enforce this because staff_teams doesn't
	// carry a denormalized user_id check on its own row in this query.
	if product.StaffTeamID != nil && h.staffTeamRepo != nil {
		if _, err := h.staffTeamRepo.GetByID(r.Context(), *product.StaffTeamID, userID); err != nil {
			if errors.Is(err, repository.ErrStaffTeamNotFound) {
				writeError(w, http.StatusBadRequest, "staff_team_id does not belong to this user")
				return
			}
			slog.Error("verify staff team ownership failed", "error", err, "user_id", userID)
			writeError(w, http.StatusInternalServerError, "Failed to verify team ownership")
			return
		}
	}

	if normalizePlan(user.Plan) == "basic" {
		// Compound limit: products ≤ 15 AND products+inventory ≤ 20.
		// A single "catalog" advisory lock covers both counts atomically.
		const productLimit = 15
		const catalogLimit = 20
		// countSQL is for the products-only check (limit = productLimit); the
		// compound catalog check is done inline inside insertFn.
		const countSQL = `SELECT COUNT(*) FROM products WHERE user_id = $1`
		err := withPlanLimit(r.Context(), h.pool, userID, "catalog", productLimit, countSQL,
			func(ctx context.Context, tx pgx.Tx) error {
				// Re-check compound limit inside the locked transaction.
				var invCount int
				if err := tx.QueryRow(ctx,
					`SELECT COUNT(*) FROM inventory WHERE user_id = $1`, userID,
				).Scan(&invCount); err != nil {
					return err
				}
				// productCount was already verified as < productLimit by withPlanLimit
				// but we need the exact value for the compound check. Re-query under lock.
				var pCount int
				if err := tx.QueryRow(ctx,
					`SELECT COUNT(*) FROM products WHERE user_id = $1`, userID,
				).Scan(&pCount); err != nil {
					return err
				}
				if pCount+invCount >= catalogLimit {
					return ErrPlanLimitReached
				}
				if err := tx.QueryRow(ctx,
					`INSERT INTO products (user_id, name, category, base_price, recipe, image_url, is_active, staff_team_id)
					VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
					RETURNING id, created_at, updated_at`,
					product.UserID, product.Name, product.Category, product.BasePrice,
					product.Recipe, product.ImageURL, product.IsActive, product.StaffTeamID,
				).Scan(&product.ID, &product.CreatedAt, &product.UpdatedAt); err != nil {
					return err
				}
				return repository.SaveIdempotentResultTx(ctx, tx, &product)
			},
		)
		if err == errPoolNil {
			// Fallback: pool not available (unit tests with mocks).
			productCount, cErr := h.productRepo.CountByUserID(r.Context(), userID)
			if cErr != nil {
				writeError(w, http.StatusInternalServerError, "Failed to verify product limits")
				return
			}
			if productCount >= productLimit {
				writePlanLimitError(w, r, "products", productCount, productLimit)
				return
			}
			inventoryCount, cErr := h.inventoryRepo.CountByUserID(r.Context(), userID)
			if cErr != nil {
				writeError(w, http.StatusInternalServerError, "Failed to verify inventory limits")
				return
			}
			if productCount+inventoryCount >= catalogLimit {
				writePlanLimitError(w, r, "catalog", productCount+inventoryCount, catalogLimit)
				return
			}
			if cErr := h.productRepo.Create(r.Context(), &product); cErr != nil {
				writeError(w, http.StatusInternalServerError, "Failed to create product")
				return
			}
		} else if errors.Is(err, ErrPlanLimitReached) {
			writePlanLimitError(w, r, "catalog", catalogLimit, catalogLimit)
			return
		} else if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to create product")
			return
		}
	} else {
		if err := h.productRepo.Create(r.Context(), &product); err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to create product")
			return
		}
	}

	writeJSON(w, http.StatusCreated, product)
}

func (h *CRUDHandler) UpdateProduct(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid product ID")
		return
	}
	var product models.Product
	if err := decodeJSON(w, r, &product); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Validate business rules
	if err := ValidateProduct(&product); err != nil {
		writeError(w, http.StatusBadRequest, validationErrorMessage(r.Context(), err))
		return
	}

	product.ID = id
	product.UserID = userID

	if product.StaffTeamID != nil && h.staffTeamRepo != nil {
		if _, err := h.staffTeamRepo.GetByID(r.Context(), *product.StaffTeamID, userID); err != nil {
			if errors.Is(err, repository.ErrStaffTeamNotFound) {
				writeError(w, http.StatusBadRequest, "staff_team_id does not belong to this user")
				return
			}
			slog.Error("verify staff team ownership failed", "error", err, "user_id", userID)
			writeError(w, http.StatusInternalServerError, "Failed to verify team ownership")
			return
		}
	}

	if err := h.productRepo.Update(r.Context(), &product); err != nil {
		writeRecordError(w, r, err, "Product not found", "Failed to update product")
		return
	}
	writeJSON(w, http.StatusOK, product)
}

func (h *CRUDHandler) DeleteProduct(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid product ID")
		return
	}
	if err := h.productRepo.Delete(r.Context(), id, userID); err != nil {
		writeRecordError(w, r, err, "Product not found", "Failed to delete product")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *CRUDHandler) GetProductIngredients(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid product ID")
		return
	}
	// Verify product belongs to user
	if _, err := h.productRepo.GetByID(r.Context(), id, userID); err != nil {
		writeRecordError(w, r, err, "Product not found", "Failed to fetch product")
		return
	}
	ingredients, err := h.productRepo.GetIngredients(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch ingredients")
		return
	}
	writeJSON(w, http.StatusOK, ingredients)
}

func (h *CRUDHandler) UpdateProductIngredients(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid product ID")
		return
	}
	// Verify product belongs to user
	if _, err := h.productRepo.GetByID(r.Context(), id, userID); err != nil {
		writeRecordError(w, r, err, "Product not found", "Failed to fetch product")
		return
	}
	var req struct {
		Ingredients []models.ProductIngredient `json:"ingredients"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Validate all ingredients
	seenInventory := make(map[uuid.UUID]bool)
	for i, ingredient := range req.Ingredients {
		if err := ValidateProductIngredient(&ingredient); err != nil {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("ingredients[%d]: %s", i, validationErrorMessage(r.Context(), err)))
			return
		}
		if seenInventory[ingredient.InventoryID] {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("ingredients[%d]: duplicate inventory item %s", i, ingredient.InventoryID))
			return
		}
		seenInventory[ingredient.InventoryID] = true
	}

	inventoryIDs := make([]uuid.UUID, 0, len(req.Ingredients))
	for _, ingredient := range req.Ingredients {
		inventoryIDs = append(inventoryIDs, ingredient.InventoryID)
	}
	if err := h.inventoryRepo.VerifyOwnership(r.Context(), inventoryIDs, userID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusBadRequest, "one or more inventory items not found")
			return
		}
		slog.Error("verify inventory ownership failed", "error", err, "user_id", userID)
		writeError(w, http.StatusInternalServerError, "Failed to verify inventory items")
		return
	}

	if err := h.productRepo.UpdateIngredients(r.Context(), id, req.Ingredients); err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to update ingredients: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *CRUDHandler) GetBatchProductIngredients(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	var req struct {
		ProductIDs []string `json:"product_ids"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if len(req.ProductIDs) == 0 {
		writeJSON(w, http.StatusOK, []models.ProductIngredient{})
		return
	}
	if len(req.ProductIDs) > 100 {
		writeError(w, http.StatusBadRequest, "Too many product IDs (max 100)")
		return
	}

	// Parse all product IDs
	var productUUIDs []uuid.UUID
	for _, idStr := range req.ProductIDs {
		id, err := uuid.Parse(idStr)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Invalid product ID: "+idStr)
			return
		}
		productUUIDs = append(productUUIDs, id)
	}

	// Verify ownership of all products in a single query
	if err := h.productRepo.VerifyOwnership(r.Context(), productUUIDs, userID); err != nil {
		writeRecordError(w, r, err, "One or more products not found", "Failed to verify products")
		return
	}

	ingredients, err := h.productRepo.GetIngredientsForProducts(r.Context(), productUUIDs)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch ingredients")
		return
	}
	writeJSON(w, http.StatusOK, ingredients)
}

// ===================
// INVENTORY
// ===================

var inventorySortAllowlist = map[string]string{
	"ingredient_name": "ingredient_name",
	"current_stock":   "current_stock",
	"unit_cost":       "unit_cost",
	"type":            "type",
	"last_updated":    "last_updated",
}

var inventoryValidTypes = map[string]bool{
	"ingredient": true,
	"equipment":  true,
	"supply":     true,
}

func (h *CRUDHandler) ListInventory(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())

	typeFilter := r.URL.Query().Get("type")
	if typeFilter != "" && !inventoryValidTypes[typeFilter] {
		writeError(w, http.StatusBadRequest, "Invalid type value")
		return
	}

	params := parsePaginationParams(r, inventorySortAllowlist, "ingredient_name")
	if params != nil {
		offset := (params.Page - 1) * params.Limit
		items, total, err := h.inventoryRepo.GetAllPaginated(r.Context(), userID, offset, params.Limit, params.Sort, params.Order, typeFilter)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to fetch inventory")
			return
		}
		if items == nil {
			items = []models.InventoryItem{}
		}
		writePaginatedJSON(w, http.StatusOK, items, total, params)
		return
	}

	items, err := h.inventoryRepo.GetAll(r.Context(), userID, typeFilter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch inventory")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *CRUDHandler) GetInventoryItem(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid inventory ID")
		return
	}
	item, err := h.inventoryRepo.GetByID(r.Context(), id, userID)
	if err != nil {
		writeRecordError(w, r, err, "Inventory item not found", "Failed to fetch inventory item")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *CRUDHandler) CreateInventoryItem(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	var item models.InventoryItem
	if err := decodeJSON(w, r, &item); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Validate business rules
	if err := ValidateInventoryItem(&item); err != nil {
		writeError(w, http.StatusBadRequest, validationErrorMessage(r.Context(), err))
		return
	}

	// Check limits
	user, err := h.userRepo.GetByID(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch user limits")
		return
	}

	item.UserID = userID

	if normalizePlan(user.Plan) == "basic" {
		// Compound limit: inventory ≤ 30 AND products+inventory ≤ 20.
		const inventoryLimit = 30
		const catalogLimit = 20
		const countSQL = `SELECT COUNT(*) FROM inventory WHERE user_id = $1`
		err := withPlanLimit(r.Context(), h.pool, userID, "catalog", inventoryLimit, countSQL,
			func(ctx context.Context, tx pgx.Tx) error {
				var pCount int
				if err := tx.QueryRow(ctx,
					`SELECT COUNT(*) FROM products WHERE user_id = $1`, userID,
				).Scan(&pCount); err != nil {
					return err
				}
				var invCount int
				if err := tx.QueryRow(ctx,
					`SELECT COUNT(*) FROM inventory WHERE user_id = $1`, userID,
				).Scan(&invCount); err != nil {
					return err
				}
				if pCount+invCount >= catalogLimit {
					return ErrPlanLimitReached
				}
				if err := tx.QueryRow(ctx,
					`INSERT INTO inventory (user_id, ingredient_name, current_stock, minimum_stock, unit, unit_cost, type)
					VALUES ($1, $2, $3, $4, $5, $6, $7)
					RETURNING id, last_updated`,
					item.UserID, item.IngredientName, item.CurrentStock,
					item.MinimumStock, item.Unit, item.UnitCost, item.Type,
				).Scan(&item.ID, &item.LastUpdated); err != nil {
					return err
				}
				return repository.SaveIdempotentResultTx(ctx, tx, &item)
			},
		)
		if err == errPoolNil {
			// Fallback: pool not available (unit tests with mocks).
			inventoryCount, cErr := h.inventoryRepo.CountByUserID(r.Context(), userID)
			if cErr != nil {
				writeError(w, http.StatusInternalServerError, "Failed to verify inventory limits")
				return
			}
			if inventoryCount >= inventoryLimit {
				writePlanLimitError(w, r, "inventory", inventoryCount, inventoryLimit)
				return
			}
			productCount, cErr := h.productRepo.CountByUserID(r.Context(), userID)
			if cErr != nil {
				writeError(w, http.StatusInternalServerError, "Failed to verify product limits")
				return
			}
			if productCount+inventoryCount >= catalogLimit {
				writePlanLimitError(w, r, "catalog", productCount+inventoryCount, catalogLimit)
				return
			}
			if cErr := h.inventoryRepo.Create(r.Context(), &item); cErr != nil {
				writeError(w, http.StatusInternalServerError, "Failed to create inventory item")
				return
			}
		} else if errors.Is(err, ErrPlanLimitReached) {
			writePlanLimitError(w, r, "catalog", catalogLimit, catalogLimit)
			return
		} else if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to create inventory item")
			return
		}
	} else {
		if err := h.inventoryRepo.Create(r.Context(), &item); err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to create inventory item")
			return
		}
	}

	writeJSON(w, http.StatusCreated, item)
}

func (h *CRUDHandler) UpdateInventoryItem(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid inventory ID")
		return
	}
	var item models.InventoryItem
	if err := decodeJSON(w, r, &item); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Validate business rules
	if err := ValidateInventoryItem(&item); err != nil {
		writeError(w, http.StatusBadRequest, validationErrorMessage(r.Context(), err))
		return
	}

	item.ID = id
	item.UserID = userID
	if err := h.inventoryRepo.Update(r.Context(), &item); err != nil {
		writeRecordError(w, r, err, "Inventory item not found", "Failed to update inventory item")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *CRUDHandler) DeleteInventoryItem(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid inventory ID")
		return
	}
	if err := h.inventoryRepo.Delete(r.Context(), id, userID); err != nil {
		writeRecordError(w, r, err, "Inventory item not found", "Failed to delete inventory item")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ===================
// PAYMENTS
// ===================

var paymentSortAllowlist = map[string]string{
	"payment_date":   "payment_date",
	"created_at":     "created_at",
	"amount":         "amount",
	"payment_method": "payment_method",
}

func (h *CRUDHandler) GetPayment(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid payment ID")
		return
	}

	payment, err := h.paymentRepo.GetByID(r.Context(), id, userID)
	if err != nil {
		writeRecordError(w, r, err, "Payment not found", "Failed to fetch payment")
		return
	}

	writeJSON(w, http.StatusOK, payment)
}

func (h *CRUDHandler) ListPayments(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	eventID := r.URL.Query().Get("event_id")
	start := r.URL.Query().Get("start")
	end := r.URL.Query().Get("end")
	eventIDs := r.URL.Query().Get("event_ids")

	// Filtered queries don't support pagination
	if eventID != "" {
		eid, err := uuid.Parse(eventID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Invalid event_id")
			return
		}
		payments, err := h.paymentRepo.GetByEventID(r.Context(), userID, eid)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to fetch payments")
			return
		}
		writeJSON(w, http.StatusOK, payments)
		return
	}

	if start != "" && end != "" {
		payments, err := h.paymentRepo.GetByDateRange(r.Context(), userID, start, end)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to fetch payments")
			return
		}
		writeJSON(w, http.StatusOK, payments)
		return
	}

	if eventIDs != "" {
		var ids []uuid.UUID
		for _, s := range splitCSV(eventIDs) {
			id, err := uuid.Parse(s)
			if err != nil {
				writeError(w, http.StatusBadRequest, "Invalid event_ids")
				return
			}
			ids = append(ids, id)
		}
		if len(ids) == 0 {
			writeError(w, http.StatusBadRequest, "Invalid event_ids")
			return
		}
		payments, err := h.paymentRepo.GetByEventIDs(r.Context(), userID, ids)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to fetch payments")
			return
		}
		writeJSON(w, http.StatusOK, payments)
		return
	}

	// Unfiltered list: supports pagination
	params := parsePaginationParams(r, paymentSortAllowlist, "payment_date")
	if params != nil {
		offset := (params.Page - 1) * params.Limit
		payments, total, err := h.paymentRepo.GetAllPaginated(r.Context(), userID, offset, params.Limit, params.Sort, params.Order)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to fetch payments")
			return
		}
		if payments == nil {
			payments = []models.Payment{}
		}
		writePaginatedJSON(w, http.StatusOK, payments, total, params)
		return
	}

	payments, err := h.paymentRepo.GetAll(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to fetch payments")
		return
	}
	writeJSON(w, http.StatusOK, payments)
}

func (h *CRUDHandler) CreatePayment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.GetUserID(ctx)
	var payment models.Payment
	if err := decodeJSON(w, r, &payment); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Validate business rules
	if err := ValidatePayment(&payment); err != nil {
		writeError(w, http.StatusBadRequest, validationErrorMessage(ctx, err))
		return
	}
	payment.Amount = roundCents(payment.Amount)

	if h.eventRepo != nil {
		if _, err := h.eventRepo.GetByID(ctx, payment.EventID, userID); err != nil {
			writeRecordI18nError(w, r, err, "crud.event_not_found", "crud.fetch_event_failed")
			return
		}
	}

	payment.UserID = userID

	// A10: wrap insert + autoConfirm in a single transaction when pool is available.
	if h.pool != nil && h.eventRepo != nil {
		tx, err := h.pool.Begin(ctx)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to start transaction")
			return
		}
		defer func() { _ = tx.Rollback(ctx) }()

		paymentRepoImpl := repository.NewPaymentRepo(h.pool)
		if err := paymentRepoImpl.CreateTx(ctx, tx, &payment); err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to create payment")
			return
		}

		if _, err := autoConfirmQuotedEventIfDepositCovered(ctx,
			txEventStatusRepo{repo: repository.NewEventRepo(h.pool), tx: tx},
			txPaymentStatusRepo{repo: paymentRepoImpl, tx: tx},
			payment.EventID, userID,
		); err != nil {
			slog.Warn("Failed to auto-confirm event after payment", "event_id", payment.EventID, "error", err)
		}

		if err := tx.Commit(ctx); err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to commit payment")
			return
		}
	} else {
		// Fallback (no pool wired — tests / legacy callers).
		if err := h.paymentRepo.Create(ctx, &payment); err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to create payment")
			return
		}
		if h.eventRepo != nil {
			if _, err := autoConfirmQuotedEventIfDepositCovered(ctx, h.eventRepo, h.paymentRepo, payment.EventID, userID); err != nil {
				slog.Warn("Failed to auto-confirm event after payment", "event_id", payment.EventID, "error", err)
			}
		}
	}

	// Send push notification (fire-and-forget)
	if h.notifier != nil {
		go func() {
			_ = h.notifier.SendPaymentReceived(context.Background(), userID, payment.EventID, payment.Amount)
		}()
	}

	// Send payment receipt email (fire-and-forget, respects user preference)
	if h.emailService != nil {
		go func() {
			user, err := h.userRepo.GetByID(context.Background(), userID)
			if err != nil {
				return
			}
			if user.EmailPaymentReceipt != nil && !*user.EmailPaymentReceipt {
				return
			}
			eventName := "Evento"
			if event, err := h.eventRepo.GetByID(context.Background(), payment.EventID, userID); err == nil {
				eventName = event.ServiceType
			}
			_ = h.emailService.SendPaymentReceiptLocalized(
				user.Email, user.Name, eventName,
				fmt.Sprintf("$%.2f MXN", payment.Amount),
				payment.PaymentDate,
				i18n.NormalizeLocale(user.PreferredLanguage),
			)
		}()
	}

	writeJSON(w, http.StatusCreated, payment)
}

func (h *CRUDHandler) UpdatePayment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.GetUserID(ctx)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid payment ID")
		return
	}
	var payment models.Payment
	if err := decodeJSON(w, r, &payment); err != nil {
		if isRequestBodyTooLarge(err) {
			return
		}
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Validate business rules
	if err := ValidatePayment(&payment); err != nil {
		writeError(w, http.StatusBadRequest, validationErrorMessage(ctx, err))
		return
	}
	payment.Amount = roundCents(payment.Amount)

	payment.ID = id

	// M14: update + re-evaluate status in a single transaction when pool is available.
	if h.pool != nil && h.eventRepo != nil {
		tx, err := h.pool.Begin(ctx)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to start transaction")
			return
		}
		defer func() { _ = tx.Rollback(ctx) }()

		paymentRepoImpl := repository.NewPaymentRepo(h.pool)
		if err := paymentRepoImpl.UpdateTx(ctx, tx, userID, &payment); err != nil {
			writeRecordError(w, r, err, "Payment not found", "Failed to update payment")
			return
		}

		if _, err := reEvaluateEventStatus(ctx,
			txEventStatusRepo{repo: repository.NewEventRepo(h.pool), tx: tx},
			txPaymentStatusRepo{repo: paymentRepoImpl, tx: tx},
			payment.EventID, userID,
		); err != nil {
			slog.Warn("Failed to re-evaluate event status after payment update", "event_id", payment.EventID, "error", err)
		}

		if err := tx.Commit(ctx); err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to commit payment update")
			return
		}
	} else {
		if err := h.paymentRepo.Update(ctx, userID, &payment); err != nil {
			writeRecordError(w, r, err, "Payment not found", "Failed to update payment")
			return
		}
	}

	writeJSON(w, http.StatusOK, payment)
}

func (h *CRUDHandler) DeletePayment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.GetUserID(ctx)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid payment ID")
		return
	}

	// M14: delete + re-evaluate event status in a single transaction when pool is available.
	if h.pool != nil && h.eventRepo != nil {
		tx, err := h.pool.Begin(ctx)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to start transaction")
			return
		}
		defer func() { _ = tx.Rollback(ctx) }()

		paymentRepoImpl := repository.NewPaymentRepo(h.pool)
		eventID, err := paymentRepoImpl.DeleteAndReturnEventIDTx(ctx, tx, id, userID)
		if err != nil {
			writeRecordError(w, r, err, "Payment not found", "Failed to delete payment")
			return
		}

		if _, err := reEvaluateEventStatus(ctx,
			txEventStatusRepo{repo: repository.NewEventRepo(h.pool), tx: tx},
			txPaymentStatusRepo{repo: paymentRepoImpl, tx: tx},
			eventID, userID,
		); err != nil {
			slog.Warn("Failed to re-evaluate event status after payment delete", "event_id", eventID, "error", err)
		}

		if err := tx.Commit(ctx); err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to commit payment deletion")
			return
		}
	} else {
		if err := h.paymentRepo.Delete(ctx, id, userID); err != nil {
			writeRecordError(w, r, err, "Payment not found", "Failed to delete payment")
			return
		}
	}

	w.WriteHeader(http.StatusNoContent)
}

// Helper
func splitCSV(s string) []string {
	var result []string
	for _, part := range split(s, ",") {
		trimmed := trim(part)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func split(s, sep string) []string {
	return strings.Split(s, sep)
}

func trim(s string) string {
	return strings.TrimSpace(s)
}

func normalizeDateParam(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		return t.Format("2006-01-02"), nil
	}
	if t, err := time.Parse("2006-01-02", value); err == nil {
		return t.Format("2006-01-02"), nil
	}
	return "", fmt.Errorf("invalid date format")
}
