package graph

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/lib/pq"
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
 SELECT id,$2,$3,$4::double precision[]::public.vector FROM units WHERE id=$1 AND md5(jsonb_build_array(name,content)::text)=$2
 ON CONFLICT(unit_id) DO UPDATE SET fingerprint=excluded.fingerprint,space=excluded.space,embedding=excluded.embedding`, id, fingerprint, e.Space(), pq.Array(v))
	return id, err
}

// SearchPublished combines text and cosine matches. Preserve lexical search
// when the optional service is offline, busy or too slow.
func SearchPublished(ctx context.Context, db *sql.DB, e Embedder, query string, limit, offset int) ([]Unit, int, error) {
	query = strings.TrimSpace(query)
	if e == nil || query == "" || len([]rune(query)) > 200 {
		return SearchCurriculumUnits(db, query, limit, offset)
	}
	timeout, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	vector, err := NormalizeText(timeout, e, query)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		return SearchCurriculumUnits(db, query, limit, offset)
	}
	rows, err := db.QueryContext(ctx, `
 WITH scored AS MATERIALIZED (
 SELECT u.id,u.name,lower(u.name)=lower($1) AS exact,
 strpos(lower(u.name),lower($1))>0 AS title,
 strpos(lower(u.content),lower($1))>0 AS body,
 embedding_similarity(e.embedding,$2::double precision[]::public.vector) AS similarity
 FROM units u LEFT JOIN published_embeddings e ON e.id=u.id AND e.space=$3
 ), hits AS (
 SELECT * FROM scored WHERE title OR body OR similarity>0.5
 ), page AS (
 SELECT * FROM hits ORDER BY exact DESC,title DESC,similarity DESC NULLS LAST,lower(name),id LIMIT $4 OFFSET $5
 )
 SELECT id,name,similarity,n FROM (SELECT count(*) n FROM hits) total LEFT JOIN page ON true
 ORDER BY exact DESC,title DESC,similarity DESC NULLS LAST,lower(name),id`, query, pq.Array(vector), e.Space(), limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("rank published units: %w", err)
	}
	defer rows.Close()
	var units []Unit
	var total int
	for rows.Next() {
		var id sql.NullInt64
		var name sql.NullString
		var similarity *float64
		if err := rows.Scan(&id, &name, &similarity, &total); err != nil {
			return nil, 0, err
		}
		if id.Valid {
			units = append(units, Unit{ID: id.Int64, Name: name.String, Similarity: similarity})
		}
	}
	return units, total, rows.Err()
}

// GoalSimilarities returns all indexed candidates without the search cutoff
// or pagination. The editor can adjust threshold and gain without another call.
func GoalSimilarities(ctx context.Context, db *sql.DB, e Embedder, text string) (map[int64]float64, error) {
	v, err := NormalizeText(ctx, e, text)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT id,embedding_similarity(embedding,$1::double precision[]::public.vector)
 FROM published_embeddings WHERE space=$2 AND public.vector_dims(embedding)=$3`, pq.Array(v), e.Space(), len(v))
	if err != nil {
		return nil, fmt.Errorf("preview semantic matches: %w", err)
	}
	defer rows.Close()
	scores := map[int64]float64{}
	for rows.Next() {
		var id int64
		var score float64
		if err := rows.Scan(&id, &score); err != nil {
			return nil, err
		}
		scores[id] = score
	}
	return scores, rows.Err()
}
