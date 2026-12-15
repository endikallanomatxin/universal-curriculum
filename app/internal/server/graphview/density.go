package graphview

import (
	"cmp"
	"slices"
)

// Each cut between rows carries links from placed units to unplaced
// dependents. Sum of cut sizes equals total edge length. Squaring the
// sizes favours shorter links and penalizes crowded rows more heavily.
type placement struct {
	placed       [4]uint64
	cost         int64
	open         int
	parent, unit int
}

func (p placement) has(i int) bool {
	return p.placed[i/64]&(1<<(i%64)) != 0
}

// Search a bounded set of topological prefixes. The initial order breaks
// ties and is retained whenever the search fails to improve the score.
func reduceGraphDensity(layout *CurriculumGraphLayout) {
	n := len(layout.Nodes)
	if n < 2 || n > 256 || len(layout.Edges) == 0 {
		return
	}
	width := min(64, 500_000/n/n)
	indexes := make(map[int64]int, n)
	for i, node := range layout.Nodes {
		indexes[node.ID] = i
	}
	prerequisites := make([][]int, n)
	delta := make([]int, n)
	for _, edge := range layout.Edges {
		a, ok := indexes[edge.PrerequisiteID]
		b, exists := indexes[edge.DependentID]
		if !ok || !exists {
			continue
		}
		prerequisites[b] = append(prerequisites[b], a)
		delta[a]++
		delta[b]--
	}
	var baseline int64
	open := 0
	for _, d := range delta {
		open += d
		baseline += int64(open) * int64(open)
	}

	beam := []placement{{}}
	history := make([]placement, 0, n*width)
	candidates := make([]placement, 0, n*width)
	seen := make(map[[4]uint64]bool, width)
	for row := 0; row < n; row++ {
		candidates = candidates[:0]
		for parent, p := range beam {
		units:
			for i, d := range delta {
				if p.has(i) {
					continue
				}
				for _, before := range prerequisites[i] {
					if !p.has(before) {
						continue units
					}
				}
				next := p
				next.placed[i/64] |= 1 << (i % 64)
				next.open += d
				next.cost += int64(next.open) * int64(next.open)
				next.parent = len(history) - len(beam) + parent
				next.unit = i
				candidates = append(candidates, next)
			}
		}
		slices.SortFunc(candidates, func(a, b placement) int {
			return cmp.Or(cmp.Compare(a.cost, b.cost), cmp.Compare(a.parent, b.parent), cmp.Compare(a.unit, b.unit))
		})
		clear(seen)
		start := len(history)
		for _, p := range candidates {
			// Equivalent prefixes have identical available units and cut sizes.
			if seen[p.placed] {
				continue
			}
			seen[p.placed] = true
			history = append(history, p)
			if len(seen) == width {
				break
			}
		}
		beam = history[start:]
		if len(beam) == 0 || beam[0].cost >= baseline {
			return
		}
	}
	result := make([]CurriculumGraphNode, n)
	index := len(history) - len(beam)
	for i := n - 1; i >= 0; i-- {
		p := history[index]
		result[i] = layout.Nodes[p.unit]
		index = p.parent
	}
	layout.Nodes = result
}
