package repository

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tiagofur/solennix-backend/internal/models"
)

// nonSlugChars matches anything that is not a-z / 0-9 for public_slug generation.
var nonSlugChars = regexp.MustCompile(`[^a-z0-9]+`)

var (
	ErrStaffInviteNotFound   = errors.New("staff invite not found")
	ErrStaffInviteNotPending = errors.New("staff invite is not pending")
	ErrStaffInviteExpired    = errors.New("staff invite expired")
	ErrStaffInviteEmailTaken = errors.New("invite email already registered")
	ErrStaffInviteRoleDenied = errors.New("invite role is not allowed for owner plan")
	ErrPublicSlugTaken       = errors.New("public slug already taken")
	ErrUserNotFound          = errors.New("user not found")
)

// IsUserNotFound reports whether err represents a missing user row (not a DB outage).
// Callers must use this to avoid treating transient lookup failures as auth failures.
func IsUserNotFound(err error) bool {
	return errors.Is(err, ErrUserNotFound) || errors.Is(err, pgx.ErrNoRows)
}

// mapUserLookupError maps a QueryRow/Scan error from a user SELECT.
// Missing rows become ErrUserNotFound; all other errors keep their cause
// without the misleading "user not found" prefix.
func mapUserLookupError(err error, op string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrUserNotFound
	}
	return fmt.Errorf("%s: %w", op, err)
}

type UserRepo struct {
	pool *pgxpool.Pool
}

func NewUserRepo(pool *pgxpool.Pool) *UserRepo {
	return &UserRepo{pool: pool}
}

// normalizePlan delegates to models.NormalizePlan so the entire codebase uses
// a single canonical mapping. See models.NormalizePlan for the full alias table.
func normalizePlan(plan string) string {
	return models.NormalizePlan(plan)
}

func (r *UserRepo) Create(ctx context.Context, user *models.User) error {
	user.Email = strings.ToLower(strings.TrimSpace(user.Email))
	query := `
		INSERT INTO users (email, password_hash, name, business_name, logo_url, cover_url, brand_color, show_business_name_in_pdf, plan, role, registration_platform, default_currency, preferred_language)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING id, created_at, updated_at`
	if user.Role == "" {
		user.Role = "user"
	}
	if user.RegistrationPlatform == "" {
		user.RegistrationPlatform = "unknown"
	}
	if user.DefaultCurrency == "" {
		user.DefaultCurrency = "MXN"
	}
	if user.PreferredLanguage == "" {
		user.PreferredLanguage = "es"
	}
	if err := r.pool.QueryRow(ctx, query,
		user.Email, user.PasswordHash, user.Name, user.BusinessName, user.LogoURL, user.CoverURL, user.BrandColor, user.ShowBusinessNameInPdf, user.Plan, user.Role, user.RegistrationPlatform, user.DefaultCurrency, user.PreferredLanguage,
	).Scan(&user.ID, &user.CreatedAt, &user.UpdatedAt); err != nil {
		return err
	}

	if err := r.assignPublicSlug(ctx, user); err != nil {
		return err
	}
	return nil
}

// assignPublicSlug sets a unique default public_slug on a newly created user.
func (r *UserRepo) assignPublicSlug(ctx context.Context, user *models.User) error {
	slug := defaultPublicSlugForUser(user)
	if err := r.UpdatePublicSlug(ctx, user.ID, slug); err != nil {
		// Extremely rare collision: append more of the UUID.
		if errors.Is(err, ErrPublicSlugTaken) {
			slug = slug + "-" + strings.ReplaceAll(user.ID.String(), "-", "")[:12]
			if err2 := r.UpdatePublicSlug(ctx, user.ID, slug); err2 != nil {
				return fmt.Errorf("assign public_slug after create: %w", err2)
			}
		} else {
			return fmt.Errorf("assign public_slug after create: %w", err)
		}
	}
	user.PublicSlug = &slug
	return nil
}

// defaultPublicSlugForUser builds a kebab slug from business_name/name/email
// plus an 8-char id suffix (same idea as 054_add_users_public_slug).
func defaultPublicSlugForUser(user *models.User) string {
	base := ""
	if user.BusinessName != nil && strings.TrimSpace(*user.BusinessName) != "" {
		base = *user.BusinessName
	} else if strings.TrimSpace(user.Name) != "" {
		base = user.Name
	} else if strings.TrimSpace(user.Email) != "" {
		base = strings.Split(user.Email, "@")[0]
	}
	base = strings.ToLower(strings.TrimSpace(base))
	base = nonSlugChars.ReplaceAllString(base, "-")
	base = strings.Trim(base, "-")
	if base == "" {
		base = "user"
	}
	idPart := strings.ReplaceAll(user.ID.String(), "-", "")
	if len(idPart) > 8 {
		idPart = idPart[:8]
	}
	return base + "-" + idPart
}

