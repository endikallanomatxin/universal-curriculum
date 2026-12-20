package graphview

import (
	"cmp"
	"container/heap"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"universal-curriculum/internal/domain/curriculum"
	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
)

var ErrCurriculumUnitNotFound = errors.New("curriculum unit not found")

const (
	curriculumDirectNeighborLimit = 4
	curriculumSecondNeighborLimit = 4
	curriculumCoPrerequisiteLimit = 3
	curriculumOrderSearchLimit    = 128
	curriculumOrderWorkLimit      = 1_500_000
)

type CurriculumGraphLayoutHints struct {
	Order      map[int64]int
	Priorities map[int64]float64
	AnchorID   *int64
}

func CurriculumNeighborhood(graph *curriculumgraph.CurriculumGraph, focusID *int64) (*curriculumgraph.CurriculumGraph, *curriculumgraph.Unit, []CurriculumGraphBoundary, error) {
	return curriculumNeighborhood(graph, focusID, nil)
}

func curriculumNeighborhood(graph *curriculumgraph.CurriculumGraph, focusID *int64, affected map[int64]bool) (*curriculumgraph.CurriculumGraph, *curriculumgraph.Unit, []CurriculumGraphBoundary, error) {
	neighborhood := &curriculumgraph.CurriculumGraph{}
	if graph == nil {
		return neighborhood, nil, nil, nil
	}
	index := curriculumgraph.IndexCurriculumGraph(graph)
	included := make(map[int64]bool)
	var focus *curriculumgraph.Unit
	if focusID == nil {
		for _, unit := range graph.Units {
			if len(index.Prerequisites(unit.ID)) == 0 {
				included[unit.ID] = true
			}
		}
	} else {
		unit := index.Unit(*focusID)
		if unit == nil {
			return nil, nil, nil, ErrCurriculumUnitNotFound
		}
		focus = unit
		included[unit.ID] = true
		includeCurriculumNeighbors(included, prioritizeAffected(index.Prerequisites(unit.ID), affected), curriculumDirectNeighborLimit)
		directDependents := includeCurriculumNeighbors(included, prioritizeAffected(index.Dependents(unit.ID), affected), curriculumDirectNeighborLimit)
		includeSecondCurriculumNeighbors(included, directDependents, index, curriculumSecondNeighborLimit)

		coPrerequisites := make(map[int64]bool)
		for _, dependentID := range directDependents {
			for _, prerequisiteID := range index.Prerequisites(dependentID) {
				if prerequisiteID != unit.ID && !included[prerequisiteID] {
					coPrerequisites[prerequisiteID] = true
				}
			}
		}
		if len(coPrerequisites) <= curriculumCoPrerequisiteLimit {
			for id := range coPrerequisites {
				included[id] = true
			}
		}
	}
	neighborhood = curriculumSubgraph(graph, included)
	return neighborhood, focus, graphBoundaries(index, neighborhood), nil
}

func prioritizeAffected(ids []int64, affected map[int64]bool) []int64 {
	if len(affected) == 0 || len(ids) <= curriculumDirectNeighborLimit {
		return ids
	}
	result := make([]int64, 0, len(ids))
	for _, changed := range []bool{true, false} {
		for _, id := range ids {
			if affected[id] == changed {
				result = append(result, id)
			}
		}
	}
	return result
}

// CurriculumProposalNeighborhood keeps all changes in the overview and
// prioritizes nearby changes within the focused unit's normal limits.
func CurriculumProposalNeighborhood(
	graph *curriculumgraph.CurriculumGraph,
	proposal *curriculum.CurriculumProposal,
	focusID *int64,
) (*curriculumgraph.CurriculumGraph, *curriculumgraph.Unit, []CurriculumGraphBoundary, error) {
	if proposal == nil {
		return CurriculumNeighborhood(graph, focusID)
	}
	if graph == nil {
		return &curriculumgraph.CurriculumGraph{}, nil, nil, nil
	}

	included := proposalAffectedUnitIDs(proposal)
	if len(included) == 0 {
		return CurriculumNeighborhood(graph, focusID)
	}
	if focusID != nil {
		return curriculumNeighborhood(graph, focusID, included)
	}
	index := curriculumgraph.IndexCurriculumGraph(graph)
	addProposalContext(graph, index, included)
	visible := curriculumSubgraph(graph, included)
	return visible, nil, graphBoundaries(index, visible), nil
}

