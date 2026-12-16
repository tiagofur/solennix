package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Product event names accepted from clients. Every other activation step is
// derived from existing tables, so this list only covers actions that leave
// no row anywhere else.
const (
	ProductEventQuickQuoteExported = "quick_quote_exported"
	ProductEventQuoteShared        = "quote_shared"
	ProductEventPortalLinkShared   = "portal_link_shared"
)

// IsProductEventName reports whether name is an accepted product event.
func IsProductEventName(name string) bool {
	switch name {
	case ProductEventQuickQuoteExported, ProductEventQuoteShared, ProductEventPortalLinkShared:
		return true
	}
	return false
}

// ActivationFunnelDays is the signup window of the activation funnel.
const ActivationFunnelDays = 30

// MaxActivationCohortWeeks caps the cohort table (activity history starts at
// migration 079, so older cohorts would read as churned).
const MaxActivationCohortWeeks = 12

// ActivationFunnel counts organizers who signed up in the window and reached
// each step at least once. Steps are cumulative facts, not a strict sequence.
type ActivationFunnel struct {
	WindowDays     int `json:"window_days"`
	Registered     int `json:"registered"`
	CatalogReady   int `json:"catalog_ready"`
	FirstQuote     int `json:"first_quote"`
	QuoteShared    int `json:"quote_shared"`
	ClientViewed   int `json:"client_viewed"`
	EventConfirmed int `json:"event_confirmed"`
	PaymentLogged  int `json:"payment_logged"`
	// SharedWithin7d is the activation target: shared a quote or portal link
	// within 7 days of signing up.
	SharedWithin7d int `json:"shared_within_7d"`
}

// ActivationByVertical splits the funnel window by starter-catalog vertical
// ("none" = did not use a starter catalog).
type ActivationByVertical struct {
	Vertical       string `json:"vertical"`
	Registered     int    `json:"registered"`
	SharedWithin7d int    `json:"shared_within_7d"`
	EventConfirmed int    `json:"event_confirmed"`
}

// ActivationCohort is one weekly signup cohort (weeks start Monday, UTC).
// Active[k] is how many came back in week k+1 after the signup week; nil when
// that week has not finished yet.
type ActivationCohort struct {
	WeekStart string `json:"week_start"`
	Size      int    `json:"size"`
	Active    []*int `json:"active"`
}

// ActivationReport is the admin activation and retention report.
type ActivationReport struct {
	Funnel     ActivationFunnel       `json:"funnel"`
	ByVertical []ActivationByVertical `json:"by_vertical"`
	Cohorts    []ActivationCohort     `json:"cohorts"`
}

// AnalyticsRepo stores product events and builds the activation report.
type AnalyticsRepo struct {
	pool *pgxpool.Pool
}

func NewAnalyticsRepo(pool *pgxpool.Pool) *AnalyticsRepo {
	return &AnalyticsRepo{pool: pool}
}

// RecordProductEvent stores one client-side product event.
func (r *AnalyticsRepo) RecordProductEvent(ctx context.Context, userID uuid.UUID, name, platform string) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO product_events (user_id, name, platform) VALUES ($1, $2, $3)`,
		userID, name, platform)
	if err != nil {
		return fmt.Errorf("record product event: %w", err)
	}
	return nil
}

// signupCohortSQL selects end-user organizers, the same population as the
// admin platform stats.
const signupCohortSQL = `
	SELECT id, created_at FROM users
	WHERE role = 'user' AND COALESCE(account_status, 'active') = 'active'
	  AND deleted_at IS NULL AND created_at >= $1`

// Per-user step predicates over the cohort alias c.
const (
	stepCatalogSQL = `(EXISTS (SELECT 1 FROM products p WHERE p.user_id = c.id)
		OR EXISTS (SELECT 1 FROM inventory i WHERE i.user_id = c.id))`
	stepQuoteSQL = `(EXISTS (SELECT 1 FROM events e WHERE e.user_id = c.id)
		OR EXISTS (SELECT 1 FROM product_events pe WHERE pe.user_id = c.id AND pe.name = 'quick_quote_exported'))`
	stepSharedSQL = `(EXISTS (SELECT 1 FROM event_public_links l WHERE l.user_id = c.id)
		OR EXISTS (SELECT 1 FROM product_events pe WHERE pe.user_id = c.id AND pe.name IN ('quote_shared', 'portal_link_shared')))`
	stepViewedSQL     = `EXISTS (SELECT 1 FROM event_public_links l WHERE l.user_id = c.id AND l.first_viewed_at IS NOT NULL)`
	stepConfirmedSQL  = `EXISTS (SELECT 1 FROM events e WHERE e.user_id = c.id AND e.status IN ('confirmed', 'completed'))`
	stepPaymentSQL    = `EXISTS (SELECT 1 FROM payments pay WHERE pay.user_id = c.id)`
	sharedWithin7dSQL = `(EXISTS (SELECT 1 FROM event_public_links l WHERE l.user_id = c.id AND l.created_at < c.created_at + INTERVAL '7 days')
		OR EXISTS (SELECT 1 FROM product_events pe WHERE pe.user_id = c.id AND pe.name IN ('quote_shared', 'portal_link_shared')
			AND pe.occurred_at < c.created_at + INTERVAL '7 days'))`
)

// GetActivationReport builds the funnel for signups in the last
// ActivationFunnelDays and the weekly retention of the last `weeks` cohorts.
func (r *AnalyticsRepo) GetActivationReport(ctx context.Context, weeks int, now time.Time) (*ActivationReport, error) {
	if weeks < 1 {
		weeks = 1
	}
	if weeks > MaxActivationCohortWeeks {
		weeks = MaxActivationCohortWeeks
	}
	now = now.UTC()
	report := &ActivationReport{
		Funnel:     ActivationFunnel{WindowDays: ActivationFunnelDays},
		ByVertical: []ActivationByVertical{},
		Cohorts:    []ActivationCohort{},
	}

	since := now.AddDate(0, 0, -ActivationFunnelDays)
	f := &report.Funnel
	if err := r.pool.QueryRow(ctx, `
		WITH c AS (`+signupCohortSQL+`)
		SELECT COUNT(*),
			COUNT(*) FILTER (WHERE `+stepCatalogSQL+`),
			COUNT(*) FILTER (WHERE `+stepQuoteSQL+`),
			COUNT(*) FILTER (WHERE `+stepSharedSQL+`),
			COUNT(*) FILTER (WHERE `+stepViewedSQL+`),
			COUNT(*) FILTER (WHERE `+stepConfirmedSQL+`),
			COUNT(*) FILTER (WHERE `+stepPaymentSQL+`),
			COUNT(*) FILTER (WHERE `+sharedWithin7dSQL+`)
		FROM c`, since,
	).Scan(&f.Registered, &f.CatalogReady, &f.FirstQuote, &f.QuoteShared,
		&f.ClientViewed, &f.EventConfirmed, &f.PaymentLogged, &f.SharedWithin7d); err != nil {
		return nil, fmt.Errorf("activation funnel: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
		WITH c AS (`+signupCohortSQL+`)
		SELECT COALESCE(oc.vertical, 'none') AS vertical, COUNT(*),
			COUNT(*) FILTER (WHERE `+sharedWithin7dSQL+`),
			COUNT(*) FILTER (WHERE `+stepConfirmedSQL+`)
		FROM c LEFT JOIN onboarding_choices oc ON oc.user_id = c.id
		GROUP BY 1 ORDER BY 2 DESC, 1`, since)
	if err != nil {
		return nil, fmt.Errorf("activation by vertical: %w", err)
	}
	for rows.Next() {
		var v ActivationByVertical
		if err := rows.Scan(&v.Vertical, &v.Registered, &v.SharedWithin7d, &v.EventConfirmed); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan activation by vertical: %w", err)
		}
		report.ByVertical = append(report.ByVertical, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("activation by vertical rows: %w", err)
	}

	cohorts, err := r.weeklyCohorts(ctx, weeks, now)
	if err != nil {
		return nil, err
	}
	report.Cohorts = cohorts
	return report, nil
}