func (r *UserRepo) GetByEmail(ctx context.Context, email string) (*models.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	user := &models.User{}
	query := `SELECT id, email, COALESCE(password_hash, '') AS password_hash, name, business_name, logo_url, cover_url, brand_color, show_business_name_in_pdf,
		default_deposit_percent, default_cancellation_days, default_refund_percent,
		contract_template,
		email_payment_receipt, email_event_reminder, email_subscription_updates,
		email_weekly_summary, email_marketing, push_enabled, push_event_reminder, push_payment_received,
		preferred_language, default_currency, document_language,
		email_verified_at, email_verification_token_hash, email_verification_sent_at, email_verification_expires_at,
		plan, role, public_slug,
		COALESCE(account_status, 'active') AS account_status,
		blocked_at, blocked_reason, blocked_by, deletion_eligible_at, deleted_at,
		stripe_customer_id, last_active_at, registration_platform,
		COALESCE(inactivity_stage, 0) AS inactivity_stage, inactivity_warning_sent_at,
		created_at, updated_at
		FROM users WHERE LOWER(email) = LOWER($1)`
	err := r.pool.QueryRow(ctx, query, email).Scan(
		&user.ID, &user.Email, &user.PasswordHash, &user.Name, &user.BusinessName, &user.LogoURL, &user.CoverURL, &user.BrandColor, &user.ShowBusinessNameInPdf,
		&user.DefaultDepositPercent, &user.DefaultCancellationDays, &user.DefaultRefundPercent,
		&user.ContractTemplate,
		&user.EmailPaymentReceipt, &user.EmailEventReminder, &user.EmailSubscriptionUpdates,
		&user.EmailWeeklySummary, &user.EmailMarketing, &user.PushEnabled, &user.PushEventReminder, &user.PushPaymentReceived,
		&user.PreferredLanguage, &user.DefaultCurrency, &user.DocumentLanguage,
		&user.EmailVerifiedAt, &user.EmailVerificationHash, &user.EmailVerificationSentAt, &user.EmailVerificationExpiry,
		&user.Plan, &user.Role, &user.PublicSlug,
		&user.AccountStatus, &user.BlockedAt, &user.BlockedReason, &user.BlockedBy, &user.DeletionEligibleAt, &user.DeletedAt,
		&user.StripeCustomerID, &user.LastActiveAt, &user.RegistrationPlatform,
		&user.InactivityStage, &user.InactivityWarningSentAt,
		&user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		return nil, mapUserLookupError(err, "get user by email")
	}
	return user, nil
}

func (r *UserRepo) GetByID(ctx context.Context, id uuid.UUID) (*models.User, error) {
	user := &models.User{}
	query := `SELECT id, email, COALESCE(password_hash, '') AS password_hash, name, business_name, logo_url, cover_url, brand_color, show_business_name_in_pdf,
		default_deposit_percent, default_cancellation_days, default_refund_percent,
		contract_template,
		email_payment_receipt, email_event_reminder, email_subscription_updates,
		email_weekly_summary, email_marketing, push_enabled, push_event_reminder, push_payment_received,
		preferred_language, default_currency, document_language,
		email_verified_at, email_verification_token_hash, email_verification_sent_at, email_verification_expires_at,
		plan, role, public_slug,
		COALESCE(account_status, 'active') AS account_status,
		blocked_at, blocked_reason, blocked_by, deletion_eligible_at, deleted_at,
		stripe_customer_id, last_active_at, registration_platform,
		COALESCE(inactivity_stage, 0) AS inactivity_stage, inactivity_warning_sent_at,
		created_at, updated_at
		FROM users WHERE id = $1`
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&user.ID, &user.Email, &user.PasswordHash, &user.Name, &user.BusinessName, &user.LogoURL, &user.CoverURL, &user.BrandColor, &user.ShowBusinessNameInPdf,
		&user.DefaultDepositPercent, &user.DefaultCancellationDays, &user.DefaultRefundPercent,
		&user.ContractTemplate,
		&user.EmailPaymentReceipt, &user.EmailEventReminder, &user.EmailSubscriptionUpdates,
		&user.EmailWeeklySummary, &user.EmailMarketing, &user.PushEnabled, &user.PushEventReminder, &user.PushPaymentReceived,
		&user.PreferredLanguage, &user.DefaultCurrency, &user.DocumentLanguage,
		&user.EmailVerifiedAt, &user.EmailVerificationHash, &user.EmailVerificationSentAt, &user.EmailVerificationExpiry,
		&user.Plan, &user.Role, &user.PublicSlug,
		&user.AccountStatus, &user.BlockedAt, &user.BlockedReason, &user.BlockedBy, &user.DeletionEligibleAt, &user.DeletedAt,
		&user.StripeCustomerID, &user.LastActiveAt, &user.RegistrationPlatform,
		&user.InactivityStage, &user.InactivityWarningSentAt,
		&user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		return nil, mapUserLookupError(err, "get user by id")
	}
	return user, nil
}

