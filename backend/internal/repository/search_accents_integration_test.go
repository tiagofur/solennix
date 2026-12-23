package repository

import (
	"context"
	"testing"
)

func TestSearchIgnoresAccents(t *testing.T) {
	pool := openTestPool(t)
	defer pool.Close()
	resetDatabase(t, pool)

	ctx := context.Background()
	userID := seedUser(t, pool, "accents@test.dev")
	clientID := seedClient(t, pool, userID, "Hernández y Asociados del Bajío")
	eventID := seedEvent(t, pool, userID, clientID, "2027-03-01")
	if _, err := pool.Exec(ctx, "UPDATE events SET service_type = 'Graduación de generación', location = 'Salón Jardín Las Américas' WHERE id = $1", eventID); err != nil {
		t.Fatalf("update event: %v", err)
	}

	events := NewEventRepo(pool)
	for _, query := range []string{"jardin", "JARDÍN", "americas", "graduacion", "bajio"} {
		found, err := events.Search(ctx, userID, query)
		if err != nil || len(found) != 1 {
			t.Errorf("Search(%q) = %d events, %v; want 1", query, len(found), err)
		}
		advanced, err := events.SearchEventsAdvanced(ctx, userID, EventSearchFilters{Query: query, Limit: 10})
		if err != nil || len(advanced) != 1 {
			t.Errorf("SearchEventsAdvanced(%q) = %d events, %v; want 1", query, len(advanced), err)
		}
	}
	if found, err := NewClientRepo(pool).Search(ctx, userID, "bajio"); err != nil || len(found) != 1 {
		t.Errorf("client Search = %d, %v; want 1", len(found), err)
	}
	if _, err := NewProductRepo(pool).Search(ctx, userID, "azucar"); err != nil {
		t.Errorf("product Search: %v", err)
	}
	if _, err := NewInventoryRepo(pool).Search(ctx, userID, "azucar"); err != nil {
		t.Errorf("inventory Search: %v", err)
	}
}
