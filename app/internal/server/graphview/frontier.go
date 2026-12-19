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
func LearningFrontier(graph *curriculumgraph.CurriculumGraph, completed map[int64]bool, goals map[int64]float64) Frontier {
	var available []curriculumgraph.Unit
	var frontier Frontier
	if len(goals) == 0 {
		targets := make([]int64, 0, len(graph.Units))
		for _, unit := range graph.Units {
			targets = append(targets, unit.ID)
		}
		available, frontier.Pending = learning.AvailableLearningPathUnits(graph, targets, completed)
	} else {
		steps, pending := learning.WeightedPathSteps(graph, goals, completed)
		frontier.Pending = pending
		for _, step := range steps {
			available = append(available, step.Unit)
		}
	}
	frontier.Available = len(available)
	frontier.Shown = min(12, len(available))
	// Eligible units cannot depend on one another.
	frontier.Graph = &curriculumgraph.CurriculumGraph{Units: available[:frontier.Shown]}
	frontier.Boundaries = CurriculumGraphBoundaries(graph, frontier.Graph)
	return frontier
}
