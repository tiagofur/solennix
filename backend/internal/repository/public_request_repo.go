package repository

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tiagofur/solennix-backend/internal/models"
)

// PublicRequestRepo persists structured quote requests (PublicRequest) and
// organizer responses (PublicResponse). See PRD docs/PRD/15_MARKETPLACE_V2.md §3
// and openspec/changes/add-public-request-flow/.
//
// Pagination follows the project convention (LIMIT/OFFSET + total count), same
// as ClientRepo and EventRepo. NG1 ratified: the requester is a visitor with a
// contact email, not a Solennix user; client_token lets them act on their own
// request without an account.
type PublicRequestRepo struct {
	pool *pgxpool.Pool
}

func NewPublicRequestRepo(pool *pgxpool.Pool) *PublicRequestRepo {
	return &PublicRequestRepo{pool: pool}
}

// publicRequestFields lists the columns in stable order for SELECT/RETURNING.
// Keep in sync with scanPublicRequest.
const publicRequestFields = `
	id, organizer_user_id, client_token, contact_email, contact_name, contact_phone,
	event_type, to_char(event_date, 'YYYY-MM-DD') AS event_date, location, city, guest_count, budget, currency,
	services, message, package_quote, status, source, link_id, submit_mode, is_read, event_id, declined_reason,
	last_status_change, created_at, updated_at`

// PublicRequestListFilters controls ListByOrganizer pagination + filtering.
// Status is optional ("" = all). FromDate/ToDate filter on event_date.
type PublicRequestListFilters struct {
	Status  string // models.RequestStatus; empty = all
	FromDay string // YYYY-MM-DD inclusive, optional
	ToDay   string // YYYY-MM-DD inclusive, optional
	SortBy  string // "created_at" (default) | "event_date"
	Order   string // "desc" (default) | "asc"
	Limit   int
	Offset  int
}

// PublicRequestCursorFilters is keyset pagination for mobile inbox (#1121).
// Cursor is opaque (EncodeRequestCursor / DecodeRequestCursor). Sort is always
// created_at + id for stable ordering under concurrent inserts.
type PublicRequestCursorFilters struct {
	Status  string
	FromDay string
	ToDay   string
	Order   string // "desc" (default) | "asc"
	Limit   int
	// CursorCreatedAt + CursorID are the exclusive seek point (nil = first page).
	CursorCreatedAt *time.Time
	CursorID        *uuid.UUID
}

// Create inserts a public request and returns the stored row (id, tokens,
// timestamps populated by DB defaults).
func (r *PublicRequestRepo) Create(ctx context.Context, req *models.PublicRequest) error {
	return r.createWith(ctx, r.pool, req)
}

// CreateTx inserts a public request inside an existing transaction.
func (r *PublicRequestRepo) CreateTx(ctx context.Context, tx pgx.Tx, req *models.PublicRequest) error {
	return r.createWith(ctx, tx, req)
}

type queryRower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (r *PublicRequestRepo) createWith(ctx context.Context, q queryRower, req *models.PublicRequest) error {
	servicesJSON, err := json.Marshal(req.Services)
	if err != nil {
		return fmt.Errorf("marshal services: %w", err)
	}
	if req.Source == "" {
		req.Source = models.RequestSourcePublicProfile
	}
	if req.SubmitMode == "" {
		req.SubmitMode = models.SubmitModeStandard
	}
	if req.Status == "" {
		req.Status = models.RequestStatusPending
	}
	if req.Currency == "" {
		req.Currency = "MXN"
	}
	// Normalize snapshot qty defaults before persist.
	for i := range req.Services {
		if req.Services[i].Qty <= 0 {
			req.Services[i].Qty = 1
		}
	}
	servicesJSON, err = json.Marshal(req.Services)
	if err != nil {
		return fmt.Errorf("marshal services: %w", err)
	}
	var packageQuoteJSON []byte
	if req.PackageQuote != nil {
		packageQuoteJSON, err = json.Marshal(req.PackageQuote)
		if err != nil {
			return fmt.Errorf("marshal package_quote: %w", err)
		}
	}
	query := `
		INSERT INTO public_requests
			(organizer_user_id, contact_email, contact_name, contact_phone, event_type, event_date,
			 location, city, guest_count, budget, currency, services, message, package_quote, status,
			 source, link_id, submit_mode)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
		RETURNING ` + publicRequestFields
	args := []any{
		req.OrganizerUserID, req.ContactEmail, req.ContactName, req.ContactPhone,
		req.EventType, req.EventDate, req.Location, req.City, req.GuestCount,
		req.Budget, req.Currency, servicesJSON, req.Message, packageQuoteJSON, string(req.Status),
		string(req.Source), req.LinkID, string(req.SubmitMode),
	}
	return scanPublicRequest(
		q.QueryRow(ctx, query, args...),
		req,
		"create public request",
	)
}