// GetByPublicSlug resolves an organizer by users.public_slug (public profile lookup).
func (r *UserRepo) GetByPublicSlug(ctx context.Context, slug string) (*models.User, error) {
	user := &models.User{}
	query := `SELECT id, email, COALESCE(password_hash, '') AS password_hash, name, business_name, logo_url, cover_url, brand_color, show_business_name_in_pdf,
		default_deposit_percent, default_cancellation_days, default_refund_percent,
		contract_template,
		email_payment_receipt, email_event_reminder, email_subscription_updates,
		email_weekly_summary, email_marketing, push_enabled, push_event_reminder, push_payment_received,
		preferred_language, default_currency, document_language,
		email_verified_at, email_verification_token_hash, email_verification_sent_at, email_verification_expires_at,
		plan, role, public_slug,
		COALESCE(account_status, 'active') AS account_status,
		blocked_at, blocked_reason, blocked_by, deletion_eligible_at, deleted_at,
		stripe_customer_id, last_active_at, registration_platform,
		COALESCE(inactivity_stage, 0) AS inactivity_stage, inactivity_warning_sent_at,
		created_at, updated_at
		FROM users
		WHERE public_slug = $1
		  AND COALESCE(account_status, 'active') = 'active'
		  AND deleted_at IS NULL`
	err := r.pool.QueryRow(ctx, query, slug).Scan(
		&user.ID, &user.Email, &user.PasswordHash, &user.Name, &user.BusinessName, &user.LogoURL, &user.CoverURL, &user.BrandColor, &user.ShowBusinessNameInPdf,
		&user.DefaultDepositPercent, &user.DefaultCancellationDays, &user.DefaultRefundPercent,
		&user.ContractTemplate,
		&user.EmailPaymentReceipt, &user.EmailEventReminder, &user.EmailSubscriptionUpdates,
		&user.EmailWeeklySummary, &user.EmailMarketing, &user.PushEnabled, &user.PushEventReminder, &user.PushPaymentReceived,
		&user.PreferredLanguage, &user.DefaultCurrency, &user.DocumentLanguage,
		&user.EmailVerifiedAt, &user.EmailVerificationHash, &user.EmailVerificationSentAt, &user.EmailVerificationExpiry,
		&user.Plan, &user.Role, &user.PublicSlug,
		&user.AccountStatus, &user.BlockedAt, &user.BlockedReason, &user.BlockedBy, &user.DeletionEligibleAt, &user.DeletedAt,
		&user.StripeCustomerID, &user.LastActiveAt, &user.RegistrationPlatform,
		&user.InactivityStage, &user.InactivityWarningSentAt,
		&user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		return nil, mapUserLookupError(err, "get user by public slug")
	}
	return user, nil
}

