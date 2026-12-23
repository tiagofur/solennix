package repository

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// Rows loaded in one go share their timestamps. Without a unique tie-breaker
// Postgres orders them differently for each LIMIT/OFFSET, so some rows showed up
// on two pages and others on none.
func TestPaginatedListsReturnEveryRowOnceWhenSortKeysTie(t *testing.T) {
	pool := openTestPool(t)
	defer pool.Close()
	resetDatabase(t, pool)

	ctx := context.Background()
	userID := seedUser(t, pool, "pagination.ties@test.dev")
	const rows, pageSize = 72, 20

	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, userID, rows); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	exec(`INSERT INTO clients (user_id, name, phone) SELECT $1, 'C' || n, '555' FROM generate_series(1, $2::int) n`)
	exec(`INSERT INTO products (user_id, name, category, base_price) SELECT $1, 'P' || n, 'X', 1 FROM generate_series(1, $2::int) n`)
	exec(`INSERT INTO inventory (user_id, ingredient_name, current_stock, minimum_stock, unit, type) SELECT $1, 'I' || n, 1, 0, 'kg', 'ingredient' FROM generate_series(1, $2::int) n`)
	exec(`INSERT INTO staff (user_id, name) SELECT $1, 'S' || n FROM generate_series(1, $2::int) n`)

	clientID := seedClient(t, pool, userID, "Con eventos")
	eventID := seedEvent(t, pool, userID, clientID, "2026-12-22")
	for range rows - 1 {
		seedEvent(t, pool, userID, clientID, "2026-12-22")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO payments (event_id, user_id, amount, payment_date, payment_method)
		SELECT $1, $2, 1, '2026-12-22', 'cash' FROM generate_series(1, $3::int)`, eventID, userID, rows); err != nil {
		t.Fatalf("seed payments: %v", err)
	}

	// A few rows with their own sort key, as in a real account: all rows tied
	// happen to come back in the same order for every page.
	for _, sql := range []string{
		`UPDATE clients SET created_at = created_at + interval '1 hour' WHERE user_id = $1 AND name LIKE 'C%5'`,
		`UPDATE products SET created_at = created_at + interval '1 hour' WHERE user_id = $1 AND name LIKE 'P%5'`,
		`UPDATE inventory SET current_stock = 5 WHERE user_id = $1 AND ingredient_name LIKE 'I%5'`,
		`UPDATE staff SET created_at = created_at + interval '1 hour' WHERE user_id = $1 AND name LIKE 'S%5'`,
		`UPDATE events SET event_date = event_date + 1 WHERE id IN (SELECT id FROM events WHERE user_id = $1 LIMIT 12)`,
		`UPDATE payments SET payment_date = payment_date + 1 WHERE id IN (SELECT id FROM payments WHERE user_id = $1 LIMIT 12)`,
	} {
		if _, err := pool.Exec(ctx, sql, userID); err != nil {
			t.Fatalf("spread sort keys: %v", err)
		}
	}

	lists := map[string]func(offset int) ([]uuid.UUID, int, error){
		"clients": func(offset int) ([]uuid.UUID, int, error) {
			items, total, err := NewClientRepo(pool).GetAllPaginated(ctx, userID, offset, pageSize, "created_at", "DESC", "")
			return idsOf(items, func(i int) uuid.UUID { return items[i].ID }), total, err
		},
		"clients search": func(offset int) ([]uuid.UUID, int, error) {
			items, total, err := NewClientRepo(pool).GetAllPaginated(ctx, userID, offset, pageSize, "created_at", "DESC", "C")
			return idsOf(items, func(i int) uuid.UUID { return items[i].ID }), total, err
		},
		"products": func(offset int) ([]uuid.UUID, int, error) {
			items, total, err := NewProductRepo(pool).GetAllPaginated(ctx, userID, offset, pageSize, "created_at", "DESC")
			return idsOf(items, func(i int) uuid.UUID { return items[i].ID }), total, err
		},
		"inventory": func(offset int) ([]uuid.UUID, int, error) {
			items, total, err := NewInventoryRepo(pool).GetAllPaginated(ctx, userID, offset, pageSize, "current_stock", "DESC", "")
			return idsOf(items, func(i int) uuid.UUID { return items[i].ID }), total, err
		},
		"staff": func(offset int) ([]uuid.UUID, int, error) {
			items, total, err := NewStaffRepo(pool).GetAllPaginated(ctx, userID, offset, pageSize, "created_at", "DESC")
			return idsOf(items, func(i int) uuid.UUID { return items[i].ID }), total, err
		},
		"events": func(offset int) ([]uuid.UUID, int, error) {
			items, total, err := NewEventRepo(pool).GetAllPaginated(ctx, userID, offset, pageSize, "e.event_date", "DESC")
			return idsOf(items, func(i int) uuid.UUID { return items[i].ID }), total, err
		},
		"payments": func(offset int) ([]uuid.UUID, int, error) {
			items, total, err := NewPaymentRepo(pool).GetAllPaginated(ctx, userID, offset, pageSize, "payment_date", "DESC")
			return idsOf(items, func(i int) uuid.UUID { return items[i].ID }), total, err
		},
	}
	for name, page := range lists {
		t.Run(name, func(t *testing.T) {
			seen := map[uuid.UUID]bool{}
			for offset, total := 0, 1; offset < total; offset += pageSize {
				ids, count, err := page(offset)
				if err != nil {
					t.Fatalf("offset %d: %v", offset, err)
				}
				total = count
				for _, id := range ids {
					if seen[id] {
						t.Errorf("row %s is on two pages", id)
					}
					seen[id] = true
				}
			}
			if len(seen) < rows {
				t.Errorf("the pages hold %d different rows, want at least %d", len(seen), rows)
			}
		})
	}
}

func idsOf[T any](items []T, id func(int) uuid.UUID) []uuid.UUID {
	ids := make([]uuid.UUID, len(items))
	for i := range items {
		ids[i] = id(i)
	}
	return ids
}
