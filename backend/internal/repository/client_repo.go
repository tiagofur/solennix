package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tiagofur/solennix-backend/internal/models"
)

type ClientRepo struct {
	pool *pgxpool.Pool
}

func NewClientRepo(pool *pgxpool.Pool) *ClientRepo {
	return &ClientRepo{pool: pool}
}
func (r *ClientRepo) CountByUserID(ctx context.Context, userID uuid.UUID) (int, error) {
	var count int
	query := `SELECT COUNT(*) FROM clients WHERE user_id = $1`
	err := r.pool.QueryRow(ctx, query, userID).Scan(&count)
	return count, err
}

func (r *ClientRepo) GetAll(ctx context.Context, userID uuid.UUID) ([]models.Client, error) {
	query := fmt.Sprintf(`SELECT id, user_id, name, phone, email, address, city, notes, photo_url,
		total_events, total_spent, created_at, updated_at
		FROM clients WHERE user_id = $1 ORDER BY name LIMIT %d`, GetAllSafetyLimit)
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	clients := make([]models.Client, 0)
	for rows.Next() {
		var c models.Client
		if err := rows.Scan(&c.ID, &c.UserID, &c.Name, &c.Phone, &c.Email,
			&c.Address, &c.City, &c.Notes, &c.PhotoURL, &c.TotalEvents, &c.TotalSpent,
			&c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		clients = append(clients, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating clients: %w", err)
	}
	return clients, nil
}

var clientAllowedSortCols = []string{"name", "created_at", "total_events", "total_spent"}

func (r *ClientRepo) GetAllPaginated(ctx context.Context, userID uuid.UUID, offset, limit int, sortCol, order, search string) ([]models.Client, int, error) {
	sortCol = safeSortColumn(sortCol, clientAllowedSortCols, "name")
	order = safeSortOrder(order)

	var total int
	if search != "" {
		like := "%" + search + "%"
		countQuery := `SELECT COUNT(*) FROM clients
			WHERE user_id = $1
			AND (name ILIKE $2 OR email ILIKE $2 OR phone ILIKE $2 OR city ILIKE $2)`
		if err := r.pool.QueryRow(ctx, countQuery, userID, like).Scan(&total); err != nil {
			return nil, 0, fmt.Errorf("count clients (search): %w", err)
		}
	} else {
		countQuery := `SELECT COUNT(*) FROM clients WHERE user_id = $1`
		if err := r.pool.QueryRow(ctx, countQuery, userID).Scan(&total); err != nil {
			return nil, 0, fmt.Errorf("count clients: %w", err)
		}
	}

	var rows pgx.Rows
	var err error
	if search != "" {
		like := "%" + search + "%"
		query := fmt.Sprintf(`SELECT id, user_id, name, phone, email, address, city, notes, photo_url,
			total_events, total_spent, created_at, updated_at
			FROM clients
			WHERE user_id = $1
			AND (name ILIKE $2 OR email ILIKE $2 OR phone ILIKE $2 OR city ILIKE $2)
			ORDER BY %s %s, id LIMIT $3 OFFSET $4`, sortCol, order)
		rows, err = r.pool.Query(ctx, query, userID, like, limit, offset)
	} else {
		query := fmt.Sprintf(`SELECT id, user_id, name, phone, email, address, city, notes, photo_url,
			total_events, total_spent, created_at, updated_at
			FROM clients WHERE user_id = $1 ORDER BY %s %s, id LIMIT $2 OFFSET $3`, sortCol, order)
		rows, err = r.pool.Query(ctx, query, userID, limit, offset)
	}
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	clients := make([]models.Client, 0)
	for rows.Next() {
		var c models.Client
		if err := rows.Scan(&c.ID, &c.UserID, &c.Name, &c.Phone, &c.Email,
			&c.Address, &c.City, &c.Notes, &c.PhotoURL, &c.TotalEvents, &c.TotalSpent,
			&c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, 0, err
		}
		clients = append(clients, c)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("error iterating paginated clients: %w", err)
	}
	return clients, total, nil
}

func (r *ClientRepo) GetByID(ctx context.Context, id, userID uuid.UUID) (*models.Client, error) {
	c := &models.Client{}
	query := `
		SELECT
			c.id, c.user_id, c.name, c.phone, c.email, c.address, c.city, c.notes, c.photo_url,
			c.total_events, c.total_spent,
			COALESCE((
				SELECT SUM(e.total_amount)
				FROM events e
				WHERE e.client_id = c.id AND e.status IN ('confirmed', 'completed')
			), 0) -
			COALESCE((
				SELECT SUM(p.amount)
				FROM payments p
				JOIN events e ON e.id = p.event_id
				WHERE e.client_id = c.id AND e.status IN ('confirmed', 'completed')
			), 0) AS pending_balance,
			c.created_at, c.updated_at
		FROM clients c
		WHERE c.id = $1 AND c.user_id = $2`
	var pendingBalance float64
	err := r.pool.QueryRow(ctx, query, id, userID).Scan(
		&c.ID, &c.UserID, &c.Name, &c.Phone, &c.Email,
		&c.Address, &c.City, &c.Notes, &c.PhotoURL, &c.TotalEvents, &c.TotalSpent,
		&pendingBalance,
		&c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("client not found: %w", err)
	}
	c.PendingBalance = &pendingBalance
	return c, nil
}

func (r *ClientRepo) Create(ctx context.Context, c *models.Client) error {
	query := `INSERT INTO clients (user_id, name, phone, email, address, city, notes, photo_url)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, total_events, total_spent, created_at, updated_at`
	return insertRecord(ctx, r.pool, c, func(db rowQuerier) error {
		return db.QueryRow(ctx, query,
			c.UserID, c.Name, c.Phone, c.Email, c.Address, c.City, c.Notes, c.PhotoURL,
		).Scan(&c.ID, &c.TotalEvents, &c.TotalSpent, &c.CreatedAt, &c.UpdatedAt)
	})
}

func (r *ClientRepo) Update(ctx context.Context, c *models.Client) error {
	query := `UPDATE clients SET name=$3, phone=$4, email=$5, address=$6, city=$7, notes=$8, photo_url=$9, updated_at=NOW()
		WHERE id=$1 AND user_id=$2
		RETURNING total_events, total_spent, created_at, updated_at`
	return r.pool.QueryRow(ctx, query,
		c.ID, c.UserID, c.Name, c.Phone, c.Email, c.Address, c.City, c.Notes, c.PhotoURL,
	).Scan(&c.TotalEvents, &c.TotalSpent, &c.CreatedAt, &c.UpdatedAt)
}

func (r *ClientRepo) Delete(ctx context.Context, id, userID uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, "DELETE FROM clients WHERE id=$1 AND user_id=$2", id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("client not found: %w", pgx.ErrNoRows)
	}
	return nil
}

// Search performs a fuzzy search on clients using pg_trgm similarity + ILIKE fallback
func (r *ClientRepo) Search(ctx context.Context, userID uuid.UUID, query string) ([]models.Client, error) {
	sqlQuery := `SELECT id, user_id, name, phone, email, address, city, notes, photo_url,
		total_events, total_spent, created_at, updated_at
		FROM clients
		WHERE user_id = $1
		AND (
			name % $2 OR
			email % $2 OR
			phone % $2 OR
			city % $2 OR
			` + matchesText("name", "$2") + ` OR
			` + matchesText("email", "$2") + ` OR
			` + matchesText("phone", "$2") + ` OR
			` + matchesText("city", "$2") + `
		)
		ORDER BY GREATEST(
			similarity(COALESCE(name, ''), $2),
			similarity(COALESCE(email, ''), $2),
			similarity(COALESCE(phone, ''), $2),
			similarity(COALESCE(city, ''), $2)
		) DESC, created_at DESC
		LIMIT 10`

	rows, err := r.pool.Query(ctx, sqlQuery, userID, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	clients := make([]models.Client, 0)
	for rows.Next() {
		var c models.Client
		if err := rows.Scan(&c.ID, &c.UserID, &c.Name, &c.Phone, &c.Email,
			&c.Address, &c.City, &c.Notes, &c.PhotoURL, &c.TotalEvents, &c.TotalSpent,
			&c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		clients = append(clients, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating client search: %w", err)
	}

	if clients == nil {
		clients = []models.Client{}
	}

	return clients, nil
}
