package repository

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tiagofur/solennix-backend/internal/models"
)

func TestEventPublicLinkRecordViewIntegration(t *testing.T) {
	pool := openTestPool(t)
	defer pool.Close()
	resetDatabase(t, pool)
	ctx := context.Background()

	userID := seedUser(t, pool, "portal.views@test.dev")
	clientID := seedClient(t, pool, userID, "Cliente")
	eventID := seedEvent(t, pool, userID, clientID, "2026-12-20")

	repo := NewEventPublicLinkRepo(pool)
	link := &models.EventPublicLink{EventID: eventID, UserID: userID, Token: "view-token-integration"}
	require.NoError(t, repo.Create(ctx, link))

	// Fresh link: inside the grace window, the organizer previewing it must not
	// trigger a notification, but the view still counts.
	notify, err := repo.RecordView(ctx, link.ID, userID, time.Hour, 24*time.Hour)
	require.NoError(t, err)
	assert.False(t, notify, "views inside the grace window must not notify")

	// Make the link look old enough, then fire concurrent views: exactly one
	// of them must win the notification.
	_, err = pool.Exec(ctx, `UPDATE event_public_links SET created_at = NOW() - INTERVAL '1 day' WHERE id = $1`, link.ID)
	require.NoError(t, err)

	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		winners int
	)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n, err := repo.RecordView(ctx, link.ID, userID, time.Hour, 24*time.Hour)
			assert.NoError(t, err)
			if n {
				mu.Lock()
				winners++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	assert.Equal(t, 1, winners, "exactly one concurrent view must trigger the notification")

	// Throttled: a later view within 24h does not notify again.
	notify, err = repo.RecordView(ctx, link.ID, userID, time.Hour, 24*time.Hour)
	require.NoError(t, err)
	assert.False(t, notify)

	var count int
	require.NoError(t, pool.QueryRow(ctx, `SELECT view_count FROM event_public_links WHERE id = $1`, link.ID).Scan(&count))
	assert.Equal(t, 7, count)

	// Multi-tenant guard: another user id never matches the row.
	_, err = repo.RecordView(ctx, link.ID, seedUser(t, pool, "other.views@test.dev"), time.Hour, 24*time.Hour)
	assert.Error(t, err)
}
