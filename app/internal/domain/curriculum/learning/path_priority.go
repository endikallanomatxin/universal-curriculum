package learning

import (
	"fmt"
	"sort"
	"strings"

	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
)

// PathStep measures the longest unfinished chain from an available unit to a target.
type PathStep struct {
	curriculumgraph.Unit
	TargetName       string
	Remaining        int
	Weight, Priority float64
	unlocks          int
}

func (step PathStep) Reason() string {
	if step.Priority > 0 && step.Priority < float64(step.Remaining) {
		return fmt.Sprintf("%d pending toward %s (target weight %.4g).", step.Remaining, step.TargetName, step.Priority/float64(step.Remaining))
	}
	switch step.Remaining {
	case 0:
		return "All prerequisites are completed."
	case 1:
		return "Target ready to study."
	default:
		return fmt.Sprintf("%d units on the longest remaining chain to %s.", step.Remaining, step.TargetName)
	}
}

// PrioritizedLearningPathUnits expects the induced path graph, including its targets.
func PrioritizedLearningPathUnits(path *curriculumgraph.CurriculumGraph, targets, completed map[int64]bool) ([]PathStep, int) {
	weights := map[int64]float64{}
	for id, selected := range targets {
		if selected {
			weights[id] = 1
		}
	}
	return WeightedPathSteps(path, weights, completed)
}

// upstream visits each unit once, after all its dependents. Published paths are DAGs.
func upstream(path *curriculumgraph.CurriculumGraph, index *curriculumgraph.CurriculumGraphIndex, visit func(int64)) {
	remaining := make(map[int64]int, len(path.Units))
	var ready []int64
	for _, unit := range path.Units {
		remaining[unit.ID] = len(index.Dependents(unit.ID))
		if remaining[unit.ID] == 0 {
			ready = append(ready, unit.ID)
		}
	}
	for len(ready) > 0 {
		id := ready[len(ready)-1]
		ready = ready[:len(ready)-1]
		visit(id)
		for _, pre := range index.Prerequisites(id) {
			remaining[pre]--
			if remaining[pre] == 0 {
				ready = append(ready, pre)
			}
		}
	}
}

// All routes of the same length gain the same number of steps upstream.
// Only the heaviest target at that length can ever win.
type routeTargets map[int]int64

func (routes routeTargets) offer(length int, target int64, weights map[int64]float64) {
	current, ok := routes[length]
	if !ok || weights[target] > weights[current] || weights[target] == weights[current] && target < current {
		routes[length] = target
	}
}

// WeightedPathSteps processes all goals together. Only the unfinished frontier
// needs route storage. Completed units stop the propagation of pending chains.
func WeightedPathSteps(path *curriculumgraph.CurriculumGraph, weights map[int64]float64, completed map[int64]bool) ([]PathStep, int) {
	index := curriculumgraph.IndexCurriculumGraph(path)
	missing := make(map[int64]int)
	for _, edge := range path.Dependencies {
		if !completed[edge.PrerequisiteID] {
			missing[edge.UnitID]++
		}
	}
	pending := 0
	var steps []PathStep
	incoming := make(map[int64]routeTargets)
	upstream(path, index, func(id int64) {
		if completed[id] {
			return
		}
		pending++
		routes := incoming[id]
		delete(incoming, id)
		if weights[id] > 0 {
			if routes == nil {
				routes = routeTargets{}
			}
			routes.offer(1, id, weights)
		}
		var best int64
		step := PathStep{}
		for length, target := range routes {
			w := weights[target]
			step.Weight = max(step.Weight, w)
			score := w * float64(length)
			if score > step.Priority || score == step.Priority && target < best {
				best = target
				step.Priority = score
				step.Remaining = length
			}
		}
		if missing[id] == 0 {
			step.Unit = *index.Unit(id)
			if target := index.Unit(best); target != nil {
				step.TargetName = target.Name
			}
			for _, dependent := range index.Dependents(id) {
				if !completed[dependent] && missing[dependent] == 1 {
					step.unlocks++
				}
			}
			steps = append(steps, step)
			return
		}
		// A route behind the winner with no greater weight cannot catch up.
		for _, pre := range index.Prerequisites(id) {
			if completed[pre] || len(routes) == 0 {
				continue
			}
			if incoming[pre] == nil {
				incoming[pre] = routeTargets{}
			}
			for length, target := range routes {
				if target == best && length == step.Remaining || weights[target] > weights[best] {
					incoming[pre].offer(length+1, target, weights)
				}
			}
		}
	})
	sort.Slice(steps, func(i, j int) bool {
		left, right := steps[i], steps[j]
		if left.Priority != right.Priority {
			return left.Priority > right.Priority
		}
		if left.unlocks != right.unlocks {
			return left.unlocks > right.unlocks
		}
		if a, b := strings.ToLower(left.Name), strings.ToLower(right.Name); a != b {
			return a < b
		}
		return left.ID < right.ID
	})
	return steps, pending
}

// EffectiveWeights includes every prerequisite in the full path, even when
// the view displays only a neighborhood or a learner has completed a unit.
func EffectiveWeights(path *curriculumgraph.CurriculumGraph, targets map[int64]float64) map[int64]float64 {
	effective := map[int64]float64{}
	if len(targets) == 0 {
		return effective
	}
	index := curriculumgraph.IndexCurriculumGraph(path)
	upstream(path, index, func(id int64) {
		effective[id] = max(effective[id], targets[id])
		for _, pre := range index.Prerequisites(id) {
			effective[pre] = max(effective[pre], effective[id])
		}
	})
	return effective
}

func (path LearningPath) NextSteps(graph *curriculumgraph.CurriculumGraph, completed map[int64]bool) ([]PathStep, int) {
	ids := make([]int64, 0, len(path.Units))
	weights := make(map[int64]float64, len(path.Units))
	for _, u := range path.Units {
		ids = append(ids, u.ID)
		weights[u.ID] = path.TargetWeight(u.ID)
	}
	return WeightedPathSteps(CurriculumPathSubgraph(graph, ids), weights, completed)
}
