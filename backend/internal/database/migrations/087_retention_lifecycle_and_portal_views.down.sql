DROP TABLE IF EXISTS lifecycle_email_log;

ALTER TABLE users DROP COLUMN IF EXISTS email_lifecycle;

ALTER TABLE event_public_links
    DROP COLUMN IF EXISTS last_view_notified_at,
    DROP COLUMN IF EXISTS last_viewed_at,
    DROP COLUMN IF EXISTS first_viewed_at,
    DROP COLUMN IF EXISTS view_count;