// Rank one-hop bridges first, then neighbours shared by multiple
// changes. Only context consumes the budget, never changed units.
func addProposalContext(graph *curriculumgraph.CurriculumGraph, index *curriculumgraph.CurriculumGraphIndex, affected map[int64]bool) {
	type score struct{ incoming, outgoing int }
	scores := make(map[int64]score)
	for id := range affected {
		for _, from := range index.Prerequisites(id) {
			if !affected[from] {
				c := scores[from]
				c.outgoing++
				scores[from] = c
			}
		}
		for _, to := range index.Dependents(id) {
			if !affected[to] {
				c := scores[to]
				c.incoming++
				scores[to] = c
			}
		}
	}
	budget := min(30, 8+int(math.Round(7*math.Log1p(float64(len(affected)-1)/5))))
	ranked := make([]int64, 0, len(scores))
	for id, s := range scores {
		if s.incoming+s.outgoing > 1 {
			ranked = append(ranked, id)
		}
	}
	sort.Slice(ranked, func(i, j int) bool {
		a, b := scores[ranked[i]], scores[ranked[j]]
		bridgeA, bridgeB := a.incoming > 0 && a.outgoing > 0, b.incoming > 0 && b.outgoing > 0
		if bridgeA != bridgeB {
			return bridgeA
		}
		if a.incoming+a.outgoing != b.incoming+b.outgoing {
			return a.incoming+a.outgoing > b.incoming+b.outgoing
		}
		return ranked[i] < ranked[j]
	})
	for _, id := range ranked[:min(budget, len(ranked))] {
		affected[id] = true
	}
	budget -= len(ranked)
	// A change with no visible relationship gets at most one neighbour
	// on each side. Never expand the context units themselves.
	visible := func(id int64) bool { return affected[id] }
	for _, unit := range graph.Units {
		if budget <= 0 {
			break
		}
		if !affected[unit.ID] {
			continue
		}
		before, after := index.Prerequisites(unit.ID), index.Dependents(unit.ID)
		if slices.ContainsFunc(before, visible) || slices.ContainsFunc(after, visible) {
			continue
		}
		for _, ids := range [][]int64{before, after} {
			if len(ids) > 0 && budget > 0 {
				affected[slices.Min(ids)] = true
				budget--
			}
		}
	}
}

func proposalAffectedUnitIDs(proposal *curriculum.CurriculumProposal) map[int64]bool {
	ids := make(map[int64]bool)
	if proposal == nil {
		return ids
	}
	for _, change := range proposal.Changes {
		if change.UnitID > 0 {
			ids[change.UnitID] = true
		}
		if change.PrerequisiteID != nil && *change.PrerequisiteID > 0 {
			ids[*change.PrerequisiteID] = true
		}
		if change.Recognition != nil {
			for _, unit := range change.Recognition.Sources {
				ids[unit.ID] = true
			}
			for _, unit := range change.Recognition.Targets {
				ids[unit.ID] = true
			}
		}
	}
	return ids
}

// LearningTargetGraph retains direct relationships between published targets.
func LearningTargetGraph(path *curriculumgraph.CurriculumGraph, targets map[int64]bool) (*curriculumgraph.CurriculumGraph, []CurriculumGraphBoundary) {
	visible := curriculumSubgraph(path, targets)
	return visible, CurriculumGraphBoundaries(path, visible)
}

func curriculumSubgraph(graph *curriculumgraph.CurriculumGraph, included map[int64]bool) *curriculumgraph.CurriculumGraph {
	visible := &curriculumgraph.CurriculumGraph{}
	for _, unit := range graph.Units {
		if included[unit.ID] {
			visible.Units = append(visible.Units, unit)
		}
	}
	for _, dependency := range graph.Dependencies {
		if included[dependency.UnitID] && included[dependency.PrerequisiteID] {
			visible.Dependencies = append(visible.Dependencies, dependency)
		}
	}
	return visible
}

func CurriculumGraphBoundaries(
	graph *curriculumgraph.CurriculumGraph,
	visible *curriculumgraph.CurriculumGraph,
) []CurriculumGraphBoundary {
	if graph == nil || visible == nil {
		return nil
	}
	return graphBoundaries(curriculumgraph.IndexCurriculumGraph(graph), visible)
}

