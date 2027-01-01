package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tiagofur/solennix-backend/internal/models"
)

type ProductRepo struct {
	pool *pgxpool.Pool
}

func NewProductRepo(pool *pgxpool.Pool) *ProductRepo {
	return &ProductRepo{pool: pool}
}
func (r *ProductRepo) CountByUserID(ctx context.Context, userID uuid.UUID) (int, error) {
	var count int
	query := `SELECT COUNT(*) FROM products WHERE user_id = $1`
	err := r.pool.QueryRow(ctx, query, userID).Scan(&count)
	return count, err
}

func (r *ProductRepo) GetAll(ctx context.Context, userID uuid.UUID) ([]models.Product, error) {
	query := fmt.Sprintf(`SELECT id, user_id, name, category, base_price, recipe, image_url, is_active, show_on_public_profile, is_featured, staff_team_id, created_at, updated_at
		FROM products WHERE user_id = $1 ORDER BY name LIMIT %d`, GetAllSafetyLimit)
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	products := make([]models.Product, 0)
	for rows.Next() {
		var p models.Product
		if err := rows.Scan(&p.ID, &p.UserID, &p.Name, &p.Category, &p.BasePrice,
			&p.Recipe, &p.ImageURL, &p.IsActive, &p.ShowOnPublicProfile, &p.IsFeatured, &p.StaffTeamID, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		products = append(products, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating products: %w", err)
	}
	return products, nil
}

// ListPublicProfileServices returns the active products flagged for public
// profile visibility for the given organizer, ordered featured-first then by
// name. Used by the public aggregate GET; Free-plan capping to 3 is applied by
// the handler.
func (r *ProductRepo) ListPublicProfileServices(ctx context.Context, userID uuid.UUID) ([]models.Product, error) {
	query := `SELECT id, user_id, name, category, base_price, recipe, image_url, is_active, show_on_public_profile, is_featured, staff_team_id, created_at, updated_at
		FROM products
		WHERE user_id = $1 AND is_active = true AND show_on_public_profile = true
		ORDER BY is_featured DESC, name`
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	products := make([]models.Product, 0)
	for rows.Next() {
		var p models.Product
		if err := rows.Scan(&p.ID, &p.UserID, &p.Name, &p.Category, &p.BasePrice,
			&p.Recipe, &p.ImageURL, &p.IsActive, &p.ShowOnPublicProfile, &p.IsFeatured, &p.StaffTeamID, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		products = append(products, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating public profile services: %w", err)
	}
	return products, nil
}

var productAllowedSortCols = []string{"name", "category", "base_price", "is_active", "created_at", "updated_at"}

func (r *ProductRepo) GetAllPaginated(ctx context.Context, userID uuid.UUID, offset, limit int, sortCol, order string) ([]models.Product, int, error) {
	sortCol = safeSortColumn(sortCol, productAllowedSortCols, "name")
	order = safeSortOrder(order)

	var total int
	countQuery := `SELECT COUNT(*) FROM products WHERE user_id = $1`
	if err := r.pool.QueryRow(ctx, countQuery, userID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count products: %w", err)
	}

	query := fmt.Sprintf(`SELECT id, user_id, name, category, base_price, recipe, image_url, is_active, show_on_public_profile, is_featured, staff_team_id, created_at, updated_at
		FROM products WHERE user_id = $1 ORDER BY %s %s, id LIMIT $2 OFFSET $3`, sortCol, order)
	rows, err := r.pool.Query(ctx, query, userID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	products := make([]models.Product, 0)
	for rows.Next() {
		var p models.Product
		if err := rows.Scan(&p.ID, &p.UserID, &p.Name, &p.Category, &p.BasePrice,
			&p.Recipe, &p.ImageURL, &p.IsActive, &p.ShowOnPublicProfile, &p.IsFeatured, &p.StaffTeamID, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, 0, err
		}
		products = append(products, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("error iterating paginated products: %w", err)
	}
	return products, total, nil
}

func (r *ProductRepo) GetByID(ctx context.Context, id, userID uuid.UUID) (*models.Product, error) {
	p := &models.Product{}
	query := `SELECT id, user_id, name, category, base_price, recipe, image_url, is_active, show_on_public_profile, is_featured, staff_team_id, created_at, updated_at
		FROM products WHERE id = $1 AND user_id = $2`
	err := r.pool.QueryRow(ctx, query, id, userID).Scan(
		&p.ID, &p.UserID, &p.Name, &p.Category, &p.BasePrice,
		&p.Recipe, &p.ImageURL, &p.IsActive, &p.ShowOnPublicProfile, &p.IsFeatured, &p.StaffTeamID, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("product not found: %w", err)
	}
	return p, nil
}

func (r *ProductRepo) Create(ctx context.Context, p *models.Product) error {
	query := `INSERT INTO products (user_id, name, category, base_price, recipe, image_url, is_active, show_on_public_profile, is_featured, staff_team_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id, created_at, updated_at`
	return insertRecord(ctx, r.pool, p, func(db rowQuerier) error {
		return db.QueryRow(ctx, query,
			p.UserID, p.Name, p.Category, p.BasePrice, p.Recipe, p.ImageURL, p.IsActive, p.ShowOnPublicProfile, p.IsFeatured, p.StaffTeamID,
		).Scan(&p.ID, &p.CreatedAt, &p.UpdatedAt)
	})
}

func (r *ProductRepo) Update(ctx context.Context, p *models.Product) error {
	query := `UPDATE products SET name=$3, category=$4, base_price=$5, recipe=$6, image_url=$7, is_active=$8, show_on_public_profile=$9, is_featured=$10, staff_team_id=$11, updated_at=NOW()
		WHERE id=$1 AND user_id=$2
		RETURNING created_at, updated_at`
	return r.pool.QueryRow(ctx, query,
		p.ID, p.UserID, p.Name, p.Category, p.BasePrice, p.Recipe, p.ImageURL, p.IsActive, p.ShowOnPublicProfile, p.IsFeatured, p.StaffTeamID,
	).Scan(&p.CreatedAt, &p.UpdatedAt)
}

// CountPublicProfile returns the number of active products flagged for the
// public profile for the given organizer. Used to enforce the Free-plan cap
// of 3 public services on create/update.
func (r *ProductRepo) CountPublicProfile(ctx context.Context, userID uuid.UUID) (int, error) {
	var count int
	err := r.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM products WHERE user_id = $1 AND is_active = true AND show_on_public_profile = true`,
		userID,
	).Scan(&count)
	return count, err
}

// ErrInvalidProductSelection is returned when bulk public-profile service
// selection includes IDs that are not active products owned by the user.
var ErrInvalidProductSelection = fmt.Errorf("invalid product selection")

// ListActiveForPublicProfileSettings returns all active products for the
// organizer (with show_on_public_profile flag) for the Settings multi-select UI.
func (r *ProductRepo) ListActiveForPublicProfileSettings(ctx context.Context, userID uuid.UUID) ([]models.Product, error) {
	query := `SELECT id, user_id, name, category, base_price, recipe, image_url, is_active, show_on_public_profile, is_featured, staff_team_id, created_at, updated_at
		FROM products
		WHERE user_id = $1 AND is_active = true
		ORDER BY name`
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	products := make([]models.Product, 0)
	for rows.Next() {
		var p models.Product
		if err := rows.Scan(&p.ID, &p.UserID, &p.Name, &p.Category, &p.BasePrice,
			&p.Recipe, &p.ImageURL, &p.IsActive, &p.ShowOnPublicProfile, &p.IsFeatured, &p.StaffTeamID, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		products = append(products, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating active products: %w", err)
	}
	return products, nil
}

// SetPublicProfileServices sets show_on_public_profile=true for the given
// active product IDs owned by userID, and false for all other products of that
// user. productIDs may be empty (clears all flags). Returns error when any ID
// is not an active product owned by the user.
func (r *ProductRepo) SetPublicProfileServices(ctx context.Context, userID uuid.UUID, productIDs []uuid.UUID) error {
	if productIDs == nil {
		productIDs = []uuid.UUID{}
	}
	if len(productIDs) > 0 {
		var owned int
		err := r.pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM products
			WHERE user_id = $1 AND is_active = true AND id = ANY($2)`,
			userID, productIDs,
		).Scan(&owned)
		if err != nil {
			return err
		}
		if owned != len(productIDs) {
			return ErrInvalidProductSelection
		}
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	// Clear all flags for this user first (including inactive — keeps state clean).
	if _, err := tx.Exec(ctx, `
		UPDATE products SET show_on_public_profile = false, updated_at = NOW()
		WHERE user_id = $1 AND show_on_public_profile = true`, userID); err != nil {
		return err
	}

	if len(productIDs) > 0 {
		if _, err := tx.Exec(ctx, `
			UPDATE products SET show_on_public_profile = true, updated_at = NOW()
			WHERE user_id = $1 AND is_active = true AND id = ANY($2)`,
			userID, productIDs); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

func (r *ProductRepo) Delete(ctx context.Context, id, userID uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, "DELETE FROM products WHERE id=$1 AND user_id=$2", id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("product not found: %w", pgx.ErrNoRows)
	}
	return nil
}

// -- Ingredients --

func (r *ProductRepo) GetIngredients(ctx context.Context, productID uuid.UUID) ([]models.ProductIngredient, error) {
	query := `SELECT pi.id, pi.product_id, pi.inventory_id, pi.quantity_required, pi.capacity, pi.bring_to_event, pi.created_at,
		i.ingredient_name, i.unit, i.unit_cost, i.type, i.current_stock
		FROM product_ingredients pi LEFT JOIN inventory i ON pi.inventory_id = i.id
		WHERE pi.product_id = $1`
	rows, err := r.pool.Query(ctx, query, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ingredients := make([]models.ProductIngredient, 0)
	for rows.Next() {
		var pi models.ProductIngredient
		if err := rows.Scan(&pi.ID, &pi.ProductID, &pi.InventoryID, &pi.QuantityRequired, &pi.Capacity, &pi.BringToEvent,
			&pi.CreatedAt, &pi.IngredientName, &pi.Unit, &pi.UnitCost, &pi.Type, &pi.CurrentStock); err != nil {
			return nil, err
		}
		ingredients = append(ingredients, pi)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating ingredients: %w", err)
	}
	return ingredients, nil
}

func (r *ProductRepo) GetIngredientsForProducts(ctx context.Context, productIDs []uuid.UUID) ([]models.ProductIngredient, error) {
	if len(productIDs) == 0 {
		return nil, nil
	}
	query := `SELECT pi.id, pi.product_id, pi.inventory_id, pi.quantity_required, pi.capacity, pi.bring_to_event, pi.created_at,
		i.ingredient_name, i.unit, i.unit_cost, i.type, i.current_stock
		FROM product_ingredients pi LEFT JOIN inventory i ON pi.inventory_id = i.id
		WHERE pi.product_id = ANY($1)`
	rows, err := r.pool.Query(ctx, query, productIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ingredients := make([]models.ProductIngredient, 0)
	for rows.Next() {
		var pi models.ProductIngredient
		if err := rows.Scan(&pi.ID, &pi.ProductID, &pi.InventoryID, &pi.QuantityRequired, &pi.Capacity, &pi.BringToEvent,
			&pi.CreatedAt, &pi.IngredientName, &pi.Unit, &pi.UnitCost, &pi.Type, &pi.CurrentStock); err != nil {
			return nil, err
		}
		ingredients = append(ingredients, pi)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating batch ingredients: %w", err)
	}
	return ingredients, nil
}

func (r *ProductRepo) UpdateIngredients(ctx context.Context, productID uuid.UUID, ingredients []models.ProductIngredient) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, "DELETE FROM product_ingredients WHERE product_id=$1", productID); err != nil {
		return err
	}

	for _, ing := range ingredients {
		_, err := tx.Exec(ctx,
			`INSERT INTO product_ingredients (product_id, inventory_id, quantity_required, capacity, bring_to_event)
			VALUES ($1, $2, $3, $4, $5)`,
			productID, ing.InventoryID, ing.QuantityRequired, ing.Capacity, ing.BringToEvent)
		if err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

// VerifyOwnership checks that all product IDs belong to the given user. Returns an error if any don't.
func (r *ProductRepo) VerifyOwnership(ctx context.Context, productIDs []uuid.UUID, userID uuid.UUID) error {
	if len(productIDs) == 0 {
		return nil
	}
	// Count the ids that are not there, so that a repeated id is not taken for a missing one.
	query := `SELECT COUNT(*) FROM unnest($1::uuid[]) AS wanted(id)
		WHERE NOT EXISTS (SELECT 1 FROM products t WHERE t.id = wanted.id AND t.user_id = $2)`
	var missing int
	if err := r.pool.QueryRow(ctx, query, productIDs, userID).Scan(&missing); err != nil {
		return fmt.Errorf("failed to verify product ownership: %w", err)
	}
	if missing > 0 {
		return fmt.Errorf("one or more products not found: %w", pgx.ErrNoRows)
	}
	return nil
}

// Search performs a fuzzy search on products using pg_trgm similarity + ILIKE fallback
func (r *ProductRepo) Search(ctx context.Context, userID uuid.UUID, query string) ([]models.Product, error) {
	sqlQuery := `SELECT id, user_id, name, category, base_price, recipe, image_url, is_active, show_on_public_profile, is_featured, staff_team_id, created_at, updated_at
		FROM products
		WHERE user_id = $1
		AND (
			name % $2 OR
			category % $2 OR
			` + matchesText("name", "$2") + ` OR
			` + matchesText("category", "$2") + `
		)
		ORDER BY GREATEST(
			similarity(COALESCE(name, ''), $2),
			similarity(COALESCE(category, ''), $2)
		) DESC, created_at DESC
		LIMIT 10`

	rows, err := r.pool.Query(ctx, sqlQuery, userID, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	products := make([]models.Product, 0)
	for rows.Next() {
		var p models.Product
		if err := rows.Scan(&p.ID, &p.UserID, &p.Name, &p.Category, &p.BasePrice,
			&p.Recipe, &p.ImageURL, &p.IsActive, &p.ShowOnPublicProfile, &p.IsFeatured, &p.StaffTeamID, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		products = append(products, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating product search: %w", err)
	}

	if products == nil {
		products = []models.Product{}
	}

	return products, nil
}
