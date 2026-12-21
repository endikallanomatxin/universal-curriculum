package graphview

import (
	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
	learning "universal-curriculum/internal/domain/curriculum/learning"
)

type Frontier struct {
	Graph                     *curriculumgraph.CurriculumGraph
	Boundaries                []CurriculumGraphBoundary
	Available, Shown, Pending int
}

// LearningFrontier bounds the initial presentation without requiring a sequence.
func LearningFrontier(index *curriculumgraph.CurriculumGraphIndex, completed map[int64]bool, priorities learning.PathPriorities) Frontier {
	var available []curriculumgraph.Unit
	var frontier Frontier
	if priorities.ByUnit == nil {
		available, frontier.Pending = learning.AvailableUnits(index.Snapshot(), completed)
	} else {
		frontier.Pending = priorities.Pending
		for _, step := range priorities.Steps {
			available = append(available, step.Unit)
		}
	}
	frontier.Available = len(available)
	frontier.Shown = min(12, len(available))
	// Eligible units cannot depend on one another.
	frontier.Graph = &curriculumgraph.CurriculumGraph{Units: available[:frontier.Shown]}
	frontier.Boundaries = graphBoundaries(index, frontier.Graph)
	return frontier
}
