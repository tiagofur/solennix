package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnlockRequestRepoIntegration(t *testing.T) {
	pool := openTestPool(t)
	defer pool.Close()
	resetDatabase(t, pool)
	ctx := context.Background()
	repo := NewUnlockRequestRepo(pool)

	block := func(email string) uuid.UUID {
		t.Helper()
		id := seedUser(t, pool, email)
		_, err := pool.Exec(ctx, `
			UPDATE users SET account_status = 'blocked', blocked_at = NOW(),
				blocked_reason = 'spam', deletion_eligible_at = NOW() + INTERVAL '180 days'
			WHERE id = $1`, id)
		require.NoError(t, err)
		return id
	}
	admin := seedUser(t, pool, "admin@test.dev")

	t.Run("one pending request per user", func(t *testing.T) {
		user := block("dup@test.dev")
		_, err := repo.CreatePending(ctx, user, "first request with enough context")
		require.NoError(t, err)

		_, err = repo.CreatePending(ctx, user, "second request while the first is open")
		assert.ErrorIs(t, err, ErrUnlockRequestAlreadyPending)

		n, err := repo.CountSince(ctx, user, time.Now().Add(-time.Hour))
		require.NoError(t, err)
		assert.Equal(t, 1, n)
	})

	t.Run("approve reactivates the account in the same transaction", func(t *testing.T) {
		user := block("approve@test.dev")
		req, err := repo.CreatePending(ctx, user, "please review, legit business")
		require.NoError(t, err)

		pending, err := repo.List(ctx, UnlockRequestStatusPendingReview, 50, 0)
		require.NoError(t, err)
		var found *AdminUnlockRequest
		for i := range pending {
			if pending[i].ID == req.ID {
				found = &pending[i]
			}
		}
		require.NotNil(t, found, "pending request is in the admin queue")
		assert.Equal(t, "approve@test.dev", found.UserEmail)
		assert.Equal(t, AccountStatusBlocked, found.AccountStatus)
		require.NotNil(t, found.BlockedReason)
		assert.Equal(t, "spam", *found.BlockedReason)

		notes := "verified by phone"
		reviewed, err := repo.Review(ctx, req.ID, admin, true, &notes)
		require.NoError(t, err)
		assert.Equal(t, UnlockRequestStatusApproved, reviewed.Status)
		assert.Equal(t, AccountStatusActive, reviewed.AccountStatus)
		require.NotNil(t, reviewed.ReviewedBy)
		assert.Equal(t, admin, *reviewed.ReviewedBy)
		assert.NotNil(t, reviewed.ReviewedAt)

		var blockedAt, eligibleAt *time.Time
		require.NoError(t, pool.QueryRow(ctx,
			`SELECT blocked_at, deletion_eligible_at FROM users WHERE id = $1`, user).Scan(&blockedAt, &eligibleAt))
		assert.Nil(t, blockedAt)
		assert.Nil(t, eligibleAt, "deletion schedule is cleared")

		_, err = repo.Review(ctx, req.ID, admin, false, nil)
		assert.ErrorIs(t, err, ErrUnlockRequestNotPending, "a reviewed request cannot be reviewed again")
	})

	t.Run("reject keeps the account blocked and allows a new request", func(t *testing.T) {
		user := block("reject@test.dev")
		req, err := repo.CreatePending(ctx, user, "please review, legit business")
		require.NoError(t, err)

		reviewed, err := repo.Review(ctx, req.ID, admin, false, nil)
		require.NoError(t, err)
		assert.Equal(t, UnlockRequestStatusRejected, reviewed.Status)
		assert.Equal(t, AccountStatusBlocked, reviewed.AccountStatus)

		_, err = repo.CreatePending(ctx, user, "new information after the rejection")
		assert.NoError(t, err, "the one-pending rule only counts open requests")
	})

	t.Run("unknown request", func(t *testing.T) {
		_, err := repo.Review(ctx, uuid.New(), admin, true, nil)
		assert.ErrorIs(t, err, ErrUnlockRequestNotFound)
	})
}
