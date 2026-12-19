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

// WeightedPathSteps propagates importance and scores each unfinished route separately.
func WeightedPathSteps(path *curriculumgraph.CurriculumGraph, weights map[int64]float64, completed map[int64]bool) ([]PathStep, int) {
	available, pending := availableUnits(path, completed)
	index := curriculumgraph.IndexCurriculumGraph(path)
	missing := make(map[int64]int)
	for _, edge := range path.Dependencies {
		if !completed[edge.PrerequisiteID] {
			missing[edge.UnitID]++
		}
	}
	type chain struct {
		length int
		target int64
	}
	// Keep the longest route for each weight. Adding a prerequisite can
	// change which route wins, so caching only the best score is incorrect.
	type routes map[float64]chain
	chains := map[int64]routes{}
	var visit func(int64) routes
	visit = func(id int64) routes {
		if completed[id] {
			return nil
		}
		if result, ok := chains[id]; ok {
			return result
		}
		result := routes{}
		if w := weights[id]; w > 0 {
			result[w] = chain{1, id}
		}
		for _, dependent := range index.Dependents(id) {
			for w, next := range visit(dependent) {
				best := result[w]
				if next.length+1 > best.length || next.length+1 == best.length && next.target < best.target {
					result[w] = chain{next.length + 1, next.target}
				}
			}
		}
		chains[id] = result
		return result
	}
	steps := make([]PathStep, 0, len(available))
	for _, unit := range available {
		step := PathStep{Unit: unit}
		var route chain
		for weight, candidate := range visit(unit.ID) {
			step.Weight = max(step.Weight, weight)
			score := weight * float64(candidate.length)
			if score > step.Priority || score == step.Priority && candidate.target < route.target {
				route = candidate
				step.Priority = score
				step.Remaining = route.length
			}
		}
		if target := index.Unit(route.target); target != nil {
			step.TargetName = target.Name
		}
		for _, dependent := range index.Dependents(unit.ID) {
			if !completed[dependent] && missing[dependent] == 1 {
				step.unlocks++
			}
		}
		steps = append(steps, step)
	}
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
	var visit func(int64) float64
	visit = func(id int64) float64 {
		if w, ok := effective[id]; ok {
			return w
		}
		w := targets[id]
		for _, dependent := range index.Dependents(id) {
			w = max(w, visit(dependent))
		}
		effective[id] = w
		return w
	}
	for _, u := range path.Units {
		visit(u.ID)
	}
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