// GetByID returns one request scoped to organizerUserID (404 if missing or
// belonging to another organizer).
func (r *PublicRequestRepo) GetByID(ctx context.Context, id, organizerUserID uuid.UUID) (*models.PublicRequest, error) {
	req := &models.PublicRequest{}
	query := `SELECT ` + publicRequestFields + `
		FROM public_requests
		WHERE id = $1 AND organizer_user_id = $2`
	if err := scanPublicRequest(
		r.pool.QueryRow(ctx, query, id, organizerUserID),
		req,
		"get public request",
	); err != nil {
		return nil, err
	}
	single := []models.PublicRequest{*req}
	if err := r.AttachDateConflicts(ctx, organizerUserID, single); err != nil {
		return nil, err
	}
	req.DateConflict = single[0].DateConflict
	return req, nil
}

// GetByIDAndToken returns one request matched by (id, client_token). Used by the
// public action endpoint (visitor without account proves possession via token).
func (r *PublicRequestRepo) GetByIDAndToken(ctx context.Context, id uuid.UUID, clientToken uuid.UUID) (*models.PublicRequest, error) {
	req := &models.PublicRequest{}
	query := `SELECT ` + publicRequestFields + `
		FROM public_requests
		WHERE id = $1 AND client_token = $2`
	if err := scanPublicRequest(
		r.pool.QueryRow(ctx, query, id, clientToken),
		req,
		"get public request by token",
	); err != nil {
		return nil, err
	}
	return req, nil
}

