-- Result of each create request sent with X-Idempotency-Key. The row is written
-- in the same transaction as the record, so a repeated request gets this answer
-- instead of creating the record again. A background job deletes old rows.
CREATE TABLE IF NOT EXISTS idempotency_keys (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    key VARCHAR(255) NOT NULL,
    -- SHA-256 of the endpoint and the request body.
    request_hash BYTEA NOT NULL,
    response_body TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, key)
);

CREATE INDEX IF NOT EXISTS idx_idempotency_keys_created_at ON idempotency_keys (created_at);