// UpdatePublicSlug renames users.public_slug. Returns ErrPublicSlugTaken on unique conflict.
func (r *UserRepo) UpdatePublicSlug(ctx context.Context, userID uuid.UUID, slug string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE users
		SET public_slug = $2,
			updated_at = NOW()
		WHERE id = $1`, userID, slug)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrPublicSlugTaken
		}
		return fmt.Errorf("failed to update public slug: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	return nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return true
	}
	// Fallback for wrapped drivers that strip typed errors.
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate key") || strings.Contains(msg, "unique constraint")
}

func (r *UserRepo) Update(ctx context.Context, id uuid.UUID, name, businessName, logoURL, coverURL, brandColor *string, showBusinessNameInPdf *bool,
	depositPercent, cancellationDays, refundPercent *float64, contractTemplate *string,
	emailPaymentReceipt, emailEventReminder, emailSubscriptionUpdates, emailWeeklySummary, emailMarketing, pushEnabled, pushEventReminder, pushPaymentReceived *bool,
	preferredLanguage, defaultCurrency, documentLanguage *string) (*models.User, error) {
	query := `
		UPDATE users SET
			name = COALESCE($2, name),
			business_name = COALESCE($3, business_name),
			logo_url = COALESCE($4, logo_url),
			cover_url = COALESCE($5, cover_url),
			brand_color = COALESCE($6, brand_color),
			show_business_name_in_pdf = COALESCE($7, show_business_name_in_pdf),
			default_deposit_percent = COALESCE($8, default_deposit_percent),
			default_cancellation_days = COALESCE($9, default_cancellation_days),
			default_refund_percent = COALESCE($10, default_refund_percent),
			contract_template = COALESCE($11, contract_template),
			email_payment_receipt = COALESCE($12, email_payment_receipt),
			email_event_reminder = COALESCE($13, email_event_reminder),
			email_subscription_updates = COALESCE($14, email_subscription_updates),
			email_weekly_summary = COALESCE($15, email_weekly_summary),
			email_marketing = COALESCE($16, email_marketing),
			push_enabled = COALESCE($17, push_enabled),
			push_event_reminder = COALESCE($18, push_event_reminder),
			push_payment_received = COALESCE($19, push_payment_received),
			preferred_language = COALESCE($20, preferred_language),
			default_currency = COALESCE($21, default_currency),
			document_language = COALESCE($22, document_language),
			updated_at = NOW()
		WHERE id = $1
		RETURNING id, email, COALESCE(password_hash, '') AS password_hash, name, business_name, logo_url, cover_url, brand_color, show_business_name_in_pdf,
			default_deposit_percent, default_cancellation_days, default_refund_percent,
			contract_template,
			email_payment_receipt, email_event_reminder, email_subscription_updates,
			email_weekly_summary, email_marketing, push_enabled, push_event_reminder, push_payment_received,
			preferred_language, default_currency, document_language,
			email_verified_at, email_verification_token_hash, email_verification_sent_at, email_verification_expires_at,
			plan, role, public_slug,
			COALESCE(account_status, 'active') AS account_status,
			blocked_at, blocked_reason, blocked_by, deletion_eligible_at, deleted_at,
			stripe_customer_id, created_at, updated_at`
	user := &models.User{}
	err := r.pool.QueryRow(ctx, query, id, name, businessName, logoURL, coverURL, brandColor, showBusinessNameInPdf,
		depositPercent, cancellationDays, refundPercent, contractTemplate,
		emailPaymentReceipt, emailEventReminder, emailSubscriptionUpdates, emailWeeklySummary, emailMarketing, pushEnabled, pushEventReminder, pushPaymentReceived,
		preferredLanguage, defaultCurrency, documentLanguage).Scan(
		&user.ID, &user.Email, &user.PasswordHash, &user.Name, &user.BusinessName, &user.LogoURL, &user.CoverURL, &user.BrandColor, &user.ShowBusinessNameInPdf,
		&user.DefaultDepositPercent, &user.DefaultCancellationDays, &user.DefaultRefundPercent,
		&user.ContractTemplate,
		&user.EmailPaymentReceipt, &user.EmailEventReminder, &user.EmailSubscriptionUpdates,
		&user.EmailWeeklySummary, &user.EmailMarketing, &user.PushEnabled, &user.PushEventReminder, &user.PushPaymentReceived,
		&user.PreferredLanguage, &user.DefaultCurrency, &user.DocumentLanguage,
		&user.EmailVerifiedAt, &user.EmailVerificationHash, &user.EmailVerificationSentAt, &user.EmailVerificationExpiry,
		&user.Plan, &user.Role, &user.PublicSlug,
		&user.AccountStatus, &user.BlockedAt, &user.BlockedReason, &user.BlockedBy, &user.DeletionEligibleAt, &user.DeletedAt,
		&user.StripeCustomerID, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to update user: %w", err)
	}
	return user, nil
}

// GetPlanByID returns just the subscription plan for a user by ID.
// Used by the rate limiter to resolve plan-based limits without loading the full user.
func (r *UserRepo) GetPlanByID(ctx context.Context, id uuid.UUID) (string, error) {
	var plan string
	err := r.pool.QueryRow(ctx, `SELECT plan FROM users WHERE id = $1`, id).Scan(&plan)
	if err != nil {
		return "", fmt.Errorf("user not found: %w", err)
	}
	return plan, nil
}

// UpdatePlanAndStripeID updates the user's plan and optionally their Stripe Customer ID
func (r *UserRepo) UpdatePlanAndStripeID(ctx context.Context, id uuid.UUID, plan string, stripeCustomerID *string) error {
	query := `
		UPDATE users SET
			plan = $2,
			stripe_customer_id = COALESCE($3, stripe_customer_id),
			updated_at = NOW()
		WHERE id = $1`
	_, err := r.pool.Exec(ctx, query, id, plan, stripeCustomerID)
	return err
}

// UpdatePlanByStripeCustomerID downgrades/upgrades a user by their Stripe Customer ID.
// Used when Stripe webhooks reference a customer but not a user ID.
func (r *UserRepo) UpdatePlanByStripeCustomerID(ctx context.Context, stripeCustomerID string, plan string) error {
	query := `
		UPDATE users SET
			plan = $2,
			updated_at = NOW()
		WHERE stripe_customer_id = $1`
	tag, err := r.pool.Exec(ctx, query, stripeCustomerID, plan)
	if err != nil {
		return fmt.Errorf("failed to update plan by stripe customer id: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("no user found with stripe_customer_id: %s", stripeCustomerID)
	}
	return nil
}

// GetByStripeCustomerID retrieves a user by their Stripe Customer ID.
// Used to look up user ID for RevenueCat entitlement sync on Stripe webhook events.
func (r *UserRepo) GetByStripeCustomerID(ctx context.Context, stripeCustomerID string) (*models.User, error) {
	user := &models.User{}
	query := `SELECT id, email, COALESCE(password_hash, '') AS password_hash, name, business_name, logo_url, cover_url, brand_color, show_business_name_in_pdf,
		default_deposit_percent, default_cancellation_days, default_refund_percent,
		contract_template,
		email_payment_receipt, email_event_reminder, email_subscription_updates,
		email_weekly_summary, email_marketing, push_enabled, push_event_reminder, push_payment_received,
		preferred_language, default_currency, document_language,
		email_verified_at, email_verification_token_hash, email_verification_sent_at, email_verification_expires_at,
		plan, role,
		COALESCE(account_status, 'active') AS account_status,
		blocked_at, blocked_reason, blocked_by, deletion_eligible_at, deleted_at,
		stripe_customer_id, registration_platform, created_at, updated_at
		FROM users WHERE stripe_customer_id = $1`
	err := r.pool.QueryRow(ctx, query, stripeCustomerID).Scan(
		&user.ID, &user.Email, &user.PasswordHash, &user.Name, &user.BusinessName, &user.LogoURL, &user.CoverURL, &user.BrandColor, &user.ShowBusinessNameInPdf,
		&user.DefaultDepositPercent, &user.DefaultCancellationDays, &user.DefaultRefundPercent,
		&user.ContractTemplate,
		&user.EmailPaymentReceipt, &user.EmailEventReminder, &user.EmailSubscriptionUpdates,
		&user.EmailWeeklySummary, &user.EmailMarketing, &user.PushEnabled, &user.PushEventReminder, &user.PushPaymentReceived,
		&user.PreferredLanguage, &user.DefaultCurrency, &user.DocumentLanguage,
		&user.EmailVerifiedAt, &user.EmailVerificationHash, &user.EmailVerificationSentAt, &user.EmailVerificationExpiry,
		&user.Plan, &user.Role,
		&user.AccountStatus, &user.BlockedAt, &user.BlockedReason, &user.BlockedBy, &user.DeletionEligibleAt, &user.DeletedAt,
		&user.StripeCustomerID, &user.RegistrationPlatform, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("user not found by stripe_customer_id: %w", err)
	}
	return user, nil
}

// UpdatePassword updates a user's password hash
func (r *UserRepo) UpdatePassword(ctx context.Context, userID uuid.UUID, passwordHash string) error {
	query := `
		UPDATE users SET
			password_hash = $2,
			updated_at = NOW()
		WHERE id = $1`
	tag, err := r.pool.Exec(ctx, query, userID, passwordHash)
	if err != nil {
		return fmt.Errorf("failed to update password: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("user not found")
	}
	return nil
}

// SetEmailVerificationToken stores a one-time email verification token hash and timestamps.
func (r *UserRepo) SetEmailVerificationToken(ctx context.Context, userID uuid.UUID, tokenHash string, sentAt, expiresAt time.Time) error {
	query := `
		UPDATE users SET
			email_verification_token_hash = $2,
			email_verification_sent_at = $3,
			email_verification_expires_at = $4,
			updated_at = NOW()
		WHERE id = $1`
	tag, err := r.pool.Exec(ctx, query, userID, tokenHash, sentAt, expiresAt)
	if err != nil {
		return fmt.Errorf("failed to store email verification token: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("user not found")
	}
	return nil
}

// VerifyEmailByTokenHash marks a user as verified if the token is valid and not expired.
func (r *UserRepo) VerifyEmailByTokenHash(ctx context.Context, tokenHash string) (*models.User, error) {
	user := &models.User{}
	query := `
		UPDATE users SET
			email_verified_at = NOW(),
			email_verification_token_hash = NULL,
			email_verification_sent_at = NULL,
			email_verification_expires_at = NULL,
			updated_at = NOW()
		WHERE email_verification_token_hash = $1
		  AND email_verification_expires_at > NOW()
		  AND email_verified_at IS NULL
		RETURNING id, email, COALESCE(password_hash, '') AS password_hash, name, business_name, logo_url, cover_url, brand_color, show_business_name_in_pdf,
			default_deposit_percent, default_cancellation_days, default_refund_percent,
			contract_template,
			email_payment_receipt, email_event_reminder, email_subscription_updates,
			email_weekly_summary, email_marketing, push_enabled, push_event_reminder, push_payment_received,
			preferred_language, default_currency, document_language, email_verified_at, email_verification_token_hash, email_verification_sent_at, email_verification_expires_at,
			plan, role, stripe_customer_id, created_at, updated_at`
	err := r.pool.QueryRow(ctx, query, tokenHash).Scan(
		&user.ID, &user.Email, &user.PasswordHash, &user.Name, &user.BusinessName, &user.LogoURL, &user.CoverURL, &user.BrandColor, &user.ShowBusinessNameInPdf,
		&user.DefaultDepositPercent, &user.DefaultCancellationDays, &user.DefaultRefundPercent,
		&user.ContractTemplate,
		&user.EmailPaymentReceipt, &user.EmailEventReminder, &user.EmailSubscriptionUpdates,
		&user.EmailWeeklySummary, &user.EmailMarketing, &user.PushEnabled, &user.PushEventReminder, &user.PushPaymentReceived,
		&user.PreferredLanguage, &user.DefaultCurrency, &user.DocumentLanguage, &user.EmailVerifiedAt, &user.EmailVerificationHash, &user.EmailVerificationSentAt, &user.EmailVerificationExpiry,
		&user.Plan, &user.Role, &user.StripeCustomerID, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("email verification token invalid: %w", err)
	}
	return user, nil
}

// AcceptStaffInvite consumes a pending staff invite token and creates the
// collaborator account as a user with role=team_member, linking it to staff.
func (r *UserRepo) AcceptStaffInvite(ctx context.Context, tokenHash, passwordHash string) (*models.User, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin accept invite tx: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	var (
		inviteID    uuid.UUID
		staffID     uuid.UUID
		ownerUserID uuid.UUID
		email       string
		targetRole  string
		status      string
		expiresAt   time.Time
		staffName   string
		ownerPlan   string
	)

	err = tx.QueryRow(ctx, `
		SELECT si.id, si.staff_id, si.owner_user_id, si.email, si.target_role, si.status, si.expires_at, s.name, u.plan
		FROM staff_invites si
		JOIN staff s ON s.id = si.staff_id
		JOIN users u ON u.id = si.owner_user_id
		WHERE si.token_hash = $1
		FOR UPDATE
	`, tokenHash).Scan(&inviteID, &staffID, &ownerUserID, &email, &targetRole, &status, &expiresAt, &staffName, &ownerPlan)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrStaffInviteNotFound
		}
		return nil, fmt.Errorf("load invite by token hash: %w", err)
	}

	if status != "pending" {
		return nil, ErrStaffInviteNotPending
	}

	if targetRole == "assistant" && normalizePlan(ownerPlan) != "business" {
		return nil, ErrStaffInviteRoleDenied
	}
	if targetRole == "" {
		targetRole = "team_member"
	}

	if time.Now().UTC().After(expiresAt) {
		if _, updErr := tx.Exec(ctx,
			`UPDATE staff_invites SET status='expired', updated_at=NOW() WHERE id=$1`,
			inviteID,
		); updErr != nil {
			return nil, fmt.Errorf("mark expired invite: %w", updErr)
		}
		return nil, ErrStaffInviteExpired
	}

	var existingUserID uuid.UUID
	err = tx.QueryRow(ctx, `SELECT id FROM users WHERE email = $1`, email).Scan(&existingUserID)
	if err == nil {
		return nil, ErrStaffInviteEmailTaken
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("check existing user by invite email: %w", err)
	}

	createdUser := &models.User{}
	err = tx.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, name, plan, role)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, email, COALESCE(password_hash, '') AS password_hash, name, plan, role, created_at, updated_at
	`, email, passwordHash, staffName, "basic", targetRole).Scan(
		&createdUser.ID,
		&createdUser.Email,
		&createdUser.PasswordHash,
		&createdUser.Name,
		&createdUser.Plan,
		&createdUser.Role,
		&createdUser.CreatedAt,
		&createdUser.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create user from staff invite: %w", err)
	}

	// Same default public_slug assignment as UserRepo.Create (within the invite tx).
	slug := defaultPublicSlugForUser(createdUser)
	if _, err = tx.Exec(ctx, `
		UPDATE users SET public_slug = $2, updated_at = NOW() WHERE id = $1`,
		createdUser.ID, slug,
	); err != nil {
		return nil, fmt.Errorf("assign public_slug for staff invite user: %w", err)
	}
	createdUser.PublicSlug = &slug

	if _, err = tx.Exec(ctx,
		`UPDATE staff SET invited_user_id = $1, updated_at = NOW() WHERE id = $2 AND user_id = $3`,
		createdUser.ID,
		staffID,
		ownerUserID,
	); err != nil {
		return nil, fmt.Errorf("link staff to invited user: %w", err)
	}

	if _, err = tx.Exec(ctx,
		`UPDATE staff_invites SET status='accepted', consumed_at=NOW(), updated_at=NOW() WHERE id=$1`,
		inviteID,
	); err != nil {
		return nil, fmt.Errorf("mark invite accepted: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit accept invite tx: %w", err)
	}

	return createdUser, nil
}

