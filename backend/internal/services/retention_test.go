package services

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/pashagolub/pgxmock/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tiagofur/solennix-backend/internal/models"
)

// --- weekly summary: skip empty ---

func TestSendWeeklySummaryEmails_GivenUserWithNothingToReport_WhenCalled_ThenSkipsThem(t *testing.T) {
	store := newQueryGuardStore(t)
	defer store.Close()

	active, quiet := uuid.New(), uuid.New()
	emails := &fakeEmailSender{}

	store.inner.ExpectQuery(`(?s)SELECT id, email, name FROM users\s+WHERE email_weekly_summary = true`).
		WillReturnRows(pgxmock.NewRows([]string{"id", "email", "name"}).
			AddRow(active, "ana@example.com", "Ana").
			AddRow(quiet, "beto@example.com", "Beto"))
	store.inner.ExpectQuery(`(?s)SELECT user_id, service_type, to_char\(event_date, 'YYYY-MM-DD'\) as event_date`).
		WithArgs(pgxmock.AnyArg()).
		WillReturnRows(pgxmock.NewRows([]string{"user_id", "service_type", "event_date"}).
			AddRow(active, "Boda", "2026-12-20"))
	store.inner.ExpectQuery(`(?s)SELECT user_id, COALESCE\(SUM\(amount\), 0\), COUNT\(\*\)`).
		WithArgs(pgxmock.AnyArg()).
		WillReturnRows(pgxmock.NewRows([]string{"user_id", "total_amount", "payment_count"}))

	svc := NewNotificationService(&PushService{enabled: false}, &mockDeviceTokenFetcher{}, store, emails)
	svc.SendWeeklySummaryEmails(context.Background())

	require.NoError(t, store.ExpectationsWereMet())
	require.Len(t, emails.weekly, 1)
	assert.Equal(t, "ana@example.com", emails.weekly[0].email)
}

// --- weekly tips rotation ---

func TestWeeklyTipHTML_RotatesByWeekAndLocalizes(t *testing.T) {
	a := weeklyTipHTML("es", 1)
	b := weeklyTipHTML("es", 2)
	assert.NotEqual(t, a, b, "consecutive weeks must show different tips")
	assert.Equal(t, a, weeklyTipHTML("es", 1+len(weeklyTips)), "rotation wraps around the catalog")
	assert.Contains(t, a, "Tip de la semana")
	assert.Contains(t, weeklyTipHTML("en", 1), "Tip of the week")
}

// --- unsubscribe token ---

func TestLifecycleUnsubscribeToken_VerifiesOnlyForSameUserAndSecret(t *testing.T) {
	secret := strings.Repeat("s", 32)
	user := uuid.New()
	tok := LifecycleUnsubscribeToken(secret, user)

	assert.True(t, VerifyLifecycleUnsubscribeToken(secret, user, tok))
	assert.False(t, VerifyLifecycleUnsubscribeToken(secret, uuid.New(), tok), "token must not work for another user")
	assert.False(t, VerifyLifecycleUnsubscribeToken(strings.Repeat("x", 32), user, tok), "token must not work with another secret")
	assert.False(t, VerifyLifecycleUnsubscribeToken(secret, user, ""))
}

// --- lifecycle job ---

type lifecycleCall struct {
	userID     uuid.UUID
	verify     bool
	final      bool
	token      string
	step       ActivationStep
	reengage   bool
	upcoming   int
	openQuotes int
}

type fakeLifecycleSender struct {
	calls []lifecycleCall
}

func (f *fakeLifecycleSender) SendActivationLocalized(_, _, _ string, userID uuid.UUID, step ActivationStep) error {
	f.calls = append(f.calls, lifecycleCall{userID: userID, step: step})
	return nil
}

func (f *fakeLifecycleSender) SendReengagementLocalized(_, _, _ string, userID uuid.UUID, upcoming, openQuotes int) error {
	f.calls = append(f.calls, lifecycleCall{userID: userID, reengage: true, upcoming: upcoming, openQuotes: openQuotes})
	return nil
}

