-- 089 Product events (activation analytics).
-- Actions that happen only on the client and leave no row elsewhere:
-- exporting a quick-quote PDF and sharing a quote or portal link (WhatsApp,
-- share sheet, copy link). Everything else in the activation funnel is derived
-- from existing tables. Names are an allowlist enforced by the API.
CREATE TABLE IF NOT EXISTS product_events (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name VARCHAR(40) NOT NULL,
    platform VARCHAR(20) NOT NULL DEFAULT 'unknown',
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_product_events_user_name
    ON product_events (user_id, name, occurred_at);