// GetByGoogleUserID finds a user by their Google OAuth user ID
func (r *UserRepo) GetByGoogleUserID(ctx context.Context, googleUserID string) (*models.User, error) {
	user := &models.User{}
	query := `SELECT id, email, COALESCE(password_hash, '') AS password_hash, name, business_name, logo_url, cover_url, brand_color, show_business_name_in_pdf,
		default_deposit_percent, default_cancellation_days, default_refund_percent,
		contract_template,
		email_payment_receipt, email_event_reminder, email_subscription_updates,
		email_weekly_summary, email_marketing, push_enabled, push_event_reminder, push_payment_received,
		preferred_language, default_currency, document_language, email_verified_at, email_verification_token_hash, email_verification_sent_at, email_verification_expires_at,
		plan, role, stripe_customer_id, google_user_id, apple_user_id, registration_platform, created_at, updated_at
		FROM users WHERE google_user_id = $1`
	err := r.pool.QueryRow(ctx, query, googleUserID).Scan(
		&user.ID, &user.Email, &user.PasswordHash, &user.Name, &user.BusinessName, &user.LogoURL, &user.CoverURL, &user.BrandColor, &user.ShowBusinessNameInPdf,
		&user.DefaultDepositPercent, &user.DefaultCancellationDays, &user.DefaultRefundPercent,
		&user.ContractTemplate,
		&user.EmailPaymentReceipt, &user.EmailEventReminder, &user.EmailSubscriptionUpdates,
		&user.EmailWeeklySummary, &user.EmailMarketing, &user.PushEnabled, &user.PushEventReminder, &user.PushPaymentReceived,
		&user.PreferredLanguage, &user.DefaultCurrency, &user.DocumentLanguage, &user.EmailVerifiedAt, &user.EmailVerificationHash, &user.EmailVerificationSentAt, &user.EmailVerificationExpiry,
		&user.Plan, &user.Role, &user.StripeCustomerID, &user.GoogleUserID, &user.AppleUserID, &user.RegistrationPlatform, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("user not found: %w", err)
	}
	return user, nil
}