func graphBoundaries(index *curriculumgraph.CurriculumGraphIndex, visible *curriculumgraph.CurriculumGraph) []CurriculumGraphBoundary {
	visibleIDs := make(map[int64]bool, len(visible.Units))
	for _, unit := range visible.Units {
		visibleIDs[unit.ID] = true
	}

	var boundaries []CurriculumGraphBoundary
	for _, unit := range visible.Units {
		hiddenPrerequisites := countHiddenCurriculumNeighbors(index.Prerequisites(unit.ID), visibleIDs)
		if hiddenPrerequisites > 0 {
			boundaries = append(boundaries, CurriculumGraphBoundary{
				UnitID: unit.ID, Direction: "prerequisites", Count: hiddenPrerequisites,
			})
		}
		hiddenDependents := countHiddenCurriculumNeighbors(index.Dependents(unit.ID), visibleIDs)
		if hiddenDependents > 0 {
			boundaries = append(boundaries, CurriculumGraphBoundary{
				UnitID: unit.ID, Direction: "dependents", Count: hiddenDependents,
			})
		}
	}
	return boundaries
}

func includeCurriculumNeighbors(included map[int64]bool, candidates []int64, limit int) []int64 {
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}
	selected := append([]int64(nil), candidates...)
	for _, id := range selected {
		included[id] = true
	}
	return selected
}

func includeSecondCurriculumNeighbors(included map[int64]bool, first []int64, index *curriculumgraph.CurriculumGraphIndex, limit int) []int64 {
	selected := make([]int64, 0, limit)
	added := 0
	for _, firstID := range first {
		for _, candidateID := range index.Dependents(firstID) {
			if included[candidateID] {
				continue
			}
			included[candidateID] = true
			selected = append(selected, candidateID)
			added++
			if added == limit {
				return selected
			}
		}
	}
	return selected
}

func countHiddenCurriculumNeighbors(candidates []int64, included map[int64]bool) int {
	count := 0
	for _, candidateID := range candidates {
		if !included[candidateID] {
			count++
		}
	}
	return count
}

func BuildCurriculumGraphLayout(graph *curriculumgraph.CurriculumGraph) (*CurriculumGraphLayout, error) {
	return BuildCurriculumGraphLayoutWithHints(graph, CurriculumGraphLayoutHints{})
}

func cloneCurriculumGraphLayout(layout *CurriculumGraphLayout) *CurriculumGraphLayout {
	if layout == nil {
		return &CurriculumGraphLayout{}
	}
	clone := *layout
	clone.Nodes = append([]CurriculumGraphNode(nil), layout.Nodes...)
	clone.Edges = append([]CurriculumGraphEdge(nil), layout.Edges...)
	clone.Boundaries = append([]CurriculumGraphBoundary(nil), layout.Boundaries...)
	return &clone
}

func BuildCurriculumGraphLayoutWithHints(graph *curriculumgraph.CurriculumGraph, hints CurriculumGraphLayoutHints) (*CurriculumGraphLayout, error) {
	layout := &CurriculumGraphLayout{}
	if graph == nil {
		return layout, nil
	}
	for _, unit := range graph.Units {
		layout.Nodes = append(layout.Nodes, CurriculumGraphNode{Unit: unit, Priority: hints.Priorities[unit.ID]})
	}
	for _, dependency := range graph.Dependencies {
		layout.Edges = append(layout.Edges, CurriculumGraphEdge{
			PrerequisiteID: dependency.PrerequisiteID,
			DependentID:    dependency.UnitID,
		})
	}
	if err := topologicallyOrderCurriculum(layout, hints.Order); err != nil {
		return nil, err
	}
	movementWeights := curriculumGraphMovementWeights(layout, hints.AnchorID)
	if budget := orderSearchBudget(len(layout.Nodes), len(layout.Edges)); budget > 0 {
		var seeds [][]CurriculumGraphNode
		if len(hints.Order) > 0 {
			canonical := cloneCurriculumGraphLayout(layout)
			if err := topologicallyOrderCurriculum(canonical, nil); err != nil {
				return nil, err
			}
			seeds = append(seeds, canonical.Nodes)
		}
		improveCurriculumNodeOrder(layout, hints.Order, movementWeights, budget, seeds...)
	} else {
		reduceGraphDensity(layout)
	}
	assignCurriculumGraphLanes(layout)
	return layout, nil
}

// Each expanded order tries up to n adjacent swaps. Scoring a swap
// copies n nodes and compares at most e² pairs of edge intervals.
func orderSearchBudget(n, e int) int {
	if n < 2 || e == 0 || n > curriculumOrderWorkLimit/n || e > curriculumOrderWorkLimit/n/e {
		return 0
	}
	// Keep the total copied node count bounded even on sparse graphs.
	return min(curriculumOrderSearchLimit, 32_000/n/n, curriculumOrderWorkLimit/n/(n+e*e))
}