func (f *fakeLifecycleSender) SendVerificationReminderLocalized(_, _, _ string, userID uuid.UUID, token string, final bool) error {
	f.calls = append(f.calls, lifecycleCall{userID: userID, verify: true, final: final, token: token})
	return nil
}

func expectNoVerifyCandidates(mock pgxmock.PgxPoolIface) {
	cols := []string{"id", "email", "name", "preferred_language"}
	for _, kind := range []string{lifecycleKindVerifyD1, lifecycleKindVerifyD3} {
		mock.ExpectQuery(`(?s)FROM users u.*email_verified_at IS NULL`).
			WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg(), kind, pgxmock.AnyArg(), pgxmock.AnyArg()).
			WillReturnRows(pgxmock.NewRows(cols))
	}
}

func TestLifecycleRun_SendsVerificationReminderWithFreshToken(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()

	unverified := uuid.New()
	cols := []string{"id", "email", "name", "preferred_language"}
	mock.ExpectQuery(`(?s)FROM users u.*email_verified_at IS NULL`).
		WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg(), lifecycleKindVerifyD1, pgxmock.AnyArg(), pgxmock.AnyArg()).
		WillReturnRows(pgxmock.NewRows(cols).AddRow(unverified, "u@example.com", "U", "es"))
	mock.ExpectExec(`(?s)UPDATE users SET\s+email_verification_token_hash = \$2.*WHERE id = \$1 AND email_verified_at IS NULL`).
		WithArgs(unverified, pgxmock.AnyArg(), VerificationReminderTokenTTL.Seconds()).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectExec(`INSERT INTO lifecycle_email_log`).
		WithArgs(unverified, lifecycleKindVerifyD1).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectQuery(`(?s)FROM users u.*email_verified_at IS NULL`).
		WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg(), lifecycleKindVerifyD3, pgxmock.AnyArg(), pgxmock.AnyArg()).
		WillReturnRows(pgxmock.NewRows(cols))
	for _, kind := range []string{lifecycleKindActivationD1, lifecycleKindActivationD3, lifecycleKindActivationD7} {
		mock.ExpectQuery(`(?s)FROM users u`).
			WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg(), kind, pgxmock.AnyArg()).
			WillReturnRows(pgxmock.NewRows(cols))
	}
	reengageCols := []string{"id", "email", "name", "preferred_language", "upcoming", "open_quotes"}
	for _, kind := range []string{lifecycleKindReengage14, lifecycleKindReengage30} {
		mock.ExpectQuery(`(?s)FROM users u.*last_active_at`).
			WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg(), kind, pgxmock.AnyArg()).
			WillReturnRows(pgxmock.NewRows(reengageCols))
	}

	sender := &fakeLifecycleSender{}
	res, err := NewLifecycleEmailService(mock, sender).Run(context.Background())

	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
	assert.Equal(t, LifecycleResult{Verification: 1}, res)
	require.Len(t, sender.calls, 1)
	assert.True(t, sender.calls[0].verify)
	assert.False(t, sender.calls[0].final)
	assert.Len(t, sender.calls[0].token, 43, "32 random bytes, base64url without padding")
}

