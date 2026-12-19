package graph

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/lib/pq"
	"math"
)

// Space identifies a model revision and preprocessing contract, independent of credentials.
type Embedder interface {
	Space() string
	Embed(context.Context, string) ([]float64, error)
}

func NormalizeText(ctx context.Context, e Embedder, text string) ([]float64, error) {
	v, err := e.Embed(ctx, text)
	if err != nil {
		return nil, err
	}
	var norm float64
	for _, x := range v {
		norm += x * x
	}
	if !(norm > 0) || math.IsInf(norm, 0) {
		return nil, errors.New("invalid embedding norm")
	}
	norm = math.Sqrt(norm)
	for i := range v {
		v[i] /= norm
	}
	return v, nil
}

// IndexUnit rechecks the fingerprint after network I/O so stale results cannot
// overwrite a newer publication. The cursor lets a failed record wait a turn.
func IndexUnit(ctx context.Context, db *sql.DB, e Embedder, after int64) (int64, error) {
	var id int64
	var text, fingerprint string
	err := db.QueryRowContext(ctx, `SELECT u.id,u.name || E'\n' || coalesce(u.content,''),md5(jsonb_build_array(u.name,u.content)::text)
 FROM units u LEFT JOIN published_embeddings p ON p.id=u.id AND p.space=$1
 WHERE p.id IS NULL AND u.id>$2 ORDER BY u.id LIMIT 1`, e.Space(), after).Scan(&id, &text, &fingerprint)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("find unindexed unit: %w", err)
	}
	v, err := NormalizeText(ctx, e, text)
	if err != nil {
		return id, err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO unit_embeddings(unit_id,fingerprint,space,embedding)
 SELECT id,$2,$3,$4 FROM units WHERE id=$1 AND md5(jsonb_build_array(name,content)::text)=$2
 ON CONFLICT(unit_id) DO UPDATE SET fingerprint=excluded.fingerprint,space=excluded.space,embedding=excluded.embedding`, id, fingerprint, e.Space(), pq.Array(v))
	return id, err
}