func curriculumGraphMovementWeights(graph *CurriculumGraphLayout, anchorID *int64) map[int64]int {
	if graph == nil || anchorID == nil {
		return nil
	}
	weights := map[int64]int{*anchorID: 4}
	for _, edge := range graph.Edges {
		if edge.PrerequisiteID == *anchorID {
			weights[edge.DependentID] = 2
		}
		if edge.DependentID == *anchorID {
			weights[edge.PrerequisiteID] = 2
		}
	}
	return weights
}

type curriculumOrderScore struct {
	Crossings        int
	EdgeSpan         int
	Movement         int
	WeightedPosition int64
}

type curriculumOrderCandidate struct {
	nodes []CurriculumGraphNode
	score curriculumOrderScore
	key   string
}

func improveCurriculumNodeOrder(
	graph *CurriculumGraphLayout,
	previousOrder map[int64]int,
	movementWeights map[int64]int,
	budget int,
	additionalSeeds ...[]CurriculumGraphNode,
) {
	if graph == nil || len(graph.Nodes) < 2 || len(graph.Edges) == 0 {
		return
	}
	directDependencies := make(map[[2]int64]bool, len(graph.Edges))
	for _, edge := range graph.Edges {
		directDependencies[[2]int64{edge.PrerequisiteID, edge.DependentID}] = true
	}
	pending := make([]curriculumOrderCandidate, 0, 1+len(additionalSeeds))
	seen := make(map[string]bool)
	addSeed := func(nodes []CurriculumGraphNode) {
		nodes = append([]CurriculumGraphNode(nil), nodes...)
		key := curriculumNodeOrderKey(nodes)
		if seen[key] {
			return
		}
		seen[key] = true
		pending = append(pending, curriculumOrderCandidate{
			nodes: nodes,
			score: scoreCurriculumNodes(nodes, graph.Edges, previousOrder, movementWeights),
			key:   key,
		})
	}
	addSeed(graph.Nodes)
	for _, seed := range additionalSeeds {
		addSeed(seed)
	}
	exploredCandidates := make([]curriculumOrderCandidate, 0, curriculumOrderSearchLimit)
	sortCandidates := func() {
		sort.SliceStable(pending, func(i, j int) bool {
			if pending[i].score != pending[j].score {
				return pending[i].score.betterThan(pending[j].score)
			}
			return pending[i].key < pending[j].key
		})
	}
	for explored := 0; explored < budget && len(pending) > 0; explored++ {
		sortCandidates()
		current := pending[0]
		pending = pending[1:]
		exploredCandidates = append(exploredCandidates, current)
		if explored+1 == budget {
			break
		}
		for index := 0; index+1 < len(current.nodes); index++ {
			left, right := current.nodes[index].ID, current.nodes[index+1].ID
			if directDependencies[[2]int64{left, right}] {
				continue
			}
			nodes := append([]CurriculumGraphNode(nil), current.nodes...)
			nodes[index], nodes[index+1] = nodes[index+1], nodes[index]
			key := curriculumNodeOrderKey(nodes)
			if seen[key] {
				continue
			}
			seen[key] = true
			pending = append(pending, curriculumOrderCandidate{
				nodes: nodes,
				score: scoreCurriculumNodes(nodes, graph.Edges, previousOrder, movementWeights),
				key:   key,
			})
		}
		if len(pending) > curriculumOrderSearchLimit {
			sortCandidates()
			pending = pending[:curriculumOrderSearchLimit]
		}
	}
	graph.Nodes = preferredCurriculumOrder(exploredCandidates, len(graph.Edges)).nodes
}

func preferredCurriculumOrder(candidates []curriculumOrderCandidate, edgeCount int) curriculumOrderCandidate {
	bestCrossings := candidates[0].score.Crossings
	bestSpan := candidates[0].score.EdgeSpan
	for _, candidate := range candidates[1:] {
		if candidate.score.Crossings < bestCrossings {
			bestCrossings = candidate.score.Crossings
			bestSpan = candidate.score.EdgeSpan
		} else if candidate.score.Crossings == bestCrossings && candidate.score.EdgeSpan < bestSpan {
			bestSpan = candidate.score.EdgeSpan
		}
	}
	spanTolerance := max(1, edgeCount/8)
	best := candidates[0]
	found := false
	for _, candidate := range candidates {
		if candidate.score.Crossings != bestCrossings || candidate.score.EdgeSpan > bestSpan+spanTolerance {
			continue
		}
		if !found || cmp.Or(
			cmp.Compare(candidate.score.Movement, best.score.Movement),
			cmp.Compare(candidate.score.EdgeSpan, best.score.EdgeSpan),
			cmp.Compare(candidate.score.WeightedPosition, best.score.WeightedPosition),
			cmp.Compare(candidate.key, best.key),
		) < 0 {
			best = candidate
			found = true
		}
	}
	return best
}

