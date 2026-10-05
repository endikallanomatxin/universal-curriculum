package learning

import (
	"errors"
	"strings"
	"testing"
	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
)

func TestLearningPathNameLengthValidationPrecedesPersistence(t *testing.T) {
	_, err := CreateLearningPath(
		nil, 1, strings.Repeat("a", MaximumLearningPathNameLength+1), []int64{1},
	)
	if !errors.Is(err, ErrLearningPathNameTooLong) {
		t.Fatalf("long learning path name error = %v", err)
	}
}

func TestCurriculumPathSubgraphContainsTargetsAndEveryPrerequisite(t *testing.T) {
	graph := &curriculumgraph.CurriculumGraph{
		Units: []curriculumgraph.Unit{
			{ID: 1, Name: "Shared foundation"},
			{ID: 2, Name: "First branch"},
			{ID: 3, Name: "Second branch"},
			{ID: 4, Name: "First target"},
			{ID: 5, Name: "Second target"},
			{ID: 6, Name: "Unrelated"},
		},
		Dependencies: []curriculumgraph.UnitDependency{
			{UnitID: 2, PrerequisiteID: 1},
			{UnitID: 3, PrerequisiteID: 1},
			{UnitID: 4, PrerequisiteID: 2},
			{UnitID: 5, PrerequisiteID: 3},
			{UnitID: 6, PrerequisiteID: 1},
		},
	}

	subgraph := CurriculumPathSubgraph(graph, []int64{4, 5})

	visible := make(map[int64]bool)
	for _, unit := range subgraph.Units {
		visible[unit.ID] = true
	}
	for _, expected := range []int64{1, 2, 3, 4, 5} {
		if !visible[expected] {
			t.Fatalf("expected unit %d in path subgraph: %#v", expected, subgraph.Units)
		}
	}
	if visible[6] {
		t.Fatalf("unrelated unit leaked into path subgraph: %#v", subgraph.Units)
	}
	if len(subgraph.Dependencies) != 4 {
		t.Fatalf("dependencies = %#v, want four induced edges", subgraph.Dependencies)
	}
}

func TestCurriculumPathSubgraphIgnoresMissingAndRepeatedTargets(t *testing.T) {
	graph := &curriculumgraph.CurriculumGraph{
		Units: []curriculumgraph.Unit{{ID: 1}, {ID: 2}},
		Dependencies: []curriculumgraph.UnitDependency{
			{UnitID: 2, PrerequisiteID: 1},
		},
	}

	subgraph := CurriculumPathSubgraph(graph, []int64{2, 2, 99})

	if len(subgraph.Units) != 2 || len(subgraph.Dependencies) != 1 {
		t.Fatalf("unexpected path subgraph: %#v", subgraph)
	}
}

func TestAvailableLearningPathUnitsRequiresCompletedPrerequisites(t *testing.T) {
	graph := &curriculumgraph.CurriculumGraph{
		Units: []curriculumgraph.Unit{
			{ID: 1, Name: "Foundation"},
			{ID: 2, Name: "First branch"},
			{ID: 3, Name: "Second branch"},
			{ID: 4, Name: "Target"},
		},
		Dependencies: []curriculumgraph.UnitDependency{
			{UnitID: 2, PrerequisiteID: 1},
			{UnitID: 3, PrerequisiteID: 1},
			{UnitID: 4, PrerequisiteID: 2},
			{UnitID: 4, PrerequisiteID: 3},
		},
	}

	available, pending := AvailableLearningPathUnits(graph, []int64{4}, nil)
	if pending != 4 || len(available) != 1 || available[0].ID != 1 {
		t.Fatalf("initial recommendations = %#v pending=%d, want foundation and four pending", available, pending)
	}

	available, pending = AvailableLearningPathUnits(graph, []int64{4}, map[int64]bool{1: true})
	if pending != 3 || len(available) != 2 || available[0].ID != 2 || available[1].ID != 3 {
		t.Fatalf("branch recommendations = %#v pending=%d, want both branches and three pending", available, pending)
	}

	available, pending = AvailableLearningPathUnits(graph, []int64{4}, map[int64]bool{1: true, 2: true, 3: true, 4: true})
	if pending != 0 || len(available) != 0 {
		t.Fatalf("completed path recommendations = %#v pending=%d, want none", available, pending)
	}
}
