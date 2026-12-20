-- +goose Up
-- The extension is shared by all schemas. Serialize installation with other
-- migration runners and leave a preinstalled extension in place on rollback.
SELECT pg_advisory_xact_lock(843015922);
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_extension WHERE extname = 'vector') THEN
        CREATE EXTENSION vector WITH SCHEMA public;
    ELSIF NOT EXISTS (
        SELECT FROM pg_extension WHERE extname = 'vector' AND extnamespace = 'public'::regnamespace
    ) THEN
        RAISE EXCEPTION 'The vector extension must be installed in the public schema';
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE learning_path_units ADD COLUMN weight double precision NOT NULL DEFAULT 1
    CHECK (weight > 0 AND weight <= 1);

CREATE TABLE unit_embeddings (
    unit_id bigint PRIMARY KEY REFERENCES units(id) ON DELETE CASCADE,
    fingerprint text NOT NULL,
    space text NOT NULL,
    embedding public.vector NOT NULL
);

CREATE TABLE learning_path_goals (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    path_id bigint NOT NULL REFERENCES learning_paths(id) ON DELETE CASCADE,
    description text NOT NULL CHECK (length(trim(description)) BETWEEN 1 AND 2000),
    threshold double precision NOT NULL CHECK (threshold >= 0 AND threshold < 1),
    gain double precision NOT NULL CHECK (gain BETWEEN 0 AND 1),
    space text,
    embedding public.vector,
    saturation double precision NOT NULL DEFAULT 1,
    CHECK ((space IS NULL) = (embedding IS NULL)),
    CHECK (threshold < saturation AND saturation <= 1),
    UNIQUE (path_id, description)
);

-- Keep dimensions flexible for model changes. Never compare incompatible vectors.
CREATE FUNCTION embedding_similarity(a public.vector, b public.vector)
RETURNS double precision LANGUAGE SQL IMMUTABLE STRICT PARALLEL SAFE AS $$
    SELECT CASE WHEN public.vector_dims(a) = public.vector_dims(b)
           THEN 1 - (a OPERATOR(public.<=>) b) END
$$;

CREATE VIEW published_embeddings AS
SELECT u.id, e.space, e.embedding
FROM units u JOIN unit_embeddings e ON e.unit_id = u.id
WHERE e.fingerprint = md5(jsonb_build_array(u.name, u.content)::text);

CREATE VIEW learning_targets AS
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
DROP VIEW learning_targets;
DROP VIEW published_embeddings;
DROP FUNCTION embedding_similarity(public.vector, public.vector);
DROP TABLE learning_path_goals;
DROP TABLE unit_embeddings;
ALTER TABLE learning_path_units DROP COLUMN weight;
