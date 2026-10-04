-- +goose Up

ALTER TABLE sessions
    ADD COLUMN previous_token_hash TEXT,
    ADD COLUMN previous_token_expires_at TIMESTAMPTZ,
    ADD CONSTRAINT sessions_previous_token_pair CHECK (
        (previous_token_hash IS NULL) = (previous_token_expires_at IS NULL)
    );
CREATE UNIQUE INDEX sessions_previous_token_hash_unique
    ON sessions (previous_token_hash) WHERE previous_token_hash IS NOT NULL;

-- +goose Down

DROP INDEX sessions_previous_token_hash_unique;
ALTER TABLE sessions
    DROP CONSTRAINT sessions_previous_token_pair,
    DROP COLUMN previous_token_expires_at,
    DROP COLUMN previous_token_hash;