// GetByAppleUserID finds a user by their Apple OAuth user ID
func (r *UserRepo) GetByAppleUserID(ctx context.Context, appleUserID string) (*models.User, error) {
	user := &models.User{}
	query := `SELECT id, email, COALESCE(password_hash, '') AS password_hash, name, business_name, logo_url, cover_url, brand_color, show_business_name_in_pdf,
		default_deposit_percent, default_cancellation_days, default_refund_percent,
		contract_template,
		email_payment_receipt, email_event_reminder, email_subscription_updates,
		email_weekly_summary, email_marketing, push_enabled, push_event_reminder, push_payment_received,
		preferred_language, default_currency, document_language, email_verified_at, email_verification_token_hash, email_verification_sent_at, email_verification_expires_at,
		plan, role, stripe_customer_id, google_user_id, apple_user_id, registration_platform, created_at, updated_at
		FROM users WHERE apple_user_id = $1`
	err := r.pool.QueryRow(ctx, query, appleUserID).Scan(
		&user.ID, &user.Email, &user.PasswordHash, &user.Name, &user.BusinessName, &user.LogoURL, &user.CoverURL, &user.BrandColor, &user.ShowBusinessNameInPdf,
		&user.DefaultDepositPercent, &user.DefaultCancellationDays, &user.DefaultRefundPercent,
		&user.ContractTemplate,
		&user.EmailPaymentReceipt, &user.EmailEventReminder, &user.EmailSubscriptionUpdates,
		&user.EmailWeeklySummary, &user.EmailMarketing, &user.PushEnabled, &user.PushEventReminder, &user.PushPaymentReceived,
		&user.PreferredLanguage, &user.DefaultCurrency, &user.DocumentLanguage, &user.EmailVerifiedAt, &user.EmailVerificationHash, &user.EmailVerificationSentAt, &user.EmailVerificationExpiry,
		&user.Plan, &user.Role, &user.StripeCustomerID, &user.GoogleUserID, &user.AppleUserID, &user.RegistrationPlatform, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("user not found: %w", err)
	}
	return user, nil
}

