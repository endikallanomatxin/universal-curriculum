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
	TargetName string
	Remaining  int
	unlocks    int
}

func (step PathStep) Reason() string {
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
	chains := make(map[int64]chain)
	var longest func(int64) chain
	longest = func(id int64) chain {
		if completed[id] {
			return chain{}
		}
		if result, ok := chains[id]; ok {
			return result
		}
		var best chain
		if targets[id] {
			best = chain{1, id}
		}
		for _, dependent := range index.Dependents(id) {
			next := longest(dependent)
			if next.length > 0 && (next.length+1 > best.length ||
				next.length+1 == best.length && next.target < best.target) {
				best = chain{next.length + 1, next.target}
			}
		}
		chains[id] = best
		return best
	}
	steps := make([]PathStep, 0, len(available))
	for _, unit := range available {
		route := longest(unit.ID)
		step := PathStep{Unit: unit, Remaining: route.length}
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
		if left.Remaining != right.Remaining {
			return left.Remaining > right.Remaining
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
