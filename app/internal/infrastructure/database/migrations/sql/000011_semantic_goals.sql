-- +goose Up
CREATE TABLE unit_embeddings (
    unit_id bigint PRIMARY KEY REFERENCES units(id) ON DELETE CASCADE,
    fingerprint text NOT NULL,
    space text NOT NULL,
    embedding double precision[] NOT NULL CHECK (cardinality(embedding) > 0)
);

CREATE TABLE learning_path_goals (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    path_id bigint NOT NULL REFERENCES learning_paths(id) ON DELETE CASCADE,
    description text NOT NULL CHECK (length(trim(description)) BETWEEN 1 AND 2000),
    threshold double precision NOT NULL CHECK (threshold >= 0 AND threshold < 1),
    gain double precision NOT NULL CHECK (gain BETWEEN 0 AND 1),
    space text,
    embedding double precision[],
    CHECK ((space IS NULL) = (embedding IS NULL)),
    UNIQUE (path_id, description)
);

-- Embeddings are normalized by the indexing and query workflows.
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

-- +goose Down
DROP VIEW learning_targets;
DROP VIEW published_embeddings;
DROP FUNCTION embedding_similarity(double precision[], double precision[]);
DROP TABLE learning_path_goals;
DROP TABLE unit_embeddings;
