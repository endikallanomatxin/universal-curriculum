-- +goose Up
ALTER TABLE learning_paths
    ADD COLUMN revision BIGINT NOT NULL DEFAULT 1 CHECK (revision > 0),
    ADD COLUMN share_token TEXT UNIQUE CHECK (share_token ~ '^[0-9a-f]{48}$');

CREATE TABLE learning_path_collaborators (
    path_id BIGINT NOT NULL REFERENCES learning_paths(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    accepted_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (path_id, user_id)
);

CREATE INDEX learning_path_collaborators_user_id_idx
    ON learning_path_collaborators (user_id, path_id);

CREATE TABLE learning_path_invitations (
    id BIGSERIAL PRIMARY KEY,
    path_id BIGINT NOT NULL REFERENCES learning_paths(id) ON DELETE CASCADE,
    token TEXT NOT NULL UNIQUE CHECK (token ~ '^[0-9a-f]{48}$'),
    expires_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX learning_path_invitations_path_idx
    ON learning_path_invitations (path_id, id);

CREATE TABLE learning_path_followers (
    path_id BIGINT NOT NULL REFERENCES learning_paths(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (path_id, user_id)
);

CREATE INDEX learning_path_followers_user_id_idx
    ON learning_path_followers (user_id, path_id);

-- +goose Down
DROP TABLE learning_path_followers;
DROP TABLE learning_path_invitations;
DROP TABLE learning_path_collaborators;
ALTER TABLE learning_paths DROP COLUMN share_token, DROP COLUMN revision;
