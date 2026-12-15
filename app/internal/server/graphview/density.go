package graphview

import (
	"cmp"
	"container/heap"
	"slices"
)

// Each cut between rows carries links from placed units to unplaced
// dependents. Sum of cut sizes equals total edge length. Squaring the
// sizes favours shorter links and penalizes crowded rows more heavily.
type placement struct {
	placed [4]uint64
	cost   int64
	open   int
}

func (p *placement) has(i int) bool {
	return p.placed[i/64]&(1<<(i%64)) != 0
}

type densityStep struct {
	parent, unit int
}

type densityCandidate struct {
	parent, unit, cursor int
	cost                 int64
}

type densityQueue []*densityCandidate

func (q densityQueue) Len() int { return len(q) }
func (q densityQueue) Less(i, j int) bool {
	a, b := q[i], q[j]
	if a.cost != b.cost {
		return a.cost < b.cost
	}
	if a.parent != b.parent {
		return a.parent < b.parent
	}
	return a.unit < b.unit
}
func (q densityQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *densityQueue) Push(x any)   { *q = append(*q, x.(*densityCandidate)) }
func (q *densityQueue) Pop() any {
	last := len(*q) - 1
	c := (*q)[last]
	*q = (*q)[:last]
	return c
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

	// A legal step cannot leave a negative number of open links. For
	// each parent, sorting by delta therefore also sorts by cost. Merge
	// these ordered streams until we have enough distinct prefixes.
	units := make([]int, n)
	for i := range units {
		units[i] = i
	}
	slices.SortFunc(units, func(a, b int) int { return cmp.Or(cmp.Compare(delta[a], delta[b]), cmp.Compare(a, b)) })
	advance := func(c *densityCandidate, p *placement) bool {
	unitsLoop:
		for c.cursor < n {
			i := units[c.cursor]
			c.cursor++
			if p.has(i) {
				continue
			}
			for _, before := range prerequisites[i] {
				if !p.has(before) {
					continue unitsLoop
				}
			}
			open := int64(p.open + delta[i])
			c.unit = i
			c.cost = p.cost + open*open
			return true
		}
		return false
	}

	beam := make([]placement, 1, width)
	next := make([]placement, 0, width)
	history := make([]densityStep, 0, n*width)
	candidates := make([]densityCandidate, width)
	queue := make(densityQueue, 0, width)
	seen := make(map[[4]uint64]bool, width)
	for range n {
		queue = queue[:0]
		for parent := range beam {
			c := &candidates[parent]
			*c = densityCandidate{parent: parent}
			if advance(c, &beam[parent]) {
				queue = append(queue, c)
			}
		}
		heap.Init(&queue)
		clear(seen)
		next = next[:0]
		start := len(history) - len(beam)
		for len(queue) > 0 {
			c := queue[0]
			if c.cost >= baseline {
				break
			}
			p := &beam[c.parent]
			placed := p.placed
			placed[c.unit/64] |= 1 << (c.unit % 64)
			if !seen[placed] {
				seen[placed] = true
				next = append(next, placement{placed: placed, cost: c.cost, open: p.open + delta[c.unit]})
				history = append(history, densityStep{parent: start + c.parent, unit: c.unit})
				if len(next) == width {
					break
				}
			}
			if advance(c, p) {
				heap.Fix(&queue, 0)
			} else {
				heap.Pop(&queue)
			}
		}
		if len(next) == 0 {
			return
		}
		beam, next = next, beam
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
