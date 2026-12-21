package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Unlock request statuses (#367).
const (
	UnlockRequestStatusPendingReview = "pending_review"
	UnlockRequestStatusApproved      = "approved"
	UnlockRequestStatusRejected      = "rejected"
	UnlockRequestStatusClosed        = "closed"
)

var (
	// ErrUnlockRequestAlreadyPending: the user already has a request under review.
	ErrUnlockRequestAlreadyPending = errors.New("unlock request already pending")
	// ErrUnlockRequestNotFound: no request with that id.
	ErrUnlockRequestNotFound = errors.New("unlock request not found")
	// ErrUnlockRequestNotPending: the request was already reviewed.
	ErrUnlockRequestNotPending = errors.New("unlock request is not pending review")
)

// IsUnlockRequestStatus reports whether s is a valid unlock request status.
func IsUnlockRequestStatus(s string) bool {
	switch s {
	case UnlockRequestStatusPendingReview, UnlockRequestStatusApproved,
		UnlockRequestStatusRejected, UnlockRequestStatusClosed:
		return true
	}
	return false
}

// UnlockRequest is a blocked user's request for an account review.
type UnlockRequest struct {
	ID          uuid.UUID  `json:"id"`
	UserID      uuid.UUID  `json:"user_id"`
	Reason      string     `json:"reason"`
	Status      string     `json:"status"`
	ReviewedBy  *uuid.UUID `json:"reviewed_by,omitempty"`
	ReviewNotes *string    `json:"review_notes,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	ReviewedAt  *time.Time `json:"reviewed_at,omitempty"`
}

// AdminUnlockRequest is an UnlockRequest with the user context an admin needs
// to decide (who, why they were blocked, when).
type AdminUnlockRequest struct {
	UnlockRequest
	UserEmail         string     `json:"user_email"`
	UserName          string     `json:"user_name"`
	UserPreferredLang string     `json:"-"`
	AccountStatus     string     `json:"account_status"`
	BlockedAt         *time.Time `json:"blocked_at,omitempty"`
	BlockedReason     *string    `json:"blocked_reason,omitempty"`
}

// UnlockRequestRepo persists unlock requests.
type UnlockRequestRepo struct {
	pool *pgxpool.Pool
}

func NewUnlockRequestRepo(pool *pgxpool.Pool) *UnlockRequestRepo {
	return &UnlockRequestRepo{pool: pool}
}

// CountSince returns how many requests the user created since `since`
// (any status) — used for the per-user submission cap.
func (r *UnlockRequestRepo) CountSince(ctx context.Context, userID uuid.UUID, since time.Time) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM unlock_requests WHERE user_id = $1 AND created_at >= $2`,
		userID, since).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("failed to count unlock requests: %w", err)
	}
	return n, nil
}

// CreatePending stores a new request in pending_review. Returns
// ErrUnlockRequestAlreadyPending when the user already has one open.
func (r *UnlockRequestRepo) CreatePending(ctx context.Context, userID uuid.UUID, reason string) (*UnlockRequest, error) {
	req := UnlockRequest{UserID: userID, Reason: reason, Status: UnlockRequestStatusPendingReview}
	err := r.pool.QueryRow(ctx,
		`INSERT INTO unlock_requests (user_id, reason) VALUES ($1, $2) RETURNING id, created_at`,
		userID, reason).Scan(&req.ID, &req.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrUnlockRequestAlreadyPending
		}
		return nil, fmt.Errorf("failed to create unlock request: %w", err)
	}
	return &req, nil
}

const adminUnlockRequestColumns = `
	ur.id, ur.user_id, ur.reason, ur.status, ur.reviewed_by, ur.review_notes, ur.created_at, ur.reviewed_at,
	u.email, u.name, COALESCE(u.preferred_language, ''), COALESCE(u.account_status, 'active'),
	u.blocked_at, u.blocked_reason`

func scanAdminUnlockRequest(row pgx.Row) (*AdminUnlockRequest, error) {
	var a AdminUnlockRequest
	err := row.Scan(
		&a.ID, &a.UserID, &a.Reason, &a.Status, &a.ReviewedBy, &a.ReviewNotes, &a.CreatedAt, &a.ReviewedAt,
		&a.UserEmail, &a.UserName, &a.UserPreferredLang, &a.AccountStatus,
		&a.BlockedAt, &a.BlockedReason,
	)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// List returns requests with the given status, oldest first so the queue is
// worked in order (and the oldest waiting user is on top).
func (r *UnlockRequestRepo) List(ctx context.Context, status string, limit, offset int) ([]AdminUnlockRequest, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+adminUnlockRequestColumns+`
		FROM unlock_requests ur
		JOIN users u ON u.id = ur.user_id
		WHERE ur.status = $1
		ORDER BY ur.created_at ASC
		LIMIT $2 OFFSET $3`, status, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to list unlock requests: %w", err)
	}
	defer rows.Close()

	out := []AdminUnlockRequest{}
	for rows.Next() {
		a, err := scanAdminUnlockRequest(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan unlock request: %w", err)
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

// Review approves or rejects a pending request in one transaction. Approving
// also reactivates the account (clears the block and the deletion schedule)
// if it is still blocked. Returns the reviewed request with user context for
// the notification email.
func (r *UnlockRequestRepo) Review(ctx context.Context, id, adminID uuid.UUID, approve bool, notes *string) (*AdminUnlockRequest, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin unlock review: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var userID uuid.UUID
	var status string
	err = tx.QueryRow(ctx,
		`SELECT user_id, status FROM unlock_requests WHERE id = $1 FOR UPDATE`, id).Scan(&userID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUnlockRequestNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to load unlock request: %w", err)
	}
	if status != UnlockRequestStatusPendingReview {
		return nil, ErrUnlockRequestNotPending
	}

	newStatus := UnlockRequestStatusRejected
	if approve {
		newStatus = UnlockRequestStatusApproved
	}
	if _, err := tx.Exec(ctx, `
		UPDATE unlock_requests
		SET status = $2, reviewed_by = $3, review_notes = $4, reviewed_at = NOW()
		WHERE id = $1`, id, newStatus, adminID, notes); err != nil {
		return nil, fmt.Errorf("failed to update unlock request: %w", err)
	}

	if approve {
		if _, err := tx.Exec(ctx, `
			UPDATE users
			SET account_status = $2,
				blocked_at = NULL,
				blocked_reason = NULL,
				blocked_by = NULL,
				deletion_eligible_at = NULL,
				updated_at = NOW()
			WHERE id = $1 AND account_status = $3`,
			userID, AccountStatusActive, AccountStatusBlocked); err != nil {
			return nil, fmt.Errorf("failed to unblock user: %w", err)
		}
	}

	reviewed, err := scanAdminUnlockRequest(tx.QueryRow(ctx, `
		SELECT `+adminUnlockRequestColumns+`
		FROM unlock_requests ur
		JOIN users u ON u.id = ur.user_id
		WHERE ur.id = $1`, id))
	if err != nil {
		return nil, fmt.Errorf("failed to reload unlock request: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit unlock review: %w", err)
	}
	return reviewed, nil
}
