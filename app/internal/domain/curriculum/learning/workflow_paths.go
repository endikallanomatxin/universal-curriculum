package learning

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
)

var (
	ErrLearningPathNotFound      = errors.New("learning path not found")
	ErrLearningPathNameRequired  = errors.New("learning path name is required")
	ErrLearningPathNameTooLong   = errors.New("learning path name must not exceed 200 characters")
	ErrLearningPathUnitsRequired = errors.New("learning path requires at least one target unit")
)

const MaximumLearningPathNameLength = 200

func CreateLearningPath(database *sql.DB, userID int64, name string, unitIDs []int64) (*LearningPath, error) {
	path, unitIDs, err := validatedLearningPath(userID, 0, name, unitIDs)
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
	if err := ReplaceLearningPathUnits(tx, path.ID, unitIDs); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit learning path creation: %w", err)
	}
	return path, nil
}

func UpdateLearningPath(database *sql.DB, userID, pathID int64, name string, unitIDs []int64) error {
	path, unitIDs, err := validatedLearningPath(userID, pathID, name, unitIDs)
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
	if err := validateLearningPathUnits(tx, unitIDs); err != nil {
		return err
	}
	ok, err := updateLearningPathRow(tx, path)
	if err != nil {
		return err
	}
	if !ok {
		return ErrLearningPathNotFound
	}
	if err := ReplaceLearningPathUnits(tx, path.ID, unitIDs); err != nil {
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
	unitIDs []int64,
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
	if len(validated) == 0 {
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
	subgraph := &curriculumgraph.CurriculumGraph{}
	if graph == nil {
		return subgraph
	}
	index := curriculumgraph.IndexCurriculumGraph(graph)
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
	path := CurriculumPathSubgraph(graph, targetIDs)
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