// ListByOrganizer returns a paginated, filtered slice of requests for an
// organizer plus the total count (before pagination).
func (r *PublicRequestRepo) ListByOrganizer(ctx context.Context, organizerUserID uuid.UUID, f PublicRequestListFilters) ([]models.PublicRequest, int, error) {
	if f.Limit <= 0 || f.Limit > GetAllSafetyLimit {
		f.Limit = GetAllSafetyLimit
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	sortCol := "public_requests.created_at"
	if f.SortBy == "event_date" {
		sortCol = "public_requests.event_date"
	}
	order := "DESC"
	if f.Order == "asc" {
		order = "ASC"
	}

	where := "WHERE organizer_user_id = $1"
	args := []any{organizerUserID}
	n := 2
	if f.Status != "" {
		where += fmt.Sprintf(" AND status = $%d", n)
		args = append(args, f.Status)
		n++
	}
	if f.FromDay != "" {
		where += fmt.Sprintf(" AND event_date >= $%d::date", n)
		args = append(args, f.FromDay)
		n++
	}
	if f.ToDay != "" {
		where += fmt.Sprintf(" AND event_date <= $%d::date", n)
		args = append(args, f.ToDay)
		n++
	}

	var total int
	countQuery := `SELECT count(*) FROM public_requests ` + where
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count public requests: %w", err)
	}

	listQuery := fmt.Sprintf(
		`SELECT %s FROM public_requests %s ORDER BY %s %s NULLS LAST, id LIMIT $%d OFFSET $%d`,
		publicRequestFields, where, sortCol, order, n, n+1,
	)
	args = append(args, f.Limit, f.Offset)
	rows, err := r.pool.Query(ctx, listQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list public requests: %w", err)
	}
	defer rows.Close()

	out := make([]models.PublicRequest, 0)
	for rows.Next() {
		var req models.PublicRequest
		if err := scanPublicRequest(rows, &req, "scan public request"); err != nil {
			return nil, 0, err
		}
		out = append(out, req)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate public requests: %w", err)
	}
	if err := r.AttachDateConflicts(ctx, organizerUserID, out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// requestCursorPayload is the JSON shape inside an opaque cursor token.
type requestCursorPayload struct {
	T string `json:"t"` // RFC3339Nano UTC created_at
	I string `json:"i"` // uuid
}

// EncodeRequestCursor builds an opaque cursor from the last item of a page.
func EncodeRequestCursor(createdAt time.Time, id uuid.UUID) string {
	raw, _ := json.Marshal(requestCursorPayload{
		T: createdAt.UTC().Format(time.RFC3339Nano),
		I: id.String(),
	})
	return base64.RawURLEncoding.EncodeToString(raw)
}

// DecodeRequestCursor parses an opaque cursor. Empty string is first page (ok, nils).
func DecodeRequestCursor(cursor string) (createdAt *time.Time, id *uuid.UUID, err error) {
	cursor = strings.TrimSpace(cursor)
	if cursor == "" {
		return nil, nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid cursor encoding")
	}
	var p requestCursorPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, nil, fmt.Errorf("invalid cursor payload")
	}
	t, err := time.Parse(time.RFC3339Nano, p.T)
	if err != nil {
		// Accept RFC3339 without nanos for forward/back compat.
		t, err = time.Parse(time.RFC3339, p.T)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid cursor timestamp")
		}
	}
	uid, err := uuid.Parse(p.I)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid cursor id")
	}
	t = t.UTC()
	return &t, &uid, nil
}

// ListByOrganizerCursor returns a keyset page for mobile clients (#1121).
// Fetches limit+1 rows to compute has_more; nextCursor is set when more exist.
// Does not return a total count (avoids expensive COUNT on large inboxes).
func (r *PublicRequestRepo) ListByOrganizerCursor(
	ctx context.Context,
	organizerUserID uuid.UUID,
	f PublicRequestCursorFilters,
) (items []models.PublicRequest, nextCursor *string, err error) {
	if f.Limit <= 0 || f.Limit > GetAllSafetyLimit {
		f.Limit = 20
	}
	order := "DESC"
	cmp := "<" // next page in DESC = older than cursor
	if f.Order == "asc" {
		order = "ASC"
		cmp = ">"
	}

	where := "WHERE organizer_user_id = $1"
	args := []any{organizerUserID}
	n := 2
	if f.Status != "" {
		where += fmt.Sprintf(" AND status = $%d", n)
		args = append(args, f.Status)
		n++
	}
	if f.FromDay != "" {
		where += fmt.Sprintf(" AND event_date >= $%d::date", n)
		args = append(args, f.FromDay)
		n++
	}
	if f.ToDay != "" {
		where += fmt.Sprintf(" AND event_date <= $%d::date", n)
		args = append(args, f.ToDay)
		n++
	}
	if f.CursorCreatedAt != nil && f.CursorID != nil {
		// Composite keyset: (created_at, id) for stable seek under concurrent inserts.
		where += fmt.Sprintf(" AND (created_at, id) %s ($%d, $%d)", cmp, n, n+1)
		args = append(args, *f.CursorCreatedAt, *f.CursorID)
		n += 2
	}

	// Fetch one extra row to know if another page exists.
	listQuery := fmt.Sprintf(
		`SELECT %s FROM public_requests %s ORDER BY created_at %s, id %s LIMIT $%d`,
		publicRequestFields, where, order, order, n,
	)
	args = append(args, f.Limit+1)

	rows, err := r.pool.Query(ctx, listQuery, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("list public requests cursor: %w", err)
	}
	defer rows.Close()

	out := make([]models.PublicRequest, 0, f.Limit+1)
	for rows.Next() {
		var req models.PublicRequest
		if err := scanPublicRequest(rows, &req, "scan public request cursor"); err != nil {
			return nil, nil, err
		}
		out = append(out, req)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate public requests cursor: %w", err)
	}

	if len(out) > f.Limit {
		last := out[f.Limit-1]
		tok := EncodeRequestCursor(last.CreatedAt, last.ID)
		nextCursor = &tok
		out = out[:f.Limit]
	}
	if err := r.AttachDateConflicts(ctx, organizerUserID, out); err != nil {
		return nil, nil, err
	}
	return out, nextCursor, nil
}

