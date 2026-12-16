package services

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

// lifecycleEmailSender is the email seam of the lifecycle job; *EmailService
// satisfies it.
type lifecycleEmailSender interface {
	SendActivationLocalized(email, userName, locale string, userID uuid.UUID, step ActivationStep) error
	SendReengagementLocalized(email, userName, locale string, userID uuid.UUID, upcoming, openQuotes int) error
}

// Lifecycle email kinds, stored in lifecycle_email_log.kind.
const (
	lifecycleKindActivationD1 = "activation_d1"
	lifecycleKindActivationD3 = "activation_d3"
	lifecycleKindActivationD7 = "activation_d7"
	lifecycleKindReengage14   = "reengage_14"
	lifecycleKindReengage30   = "reengage_30"
)

// activationRule: accounts created between MinAge and MaxAge ago that still
// have zero events get Step once.
type activationRule struct {
	Kind   string
	Step   ActivationStep
	MinAge time.Duration
	MaxAge time.Duration
}

// reengageRule: organizers with at least one event whose last activity was
// between MinIdle and MaxIdle ago get one nudge per inactivity period.
type reengageRule struct {
	Kind    string
	MinIdle time.Duration
	MaxIdle time.Duration
}

const lifecycleDay = 24 * time.Hour

var activationRules = []activationRule{
	{Kind: lifecycleKindActivationD1, Step: ActivationStepFirstQuote, MinAge: 1 * lifecycleDay, MaxAge: 3 * lifecycleDay},
	{Kind: lifecycleKindActivationD3, Step: ActivationStepShareLink, MinAge: 3 * lifecycleDay, MaxAge: 7 * lifecycleDay},
	{Kind: lifecycleKindActivationD7, Step: ActivationStepNeedHelp, MinAge: 7 * lifecycleDay, MaxAge: 14 * lifecycleDay},
}

// Re-engagement stops at 60 days: from 90 days on, the inactivity-cleanup
// lifecycle (UserCleanupService) takes over with its own warnings.
var reengageRules = []reengageRule{
	{Kind: lifecycleKindReengage14, MinIdle: 14 * lifecycleDay, MaxIdle: 30 * lifecycleDay},
	{Kind: lifecycleKindReengage30, MinIdle: 30 * lifecycleDay, MaxIdle: 60 * lifecycleDay},
}

// lifecycleMaxPerRun caps one run so a backlog (e.g. after an outage) never
// turns into a burst that hurts sender reputation.
const lifecycleMaxPerRun = 500

// Base audience shared by every lifecycle query: real organizer accounts that
// can log in and did not opt out.
const lifecycleAudienceSQL = `
	u.role = 'user'
	AND u.account_status = 'active'
	AND u.email_verified_at IS NOT NULL
	AND u.email_lifecycle = true`

type lifecycleCandidate struct {
	UserID     uuid.UUID
	Email      string
	Name       string
	Locale     string
	Upcoming   int
	OpenQuotes int
}

// LifecycleEmailService sends activation and re-engagement emails.
type LifecycleEmailService struct {
	pool   NotificationStore
	sender lifecycleEmailSender
}

func NewLifecycleEmailService(pool NotificationStore, sender lifecycleEmailSender) *LifecycleEmailService {
	return &LifecycleEmailService{pool: pool, sender: sender}
}

// LifecycleResult summarizes one run.
type LifecycleResult struct {
	Activation   int `json:"activation"`
	Reengagement int `json:"reengagement"`
}

