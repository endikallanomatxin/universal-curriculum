package graph

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type DuplicatePair struct {
	First, Second Unit
	SameTitle     bool
	Similarity    float64
}

type DuplicateReview struct {
	Published, Indexed, Total int
	Pairs                     []DuplicatePair
}

// PublishedDuplicates compares each unordered pair once, using only vectors
// for current published content in the configured space. Title matching is
// independent of indexing and stays available without an embedding service.
func PublishedDuplicates(ctx context.Context, db *sql.DB, provider Embedder, limit, offset int) (DuplicateReview, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var space *string
	if provider != nil {
		active := provider.Space()
		space = &active
	}
	rows, err := db.QueryContext(ctx, `
 WITH titles AS MATERIALIZED (
   SELECT id,name,lower(regexp_replace(name,'[[:space:]]+',' ','g')) AS title FROM units
 ), indexed AS MATERIALIZED (
   -- Materialize inline float32 vectors once instead of fetching TOAST
   -- values for every pair in the self-join.
   SELECT id,embedding::real[]::public.vector AS embedding FROM published_embeddings WHERE space=$1
 ), candidates AS (
   SELECT a.id AS first_id,b.id AS second_id,true AS same_title,0::float8 AS similarity
   FROM titles a JOIN titles b ON a.id<b.id AND a.title=b.title
   UNION ALL
   -- Inline the dimension guard and cosine operator in this quadratic scan.
   SELECT a.id,b.id,false,CASE WHEN public.vector_dims(a.embedding)=public.vector_dims(b.embedding)
     THEN 1-(a.embedding OPERATOR(public.<=>) b.embedding) END
   FROM indexed a JOIN indexed b ON a.id<b.id
 ), pairs AS (
   SELECT first_id,second_id,bool_or(same_title) AS same_title,max(similarity) AS similarity
   FROM candidates WHERE same_title OR similarity>=0.85
   GROUP BY first_id,second_id
 ), page AS (
   SELECT * FROM pairs ORDER BY same_title DESC,similarity DESC,first_id,second_id LIMIT $2 OFFSET $3
 )
 SELECT (SELECT count(*) FROM titles),(SELECT count(*) FROM indexed),(SELECT count(*) FROM pairs),
        a.id,a.name,b.id,b.name,p.same_title,p.similarity
 FROM (SELECT 1) summary LEFT JOIN page p ON true
 LEFT JOIN titles a ON a.id=p.first_id LEFT JOIN titles b ON b.id=p.second_id
 ORDER BY p.same_title DESC,p.similarity DESC,p.first_id,p.second_id`, space, limit, offset)
	if err != nil {
		return DuplicateReview{}, fmt.Errorf("compare published units: %w", err)
	}
	defer rows.Close()
	var review DuplicateReview
	for rows.Next() {
		var pair DuplicatePair
		var a, b *int64
		var first, second *string
		var same *bool
		var score *float64
		if err := rows.Scan(&review.Published, &review.Indexed, &review.Total, &a, &first, &b, &second, &same, &score); err != nil {
			return DuplicateReview{}, err
		}
		if a != nil {
			pair.First.ID, pair.First.Name = *a, *first
			pair.Second.ID, pair.Second.Name = *b, *second
			pair.SameTitle, pair.Similarity = *same, *score
			review.Pairs = append(review.Pairs, pair)
		}
	}
	return review, rows.Err()
}
