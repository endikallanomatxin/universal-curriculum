package learning

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"universal-curriculum/internal/domain/curriculum/graph"

	"github.com/lib/pq"
)

// Descriptions are immutable. Replacing one assigns a new ID, so a response
// arriving after an edit or deletion cannot change the replacement.
func IndexGoal(ctx context.Context, db *sql.DB, e graph.Embedder, after int64) (int64, error) {
	var id int64
	var text string
	err := db.QueryRowContext(ctx, `SELECT id,description FROM learning_path_goals
 WHERE space IS DISTINCT FROM $1 AND id>$2 ORDER BY id LIMIT 1`, e.Space(), after).Scan(&id, &text)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("find unindexed goal: %w", err)
	}
	v, err := graph.NormalizeText(ctx, e, text)
	if err != nil {
		return id, err
	}
	_, err = db.ExecContext(ctx, "UPDATE learning_path_goals SET space=$2,embedding=$3::double precision[]::public.vector WHERE id=$1", id, e.Space(), pq.Array(v))
	return id, err
}

// EditorSimilarities reuses stored embeddings, including when indexing is offline.
// Only positive similarities can pass a goal's nonnegative threshold.
func EditorSimilarities(ctx context.Context, db *sql.DB, userID, pathID int64) (map[string]map[int64]float64, error) {
	rows, err := db.QueryContext(ctx, `
 SELECT g.description, u.id, embedding_similarity(g.embedding, u.embedding)
 FROM learning_path_goals g
 JOIN learning_paths p ON p.id = g.path_id
 LEFT JOIN published_embeddings u ON u.space = g.space
 WHERE p.id = $1 AND g.embedding IS NOT NULL AND
       (p.user_id = $2 OR EXISTS (
           SELECT 1 FROM learning_path_collaborators c
           WHERE c.path_id = p.id AND c.user_id = $2 AND c.accepted_at IS NOT NULL
       ))`, pathID, userID)
	if err != nil {
		return nil, fmt.Errorf("read editor similarities: %w", err)
	}
	defer rows.Close()
	scores := make(map[string]map[int64]float64)
	for rows.Next() {
		var description string
		var id sql.NullInt64
		var score sql.NullFloat64
		if err := rows.Scan(&description, &id, &score); err != nil {
			return nil, fmt.Errorf("scan editor similarity: %w", err)
		}
		if scores[description] == nil {
			scores[description] = make(map[int64]float64)
		}
		if id.Valid && score.Valid && score.Float64 > 0 {
			scores[description][id.Int64] = score.Float64
		}
	}
	return scores, rows.Err()
}
