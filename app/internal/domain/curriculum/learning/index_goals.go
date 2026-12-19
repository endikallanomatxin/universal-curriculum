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
