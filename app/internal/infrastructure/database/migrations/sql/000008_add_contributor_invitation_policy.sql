-- +goose Up
CREATE TABLE contributor_invitation_policy (
    singleton BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (singleton),
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    renewal_days INTEGER NOT NULL DEFAULT 7 CHECK (renewal_days BETWEEN 1 AND 365)
);

INSERT INTO contributor_invitation_policy DEFAULT VALUES;

ALTER TABLE contributor_invitations
    ADD COLUMN consumes_quota BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX contributor_invitations_quota_idx
    ON contributor_invitations (invited_by, created_at DESC)
    WHERE consumes_quota;

-- +goose Down
DROP INDEX contributor_invitations_quota_idx;

ALTER TABLE contributor_invitations DROP COLUMN consumes_quota;

DROP TABLE contributor_invitation_policy;
