package graphview

import (
	"container/heap"
	"math"

	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
)

type NeighborhoodOptions struct {
	SharedConnections bool
	MaxVisible        int
	Priorities        map[int64]float64
}

func DefaultNeighborhood() NeighborhoodOptions {
	return NeighborhoodOptions{SharedConnections: true, MaxVisible: 16}
}

type direction int

const (
	upstream direction = iota
	downstream
)

type neighborCandidate struct {
	id         int64
	direction  direction
	distance   int
	turnFactor float64
	relevance  float64
	score      float64
	order      int
}

type neighborQueue []neighborCandidate

func (q neighborQueue) Len() int { return len(q) }
func (q neighborQueue) Less(i, j int) bool {
	a, b := q[i], q[j]
	if a.score != b.score {
		return a.score > b.score
	}
	if a.relevance != b.relevance {
		return a.relevance > b.relevance
	}
	if a.distance != b.distance {
		return a.distance < b.distance
	}
	return a.order < b.order
}
func (q neighborQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *neighborQueue) Push(v any)   { *q = append(*q, v.(neighborCandidate)) }
func (q *neighborQueue) Pop() any {
	last := len(*q) - 1
	v := (*q)[last]
	*q = (*q)[:last]
	return v
}

// Select grows a connected learning view. Only neighbors of visible units
// compete for the remaining places, across both directions and all depths.
func (options NeighborhoodOptions) Select(index *curriculumgraph.CurriculumGraphIndex, focusID int64) (*curriculumgraph.CurriculumGraph, *curriculumgraph.Unit, []CurriculumGraphBoundary, error) {
	graph := index.Snapshot()
	focus := index.Unit(focusID)
	if focus == nil {
		return nil, nil, nil, ErrCurriculumUnitNotFound
	}
	included := map[int64]bool{focusID: true}
	var queue neighborQueue
	// Each selected connector contributes at most one route to a candidate.
	// Keep the strongest route for expansion and reward independent support
	// without propagating that bonus to the candidate's own neighbors.
	type support struct {
		best             neighborCandidate
		strongest, total float64
	}
	pending := make(map[int64]support)
	offer := func(from neighborCandidate, ids []int64, dir direction) {
		factor := from.turnFactor
		if from.distance > 0 && dir != from.direction {
			if !options.SharedConnections || len(ids) < 2 {
				return
			}
			// One other unit sharing this prerequisite or dependent gives
			// a two-hop factor of 0.45. Broad connectors carry less signal.
			factor *= 0.675 / math.Sqrt(float64(len(ids)-1))
		}
		distance := from.distance + 1
		strength := factor / (1 + 0.5*float64(distance-1))
		for _, id := range ids {
			if included[id] {
				continue
			}
			entry, ok := pending[id]
			if !ok {
				entry.best.order = len(pending)
			}
			if strength > entry.strongest {
				entry.strongest = strength
				entry.best.id = id
				entry.best.direction = dir
				entry.best.distance = distance
				entry.best.turnFactor = factor
			}
			entry.total += strength
			extra := entry.total - entry.strongest
			entry.best.relevance = entry.strongest * (1 + extra/entry.total)
			entry.best.score = options.Priorities[id] * entry.best.relevance
			pending[id] = entry
			heap.Push(&queue, entry.best)
		}
	}
	expand := func(from neighborCandidate) {
		offer(from, index.Prerequisites(from.id), upstream)
		offer(from, index.Dependents(from.id), downstream)
	}
	expand(neighborCandidate{id: focusID, turnFactor: 1})
	for len(queue) > 0 && len(included) < options.MaxVisible {
		c := heap.Pop(&queue).(neighborCandidate)
		// Updated scores only increase. Older offers are stale once selected.
		if included[c.id] {
			continue
		}
		included[c.id] = true
		if len(included) < options.MaxVisible {
			expand(c)
		}
	}
	visible := curriculumSubgraph(graph, included)
	return visible, focus, graphBoundaries(index, visible), nil
}
