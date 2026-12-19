-- +goose Up
-- The extension is shared by all schemas. Serialize installation with other
-- migration runners and leave a preinstalled extension in place on rollback.
SELECT pg_advisory_xact_lock(843015922);
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_extension WHERE extname = 'vector') THEN
        CREATE EXTENSION vector WITH SCHEMA public;
    END IF;
END $$;
-- +goose StatementEnd

DROP VIEW learning_targets;
DROP VIEW published_embeddings;
DROP FUNCTION embedding_similarity(double precision[], double precision[]);

ALTER TABLE unit_embeddings DROP CONSTRAINT unit_embeddings_embedding_check;
ALTER TABLE unit_embeddings ALTER COLUMN embedding TYPE public.vector USING embedding::public.vector;
ALTER TABLE learning_path_goals ALTER COLUMN embedding TYPE public.vector USING embedding::public.vector;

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
    SELECT g.path_id, u.id, g.gain * ((embedding_similarity(g.embedding,u.embedding) - g.threshold)
        / (1 - g.threshold)), NULL
    FROM learning_path_goals g JOIN published_embeddings u ON u.space = g.space
    WHERE g.gain > 0
) candidates
WHERE weight > 0
GROUP BY path_id, unit_id;

-- +goose Down
DROP VIEW learning_targets;
DROP VIEW published_embeddings;
DROP FUNCTION embedding_similarity(public.vector, public.vector);

ALTER TABLE unit_embeddings ALTER COLUMN embedding TYPE double precision[]
    USING embedding::real[]::double precision[];
ALTER TABLE unit_embeddings ADD CHECK (cardinality(embedding) > 0);
ALTER TABLE learning_path_goals ALTER COLUMN embedding TYPE double precision[]
    USING embedding::real[]::double precision[];

CREATE FUNCTION embedding_similarity(a double precision[], b double precision[])
RETURNS double precision LANGUAGE SQL IMMUTABLE STRICT PARALLEL SAFE AS $$
    SELECT least(1.0, sum(x*y)) FROM unnest(a,b) AS pair(x,y)
    HAVING cardinality(a) = cardinality(b)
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
    SELECT g.path_id, u.id, g.gain * ((embedding_similarity(g.embedding,u.embedding) - g.threshold)
        / (1 - g.threshold)), NULL
    FROM learning_path_goals g JOIN published_embeddings u ON u.space = g.space
    WHERE g.gain > 0
) candidates
WHERE weight > 0
GROUP BY path_id, unit_id;
