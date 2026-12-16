package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestActivationReportIntegration(t *testing.T) {
	pool := openTestPool(t)
	defer pool.Close()
	resetDatabase(t, pool)
	ctx := context.Background()
	repo := NewAnalyticsRepo(pool)

	// Fixed clock: Wednesday noon of the current week, so cohorts are stable.
	week := mondayUTC(time.Now())
	now := week.AddDate(0, 0, 2).Add(12 * time.Hour)

	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := pool.Exec(ctx, sql, args...)
		require.NoError(t, err)
	}
	signup := func(email string, at time.Time) uuid.UUID {
		t.Helper()
		id := seedUser(t, pool, email)
		exec(`UPDATE users SET created_at = $2 WHERE id = $1`, id, at)
		return id
	}

	// A: this week, full journey through the portal, starter catalog "catering".
	a := signup("a@test.dev", week.AddDate(0, 0, 1))
	seedProduct(t, pool, a, "Taquiza")
	clientA := seedClient(t, pool, a, "Cliente A")
	eventA := seedEvent(t, pool, a, clientA, "2027-01-20")
	exec(`UPDATE events SET status = 'confirmed' WHERE id = $1`, eventA)
	exec(`INSERT INTO event_public_links (event_id, user_id, token, created_at, first_viewed_at)
		VALUES ($1, $2, 'tok-a', $3, $3)`, eventA, a, week.AddDate(0, 0, 1).Add(time.Hour))
	exec(`INSERT INTO payments (event_id, user_id, amount) VALUES ($1, $2, 500)`, eventA, a)
	exec(`INSERT INTO onboarding_choices (user_id, vertical, starter_products) VALUES ($1, 'catering', 6)`, a)

	// B: last week, quick quote exported, shared only after 8 days.
	bAt := week.AddDate(0, 0, -6)
	b := signup("b@test.dev", bAt)
	require.NoError(t, repo.RecordProductEvent(ctx, b, ProductEventQuickQuoteExported, "ios"))
	exec(`INSERT INTO product_events (user_id, name, platform, occurred_at) VALUES ($1, 'quote_shared', 'ios', $2)`,
		b, bAt.AddDate(0, 0, 8))

	// D: two weeks ago, nothing done, came back the following week and this week.
	d := signup("d@test.dev", week.AddDate(0, 0, -14).Add(time.Hour))
	exec(`INSERT INTO user_activity_days (user_id, activity_date, platform) VALUES
		($1, $2, 'web'), ($1, $3, 'web')`, d, week.AddDate(0, 0, -5), week.AddDate(0, 0, 1))

	// C: outside the funnel window and the cohort range.
	signup("c@test.dev", week.AddDate(0, 0, -60))

	report, err := repo.GetActivationReport(ctx, 3, now)
	require.NoError(t, err)

	assert.Equal(t, ActivationFunnel{
		WindowDays: 30, Registered: 3, CatalogReady: 1, FirstQuote: 2, QuoteShared: 2,
		ClientViewed: 1, EventConfirmed: 1, PaymentLogged: 1, SharedWithin7d: 1,
	}, report.Funnel)

	assert.Equal(t, []ActivationByVertical{
		{Vertical: "none", Registered: 2},
		{Vertical: "catering", Registered: 1, SharedWithin7d: 1, EventConfirmed: 1},
	}, report.ByVertical)

	require.Len(t, report.Cohorts, 3)
	c0 := report.Cohorts[0]
	assert.Equal(t, week.AddDate(0, 0, -14).Format("2006-01-02"), c0.WeekStart)
	assert.Equal(t, 1, c0.Size)
	require.Len(t, c0.Active, 2)
	require.NotNil(t, c0.Active[0])
	assert.Equal(t, 1, *c0.Active[0])
	assert.Nil(t, c0.Active[1], "current week is not over")

	c1 := report.Cohorts[1]
	assert.Equal(t, 1, c1.Size)
	assert.Equal(t, []*int{nil}, c1.Active)

	c2 := report.Cohorts[2]
	assert.Equal(t, week.Format("2006-01-02"), c2.WeekStart)
	assert.Equal(t, 1, c2.Size)
	assert.Empty(t, c2.Active)
}

func TestMondayUTC(t *testing.T) {
	wed := time.Date(2026, 12, 16, 15, 0, 0, 0, time.UTC)
	assert.Equal(t, time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), mondayUTC(wed))
	sun := time.Date(2026, 12, 20, 23, 0, 0, 0, time.UTC)
	assert.Equal(t, time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), mondayUTC(sun))
	mon := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	assert.Equal(t, mon, mondayUTC(mon))
}
