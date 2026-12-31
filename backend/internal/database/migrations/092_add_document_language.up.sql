-- Language of the PDFs an account sends to its clients. It is separate from
-- preferred_language because the mobile apps set that one from the phone.
-- Existing accounts keep Spanish documents. NULL (new accounts that have not
-- chosen) follows preferred_language.
ALTER TABLE users ADD COLUMN document_language VARCHAR(2) DEFAULT 'es'
    CONSTRAINT users_document_language_check CHECK (document_language IN ('es', 'en'));
ALTER TABLE users ALTER COLUMN document_language DROP DEFAULT;
