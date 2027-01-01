package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// IdempotencyKeyRetention is how long a key keeps protecting its request. It is
// long because the apps can hold an unsent change for weeks.
const IdempotencyKeyRetention = 30 * 24 * time.Hour

// ErrIdempotencyKeyUsed means another request with the same key already created
// its record, so this one must be rolled back.
var ErrIdempotencyKeyUsed = errors.New("idempotency key already used")

// IdempotencyClaim identifies a create request that may be sent again.
type IdempotencyClaim struct {
	UserID      uuid.UUID
	Key         string
	RequestHash []byte
}

// IdempotentResult is the stored answer of a create request.
type IdempotentResult struct {
	RequestHash  []byte
	ResponseBody string
}

type idempotencyClaimKey struct{}

// WithIdempotencyClaim makes the record created under ctx count as the result of claim.
func WithIdempotencyClaim(ctx context.Context, claim IdempotencyClaim) context.Context {
	return context.WithValue(ctx, idempotencyClaimKey{}, claim)
}

type IdempotencyRepo struct {
	pool *pgxpool.Pool
}

func NewIdempotencyRepo(pool *pgxpool.Pool) *IdempotencyRepo {
	return &IdempotencyRepo{pool: pool}
}

// Find returns the stored result of a key, or nil when the key has not been used.
func (r *IdempotencyRepo) Find(ctx context.Context, userID uuid.UUID, key string) (*IdempotentResult, error) {
	var res IdempotentResult
	err := r.pool.QueryRow(ctx,
		`SELECT request_hash, response_body FROM idempotency_keys WHERE user_id = $1 AND key = $2`,
		userID, key,
	).Scan(&res.RequestHash, &res.ResponseBody)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("finding idempotency key: %w", err)
	}
	return &res, nil
}

// DeleteExpired removes the keys older than IdempotencyKeyRetention.
func (r *IdempotencyRepo) DeleteExpired(ctx context.Context) (int64, error) {
	tag, err := r.pool.Exec(ctx,
		`DELETE FROM idempotency_keys WHERE created_at < $1`, time.Now().Add(-IdempotencyKeyRetention))
	if err != nil {
		return 0, fmt.Errorf("deleting expired idempotency keys: %w", err)
	}
	return tag.RowsAffected(), nil
}

// SaveIdempotentResultTx stores record as the answer of the request in ctx. Call
// it after inserting record, in the same transaction, with the value the handler
// returns to the client. It does nothing when the request has no key.
//
// If another transaction is using the same key, it waits for it to finish, and
// returns ErrIdempotencyKeyUsed if that one created its record.
func SaveIdempotentResultTx(ctx context.Context, tx pgx.Tx, record any) error {
	claim, ok := ctx.Value(idempotencyClaimKey{}).(IdempotencyClaim)
	if !ok {
		return nil
	}
	body, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encoding idempotent result: %w", err)
	}
	tag, err := tx.Exec(ctx,
		`INSERT INTO idempotency_keys (user_id, key, request_hash, response_body)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (user_id, key) DO NOTHING`,
		claim.UserID, claim.Key, claim.RequestHash, string(body)+"\n")
	if err != nil {
		return fmt.Errorf("saving idempotent result: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrIdempotencyKeyUsed
	}
	return nil
}

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// insertRecord runs insert, which must fill in record. When the request has an
// idempotency key, the record and its key are committed together.
func insertRecord(ctx context.Context, pool *pgxpool.Pool, record any, insert func(db rowQuerier) error) error {
	if _, ok := ctx.Value(idempotencyClaimKey{}).(IdempotencyClaim); !ok {
		return insert(pool)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := insert(tx); err != nil {
		return err
	}
	if err := SaveIdempotentResultTx(ctx, tx, record); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
