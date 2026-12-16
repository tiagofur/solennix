-- Onboarding (retention): the business vertical an organizer picked when
-- loading a starter catalog. Kept out of the users row on purpose: it is
-- product analytics / segmentation data, not part of the User API model.
CREATE TABLE IF NOT EXISTS onboarding_choices (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    vertical VARCHAR(40) NOT NULL,
    starter_products INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