func scoreCurriculumNodeOrder(graph *CurriculumGraphLayout, previousOrder map[int64]int) curriculumOrderScore {
	if graph == nil {
		return curriculumOrderScore{}
	}
	return scoreCurriculumNodes(graph.Nodes, graph.Edges, previousOrder, nil)
}

func scoreCurriculumNodes(
	nodes []CurriculumGraphNode,
	edges []CurriculumGraphEdge,
	previousOrder map[int64]int,
	movementWeights map[int64]int,
) curriculumOrderScore {
	score := curriculumOrderScore{}
	positions := make(map[int64]int, len(nodes))
	for index, node := range nodes {
		positions[node.ID] = index
		// Fixed point keeps tied totals independent of summation order.
		score.WeightedPosition += int64(index) * int64(math.Round(node.Priority*1e9))
		if previous, exists := previousOrder[node.ID]; exists {
			score.Movement += absoluteInt(index-previous) * curriculumMovementWeight(node.ID, movementWeights)
		}
	}
	type interval struct{ start, end int }
	intervals := make([]interval, 0, len(edges))
	for _, edge := range edges {
		start, ok := positions[edge.PrerequisiteID]
		end, exists := positions[edge.DependentID]
		if !ok || !exists {
			continue
		}
		score.EdgeSpan += end - start
		for _, other := range intervals {
			if intervalsInterleave(start, end, other.start, other.end) {
				score.Crossings++
			}
		}
		intervals = append(intervals, interval{start, end})
	}
	return score
}

func curriculumMovementWeight(id int64, weights map[int64]int) int {
	if weight := weights[id]; weight > 0 {
		return weight
	}
	return 1
}

func curriculumNodeOrderKey(nodes []CurriculumGraphNode) string {
	var key strings.Builder
	for index, node := range nodes {
		if index > 0 {
			key.WriteByte(',')
		}
		fmt.Fprintf(&key, "%d", node.ID)
	}
	return key.String()
}

func (score curriculumOrderScore) betterThan(other curriculumOrderScore) bool {
	if score.Crossings != other.Crossings {
		return score.Crossings < other.Crossings
	}
	if score.EdgeSpan != other.EdgeSpan {
		return score.EdgeSpan < other.EdgeSpan
	}
	if score.Movement != other.Movement {
		return score.Movement < other.Movement
	}
	return score.WeightedPosition < other.WeightedPosition
}

func intervalsInterleave(leftStart, leftEnd, rightStart, rightEnd int) bool {
	return leftStart < rightStart && rightStart < leftEnd && leftEnd < rightEnd ||
		rightStart < leftStart && leftStart < rightEnd && rightEnd < leftEnd
}

func absoluteInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

func topologicallyOrderCurriculum(graph *CurriculumGraphLayout, previousOrder map[int64]int) error {
	if graph == nil || len(graph.Nodes) < 2 {
		return nil
	}
	indexes := make(map[int64]int, len(graph.Nodes))
	indegree := make([]int, len(graph.Nodes))
	dependents := make([][]int, len(graph.Nodes))
	for i, node := range graph.Nodes {
		indexes[node.ID] = i
	}
	for _, edge := range graph.Edges {
		from, ok := indexes[edge.PrerequisiteID]
		to, exists := indexes[edge.DependentID]
		if !ok || !exists {
			continue
		}
		indegree[to]++
		dependents[from] = append(dependents[from], to)
	}
	var ready traversalQueue
	enqueue := func(i, position int) {
		node := graph.Nodes[i]
		previous, known := previousOrder[node.ID]
		heap.Push(&ready, traversalCandidate{node, strings.ToLower(node.Name), previous, known, position})
	}
	for i, count := range indegree {
		if count == 0 {
			enqueue(i, 0)
		}
	}
	ordered := make([]CurriculumGraphNode, 0, len(graph.Nodes))
	for len(ready) > 0 {
		node := heap.Pop(&ready).(traversalCandidate).node
		ordered = append(ordered, node)
		for _, next := range dependents[indexes[node.ID]] {
			indegree[next]--
			if indegree[next] == 0 {
				enqueue(next, len(ordered))
			}
		}
	}
	if len(ordered) != len(graph.Nodes) {
		return fmt.Errorf("%w: published curriculum", curriculum.ErrDependencyCycle)
	}
	graph.Nodes = ordered
	return nil
}

