-- 091 Unlock requests (#367).
-- A user whose account was blocked by an admin can ask for a review with a
-- written reason. Admins approve (account back to active) or reject (stays
-- blocked); the user is notified by email either way.
CREATE TABLE IF NOT EXISTS unlock_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    reason TEXT NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending_review'
        CHECK (status IN ('pending_review', 'approved', 'rejected', 'closed')),
    reviewed_by UUID REFERENCES users(id) ON DELETE SET NULL,
    review_notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    reviewed_at TIMESTAMPTZ
);

-- At most one open request per user: a second submission is rejected (409)
-- instead of piling up duplicates in the admin queue.
CREATE UNIQUE INDEX IF NOT EXISTS idx_unlock_requests_one_pending
    ON unlock_requests (user_id) WHERE status = 'pending_review';

-- Admin queue: filter by status, oldest first.
CREATE INDEX IF NOT EXISTS idx_unlock_requests_status_created
    ON unlock_requests (status, created_at);