// CreateWithOAuth creates a new user with OAuth provider ID (no password)
func (r *UserRepo) CreateWithOAuth(ctx context.Context, user *models.User) error {
	user.Email = strings.ToLower(strings.TrimSpace(user.Email))
	query := `
		INSERT INTO users (email, name, plan, role, google_user_id, apple_user_id, email_verified_at, default_currency, registration_platform, preferred_language)
		VALUES ($1, $2, $3, $4, $5, $6, NOW(), $7, $8, $9)
		RETURNING id, created_at, updated_at`
	if user.Role == "" {
		user.Role = "user"
	}
	if user.Plan == "" {
		user.Plan = "basic"
	}
	if user.DefaultCurrency == "" {
		user.DefaultCurrency = "MXN"
	}
	if user.RegistrationPlatform == "" {
		user.RegistrationPlatform = "unknown"
	}
	if user.PreferredLanguage == "" {
		user.PreferredLanguage = "es"
	}
	if err := r.pool.QueryRow(ctx, query,
		user.Email, user.Name, user.Plan, user.Role, user.GoogleUserID, user.AppleUserID, user.DefaultCurrency, user.RegistrationPlatform, user.PreferredLanguage,
	).Scan(&user.ID, &user.CreatedAt, &user.UpdatedAt); err != nil {
		return err
	}
	return r.assignPublicSlug(ctx, user)
}

