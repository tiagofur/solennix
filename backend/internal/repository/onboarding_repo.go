package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tiagofur/solennix-backend/internal/models"
	"github.com/tiagofur/solennix-backend/internal/planlimit"
)

// ErrCatalogNotEmpty is returned when a starter catalog is requested by an
// organizer who already has products or inventory.
var ErrCatalogNotEmpty = errors.New("catalog is not empty")

// OnboardingRepo persists onboarding choices and starter catalogs.
type OnboardingRepo struct {
	pool *pgxpool.Pool
}

func NewOnboardingRepo(pool *pgxpool.Pool) *OnboardingRepo {
	return &OnboardingRepo{pool: pool}
}

// starterCatalogCountSQL counts every catalog item (products + inventory): a
// starter catalog is only applied to an empty catalog.
const starterCatalogCountSQL = `SELECT
	(SELECT COUNT(*) FROM products WHERE user_id = $1) +
	(SELECT COUNT(*) FROM inventory WHERE user_id = $1)`

// ApplyStarterCatalog inserts the given products for userID and records the
// chosen vertical, atomically. It takes the same per-user "catalog" advisory
// lock as plan-limited product/inventory creation, so it cannot race a
// concurrent create, and fails with ErrCatalogNotEmpty unless the catalog is
// empty.
func (r *OnboardingRepo) ApplyStarterCatalog(ctx context.Context, userID uuid.UUID, vertical string, products []models.Product) ([]models.Product, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin starter catalog tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	// limit = 1: any existing catalog item makes CheckTx report the limit.
	if _, err := planlimit.CheckTx(ctx, tx, userID, "catalog", 1, starterCatalogCountSQL); err != nil {
		if errors.Is(err, planlimit.ErrLimitReached) {
			return nil, ErrCatalogNotEmpty
		}
		return nil, fmt.Errorf("check catalog: %w", err)
	}

	created := make([]models.Product, 0, len(products))
	for _, p := range products {
		p.UserID = userID
		if err := tx.QueryRow(ctx, `
			INSERT INTO products (user_id, name, category, base_price, is_active)
			VALUES ($1, $2, $3, $4, true)
			RETURNING id, is_active, created_at, updated_at`,
			userID, p.Name, p.Category, p.BasePrice,
		).Scan(&p.ID, &p.IsActive, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, fmt.Errorf("insert starter product: %w", err)
		}
		created = append(created, p)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO onboarding_choices (user_id, vertical, starter_products)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id) DO UPDATE
			SET vertical = EXCLUDED.vertical,
				starter_products = EXCLUDED.starter_products,
				created_at = NOW()`,
		userID, vertical, len(created)); err != nil {
		return nil, fmt.Errorf("record onboarding choice: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit starter catalog: %w", err)
	}
	return created, nil
}
