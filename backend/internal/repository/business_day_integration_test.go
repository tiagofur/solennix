package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/tiagofur/solennix-backend/internal/bizday"
	"github.com/tiagofur/solennix-backend/internal/models"
)

// zoneWhereDayDiffersFromUTC returns a zone whose calendar day is not the UTC
// one right now: UTC-12 during the first half of the UTC day, UTC+14 otherwise.
func zoneWhereDayDiffersFromUTC(now time.Time) *time.Location {
	if now.UTC().Hour() < 12 {
		return time.FixedZone("UTC-12", -12*60*60)
	}
	return time.FixedZone("UTC+14", 14*60*60)
}

func TestTodayQueriesUseBusinessDay(t *testing.T) {
	pool := openTestPool(t)
	defer pool.Close()
	resetDatabase(t, pool)

	now := time.Now()
	previous := bizday.Location()
	t.Cleanup(func() { bizday.SetLocation(previous) })
	bizday.SetLocation(zoneWhereDayDiffersFromUTC(now))

	today, err := time.Parse("2006-01-02", bizday.Today())
	if err != nil {
		t.Fatalf("parse today: %v", err)
	}
	if bizday.Today() == now.UTC().Format("2006-01-02") {
		t.Fatal("test zone must be on a different day than UTC")
	}

	ctx := context.Background()
	userID := seedUser(t, pool, "business.day@test.dev")
	clientID := seedClient(t, pool, userID, "Cliente")
	todayID := seedEvent(t, pool, userID, clientID, today.Format("2006-01-02"))
	yesterdayID := seedEvent(t, pool, userID, clientID, today.AddDate(0, 0, -1).Format("2006-01-02"))
	if _, err := pool.Exec(ctx, "UPDATE events SET status = 'confirmed', total_amount = 1000 WHERE user_id = $1", userID); err != nil {
		t.Fatalf("confirm events: %v", err)
	}
	quotedID := seedEvent(t, pool, userID, clientID, today.AddDate(0, 0, 40).Format("2006-01-02"))
	if _, err := pool.Exec(ctx, "UPDATE events SET status = 'quoted', total_amount = 5000 WHERE id = $1", quotedID); err != nil {
		t.Fatalf("quote event: %v", err)
	}

	upcoming, err := NewEventRepo(pool).GetUpcoming(ctx, userID, 10)
	if err != nil {
		t.Fatalf("GetUpcoming() error = %v", err)
	}
	if len(upcoming) != 1 || upcoming[0].ID != todayID {
		t.Fatalf("GetUpcoming() = %+v, want only today's event", upcoming)
	}

	dashboard := NewDashboardRepo(pool)
	attention, err := dashboard.GetAttention(ctx, userID)
	if err != nil {
		t.Fatalf("GetAttention() error = %v", err)
	}
	reasons := map[string]string{}
	for _, item := range attention {
		reasons[item.EventID.String()] = item.Reason
	}
	if reasons[todayID.String()] != "payment_due" || reasons[yesterdayID.String()] != "overdue_event" {
		t.Fatalf("GetAttention() reasons = %v, want today payment_due and yesterday overdue_event", reasons)
	}

	summary, err := dashboard.GetSummary(ctx, userID)
	if err != nil {
		t.Fatalf("GetSummary() error = %v", err)
	}
	if summary.KPIs.UpcomingEvents != 1 {
		t.Fatalf("UpcomingEvents = %d, want 1", summary.KPIs.UpcomingEvents)
	}
	if len(summary.Forecast) != 1 || summary.Forecast[0].ConfirmedEvents != 1 || summary.Forecast[0].ConfirmedRevenue != 1000 {
		t.Fatalf("Forecast = %+v, want one month with only the confirmed event", summary.Forecast)
	}
}

// Confirmed events that need no follow-up have no reason, so they must neither
// break the query nor use up its LIMIT 50.
func TestGetAttentionExcludesEventsWithoutReason(t *testing.T) {
	pool := openTestPool(t)
	defer pool.Close()
	resetDatabase(t, pool)

	today, err := time.Parse("2006-01-02", bizday.Today())
	if err != nil {
		t.Fatalf("parse today: %v", err)
	}

	ctx := context.Background()
	userID := seedUser(t, pool, "attention.reasons@test.dev")
	clientID := seedClient(t, pool, userID, "Cliente")
	seedConfirmed := func(daysAhead int, paid float64) uuid.UUID {
		t.Helper()
		eventID := seedEvent(t, pool, userID, clientID, today.AddDate(0, 0, daysAhead).Format("2006-01-02"))
		if _, err := pool.Exec(ctx, "UPDATE events SET status = 'confirmed', total_amount = 1000 WHERE id = $1", eventID); err != nil {
			t.Fatalf("confirm event: %v", err)
		}
		if paid > 0 {
			if _, err := pool.Exec(ctx, "INSERT INTO payments (event_id, user_id, amount) VALUES ($1, $2, $3)", eventID, userID, paid); err != nil {
				t.Fatalf("seed payment: %v", err)
			}
		}
		return eventID
	}

	// Paid in full, all sorted before the events that must be returned.
	for range 50 {
		seedConfirmed(0, 1000)
	}
	seedConfirmed(7, 1000)
	// Beyond the 7-day payment window, unpaid.
	seedConfirmed(8, 0)
	seedConfirmed(14, 0)

	partlyPaidID := seedConfirmed(7, 400)
	quotedID := seedEvent(t, pool, userID, clientID, today.AddDate(0, 0, 14).Format("2006-01-02"))

	attention, err := NewDashboardRepo(pool).GetAttention(ctx, userID)
	if err != nil {
		t.Fatalf("GetAttention() error = %v", err)
	}
	if len(attention) != 2 {
		t.Fatalf("GetAttention() = %+v, want only the partly paid and quoted events", attention)
	}
	if got := attention[0]; got.EventID != partlyPaidID || got.Reason != "payment_due" || got.PendingBalance != 600 {
		t.Errorf("attention[0] = %+v, want event %s payment_due with 600 pending", got, partlyPaidID)
	}
	if got := attention[1]; got.EventID != quotedID || got.Reason != "quote_urgent" {
		t.Errorf("attention[1] = %+v, want event %s quote_urgent", got, quotedID)
	}
}

func TestProductIngredientsIncludeCurrentStock(t *testing.T) {
	pool := openTestPoolStandard(t)
	defer pool.Close()
	resetDatabase(t, pool)

	ctx := context.Background()
	userID := seedUser(t, pool, "ingredient.stock@test.dev")
	productID := seedProduct(t, pool, userID, "Brindis")
	inventoryID := seedInventory(t, pool, userID, "Champaña")
	if _, err := pool.Exec(ctx, "UPDATE inventory SET current_stock = 36 WHERE id = $1", inventoryID); err != nil {
		t.Fatalf("set stock: %v", err)
	}
	repo := NewProductRepo(pool)
	if err := repo.UpdateIngredients(ctx, productID, []models.ProductIngredient{{InventoryID: inventoryID, QuantityRequired: 2}}); err != nil {
		t.Fatalf("UpdateIngredients() error = %v", err)
	}

	single, err := repo.GetIngredients(ctx, productID)
	if err != nil {
		t.Fatalf("GetIngredients() error = %v", err)
	}
	if len(single) != 1 || single[0].CurrentStock == nil || *single[0].CurrentStock != 36 {
		t.Fatalf("GetIngredients() = %+v, want current_stock 36", single)
	}
}