// UpdateStatus transitions a request to newStatus and bumps last_status_change
// + updated_at. declinedReason is optional (only meaningful for declined_*).
// Returns pgx.ErrNoRows if the row is missing or belongs to another organizer.
func (r *PublicRequestRepo) UpdateStatus(ctx context.Context, id, organizerUserID uuid.UUID, newStatus models.RequestStatus, declinedReason *string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE public_requests
		SET status = $3,
		    declined_reason = $4,
		    last_status_change = NOW(),
		    updated_at = NOW()
		WHERE id = $1 AND organizer_user_id = $2`,
		id, organizerUserID, string(newStatus), declinedReason)
	if err != nil {
		return fmt.Errorf("update public request status: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update public request status: %w", pgx.ErrNoRows)
	}
	return nil
}

// SetEventID links a request to a created Event (conversion to event, status=booked).
// Returns pgx.ErrNoRows if the request is missing or foreign.
func (r *PublicRequestRepo) SetEventID(ctx context.Context, id, organizerUserID, eventID uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE public_requests
		SET event_id = $3, status = $4, last_status_change = NOW(), updated_at = NOW()
		WHERE id = $1 AND organizer_user_id = $2`,
		id, organizerUserID, eventID, string(models.RequestStatusBooked))
	if err != nil {
		return fmt.Errorf("set public request event id: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("set public request event id: %w", pgx.ErrNoRows)
	}
	return nil
}

