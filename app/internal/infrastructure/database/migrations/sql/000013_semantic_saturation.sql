-- +goose Up
ALTER TABLE learning_path_goals ADD COLUMN saturation double precision NOT NULL DEFAULT 1
    CHECK (threshold < saturation AND saturation <= 1);

CREATE OR REPLACE VIEW learning_targets AS
SELECT path_id, unit_id, max(weight) AS weight, max(manual_weight) AS manual_weight
FROM (
    SELECT path_id, unit_id, weight, weight AS manual_weight FROM learning_path_units
    UNION ALL
    SELECT g.path_id, u.id, g.gain * least(1.0,
        (embedding_similarity(g.embedding, u.embedding) - g.threshold)
        / (g.saturation - g.threshold)), NULL
    FROM learning_path_goals g JOIN published_embeddings u ON u.space = g.space
    -- PostgreSQL LEAST ignores NULL. Exclude incompatible pairs explicitly.
    WHERE g.gain > 0 AND public.vector_dims(g.embedding) = public.vector_dims(u.embedding)
) candidates
WHERE weight > 0
GROUP BY path_id, unit_id;

-- +goose Down
CREATE OR REPLACE VIEW learning_targets AS
SELECT path_id, unit_id, max(weight) AS weight, max(manual_weight) AS manual_weight
FROM (
    SELECT path_id, unit_id, weight, weight AS manual_weight FROM learning_path_units
    UNION ALL
    SELECT g.path_id, u.id, g.gain * ((embedding_similarity(g.embedding,u.embedding) - g.threshold)
        / (1 - g.threshold)), NULL
    FROM learning_path_goals g JOIN published_embeddings u ON u.space = g.space
    WHERE g.gain > 0
) candidates
WHERE weight > 0
GROUP BY path_id, unit_id;

ALTER TABLE learning_path_goals DROP COLUMN saturation;
