-- 090 down: remove default_event_type column from public_request_links
ALTER TABLE public_request_links
    DROP COLUMN IF EXISTS default_event_type;
