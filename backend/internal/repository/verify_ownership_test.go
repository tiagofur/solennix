package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Handlers answer 404 or 400 only for pgx.ErrNoRows, so it must mean that an id
// is missing or foreign: not a repeated id, and not a failed query.
func TestVerifyOwnership_OnlyAMissingIDIsNoRows(t *testing.T) {
	pool := openTestPool(t)
	defer pool.Close()
	resetDatabase(t, pool)
	ctx := context.Background()
	owner, other := seedUser(t, pool, "owner@test.dev"), seedUser(t, pool, "other@test.dev")
	product := seedProduct(t, pool, owner, "P")
	var item uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO inventory (user_id, ingredient_name, current_stock, minimum_stock, unit, type)
		VALUES ($1, 'I', 1, 1, 'kg', 'ingredient') RETURNING id`, owner).Scan(&item); err != nil {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()

	for name, tc := range map[string]struct {
		verify func(context.Context, []uuid.UUID, uuid.UUID) error
		id     uuid.UUID
	}{
		"products":  {NewProductRepo(pool).VerifyOwnership, product},
		"inventory": {NewInventoryRepo(pool).VerifyOwnership, item},
	} {
		t.Run(name, func(t *testing.T) {
			if err := tc.verify(ctx, []uuid.UUID{tc.id, tc.id}, owner); err != nil {
				t.Errorf("repeated id: %v", err)
			}
			if err := tc.verify(ctx, []uuid.UUID{tc.id, uuid.New()}, owner); !errors.Is(err, pgx.ErrNoRows) {
				t.Errorf("missing id: %v, want pgx.ErrNoRows", err)
			}
			if err := tc.verify(ctx, []uuid.UUID{tc.id}, other); !errors.Is(err, pgx.ErrNoRows) {
				t.Errorf("id of another account: %v, want pgx.ErrNoRows", err)
			}
			if err := tc.verify(canceled, []uuid.UUID{tc.id}, owner); err == nil || errors.Is(err, pgx.ErrNoRows) {
				t.Errorf("failed query: %v, want another error", err)
			}
		})
	}
}