// LinkGoogleAccount links a Google account to an existing user
func (r *UserRepo) LinkGoogleAccount(ctx context.Context, userID uuid.UUID, googleUserID string) error {
	query := `
		UPDATE users SET
			google_user_id = $2,
			updated_at = NOW()
		WHERE id = $1`
	tag, err := r.pool.Exec(ctx, query, userID, googleUserID)
	if err != nil {
		return fmt.Errorf("failed to link Google account: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("user not found")
	}
	return nil
}

// LinkAppleAccount links an Apple account to an existing user
func (r *UserRepo) LinkAppleAccount(ctx context.Context, userID uuid.UUID, appleUserID string) error {
	query := `
		UPDATE users SET
			apple_user_id = $2,
			updated_at = NOW()
		WHERE id = $1`
	tag, err := r.pool.Exec(ctx, query, userID, appleUserID)
	if err != nil {
		return fmt.Errorf("failed to link Apple account: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("user not found")
	}
	return nil
}

// UpdateLastActiveAt updates the user's last activity timestamp in a throttled way (once per hour max)
// and resets inactivity stage flags if set.
func (r *UserRepo) UpdateLastActiveAt(ctx context.Context, id uuid.UUID) error {
	query := `
		UPDATE users
		SET last_active_at = NOW(),
			inactivity_stage = 0,
			inactivity_warning_sent_at = NULL
		WHERE id = $1
		  AND (last_active_at IS NULL OR last_active_at < NOW() - INTERVAL '1 hour' OR inactivity_stage > 0)`
	_, err := r.pool.Exec(ctx, query, id)
	return err
}

// UpdateLastLoginAt records a successful authentication (email/password or OAuth).
// Distinct from last_active_at (any authenticated API traffic).
func (r *UserRepo) UpdateLastLoginAt(ctx context.Context, id uuid.UUID) error {
	query := `
		UPDATE users
		SET last_login_at = NOW(),
			last_active_at = NOW(),
			inactivity_stage = 0,
			inactivity_warning_sent_at = NULL,
			updated_at = NOW()
		WHERE id = $1`
	_, err := r.pool.Exec(ctx, query, id)
	return err
}

// UpdateRegistrationPlatform updates the user's registration platform retroactively.
func (r *UserRepo) UpdateRegistrationPlatform(ctx context.Context, id uuid.UUID, platform string) error {
	query := `
		UPDATE users
		SET registration_platform = $2,
			updated_at = NOW()
		WHERE id = $1 AND (registration_platform = '' OR registration_platform IS NULL OR registration_platform = 'unknown')`
	_, err := r.pool.Exec(ctx, query, id, platform)
	return err
}

// DeleteOwnAccount flags a user account for self-deletion under a 90-day grace period.
func (r *UserRepo) DeleteOwnAccount(ctx context.Context, id uuid.UUID) error {
	query := `
		UPDATE users
		SET account_status = 'blocked',
			deletion_eligible_at = NOW() + INTERVAL '90 days',
			blocked_at = NOW(),
			blocked_reason = 'Self-requested account deletion (90-day grace period)',
			updated_at = NOW()
		WHERE id = $1`
	tag, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to initiate self-deletion: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("user not found")
	}
	return nil
}

// CancelPendingDeletion restores a user account from a self-service pending
// deletion (self-requested deletion or inactivity block). It never lifts an
// admin block: rows with blocked_by set are left untouched, so a race with
// AdminRepo.BlockUser cannot undo the admin's decision.
func (r *UserRepo) CancelPendingDeletion(ctx context.Context, id uuid.UUID) error {
	query := `
		UPDATE users
		SET account_status = 'active',
			deletion_eligible_at = NULL,
			blocked_at = NULL,
			blocked_reason = NULL,
			blocked_by = NULL,
			updated_at = NOW()
		WHERE id = $1 AND blocked_by IS NULL`
	tag, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to cancel pending deletion: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("user not found or blocked by an admin")
	}
	return nil
}

// UpsertUserPlatforms updates the aggregated platform interaction count for a user in bulk
func (r *UserRepo) UpsertUserPlatforms(ctx context.Context, records []models.UserPlatform) error {
	if len(records) == 0 {
		return nil
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	query := `
		INSERT INTO user_platforms (user_id, platform, interaction_count, last_used_at)
		VALUES ($1, $2, $3, NOW())
		ON CONFLICT (user_id, platform)
		DO UPDATE SET
			interaction_count = user_platforms.interaction_count + EXCLUDED.interaction_count,
			last_used_at = NOW()`

	// Presence row for admin DAU series (UTC calendar day).
	dayQuery := `
		INSERT INTO user_activity_days (user_id, activity_date, platform)
		VALUES ($1, (NOW() AT TIME ZONE 'UTC')::date, $2)
		ON CONFLICT (user_id, activity_date, platform) DO NOTHING`

	for _, rec := range records {
		_, err := tx.Exec(ctx, query, rec.UserID, rec.Platform, rec.InteractionCount)
		if err != nil {
			return fmt.Errorf("failed to upsert platform record: %w", err)
		}
		plat := rec.Platform
		if plat == "" {
			plat = "unknown"
		}
		if _, err := tx.Exec(ctx, dayQuery, rec.UserID, plat); err != nil {
			return fmt.Errorf("failed to upsert activity day: %w", err)
		}
	}

	return tx.Commit(ctx)
}
