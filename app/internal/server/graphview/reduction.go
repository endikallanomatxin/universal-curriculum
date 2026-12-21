package graphview

import curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"

// SimplifyLearningGraph returns a display-only transitive reduction of the
// published DAG. Keep the original order of units and surviving edges.
func SimplifyLearningGraph(graph *curriculumgraph.CurriculumGraph) *curriculumgraph.CurriculumGraph {
	if graph == nil || len(graph.Dependencies) < 3 {
		return graph
	}
	parents := make(map[int64][]int64, len(graph.Units))
	for _, edge := range graph.Dependencies {
		parents[edge.UnitID] = append(parents[edge.UnitID], edge.PrerequisiteID)
	}
	// A direct prerequisite is redundant iff it is also reachable in two
	// or more steps. Share the walk across branches and reuse marks per unit.
	reached := make(map[int64]int, len(graph.Units))
	var stack []int64
	var redundant map[[2]int64]bool
	for i, unit := range graph.Units {
		direct := parents[unit.ID]
		if len(direct) < 2 {
			continue
		}
		mark := i + 1
		for _, id := range direct {
			stack = append(stack, parents[id]...)
		}
		for len(stack) > 0 {
			id := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if reached[id] == mark {
				continue
			}
			if id == unit.ID {
				return graph
			} // Leave cycles for the layout validator.
			reached[id] = mark
			stack = append(stack, parents[id]...)
		}
		for _, id := range direct {
			if reached[id] == mark {
				if redundant == nil {
					redundant = make(map[[2]int64]bool)
				}
				redundant[[2]int64{unit.ID, id}] = true
			}
		}
	}
	if len(redundant) == 0 {
		return graph
	}
	reduced := &curriculumgraph.CurriculumGraph{Units: graph.Units, Dependencies: make([]curriculumgraph.UnitDependency, 0, len(graph.Dependencies)-len(redundant))}
	for _, edge := range graph.Dependencies {
		if !redundant[[2]int64{edge.UnitID, edge.PrerequisiteID}] {
			reduced.Dependencies = append(reduced.Dependencies, edge)
		}
	}
	return reduced
}

// ReducedPath is valid for paths containing all prerequisites recursively.
// Every alternate route between path units must then also lie inside the path.
func ReducedPath(path *curriculumgraph.CurriculumGraph, reduced *curriculumgraph.CurriculumGraphIndex) *curriculumgraph.CurriculumGraph {
	view := &curriculumgraph.CurriculumGraph{Units: path.Units, Dependencies: make([]curriculumgraph.UnitDependency, 0, len(path.Dependencies))}
	for _, edge := range path.Dependencies {
		if reduced.HasDependency(edge.UnitID, edge.PrerequisiteID) {
			view.Dependencies = append(view.Dependencies, edge)
		}
	}
	return view
}
