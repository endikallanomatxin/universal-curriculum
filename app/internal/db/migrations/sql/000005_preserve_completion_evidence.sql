-- +goose Up

ALTER TABLE unit_completions
    ADD COLUMN first_curriculum_proposal_id BIGINT REFERENCES curriculum_proposals(id) ON DELETE RESTRICT;
UPDATE unit_completions SET first_curriculum_proposal_id = curriculum_proposal_id;
ALTER TABLE unit_completions ALTER COLUMN first_curriculum_proposal_id SET NOT NULL;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION validate_unit_completion() RETURNS TRIGGER
LANGUAGE plpgsql AS $$
BEGIN
    NEW.first_curriculum_proposal_id := COALESCE(NEW.first_curriculum_proposal_id, NEW.curriculum_proposal_id);
    IF NOT EXISTS (
        SELECT 1 FROM curriculum_proposals
        WHERE id = NEW.curriculum_proposal_id AND status = 'accepted'
    ) OR NOT EXISTS (
        SELECT 1 FROM curriculum_proposals
        WHERE id = NEW.first_curriculum_proposal_id AND status = 'accepted'
    ) THEN
        RAISE EXCEPTION 'unit completion must reference accepted curriculum states';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION validate_unit_completion() RETURNS TRIGGER
LANGUAGE plpgsql AS $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM curriculum_proposals
        WHERE id = NEW.curriculum_proposal_id AND status = 'accepted'
    ) THEN
        RAISE EXCEPTION 'unit completion must reference an accepted curriculum state';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

ALTER TABLE unit_completions DROP COLUMN first_curriculum_proposal_id;
