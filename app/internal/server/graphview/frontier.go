package graphview

import "universal-curriculum/internal/domain/curriculum"

// LearningFrontier bounds the initial presentation without choosing a mandatory
// learning sequence. Readiness is calculated by the canonical domain rule.
func LearningFrontier(graph *curriculum.CurriculumGraph, completed map[int64]bool) (*curriculum.CurriculumGraph, []CurriculumGraphBoundary, int, int, int) {
	targets := make([]int64, 0, len(graph.Units))
	for _, unit := range graph.Units {
		targets = append(targets, unit.ID)
	}
	available, pending := curriculum.AvailableLearningPathUnits(graph, targets, completed)
	included := make(map[int64]bool)
	shown := min(12, len(available))
	for _, unit := range available[:shown] {
		included[unit.ID] = true
	}
	visible := &curriculum.CurriculumGraph{}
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