// A node becomes available exactly when its last prerequisite is placed.
// Its priority cannot change while it waits in the queue.
type traversalCandidate struct {
	node     CurriculumGraphNode
	name     string
	previous int
	known    bool
	readyAt  int
}
type traversalQueue []traversalCandidate

func (q traversalQueue) Len() int { return len(q) }
func (q traversalQueue) Less(i, j int) bool {
	a, b := q[i], q[j]
	if a.node.Priority != b.node.Priority {
		return a.node.Priority > b.node.Priority
	}
	if a.known != b.known {
		return a.known
	}
	if a.previous != b.previous {
		return a.previous < b.previous
	}
	if a.readyAt != b.readyAt {
		return a.readyAt > b.readyAt
	}
	if a.name != b.name {
		return a.name < b.name
	}
	return a.node.ID < b.node.ID
}
func (q traversalQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *traversalQueue) Push(x any)   { *q = append(*q, x.(traversalCandidate)) }
func (q *traversalQueue) Pop() any     { last := len(*q) - 1; x := (*q)[last]; *q = (*q)[:last]; return x }

// assignCurriculumGraphLanes aligns each chain vertically. Prefer the
// shortest continuation at a fork or merge, then reuse columns once
// the previous chain has ended with at least one row of separation.
func assignCurriculumGraphLanes(layout *CurriculumGraphLayout) {
	rows := make(map[int64]int, len(layout.Nodes))
	for i, node := range layout.Nodes {
		rows[node.ID] = i
	}
	// Keep the SVG drawing order stable even when dependencies arrived
	// in a different order. Equal spans prefer the earlier source.
	sort.SliceStable(layout.Edges, func(i, j int) bool {
		a, b := layout.Edges[i], layout.Edges[j]
		if a.PrerequisiteID != b.PrerequisiteID {
			return rows[a.PrerequisiteID] < rows[b.PrerequisiteID]
		}
		return rows[a.DependentID] < rows[b.DependentID]
	})
	bySpan := make([][]int, len(layout.Nodes))
	for _, edge := range layout.Edges {
		from, ok := rows[edge.PrerequisiteID]
		to, exists := rows[edge.DependentID]
		if ok && exists && to > from {
			bySpan[to-from] = append(bySpan[to-from], from)
		}
	}
	next := make([]int, len(layout.Nodes))
	continued := make([]bool, len(layout.Nodes))
	for span, starts := range bySpan {
		for _, from := range starts {
			to := from + span
			if next[from] == 0 && !continued[to] {
				next[from] = to
				continued[to] = true
			}
		}
	}
	var ends []int
	for row := range layout.Nodes {
		if continued[row] {
			continue
		}
		lane := 0
		for lane < len(ends) && ends[lane] >= row-1 {
			lane++
		}
		if lane == len(ends) {
			ends = append(ends, 0)
		}
		for i := row; ; i = next[i] {
			layout.Nodes[i].Lane = lane
			if next[i] == 0 {
				ends[lane] = i
				break
			}
		}
	}
	layout.LaneCount = len(ends)
}

// BuildProposalLayout uses the proposed dependencies for ordering. Removed
// edges remain visible as annotations and may point against that order.
func BuildProposalLayout(visible, working *curriculumgraph.CurriculumGraph, hints CurriculumGraphLayoutHints) (*CurriculumGraphLayout, error) {
	index := curriculumgraph.IndexCurriculumGraph(working)
	structural := &curriculumgraph.CurriculumGraph{Units: visible.Units}
	var removed []CurriculumGraphEdge
	for _, d := range visible.Dependencies {
		if index.HasDependency(d.UnitID, d.PrerequisiteID) {
			structural.Dependencies = append(structural.Dependencies, d)
		} else {
			removed = append(removed, CurriculumGraphEdge{PrerequisiteID: d.PrerequisiteID, DependentID: d.UnitID})
		}
	}
	layout, err := BuildCurriculumGraphLayoutWithHints(structural, hints)
	if err != nil {
		return nil, err
	}
	layout.Edges = append(layout.Edges, removed...)
	return layout, nil
}
