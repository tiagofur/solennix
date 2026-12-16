-- Retention: client-portal view tracking + lifecycle (activation / re-engagement) emails.

-- 1) Track when the end client opens the shared portal link so the organizer
--    can be told ("your client just viewed it"). last_view_notified_at throttles
--    the organizer notification to at most one per link per 24h.
ALTER TABLE event_public_links
    ADD COLUMN IF NOT EXISTS view_count INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS first_viewed_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS last_viewed_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS last_view_notified_at TIMESTAMPTZ;

-- 2) Opt-out for lifecycle emails (onboarding / re-engagement). Defaults to true
--    like the welcome email; every lifecycle email carries a one-click
--    unsubscribe link that flips this flag.
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS email_lifecycle BOOLEAN NOT NULL DEFAULT true;

-- 3) Dedupe ledger: one row per (user, kind). Re-engagement kinds are re-armed
--    when the user becomes active again (sent_at < users.last_active_at).
CREATE TABLE IF NOT EXISTS lifecycle_email_log (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind VARCHAR(40) NOT NULL,
    sent_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, kind)
);
