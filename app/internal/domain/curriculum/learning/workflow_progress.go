package learning

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"

	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
)

var ErrProgressChanged = errors.New("the affected units changed")

type ProgressPlan struct {
	Completed bool
	Units     []curriculumgraph.Unit
	Token     string
}

// PlanProgress traverses even units already in the requested state. A
// completed unit need not have completed prerequisites, or vice versa.
func PlanProgress(index *curriculumgraph.CurriculumGraphIndex, statuses map[int64]UnitCompletionStatus, unitID int64, completed bool) ProgressPlan {
	neighbors := index.Dependents
	if completed {
		neighbors = index.Prerequisites
	}
	seen := map[int64]bool{unitID: true}
	queue := []int64{unitID}
	for i := 0; i < len(queue); i++ {
		for _, id := range neighbors(queue[i]) {
			if !seen[id] {
				seen[id] = true
				queue = append(queue, id)
			}
		}
	}
	plan := ProgressPlan{Completed: completed}
	// Show closer units first. Bind confirmation to the exact
	// set, direction and starting unit, never to a client-provided ID list.
	digest := sha256.New()
	fmt.Fprintf(digest, "%d:%t", unitID, completed)
	for _, id := range queue {
		if unit := index.Unit(id); unit != nil && statuses[id].Completed() != completed {
			plan.Units = append(plan.Units, *unit)
			fmt.Fprintf(digest, ":%d", unit.ID)
		}
	}
	if len(plan.Units) == 0 || len(plan.Units) == 1 && plan.Units[0].ID == unitID {
		return ProgressPlan{}
	}
	plan.Token = fmt.Sprintf("%x", digest.Sum(nil))
	return plan
}

func ApplyProgressPlan(database *sql.DB, userID, unitID int64, completed bool, token string) error {
	tx, err := database.Begin()
	if err != nil {
		return fmt.Errorf("begin bulk progress change: %w", err)
	}
	defer tx.Rollback()
	if err := lockProgress(tx, userID); err != nil {
		return err
	}
	graph, err := curriculumgraph.GetCurriculumGraph(tx)
	if err != nil {
		return err
	}
	index := curriculumgraph.IndexCurriculumGraph(graph)
	if !index.HasUnit(unitID) {
		return curriculumgraph.ErrUnitNotFound
	}
	statuses, err := UnitCompletionStatuses(tx, userID)
	if err != nil {
		return err
	}
	plan := PlanProgress(index, statuses, unitID, completed)
	if token == "" || token != plan.Token {
		return ErrProgressChanged
	}
	ids := make([]int64, len(plan.Units))
	for i, u := range plan.Units {
		ids[i] = u.ID
	}
	if err := writeCompletions(tx, userID, ids, completed); err != nil {
		return err
	}
	return tx.Commit()
}
