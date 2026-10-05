package graphview

import (
	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
	learning "universal-curriculum/internal/domain/curriculum/learning"
)

// LearningFrontier bounds the initial presentation without choosing a mandatory
// learning sequence. Readiness is calculated by the canonical domain rule.
func LearningFrontier(graph *curriculumgraph.CurriculumGraph, completed map[int64]bool) (*curriculumgraph.CurriculumGraph, []CurriculumGraphBoundary, int, int, int) {
	targets := make([]int64, 0, len(graph.Units))
	for _, unit := range graph.Units {
		targets = append(targets, unit.ID)
	}
	available, pending := learning.AvailableLearningPathUnits(graph, targets, completed)
	included := make(map[int64]bool)
	shown := min(12, len(available))
	for _, unit := range available[:shown] {
		included[unit.ID] = true
	}
	visible := &curriculumgraph.CurriculumGraph{}
	for _, unit := range graph.Units {
		if included[unit.ID] {
			visible.Units = append(visible.Units, unit)
		}
	}
	for _, edge := range graph.Dependencies {
		if included[edge.UnitID] && included[edge.PrerequisiteID] {
			visible.Dependencies = append(visible.Dependencies, edge)
		}
	}
	return visible, CurriculumGraphBoundaries(graph, visible), len(available), shown, pending
}
