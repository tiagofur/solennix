package repository

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tiagofur/solennix-backend/internal/models"
)

func TestOnboardingApplyStarterCatalogIntegration(t *testing.T) {
	pool := openTestPool(t)
	defer pool.Close()
	resetDatabase(t, pool)
	ctx := context.Background()
	repo := NewOnboardingRepo(pool)

	userID := seedUser(t, pool, "starter.catalog@test.dev")
	products := []models.Product{
		{Name: "Taquiza", Category: "Menús", BasePrice: 220},
		{Name: "Mesero", Category: "Personal", BasePrice: 900},
	}

	created, err := repo.ApplyStarterCatalog(ctx, userID, "catering", products)
	require.NoError(t, err)
	require.Len(t, created, 2)
	assert.NotEqual(t, created[0].ID, created[1].ID)
	assert.True(t, created[0].IsActive)

	var count int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM products WHERE user_id = $1`, userID).Scan(&count))
	assert.Equal(t, 2, count)

	var vertical string
	var starter int
	require.NoError(t, pool.QueryRow(ctx, `SELECT vertical, starter_products FROM onboarding_choices WHERE user_id = $1`, userID).Scan(&vertical, &starter))
	assert.Equal(t, "catering", vertical)
	assert.Equal(t, 2, starter)

	// A second application never duplicates products.
	_, err = repo.ApplyStarterCatalog(ctx, userID, "decoration", products)
	assert.ErrorIs(t, err, ErrCatalogNotEmpty)
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM products WHERE user_id = $1`, userID).Scan(&count))
	assert.Equal(t, 2, count)

	// Inventory alone also counts as a non-empty catalog.
	other := seedUser(t, pool, "starter.inventory@test.dev")
	seedInventory(t, pool, other, "Harina")
	_, err = repo.ApplyStarterCatalog(ctx, other, "general", products)
	assert.ErrorIs(t, err, ErrCatalogNotEmpty)
}