// mondayUTC returns 00:00 UTC of the Monday of t's week.
func mondayUTC(t time.Time) time.Time {
	t = t.UTC()
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	offset := (int(day.Weekday()) + 6) % 7 // Monday = 0
	return day.AddDate(0, 0, -offset)
}

func (r *AnalyticsRepo) weeklyCohorts(ctx context.Context, weeks int, now time.Time) ([]ActivationCohort, error) {
	currentWeek := mondayUTC(now)
	first := currentWeek.AddDate(0, 0, -7*(weeks-1))

	cohorts := make([]ActivationCohort, weeks)
	index := make(map[string]int, weeks)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	for i := 0; i < weeks; i++ {
		start := first.AddDate(0, 0, 7*i)
		key := start.Format("2006-01-02")
		index[key] = i
		// Follow-up weeks after the signup week that fit before the current week.
		followUps := weeks - 1 - i
		active := make([]*int, followUps)
		for k := 0; k < followUps; k++ {
			if !start.AddDate(0, 0, 7*(k+2)).After(today) {
				zero := 0
				active[k] = &zero
			}
		}
		cohorts[i] = ActivationCohort{WeekStart: key, Active: active}
	}

	sizeRows, err := r.pool.Query(ctx, `
		WITH c AS (`+signupCohortSQL+`)
		SELECT to_char(date_trunc('week', c.created_at AT TIME ZONE 'UTC'), 'YYYY-MM-DD'), COUNT(*)
		FROM c GROUP BY 1`, first)
	if err != nil {
		return nil, fmt.Errorf("cohort sizes: %w", err)
	}
	for sizeRows.Next() {
		var week string
		var size int
		if err := sizeRows.Scan(&week, &size); err != nil {
			sizeRows.Close()
			return nil, fmt.Errorf("scan cohort size: %w", err)
		}
		if i, ok := index[week]; ok {
			cohorts[i].Size = size
		}
	}
	sizeRows.Close()
	if err := sizeRows.Err(); err != nil {
		return nil, fmt.Errorf("cohort size rows: %w", err)
	}

	activeRows, err := r.pool.Query(ctx, `
		WITH c AS (`+signupCohortSQL+`),
		cw AS (SELECT id, date_trunc('week', created_at AT TIME ZONE 'UTC')::date AS week FROM c)
		SELECT to_char(cw.week, 'YYYY-MM-DD'), (d.activity_date - cw.week) / 7 AS k, COUNT(DISTINCT cw.id)
		FROM cw JOIN user_activity_days d ON d.user_id = cw.id
		WHERE d.activity_date >= cw.week + 7
		GROUP BY 1, 2`, first)
	if err != nil {
		return nil, fmt.Errorf("cohort activity: %w", err)
	}
	defer activeRows.Close()
	for activeRows.Next() {
		var week string
		var k, count int
		if err := activeRows.Scan(&week, &k, &count); err != nil {
			return nil, fmt.Errorf("scan cohort activity: %w", err)
		}
		i, ok := index[week]
		if !ok || k < 1 || k > len(cohorts[i].Active) || cohorts[i].Active[k-1] == nil {
			continue
		}
		n := count
		cohorts[i].Active[k-1] = &n
	}
	if err := activeRows.Err(); err != nil {
		return nil, fmt.Errorf("cohort activity rows: %w", err)
	}
	return cohorts, nil
}