// MarkRead flags a request as read by the organizer.
func (r *PublicRequestRepo) MarkRead(ctx context.Context, id, organizerUserID uuid.UUID) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE public_requests SET is_read = true, updated_at = NOW()
		 WHERE id = $1 AND organizer_user_id = $2`,
		id, organizerUserID)
	if err != nil {
		return fmt.Errorf("mark public request read: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("mark public request read: %w", pgx.ErrNoRows)
	}
	return nil
}

// CountUnreadByOrganizer returns the number of unread requests (for the badge).
func (r *PublicRequestRepo) CountUnreadByOrganizer(ctx context.Context, organizerUserID uuid.UUID) (int, error) {
	var count int
	err := r.pool.QueryRow(ctx,
		`SELECT count(*) FROM public_requests WHERE organizer_user_id = $1 AND is_read = false`,
		organizerUserID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count unread public requests: %w", err)
	}
	return count, nil
}

// CountPendingByOrganizer returns the number of pending requests for an
// organizer. Used by the anti-spam cap (PRD §3.4) before accepting a new request.
func (r *PublicRequestRepo) CountPendingByOrganizer(ctx context.Context, organizerUserID uuid.UUID) (int, error) {
	var count int
	err := r.pool.QueryRow(ctx,
		`SELECT count(*) FROM public_requests
		 WHERE organizer_user_id = $1 AND status = $2`,
		organizerUserID, string(models.RequestStatusPending)).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count pending public requests: %w", err)
	}
	return count, nil
}

// ExpireStale marks requests past the inactivity threshold as expired.
// Only non-terminal, "active" statuses are eligible. Returns the number expired.
func (r *PublicRequestRepo) ExpireStale(ctx context.Context, inactiveDays int) (int, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE public_requests
		SET status = $1, last_status_change = NOW(), updated_at = NOW()
		WHERE status IN ('pending', 'info_requested', 'responded', 'accepted_by_client')
		  AND last_status_change < NOW() - ($2 * INTERVAL '1 day')`,
		string(models.RequestStatusExpired), inactiveDays)
	if err != nil {
		return 0, fmt.Errorf("expire stale public requests: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// --- PublicResponse ---

const publicResponseFields = `
	id, request_id, quote_amount, currency, inclusions, to_char(valid_until, 'YYYY-MM-DD') AS valid_until, message, created_at`

// CreateResponse inserts an organizer quote reply. The caller (service) is
// responsible for transitioning the parent request to "responded".
func (r *PublicRequestRepo) CreateResponse(ctx context.Context, resp *models.PublicResponse) error {
	return r.createResponseWith(ctx, r.pool, resp)
}

// CreateResponseTx inserts a response inside an existing transaction.
func (r *PublicRequestRepo) CreateResponseTx(ctx context.Context, tx pgx.Tx, resp *models.PublicResponse) error {
	return r.createResponseWith(ctx, tx, resp)
}

func (r *PublicRequestRepo) createResponseWith(ctx context.Context, q queryRower, resp *models.PublicResponse) error {
	inclusionsJSON, err := json.Marshal(resp.Inclusions)
	if err != nil {
		return fmt.Errorf("marshal inclusions: %w", err)
	}
	if resp.Inclusions == nil {
		resp.Inclusions = []string{}
	}
	if resp.Currency == "" {
		resp.Currency = "MXN"
	}
	query := `
		INSERT INTO public_responses
			(request_id, organizer_user_id, quote_amount, currency, inclusions, valid_until, message)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING ` + publicResponseFields
	return scanPublicResponse(
		q.QueryRow(ctx, query,
			resp.RequestID, resp.OrganizerUserID, resp.QuoteAmount, resp.Currency,
			inclusionsJSON, resp.ValidUntil, resp.Message),
		resp,
		"create public response",
	)
}

// SetEventIDTx links request → event and sets booked inside a transaction.
func (r *PublicRequestRepo) SetEventIDTx(ctx context.Context, tx pgx.Tx, id, organizerUserID, eventID uuid.UUID) error {
	tag, err := tx.Exec(ctx, `
		UPDATE public_requests
		SET event_id = $3, status = $4, last_status_change = NOW(), updated_at = NOW()
		WHERE id = $1 AND organizer_user_id = $2`,
		id, organizerUserID, eventID, string(models.RequestStatusBooked))
	if err != nil {
		return fmt.Errorf("set public request event id: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("set public request event id: %w", pgx.ErrNoRows)
	}
	return nil
}

// UpdateStatusTx transitions status inside a transaction.
func (r *PublicRequestRepo) UpdateStatusTx(ctx context.Context, tx pgx.Tx, id, organizerUserID uuid.UUID, newStatus models.RequestStatus, declinedReason *string) error {
	tag, err := tx.Exec(ctx, `
		UPDATE public_requests
		SET status = $3,
		    declined_reason = $4,
		    last_status_change = NOW(),
		    updated_at = NOW()
		WHERE id = $1 AND organizer_user_id = $2`,
		id, organizerUserID, string(newStatus), declinedReason)
	if err != nil {
		return fmt.Errorf("update public request status: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update public request status: %w", pgx.ErrNoRows)
	}
	return nil
}

// ListResponsesByRequest returns the response history for a request, scoped to
// the organizer (404 path: caller checks ownership of the parent request first).
func (r *PublicRequestRepo) ListResponsesByRequest(ctx context.Context, requestID, organizerUserID uuid.UUID) ([]models.PublicResponse, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+publicResponseFields+`
		 FROM public_responses
		 WHERE request_id = $1 AND organizer_user_id = $2
		 ORDER BY created_at ASC`,
		requestID, organizerUserID)
	if err != nil {
		return nil, fmt.Errorf("list public responses: %w", err)
	}
	defer rows.Close()

	out := make([]models.PublicResponse, 0)
	for rows.Next() {
		var resp models.PublicResponse
		if err := scanPublicResponse(rows, &resp, "scan public response"); err != nil {
			return nil, err
		}
		out = append(out, resp)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate public responses: %w", err)
	}
	return out, nil
}

// AttachDateConflicts batch-populates DateConflict for active, non-converted
// requests against non-cancelled events and unavailable_dates (2 queries max).
func (r *PublicRequestRepo) AttachDateConflicts(ctx context.Context, organizerUserID uuid.UUID, requests []models.PublicRequest) error {
	dateSet := make(map[string]struct{})
	for i := range requests {
		if !isActiveRequestForConflict(&requests[i]) {
			continue
		}
		d := strings.TrimSpace(*requests[i].EventDate)
		if d != "" {
			dateSet[d] = struct{}{}
		}
	}
	if len(dateSet) == 0 {
		return nil
	}

	dates := make([]string, 0, len(dateSet))
	for d := range dateSet {
		dates = append(dates, d)
	}

	eventCounts := make(map[string]int, len(dates))
	evRows, err := r.pool.Query(ctx, `
		SELECT to_char(event_date, 'YYYY-MM-DD'), COUNT(*)
		FROM events
		WHERE user_id = $1
		  AND event_date = ANY($2::date[])
		  AND status <> 'cancelled'
		GROUP BY event_date`,
		organizerUserID, dates,
	)
	if err != nil {
		return fmt.Errorf("check request event conflicts: %w", err)
	}
	defer evRows.Close()
	for evRows.Next() {
		var day string
		var cnt int
		if err := evRows.Scan(&day, &cnt); err != nil {
			return fmt.Errorf("scan request event conflict: %w", err)
		}
		eventCounts[day] = cnt
	}
	if err := evRows.Err(); err != nil {
		return fmt.Errorf("iterate request event conflicts: %w", err)
	}

	unavailableReasons := make(map[string]*string)
	unavailableSet := make(map[string]bool)
	unRows, err := r.pool.Query(ctx, `
		SELECT DISTINCT ON (d) to_char(d, 'YYYY-MM-DD'), ud.reason
		FROM unnest($2::date[]) AS d
		JOIN unavailable_dates ud
		  ON ud.user_id = $1
		 AND ud.start_date <= d
		 AND ud.end_date >= d
		ORDER BY d, ud.start_date ASC`,
		organizerUserID, dates,
	)
	if err != nil {
		return fmt.Errorf("check request unavailable conflicts: %w", err)
	}
	defer unRows.Close()
	for unRows.Next() {
		var day string
		var reason *string
		if err := unRows.Scan(&day, &reason); err != nil {
			return fmt.Errorf("scan request unavailable conflict: %w", err)
		}
		unavailableSet[day] = true
		if reason != nil && strings.TrimSpace(*reason) != "" {
			rStr := strings.TrimSpace(*reason)
			unavailableReasons[day] = &rStr
		}
	}
	if err := unRows.Err(); err != nil {
		return fmt.Errorf("iterate request unavailable conflicts: %w", err)
	}

	for i := range requests {
		if !isActiveRequestForConflict(&requests[i]) {
			continue
		}
		day := strings.TrimSpace(*requests[i].EventDate)
		cnt := eventCounts[day]
		unavail := unavailableSet[day]
		if cnt > 0 || unavail {
			requests[i].DateConflict = &models.RequestDateConflict{
				EventsCount:       cnt,
				IsUnavailable:     unavail,
				UnavailableReason: unavailableReasons[day],
			}
		}
	}
	return nil
}

func isActiveRequestForConflict(req *models.PublicRequest) bool {
	if req.EventID != nil || req.EventDate == nil || strings.TrimSpace(*req.EventDate) == "" {
		return false
	}
	switch req.Status {
	case models.RequestStatusPending,
		models.RequestStatusInfoRequested,
		models.RequestStatusResponded,
		models.RequestStatusAcceptedByClient:
		return true
	default:
		return false
	}
}

// --- scanners ---
// rowScanner is shared with public_profile_repo.go (package-level interface
// abstracting *pgx.Row and pgx.Rows so scan helpers work for single + iteration).

func scanPublicRequest(sc rowScanner, req *models.PublicRequest, wrap string) error {
	var (
		servicesRaw     []byte
		packageQuoteRaw []byte
		statusStr       string
		sourceStr       string
		modeStr         string
		eventDate       *string
		location        *string
		city            *string
		contactName     *string
		contactPhone    *string
		eventType       *string
		message         *string
		declinedReason  *string
	)
	err := sc.Scan(
		&req.ID, &req.OrganizerUserID, &req.ClientToken, &req.ContactEmail, &contactName, &contactPhone,
		&eventType, &eventDate, &location, &city, &req.GuestCount, &req.Budget, &req.Currency,
		&servicesRaw, &message, &packageQuoteRaw, &statusStr, &sourceStr, &req.LinkID, &modeStr, &req.IsRead, &req.EventID, &declinedReason,
		&req.LastStatusChange, &req.CreatedAt, &req.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("%s: %w", wrap, err)
	}
	if len(servicesRaw) > 0 && string(servicesRaw) != "null" {
		if err := json.Unmarshal(servicesRaw, &req.Services); err != nil {
			return fmt.Errorf("%s: unmarshal services: %w", wrap, err)
		}
	}
	if len(req.Services) == 0 {
		req.Services = []models.PublicRequestServiceSnapshot{}
	}
	for i := range req.Services {
		if req.Services[i].Qty <= 0 {
			req.Services[i].Qty = 1
		}
	}
	if len(packageQuoteRaw) > 0 && string(packageQuoteRaw) != "null" {
		var snap models.PackageQuoteSnapshot
		if err := json.Unmarshal(packageQuoteRaw, &snap); err != nil {
			return fmt.Errorf("%s: unmarshal package_quote: %w", wrap, err)
		}
		req.PackageQuote = &snap
	}
	req.Status = models.RequestStatus(statusStr)
	req.Source = models.RequestSource(sourceStr)
	if req.Source == "" {
		req.Source = models.RequestSourcePublicProfile
	}
	req.SubmitMode = models.SubmitMode(modeStr)
	if req.SubmitMode == "" {
		req.SubmitMode = models.SubmitModeStandard
	}
	req.ContactName = contactName
	req.ContactPhone = contactPhone
	req.EventType = eventType
	req.EventDate = eventDate
	req.Location = location
	req.City = city
	req.Message = message
	req.DeclinedReason = declinedReason
	return nil
}

func scanPublicResponse(sc rowScanner, resp *models.PublicResponse, wrap string) error {
	var (
		inclusionsRaw []byte
		validUntil    *string
		message       *string
	)
	err := sc.Scan(
		&resp.ID, &resp.RequestID, &resp.QuoteAmount, &resp.Currency,
		&inclusionsRaw, &validUntil, &message, &resp.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("%s: %w", wrap, err)
	}
	if len(inclusionsRaw) > 0 && string(inclusionsRaw) != "null" {
		if err := json.Unmarshal(inclusionsRaw, &resp.Inclusions); err != nil {
			return fmt.Errorf("%s: unmarshal inclusions: %w", wrap, err)
		}
	}
	if len(resp.Inclusions) == 0 {
		resp.Inclusions = []string{}
	}
	resp.ValidUntil = validUntil
	resp.Message = message
	return nil
}
