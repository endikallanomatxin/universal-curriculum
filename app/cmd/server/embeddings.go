package main

import (
	"context"
	"database/sql"
	"log"
	"time"

	"universal-curriculum/internal/domain/curriculum/graph"
	"universal-curriculum/internal/domain/curriculum/learning"
)

func indexEmbeddings(ctx context.Context, db *sql.DB, e graph.Embedder) {
	var unit, goal int64
	for ctx.Err() == nil {
		var unitErr, goalErr error
		unit, unitErr = graph.IndexUnit(ctx, db, e, unit)
		goal, goalErr = learning.IndexGoal(ctx, db, e, goal)
		delay := 100 * time.Millisecond
		if unit == 0 && goal == 0 {
			delay = 5 * time.Second
		}
		if unitErr != nil || goalErr != nil {
			log.Printf("Embedding index paused (unit %d: %v, goal %d: %v)", unit, unitErr, goal, goalErr)
			delay = 30 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}