func TestLifecycleRun_SendsDueEmailsOncePerUserAndLogsThem(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()

	newUser, quietUser := uuid.New(), uuid.New()
	expectNoVerifyCandidates(mock)
	activationCols := []string{"id", "email", "name", "preferred_language"}
	reengageCols := []string{"id", "email", "name", "preferred_language", "upcoming", "open_quotes"}

	// activation_d1: one new user with no events.
	mock.ExpectQuery(`(?s)FROM users u.*NOT EXISTS \(SELECT 1 FROM events`).
		WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg(), lifecycleKindActivationD1, pgxmock.AnyArg()).
		WillReturnRows(pgxmock.NewRows(activationCols).AddRow(newUser, "new@example.com", "Nueva", "es"))
	mock.ExpectExec(`INSERT INTO lifecycle_email_log`).
		WithArgs(newUser, lifecycleKindActivationD1).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	// activation_d3 / d7: nobody due.
	mock.ExpectQuery(`(?s)FROM users u`).
		WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg(), lifecycleKindActivationD3, pgxmock.AnyArg()).
		WillReturnRows(pgxmock.NewRows(activationCols))
	mock.ExpectQuery(`(?s)FROM users u`).
		WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg(), lifecycleKindActivationD7, pgxmock.AnyArg()).
		WillReturnRows(pgxmock.NewRows(activationCols))
	// reengage_14: a quiet organizer with pending work — plus the new user
	// again, who must be skipped (one lifecycle email per user per run).
	mock.ExpectQuery(`(?s)FROM users u.*last_active_at`).
		WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg(), lifecycleKindReengage14, pgxmock.AnyArg()).
		WillReturnRows(pgxmock.NewRows(reengageCols).
			AddRow(quietUser, "quiet@example.com", "Quieta", "en", 2, 1).
			AddRow(newUser, "new@example.com", "Nueva", "es", 0, 0))
	mock.ExpectExec(`INSERT INTO lifecycle_email_log`).
		WithArgs(quietUser, lifecycleKindReengage14).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectQuery(`(?s)FROM users u.*last_active_at`).
		WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg(), lifecycleKindReengage30, pgxmock.AnyArg()).
		WillReturnRows(pgxmock.NewRows(reengageCols))

	sender := &fakeLifecycleSender{}
	res, err := NewLifecycleEmailService(mock, sender).Run(context.Background())

	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
	assert.Equal(t, LifecycleResult{Activation: 1, Reengagement: 1}, res)
	require.Len(t, sender.calls, 2)
	assert.Equal(t, lifecycleCall{userID: newUser, step: ActivationStepFirstQuote}, sender.calls[0])
	assert.Equal(t, lifecycleCall{userID: quietUser, reengage: true, upcoming: 2, openQuotes: 1}, sender.calls[1])
}

// --- portal viewed notification ---

type fakePortalViewEmailSender struct {
	fakeEmailSender
	portalViewed []string
}

func (f *fakePortalViewEmailSender) SendPortalViewedLocalized(email, _, _, clientName, _, _ string, _ uuid.UUID) error {
	f.portalViewed = append(f.portalViewed, email+"|"+clientName)
	return nil
}

func TestNotifyPortalViewed_GivenNoDevices_WhenCalled_ThenFallsBackToEmail(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()

	organizer := uuid.New()
	mock.ExpectQuery(`(?s)SELECT email, name, COALESCE\(preferred_language`).
		WithArgs(organizer).
		WillReturnRows(pgxmock.NewRows([]string{"email", "name", "lang", "push", "email_pref"}).
			AddRow("org@example.com", "Org", "es", true, true))

	emails := &fakePortalViewEmailSender{}
	svc := NewNotificationService(&PushService{enabled: true}, &mockDeviceTokenFetcher{}, mock, emails)

	err = svc.NotifyPortalViewed(context.Background(), organizer, models.Event{ID: uuid.New(), ServiceType: "Boda", EventDate: "2026-12-20"}, "María")

	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
	assert.Equal(t, []string{"org@example.com|María"}, emails.portalViewed)
}

func TestNotifyPortalViewed_GivenEmailPrefOff_WhenNoPush_ThenSendsNothing(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()

	organizer := uuid.New()
	mock.ExpectQuery(`(?s)SELECT email, name, COALESCE\(preferred_language`).
		WithArgs(organizer).
		WillReturnRows(pgxmock.NewRows([]string{"email", "name", "lang", "push", "email_pref"}).
			AddRow("org@example.com", "Org", "es", false, false))

	emails := &fakePortalViewEmailSender{}
	svc := NewNotificationService(&PushService{enabled: true}, &mockDeviceTokenFetcher{}, mock, emails)

	require.NoError(t, svc.NotifyPortalViewed(context.Background(), organizer, models.Event{ID: uuid.New()}, ""))
	assert.Empty(t, emails.portalViewed)
}

func TestPortalViewedCopy_Localized(t *testing.T) {
	title, body := portalViewedCopy("es", "María", "Boda")
	assert.Equal(t, "Tu cliente abrió el portal", title)
	assert.Contains(t, body, "María")
	title, _ = portalViewedCopy("en", "", "Wedding")
	assert.Equal(t, "Your client opened the portal", title)
}
