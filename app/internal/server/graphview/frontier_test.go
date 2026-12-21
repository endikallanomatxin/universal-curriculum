package graphview

import (
	"testing"
	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
	"universal-curriculum/internal/domain/curriculum/learning"
)

func TestLearningFrontierOnlyShowsReadyUnits(t *testing.T) {
	graph := &curriculumgraph.CurriculumGraph{Units: []curriculumgraph.Unit{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}}, Dependencies: []curriculumgraph.UnitDependency{{UnitID: 3, PrerequisiteID: 1}, {UnitID: 3, PrerequisiteID: 2}, {UnitID: 4, PrerequisiteID: 3}}}
	index := curriculumgraph.IndexCurriculumGraph(graph)
	frontier := LearningFrontier(index, map[int64]bool{1: true}, learning.PathPriorities{})
	visible, boundaries, available, shown, pending := frontier.Graph, frontier.Boundaries, frontier.Available, frontier.Shown, frontier.Pending
	if available != 1 || shown != 1 || pending != 3 {
		t.Fatalf("unexpected readiness: %d %d %d", available, shown, pending)
	}
	if len(visible.Units) != 1 || visible.Units[0].ID != 2 || len(boundaries) != 1 || boundaries[0].UnitID != 2 || boundaries[0].Direction != "dependents" || boundaries[0].Count != 1 {
		t.Fatalf("unexpected frontier: %+v, %+v", visible, boundaries)
	}
	frontier = LearningFrontier(index, map[int64]bool{1: true, 2: true}, learning.PathPriorities{})
	visible, boundaries, available = frontier.Graph, frontier.Boundaries, frontier.Available
	if available != 1 || len(visible.Units) != 1 || visible.Units[0].ID != 3 {
		t.Fatalf("completed prerequisites did not unlock next unit: %v", visible.Units)
	}
	if len(boundaries) != 2 || boundaries[0].Direction != "prerequisites" || boundaries[0].Count != 2 || boundaries[1].Direction != "dependents" || boundaries[1].Count != 1 {
		t.Fatalf("hidden relationship counts = %+v", boundaries)
	}
	frontier = LearningFrontier(index, map[int64]bool{1: true, 2: true, 3: true, 4: true}, learning.PathPriorities{})
	visible, available, pending = frontier.Graph, frontier.Available, frontier.Pending
	if len(visible.Units) != 0 || available != 0 || pending != 0 {
		t.Fatal("completed path is not empty")
	}
}

func TestLearningFrontierBoundsLargePaths(t *testing.T) {
	graph := &curriculumgraph.CurriculumGraph{}
	for i := int64(1); i <= 20; i++ {
		graph.Units = append(graph.Units, curriculumgraph.Unit{ID: i}, curriculumgraph.Unit{ID: i + 20})
		graph.Dependencies = append(graph.Dependencies, curriculumgraph.UnitDependency{UnitID: i + 20, PrerequisiteID: i})
	}
	index := curriculumgraph.IndexCurriculumGraph(graph)
	frontier := LearningFrontier(index, nil, learning.PathPriorities{})
	visible, available, shown, pending := frontier.Graph, frontier.Available, frontier.Shown, frontier.Pending
	if len(visible.Units) != 12 || available != 20 || shown != 12 || pending != 40 {
		t.Fatalf("unbounded frontier: %d %d %d %d", len(visible.Units), available, shown, pending)
	}
}
