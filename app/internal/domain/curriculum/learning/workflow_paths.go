package learning

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
)

var (
	ErrLearningPathConflict      = errors.New("learning path changed since it was opened")
	ErrLearningPathNotFound      = errors.New("learning path not found")
	ErrLearningPathNameRequired  = errors.New("learning path name is required")
	ErrLearningPathNameTooLong   = errors.New("learning path name must not exceed 200 characters")
	ErrLearningPathUnitsRequired = errors.New("learning path requires at least one target unit")
)

const MaximumLearningPathNameLength = 200

func CreateLearningPath(database *sql.DB, userID int64, name string, unitIDs []int64) (*LearningPath, error) {
	return CreatePathWithGoals(database, userID, name, unitIDs, Goals{})
}

func CreatePathWithGoals(database *sql.DB, userID int64, name string, unitIDs []int64, goals Goals) (*LearningPath, error) {
	unitIDs, weights, err := goals.validate(unitIDs)
	if err != nil {
		return nil, err
	}

	path, unitIDs, err := validatedLearningPath(userID, 0, name, unitIDs, len(goals.Semantic) > 0)
	if err != nil {
		return nil, err
	}
	tx, err := database.Begin()
	if err != nil {
		return nil, fmt.Errorf("begin learning path creation: %w", err)
	}
	defer tx.Rollback()
	if _, err := curriculumgraph.LockCurrentCurriculumProposalShared(tx); err != nil {
		return nil, err
	}
	if err := validateLearningPathUnits(tx, unitIDs); err != nil {
		return nil, err
	}
	if err := InsertLearningPath(tx, path); err != nil {
		return nil, err
	}
	if err := replaceGoals(tx, path.ID, unitIDs, weights, goals.Semantic); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit learning path creation: %w", err)
	}
	return path, nil
}

func UpdateLearningPath(database *sql.DB, userID, pathID int64, name string, unitIDs []int64, revisions ...int64) error {
	return UpdatePathWithGoals(database, userID, pathID, name, unitIDs, Goals{}, revisions...)
}

func UpdatePathWithGoals(database *sql.DB, userID, pathID int64, name string, unitIDs []int64, goals Goals, revisions ...int64) error {
	unitIDs, weights, err := goals.validate(unitIDs)
	if err != nil {
		return err
	}

	path, unitIDs, err := validatedLearningPath(userID, pathID, name, unitIDs, len(goals.Semantic) > 0)
	if err != nil {
		return err
	}
	tx, err := database.Begin()
	if err != nil {
		return fmt.Errorf("begin learning path update: %w", err)
	}
	defer tx.Rollback()
	if _, err := curriculumgraph.LockCurrentCurriculumProposalShared(tx); err != nil {
		return err
	}
	owner, err := lockLearningPath(tx, pathID)
	if err != nil {
		return err
	}
	var member, collaborative bool
	var revision int64
	if err := tx.QueryRow(`
		SELECT revision,
		       EXISTS (SELECT 1 FROM learning_path_collaborators WHERE path_id = $1 AND user_id = $2 AND accepted_at IS NOT NULL),
		       EXISTS (SELECT 1 FROM learning_path_collaborators WHERE path_id = $1 AND accepted_at IS NOT NULL)
		FROM learning_paths WHERE id = $1
	`, pathID, userID).Scan(&revision, &member, &collaborative); err != nil {
		return fmt.Errorf("check learning path edit access: %w", err)
	}
	if owner != userID && !member {
		return ErrLearningPathNotFound
	}
	if len(revisions) > 0 && revisions[0] != revision || len(revisions) == 0 && collaborative {
		return ErrLearningPathConflict
	}
	if err := validateLearningPathUnits(tx, unitIDs); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE learning_paths SET name = $2, updated_at = NOW(), revision = revision + 1 WHERE id = $1`, pathID, path.Name); err != nil {
		return fmt.Errorf("update learning path: %w", err)
	}
	if err := replaceGoals(tx, path.ID, unitIDs, weights, goals.Semantic); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit learning path update: %w", err)
	}
	return nil
}

func validatedLearningPath(
	userID, pathID int64,
	name string,
	unitIDs []int64, hasSemantic bool,
) (*LearningPath, []int64, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, nil, ErrLearningPathNameRequired
	}
	if len([]rune(name)) > MaximumLearningPathNameLength {
		return nil, nil, ErrLearningPathNameTooLong
	}
	seen := make(map[int64]bool, len(unitIDs))
	validated := make([]int64, 0, len(unitIDs))
	for _, unitID := range unitIDs {
		if unitID <= 0 || seen[unitID] {
			continue
		}
		seen[unitID] = true
		validated = append(validated, unitID)
	}
	if len(validated) == 0 && !hasSemantic {
		return nil, nil, ErrLearningPathUnitsRequired
	}
	return &LearningPath{ID: pathID, UserID: userID, Name: name}, validated, nil
}

func validateLearningPathUnits(tx *sql.Tx, unitIDs []int64) error {
	for _, unitID := range unitIDs {
		unit, err := curriculumgraph.GetUnit(tx, unitID)
		if err != nil {
			return err
		}
		if unit == nil {
			return curriculumgraph.ErrUnitNotFound
		}
	}
	return nil
}

func CurriculumPathSubgraph(graph *curriculumgraph.CurriculumGraph, targetIDs []int64) *curriculumgraph.CurriculumGraph {
	return CurriculumPathFromIndex(curriculumgraph.IndexCurriculumGraph(graph), targetIDs)
}

func CurriculumPathFromIndex(index *curriculumgraph.CurriculumGraphIndex, targetIDs []int64) *curriculumgraph.CurriculumGraph {
	graph := index.Snapshot()
	subgraph := &curriculumgraph.CurriculumGraph{}
	if graph == nil {
		return subgraph
	}
	included := make(map[int64]bool)
	pending := append([]int64(nil), targetIDs...)
	for len(pending) > 0 {
		unitID := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if included[unitID] {
			continue
		}
		if !index.HasUnit(unitID) {
			continue
		}
		included[unitID] = true
		pending = append(pending, index.Prerequisites(unitID)...)
	}
	for _, unit := range graph.Units {
		if included[unit.ID] {
			subgraph.Units = append(subgraph.Units, unit)
		}
	}
	for _, dependency := range graph.Dependencies {
		if included[dependency.UnitID] && included[dependency.PrerequisiteID] {
			subgraph.Dependencies = append(subgraph.Dependencies, dependency)
		}
	}
	return subgraph
}

func AvailableLearningPathUnits(
	graph *curriculumgraph.CurriculumGraph,
	targetIDs []int64,
	completedUnitIDs map[int64]bool,
) ([]curriculumgraph.Unit, int) {
	return AvailableUnits(CurriculumPathSubgraph(graph, targetIDs), completedUnitIDs)
}

// AvailableUnits evaluates a graph already restricted to the intended path.
func AvailableUnits(path *curriculumgraph.CurriculumGraph, completedUnitIDs map[int64]bool) ([]curriculumgraph.Unit, int) {
	pendingCount := 0
	blocked := make(map[int64]bool)
	for _, dependency := range path.Dependencies {
		if !completedUnitIDs[dependency.PrerequisiteID] {
			blocked[dependency.UnitID] = true
		}
	}
	var available []curriculumgraph.Unit
	for _, unit := range path.Units {
		if completedUnitIDs[unit.ID] {
			continue
		}
		pendingCount++
		if !blocked[unit.ID] {
			available = append(available, unit)
		}
	}
	return available, pendingCount
}