// Run sends every lifecycle email that is due. A user receives at most one
// lifecycle email per run, and each kind at most once (re-engagement kinds are
// re-armed when the user is active again). Safe to run repeatedly.
func (s *LifecycleEmailService) Run(ctx context.Context) (LifecycleResult, error) {
	var res LifecycleResult
	if s.pool == nil || s.sender == nil {
		return res, nil
	}
	now := time.Now().UTC()
	contacted := map[uuid.UUID]bool{}
	budget := lifecycleMaxPerRun

	for _, rule := range activationRules {
		if budget <= 0 {
			break
		}
		cands, err := s.activationCandidates(ctx, rule, now, budget)
		if err != nil {
			return res, fmt.Errorf("activation candidates (%s): %w", rule.Kind, err)
		}
		for _, c := range cands {
			if contacted[c.UserID] {
				continue
			}
			if err := s.sender.SendActivationLocalized(c.Email, c.Name, c.Locale, c.UserID, rule.Step); err != nil {
				slog.Error("Failed to send activation email", "user_id", c.UserID, "kind", rule.Kind, "error", err)
				continue
			}
			s.markSent(ctx, c.UserID, rule.Kind)
			contacted[c.UserID] = true
			res.Activation++
			budget--
		}
	}

	for _, rule := range reengageRules {
		if budget <= 0 {
			break
		}
		cands, err := s.reengageCandidates(ctx, rule, now, budget)
		if err != nil {
			return res, fmt.Errorf("reengage candidates (%s): %w", rule.Kind, err)
		}
		for _, c := range cands {
			if contacted[c.UserID] {
				continue
			}
			if err := s.sender.SendReengagementLocalized(c.Email, c.Name, c.Locale, c.UserID, c.Upcoming, c.OpenQuotes); err != nil {
				slog.Error("Failed to send re-engagement email", "user_id", c.UserID, "kind", rule.Kind, "error", err)
				continue
			}
			s.markSent(ctx, c.UserID, rule.Kind)
			contacted[c.UserID] = true
			res.Reengagement++
			budget--
		}
	}
	return res, nil
}

func (s *LifecycleEmailService) activationCandidates(ctx context.Context, rule activationRule, now time.Time, limit int) ([]lifecycleCandidate, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, u.email, u.name, COALESCE(u.preferred_language, 'es')
		FROM users u
		WHERE `+lifecycleAudienceSQL+`
			AND u.created_at <= $1 AND u.created_at > $2
			AND NOT EXISTS (SELECT 1 FROM events e WHERE e.user_id = u.id)
			AND NOT EXISTS (
				SELECT 1 FROM lifecycle_email_log l
				WHERE l.user_id = u.id AND l.kind = $3)
		ORDER BY u.created_at
		LIMIT $4`,
		now.Add(-rule.MinAge), now.Add(-rule.MaxAge), rule.Kind, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []lifecycleCandidate
	for rows.Next() {
		var c lifecycleCandidate
		if err := rows.Scan(&c.UserID, &c.Email, &c.Name, &c.Locale); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *LifecycleEmailService) reengageCandidates(ctx context.Context, rule reengageRule, now time.Time, limit int) ([]lifecycleCandidate, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, u.email, u.name, COALESCE(u.preferred_language, 'es'),
			(SELECT COUNT(*) FROM events e
				WHERE e.user_id = u.id AND e.event_date >= CURRENT_DATE
					AND e.status IN ('quoted', 'confirmed'))::int,
			(SELECT COUNT(*) FROM events e
				WHERE e.user_id = u.id AND e.event_date >= CURRENT_DATE
					AND e.status = 'quoted')::int
		FROM users u
		WHERE `+lifecycleAudienceSQL+`
			AND u.last_active_at <= $1 AND u.last_active_at > $2
			AND EXISTS (SELECT 1 FROM events e WHERE e.user_id = u.id)
			AND NOT EXISTS (
				SELECT 1 FROM lifecycle_email_log l
				WHERE l.user_id = u.id AND l.kind = $3
					AND l.sent_at >= u.last_active_at)
		ORDER BY u.last_active_at
		LIMIT $4`,
		now.Add(-rule.MinIdle), now.Add(-rule.MaxIdle), rule.Kind, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []lifecycleCandidate
	for rows.Next() {
		var c lifecycleCandidate
		if err := rows.Scan(&c.UserID, &c.Email, &c.Name, &c.Locale, &c.Upcoming, &c.OpenQuotes); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *LifecycleEmailService) markSent(ctx context.Context, userID uuid.UUID, kind string) {
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO lifecycle_email_log (user_id, kind, sent_at)
		VALUES ($1, $2, NOW())
		ON CONFLICT (user_id, kind) DO UPDATE SET sent_at = EXCLUDED.sent_at`,
		userID, kind); err != nil {
		slog.Error("Failed to record lifecycle email", "user_id", userID, "kind", kind, "error", err)
	}
}

// UnsubscribeLifecycle turns lifecycle emails off for a user (one-click link).
func (s *LifecycleEmailService) UnsubscribeLifecycle(ctx context.Context, userID uuid.UUID) error {
	if s.pool == nil {
		return fmt.Errorf("lifecycle store not configured")
	}
	_, err := s.pool.Exec(ctx, `UPDATE users SET email_lifecycle = false WHERE id = $1`, userID)
	return err
}
