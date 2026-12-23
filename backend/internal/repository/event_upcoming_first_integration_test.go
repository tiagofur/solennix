package repository

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"
)

func TestGetUpcomingFirstPaginated(t *testing.T) {
	pool := openTestPool(t)
	defer pool.Close()
	resetDatabase(t, pool)

	ctx := context.Background()
	userID := seedUser(t, pool, "upcoming.first@test.dev")
	clientID := seedClient(t, pool, userID, "Cliente")
	otherID := seedUser(t, pool, "upcoming.other@test.dev")
	seedEvent(t, pool, otherID, seedClient(t, pool, otherID, "Ajeno"), "2026-12-22")

	names := map[uuid.UUID]string{}
	add := func(name, date string, startTime any) {
		id := seedEvent(t, pool, userID, clientID, date)
		if _, err := pool.Exec(ctx, "UPDATE events SET start_time = $2::text::time WHERE id = $1", id, startTime); err != nil {
			t.Fatalf("set start_time: %v", err)
		}
		names[id] = name
	}
	add("last month", "2026-11-22", "10:00")
	add("next year", "2027-01-05", "10:00")
	add("today untimed", "2026-12-22", nil)
	add("yesterday untimed", "2026-12-21", nil)
	add("today evening", "2026-12-22", "19:00")
	add("yesterday noon", "2026-12-21", "12:00")
	add("tomorrow", "2026-12-23", "08:00")
	add("today morning", "2026-12-22", "09:00")

	want := []string{
		"today morning", "today evening", "today untimed", "tomorrow", "next year",
		"yesterday noon", "yesterday untimed", "last month",
	}
	repo := NewEventRepo(pool)
	var got []string
	for offset := 0; offset < len(want); offset += 3 {
		events, total, err := repo.GetUpcomingFirstPaginated(ctx, userID, offset, 3, "2026-12-22")
		if err != nil {
			t.Fatalf("GetUpcomingFirstPaginated() error = %v", err)
		}
		if total != len(want) {
			t.Fatalf("total = %d, want %d", total, len(want))
		}
		for _, e := range events {
			got = append(got, names[e.ID])
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("order = %q, want %q", got, want)
	}

	// The other sorts still go through the column allowlist.
	events, _, err := repo.GetAllPaginated(ctx, userID, 0, 1, "e.event_date", "ASC")
	if err != nil {
		t.Fatalf("GetAllPaginated() error = %v", err)
	}
	if len(events) != 1 || names[events[0].ID] != "last month" {
		t.Fatalf("GetAllPaginated() = %+v, want the oldest event", events)
	}
}
