-- 090 Add optional default_event_type preset to public_request_links
ALTER TABLE public_request_links
    ADD COLUMN IF NOT EXISTS default_event_type VARCHAR(80);
