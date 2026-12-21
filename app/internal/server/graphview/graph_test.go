package graphview

import (
	"errors"
	"slices"
	"testing"
	"universal-curriculum/internal/domain/curriculum"
	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
	"universal-curriculum/internal/domain/curriculum/learning"
)

func TestCurriculumProposalOverviewShowsAffectedUnitsAndImmediateContext(t *testing.T) {
	graph := &curriculumgraph.CurriculumGraph{
		Units: []curriculumgraph.Unit{
			{ID: 1, Name: "Earlier"},
			{ID: 2, Name: "Prerequisite"},
			{ID: 3, Name: "Changed"},
			{ID: 4, Name: "Dependent"},
			{ID: 5, Name: "Later"},
			{ID: 6, Name: "Other changed"},
		},
		Dependencies: []curriculumgraph.UnitDependency{
			{PrerequisiteID: 1, UnitID: 2},
			{PrerequisiteID: 2, UnitID: 3},
			{PrerequisiteID: 3, UnitID: 4},
			{PrerequisiteID: 4, UnitID: 5},
		},
	}
	proposal := &curriculum.CurriculumProposal{Changes: []curriculum.CurriculumProposalChange{
		{Kind: "update_content", UnitID: 3},
		{Kind: "rename_unit", UnitID: 6},
	}}

	visible, focus, boundaries, err := CurriculumProposalNeighborhood(graph, proposal, nil)
	if err != nil {
		t.Fatal(err)
	}
	if focus != nil {
		t.Fatalf("overview focus = %#v, want nil", focus)
	}
	assertCurriculumUnitIDs(t, visible, []int64{2, 3, 4, 6})
	if len(boundaries) != 2 {
		t.Fatalf("overview boundaries = %#v, want the earlier and later context", boundaries)
	}
}

func TestFocusedProposalGraphOmitsDisconnectedChanges(t *testing.T) {
	graph := &curriculumgraph.CurriculumGraph{
		Units: []curriculumgraph.Unit{
			{ID: 1, Name: "Focus"},
			{ID: 2, Name: "Focus dependent"},
			{ID: 3, Name: "Affected prerequisite"},
			{ID: 4, Name: "Affected"},
			{ID: 5, Name: "Affected dependent"},
		},
		Dependencies: []curriculumgraph.UnitDependency{
			{PrerequisiteID: 1, UnitID: 2},
			{PrerequisiteID: 3, UnitID: 4},
			{PrerequisiteID: 4, UnitID: 5},
		},
	}
	proposal := &curriculum.CurriculumProposal{Changes: []curriculum.CurriculumProposalChange{{
		Kind: "update_content", UnitID: 4,
	}}}
	focusID := int64(1)

	visible, focus, _, err := CurriculumProposalNeighborhood(graph, proposal, &focusID)
	if err != nil {
		t.Fatal(err)
	}
	if focus == nil || focus.ID != focusID {
		t.Fatalf("focused unit = %#v", focus)
	}
	assertCurriculumUnitIDs(t, visible, []int64{1, 2})
}

func TestProposalAffectedUnitsIncludeDependencyAndRecognitionMembers(t *testing.T) {
	prerequisiteID := int64(2)
	proposal := &curriculum.CurriculumProposal{Changes: []curriculum.CurriculumProposalChange{
		{Kind: "add_dependency", UnitID: 3, PrerequisiteID: &prerequisiteID},
		{Kind: "recognition", Recognition: &curriculum.Recognition{
			Sources: []curriculumgraph.Unit{{ID: 4}, {ID: 5}},
			Targets: []curriculumgraph.Unit{{ID: 6}, {ID: 7}},
		}},
	}}

	ids := proposalAffectedUnitIDs(proposal)
	for _, id := range []int64{2, 3, 4, 5, 6, 7} {
		if !ids[id] {
			t.Errorf("unit %d is not marked as affected", id)
		}
	}
}

func assertCurriculumUnitIDs(t *testing.T, graph *curriculumgraph.CurriculumGraph, want []int64) {
	t.Helper()
	got := make([]int64, 0, len(graph.Units))
	for _, unit := range graph.Units {
		got = append(got, unit.ID)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("visible unit IDs = %v, want %v", got, want)
	}
}

func TestBuildCurriculumGraphLayoutOrdersDependenciesFirst(t *testing.T) {
	graph := &curriculumgraph.CurriculumGraph{
		Units: []curriculumgraph.Unit{
			{ID: 3, Name: "Calculus"},
			{ID: 1, Name: "Foundations"},
			{ID: 4, Name: "Probability"},
			{ID: 2, Name: "Algebra"},
		},
		Dependencies: []curriculumgraph.UnitDependency{
			{UnitID: 2, PrerequisiteID: 1},
			{UnitID: 3, PrerequisiteID: 2},
			{UnitID: 4, PrerequisiteID: 1},
		},
	}
	layout, err := BuildCurriculumGraphLayout(graph)
	if err != nil {
		t.Fatal(err)
	}
	positions := make(map[int64]int)
	for index, node := range layout.Nodes {
		positions[node.ID] = index
	}
	for _, edge := range layout.Edges {
		if positions[edge.PrerequisiteID] >= positions[edge.DependentID] {
			t.Fatalf("dependency is not before dependent: %#v", edge)
		}
	}
	if layout.LaneCount < 1 {
		t.Fatalf("expected graph lanes, got %d", layout.LaneCount)
	}
}

func TestBuildCurriculumGraphLayoutKeepsConnectedBranchesTogether(t *testing.T) {
	graph := &curriculumgraph.CurriculumGraph{
		Units: []curriculumgraph.Unit{
			{ID: 1, Name: "Alpha root"},
			{ID: 2, Name: "Zebra child"},
			{ID: 3, Name: "Zebra grandchild"},
			{ID: 4, Name: "Beta unrelated root"},
		},
		Dependencies: []curriculumgraph.UnitDependency{
			{UnitID: 2, PrerequisiteID: 1},
			{UnitID: 3, PrerequisiteID: 2},
		},
	}

	layout, err := BuildCurriculumGraphLayout(graph)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]int64, 0, len(layout.Nodes))
	for _, node := range layout.Nodes {
		got = append(got, node.ID)
	}
	want := []int64{1, 2, 3, 4}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("node order = %v, want %v", got, want)
		}
	}
}

func TestBuildCurriculumGraphLayoutUsesPreviousOrderAsAStartingPoint(t *testing.T) {
	graph := &curriculumgraph.CurriculumGraph{
		Units: []curriculumgraph.Unit{
			{ID: 1, Name: "Root"},
			{ID: 2, Name: "Alpha child"},
			{ID: 3, Name: "Beta child"},
		},
		Dependencies: []curriculumgraph.UnitDependency{
			{UnitID: 2, PrerequisiteID: 1},
			{UnitID: 3, PrerequisiteID: 1},
		},
	}

	layout, err := BuildCurriculumGraphLayoutWithHints(graph, CurriculumGraphLayoutHints{
		Order: map[int64]int{1: 0, 3: 1, 2: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := []int64{layout.Nodes[0].ID, layout.Nodes[1].ID, layout.Nodes[2].ID}
	want := []int64{1, 3, 2}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("node order = %v, want %v", got, want)
		}
	}
}

func TestPreferredCurriculumOrderPreservesContinuityWithinQualityBand(t *testing.T) {
	nodes := []CurriculumGraphNode{{Unit: curriculumgraph.Unit{ID: 1}}}
	candidates := []curriculumOrderCandidate{
		{nodes: nodes, score: curriculumOrderScore{Crossings: 0, EdgeSpan: 10, Movement: 20}, key: "structural"},
		{nodes: nodes, score: curriculumOrderScore{Crossings: 0, EdgeSpan: 11, Movement: 2}, key: "continuous"},
		{nodes: nodes, score: curriculumOrderScore{Crossings: 1, EdgeSpan: 5, Movement: 0}, key: "crossing"},
	}

	preferred := preferredCurriculumOrder(candidates, 8)

	if preferred.key != "continuous" {
		t.Fatalf("preferred order = %q, want continuity inside the structural tolerance", preferred.key)
	}
}

func TestPreferredCurriculumOrderRejectsMovementOutsideQualityBand(t *testing.T) {
	nodes := []CurriculumGraphNode{{Unit: curriculumgraph.Unit{ID: 1}}}
	candidates := []curriculumOrderCandidate{
		{nodes: nodes, score: curriculumOrderScore{Crossings: 0, EdgeSpan: 10, Movement: 20}, key: "structural"},
		{nodes: nodes, score: curriculumOrderScore{Crossings: 0, EdgeSpan: 12, Movement: 0}, key: "continuous"},
	}

	preferred := preferredCurriculumOrder(candidates, 8)

	if preferred.key != "structural" {
		t.Fatalf("preferred order = %q, want the structurally better order", preferred.key)
	}
}

func TestCurriculumGraphMovementWeightsIncludeImmediateNeighbors(t *testing.T) {
	anchorID := int64(2)
	graph := &CurriculumGraphLayout{
		Nodes: []CurriculumGraphNode{
			{Unit: curriculumgraph.Unit{ID: 1}},
			{Unit: curriculumgraph.Unit{ID: 2}},
			{Unit: curriculumgraph.Unit{ID: 3}},
			{Unit: curriculumgraph.Unit{ID: 4}},
		},
		Edges: []CurriculumGraphEdge{
			{PrerequisiteID: 1, DependentID: 2},
			{PrerequisiteID: 2, DependentID: 3},
		},
	}

	weights := curriculumGraphMovementWeights(graph, &anchorID)

	if weights[2] != 4 || weights[1] != 2 || weights[3] != 2 || curriculumMovementWeight(4, weights) != 1 {
		t.Fatalf("movement weights = %#v, want anchor 4, neighbors 2 and other units 1", weights)
	}
}

func TestBuildCurriculumGraphLayoutImprovesCrossingPreviousOrder(t *testing.T) {
	graph := &curriculumgraph.CurriculumGraph{
		Units: []curriculumgraph.Unit{
			{ID: 1, Name: "First root"},
			{ID: 2, Name: "Second root"},
			{ID: 3, Name: "First result"},
			{ID: 4, Name: "Second result"},
		},
		Dependencies: []curriculumgraph.UnitDependency{
			{UnitID: 3, PrerequisiteID: 1},
			{UnitID: 4, PrerequisiteID: 2},
		},
	}
	hints := CurriculumGraphLayoutHints{
		Order: map[int64]int{1: 0, 2: 1, 3: 2, 4: 3},
	}

	layout, err := BuildCurriculumGraphLayoutWithHints(graph, hints)
	if err != nil {
		t.Fatal(err)
	}
	score := scoreCurriculumNodeOrder(layout, hints.Order)
	if score.Crossings != 0 {
		t.Fatalf("avoidable crossings = %d, layout = %#v", score.Crossings, layout.Nodes)
	}
	positions := make(map[int64]int, len(layout.Nodes))
	for index, node := range layout.Nodes {
		positions[node.ID] = index
	}
	for _, edge := range layout.Edges {
		if positions[edge.PrerequisiteID] >= positions[edge.DependentID] {
			t.Fatalf("optimized order violated dependency %#v", edge)
		}
	}
}

func TestLayeredGraphKeepsChainColumnsClear(t *testing.T) {
	for _, n := range []int64{30, 60, 61, 250} {
		layout, err := BuildCurriculumGraphLayout(layeredGraph(n))
		if err != nil {
			t.Fatal(err)
		}
		assertClearChainColumns(t, layout)
	}
}

func TestBuildCurriculumGraphLayoutOptimizesDenseNeighborhood(t *testing.T) {
	graph := &curriculumgraph.CurriculumGraph{
		Units: []curriculumgraph.Unit{
			{ID: 1, Name: "Mathematical reasoning"},
			{ID: 2, Name: "Algebraic foundations"},
			{ID: 3, Name: "Propositional logic"},
			{ID: 4, Name: "Functions and relations"},
			{ID: 5, Name: "Discrete structures"},
			{ID: 13, Name: "Bash"},
			{ID: 15, Name: "Operating systems"},
			{ID: 27, Name: "Continuous delivery"},
		},
		Dependencies: []curriculumgraph.UnitDependency{
			{UnitID: 2, PrerequisiteID: 1},
			{UnitID: 13, PrerequisiteID: 1},
			{UnitID: 3, PrerequisiteID: 1},
			{UnitID: 5, PrerequisiteID: 2},
			{UnitID: 4, PrerequisiteID: 2},
			{UnitID: 27, PrerequisiteID: 13},
			{UnitID: 15, PrerequisiteID: 13},
			{UnitID: 5, PrerequisiteID: 13},
			{UnitID: 5, PrerequisiteID: 3},
			{UnitID: 4, PrerequisiteID: 3},
		},
	}

	hints := CurriculumGraphLayoutHints{
		Order: map[int64]int{1: 0, 2: 1, 13: 2, 27: 3, 15: 4, 3: 5, 5: 6, 4: 7},
	}
	layout, err := BuildCurriculumGraphLayoutWithHints(graph, hints)
	if err != nil {
		t.Fatal(err)
	}
	score := scoreCurriculumNodeOrder(layout, hints.Order)
	if score.Crossings > 5 || score.EdgeSpan > 27 {
		t.Fatalf("dense layout score = %#v, nodes = %#v", score, layout.Nodes)
	}
	assertClearChainColumns(t, layout)

	repeated, err := BuildCurriculumGraphLayoutWithHints(graph, hints)
	if err != nil {
		t.Fatal(err)
	}
	for index := range layout.Nodes {
		if layout.Nodes[index].ID != repeated.Nodes[index].ID ||
			layout.Nodes[index].Lane != repeated.Nodes[index].Lane {
			t.Fatalf("layout is not deterministic: first=%#v repeated=%#v", layout.Nodes, repeated.Nodes)
		}
	}
}

func TestBuildCurriculumGraphLayoutRejectsCycles(t *testing.T) {
	graph := &curriculumgraph.CurriculumGraph{
		Units: []curriculumgraph.Unit{{ID: 1, Name: "One"}, {ID: 2, Name: "Two"}},
		Dependencies: []curriculumgraph.UnitDependency{
			{UnitID: 2, PrerequisiteID: 1},
			{UnitID: 1, PrerequisiteID: 2},
		},
	}
	if _, err := BuildCurriculumGraphLayout(graph); !errors.Is(err, curriculum.ErrDependencyCycle) {
		t.Fatalf("cycle returned %v", err)
	}
}

func TestBuildCurriculumGraphLayoutAlignsStraightDescendants(t *testing.T) {
	graph := &curriculumgraph.CurriculumGraph{
		Units: []curriculumgraph.Unit{
			{ID: 5, Name: "Foundations of Logic"},
			{ID: 6, Name: "Set Theory"},
			{ID: 7, Name: "Functions and Relations"},
			{ID: 8, Name: "Linear Algebra"},
			{ID: 9, Name: "Limits"},
			{ID: 10, Name: "Differential Calculus"},
			{ID: 11, Name: "Probability Basics"},
			{ID: 12, Name: "Introduction to Programming"},
		},
		Dependencies: []curriculumgraph.UnitDependency{
			{UnitID: 12, PrerequisiteID: 5},
			{UnitID: 6, PrerequisiteID: 5},
			{UnitID: 7, PrerequisiteID: 6},
			{UnitID: 11, PrerequisiteID: 6},
			{UnitID: 9, PrerequisiteID: 7},
			{UnitID: 8, PrerequisiteID: 7},
			{UnitID: 10, PrerequisiteID: 9},
		},
	}

	layout, err := BuildCurriculumGraphLayout(graph)
	if err != nil {
		t.Fatal(err)
	}
	assertClearChainColumns(t, layout)
	lanes := make(map[int64]int, len(layout.Nodes))
	for _, node := range layout.Nodes {
		lanes[node.ID] = node.Lane
	}
	if lanes[9] != lanes[10] {
		t.Fatalf("straight descendants were split across lanes: Limits=%d Differential Calculus=%d", lanes[9], lanes[10])
	}
}

// Consecutive units in the same column can only be a continuation
// of one chain. An unrelated chain needs at least one intervening row.
func assertClearChainColumns(t *testing.T, layout *CurriculumGraphLayout) {
	t.Helper()
	links := make(map[[2]int64]bool)
	for _, edge := range layout.Edges {
		links[[2]int64{edge.PrerequisiteID, edge.DependentID}] = true
	}
	for i, node := range layout.Nodes {
		if node.Lane < 0 || node.Lane >= layout.LaneCount {
			t.Fatalf("invalid column %d for %d", node.Lane, node.ID)
		}
		if i > 0 {
			prev := layout.Nodes[i-1]
			if prev.Lane == node.Lane && !links[[2]int64{prev.ID, node.ID}] {
				t.Fatalf("unrelated neighbours %d and %d aligned", prev.ID, node.ID)
			}
		}
	}
}

func TestFlowSeparatesOverlappingChainsAndReusesColumns(t *testing.T) {
	layout := &CurriculumGraphLayout{}
	for i := int64(1); i <= 7; i++ {
		layout.Nodes = append(layout.Nodes, CurriculumGraphNode{Unit: curriculumgraph.Unit{ID: i}})
	}
	layout.Edges = []CurriculumGraphEdge{
		{PrerequisiteID: 1, DependentID: 5},
		{PrerequisiteID: 1, DependentID: 3},
		{PrerequisiteID: 2, DependentID: 4},
		{PrerequisiteID: 5, DependentID: 6},
	}
	assignCurriculumGraphLanes(layout)
	n := layout.Nodes
	if n[0].Lane != n[2].Lane || n[1].Lane != n[3].Lane || n[0].Lane == n[1].Lane {
		t.Fatalf("overlapping chains: %+v", n)
	}
	if layout.LaneCount != 2 || n[4].Lane != n[5].Lane {
		t.Fatalf("columns not reused: %+v", n)
	}
}

func TestCurriculumNeighborhood(t *testing.T) {
	graph := &curriculumgraph.CurriculumGraph{
		Units: []curriculumgraph.Unit{
			{ID: 1, Name: "Foundations"},
			{ID: 2, Name: "Algebra"},
			{ID: 3, Name: "Calculus"},
			{ID: 4, Name: "Geometry"},
		},
		Dependencies: []curriculumgraph.UnitDependency{
			{UnitID: 2, PrerequisiteID: 1},
			{UnitID: 3, PrerequisiteID: 2},
		},
	}

	entries, focus, boundaries, err := CurriculumNeighborhood(graph, nil)
	if err != nil {
		t.Fatal(err)
	}
	if focus != nil || len(entries.Units) != 2 || entries.Units[0].ID != 1 || entries.Units[1].ID != 4 {
		t.Fatalf("unexpected entry points: focus=%#v graph=%#v", focus, entries)
	}
	if len(boundaries) != 1 || boundaries[0].UnitID != 1 || boundaries[0].Direction != "dependents" {
		t.Fatalf("unexpected entry boundaries: %#v", boundaries)
	}

	algebraID := int64(2)
	neighborhood, focus, boundaries, err := CurriculumNeighborhood(graph, &algebraID)
	if err != nil {
		t.Fatal(err)
	}
	if focus == nil || focus.ID != algebraID {
		t.Fatalf("focus = %#v", focus)
	}
	if len(neighborhood.Units) != 3 || len(neighborhood.Dependencies) != 2 {
		t.Fatalf("unexpected algebra neighborhood: %#v", neighborhood)
	}
	if len(boundaries) != 0 {
		t.Fatalf("unexpected algebra boundaries: %#v", boundaries)
	}

	missingID := int64(99)
	if _, _, _, err := CurriculumNeighborhood(graph, &missingID); !errors.Is(err, ErrCurriculumUnitNotFound) {
		t.Fatalf("missing unit returned %v", err)
	}
}

func TestCurriculumNeighborhoodTruncatesWideBranches(t *testing.T) {
	graph := &curriculumgraph.CurriculumGraph{Units: []curriculumgraph.Unit{{ID: 1, Name: "Focus"}}}
	for id := int64(2); id <= 8; id++ {
		graph.Units = append(graph.Units, curriculumgraph.Unit{ID: id, Name: "Dependent"})
		graph.Dependencies = append(graph.Dependencies, curriculumgraph.UnitDependency{
			UnitID: id, PrerequisiteID: 1,
		})
	}

	focusID := int64(1)
	neighborhood, _, boundaries, err := CurriculumNeighborhood(graph, &focusID)
	if err != nil {
		t.Fatal(err)
	}
	if len(neighborhood.Units) != 1+curriculumDirectNeighborLimit {
		t.Fatalf("visible units = %d", len(neighborhood.Units))
	}
	if len(boundaries) != 1 || boundaries[0].UnitID != focusID ||
		boundaries[0].Direction != "dependents" || boundaries[0].Count != 3 {
		t.Fatalf("unexpected truncation boundary: %#v", boundaries)
	}
}

func TestCurriculumNeighborhoodIncludesForwardCoPrerequisitesButNotUpstreamSiblings(t *testing.T) {
	graph := &curriculumgraph.CurriculumGraph{
		Units: []curriculumgraph.Unit{
			{ID: 1, Name: "Shared foundation"},
			{ID: 2, Name: "Focus"},
			{ID: 3, Name: "Upstream sibling"},
			{ID: 4, Name: "Other requirement"},
			{ID: 5, Name: "Immediate next unit"},
			{ID: 6, Name: "Later unit"},
		},
		Dependencies: []curriculumgraph.UnitDependency{
			{UnitID: 2, PrerequisiteID: 1},
			{UnitID: 3, PrerequisiteID: 1},
			{UnitID: 5, PrerequisiteID: 2},
			{UnitID: 5, PrerequisiteID: 4},
			{UnitID: 6, PrerequisiteID: 5},
		},
	}

	focusID := int64(2)
	neighborhood, _, _, err := CurriculumNeighborhood(graph, &focusID)
	if err != nil {
		t.Fatal(err)
	}
	visible := make(map[int64]bool)
	for _, unit := range neighborhood.Units {
		visible[unit.ID] = true
	}
	for _, expected := range []int64{1, 2, 4, 5, 6} {
		if !visible[expected] {
			t.Fatalf("expected unit %d in neighborhood: %#v", expected, neighborhood.Units)
		}
	}
	if visible[3] {
		t.Fatalf("upstream sibling leaked into neighborhood: %#v", neighborhood.Units)
	}

}

func TestCurriculumNeighborhoodUsesOneUpstreamAndTwoDownstreamLevels(t *testing.T) {
	graph := &curriculumgraph.CurriculumGraph{
		Units: []curriculumgraph.Unit{
			{ID: 1, Name: "Third upstream"},
			{ID: 2, Name: "Second upstream"},
			{ID: 3, Name: "First upstream"},
			{ID: 4, Name: "Focus"},
			{ID: 5, Name: "First downstream"},
			{ID: 6, Name: "Second downstream"},
			{ID: 7, Name: "Third downstream"},
			{ID: 8, Name: "Fourth downstream"},
		},
	}
	for id := int64(2); id <= 8; id++ {
		graph.Dependencies = append(graph.Dependencies, curriculumgraph.UnitDependency{
			UnitID: id, PrerequisiteID: id - 1,
		})
	}

	focusID := int64(4)
	neighborhood, _, boundaries, err := CurriculumNeighborhood(graph, &focusID)
	if err != nil {
		t.Fatal(err)
	}
	visible := make(map[int64]bool)
	for _, unit := range neighborhood.Units {
		visible[unit.ID] = true
	}
	for _, expected := range []int64{3, 4, 5, 6} {
		if !visible[expected] {
			t.Fatalf("expected unit %d in neighborhood: %#v", expected, neighborhood.Units)
		}
	}
	if visible[1] || visible[2] || visible[7] || visible[8] {
		t.Fatalf("neighborhood exceeded its directional horizon: %#v", neighborhood.Units)
	}
	if len(boundaries) != 2 {
		t.Fatalf("expected boundaries at both horizons, got %#v", boundaries)
	}
}

func TestProposalContextPrioritizesBridgesAndSharedNeighbours(t *testing.T) {
	g := &curriculumgraph.CurriculumGraph{}
	for id := int64(1); id <= 42; id++ {
		g.Units = append(g.Units, curriculumgraph.Unit{ID: id})
		if id > 2 {
			g.Dependencies = append(g.Dependencies, curriculumgraph.UnitDependency{PrerequisiteID: 1, UnitID: id})
		}
	}
	g.Dependencies = append(g.Dependencies, curriculumgraph.UnitDependency{PrerequisiteID: 42, UnitID: 2}, curriculumgraph.UnitDependency{PrerequisiteID: 2, UnitID: 41})
	p := &curriculum.CurriculumProposal{Changes: []curriculum.CurriculumProposalChange{{UnitID: 1}, {UnitID: 2}}}
	visible, _, bounds, err := CurriculumProposalNeighborhood(g, p, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{1, 2, 41, 42} {
		if visible.Unit(id) == nil {
			t.Fatalf("missing unit %d", id)
		}
	}
	if len(visible.Units) != 4 || len(bounds) != 1 || bounds[0].Count != len(g.Units)-len(visible.Units) {
		t.Fatalf("unexpected context size %d, boundaries %v", len(visible.Units), bounds)
	}
	focus := int64(1)
	p.Changes = append(p.Changes, curriculum.CurriculumProposalChange{UnitID: 42})
	local, _, _, err := CurriculumProposalNeighborhood(g, p, &focus)
	if err != nil || local.Unit(42) == nil {
		t.Fatalf("focused graph omitted a changed direct neighbour: %v", err)
	}

}

func TestProposalOverviewKeepsContextOnlyForIsolatedChanges(t *testing.T) {
	g := &curriculumgraph.CurriculumGraph{}
	for id := int64(1); id <= 9; id++ {
		g.Units = append(g.Units, curriculumgraph.Unit{ID: id})
	}
	for _, edge := range [][2]int64{{1, 2}, {2, 3}, {3, 4}, {5, 7}, {6, 7}, {7, 8}, {7, 9}} {
		g.Dependencies = append(g.Dependencies, curriculumgraph.UnitDependency{PrerequisiteID: edge[0], UnitID: edge[1]})
	}
	p := &curriculum.CurriculumProposal{Changes: []curriculum.CurriculumProposalChange{{UnitID: 2}, {UnitID: 3}, {UnitID: 7}}}
	visible, _, bounds, err := CurriculumProposalNeighborhood(g, p, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertCurriculumUnitIDs(t, visible, []int64{2, 3, 5, 7, 8})
	if len(bounds) != 4 {
		t.Fatalf("expected hidden relationships on both clusters: %v", bounds)
	}
}

func TestDenseLayoutSeparatesIndependentChains(t *testing.T) {
	graph := &curriculumgraph.CurriculumGraph{}
	hints := CurriculumGraphLayoutHints{Order: make(map[int64]int)}
	// Historical positions alternate between two independent chains.
	for id := int64(1); id <= 130; id++ {
		graph.Units = append(graph.Units, curriculumgraph.Unit{ID: id})
		hints.Order[id] = int(id)
		if id > 2 {
			graph.Dependencies = append(graph.Dependencies, curriculumgraph.UnitDependency{PrerequisiteID: id - 2, UnitID: id})
		}
	}
	layout, err := BuildCurriculumGraphLayoutWithHints(graph, hints)
	if err != nil {
		t.Fatal(err)
	}
	if len(layout.Nodes) != len(graph.Units) {
		t.Fatalf("got %d units, want %d", len(layout.Nodes), len(graph.Units))
	}
	for i, node := range layout.Nodes {
		if node.ID > 2 && (i == 0 || layout.Nodes[i-1].ID != node.ID-2) {
			t.Fatalf("unit %d should immediately follow its prerequisite", node.ID)
		}
	}
}

func TestLayoutPrefersHigherPriorityUnitsWithinDependencyConstraints(t *testing.T) {
	graph := &curriculumgraph.CurriculumGraph{Units: []curriculumgraph.Unit{{ID: 1, Name: "A"}, {ID: 2, Name: "B"}, {ID: 3, Name: "C"}}}
	hints := CurriculumGraphLayoutHints{Priorities: map[int64]float64{1: .2, 2: .9, 3: .9}, Order: map[int64]int{1: 0, 3: 1, 2: 2}}
	check := func(want []int64) {
		t.Helper()
		layout, err := BuildCurriculumGraphLayoutWithHints(graph, hints)
		if err != nil {
			t.Fatal(err)
		}
		var got []int64
		for _, n := range layout.Nodes {
			got = append(got, n.ID)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
	check([]int64{3, 2, 1})
	hints.Order = nil
	graph.Dependencies = []curriculumgraph.UnitDependency{{PrerequisiteID: 3, UnitID: 1}, {PrerequisiteID: 3, UnitID: 2}}
	check([]int64{3, 2, 1})
}

func TestSimplifyLearningGraphPreservesBranchesAndDeclaredPrerequisites(t *testing.T) {
	edges := []curriculumgraph.UnitDependency{
		{PrerequisiteID: 1, UnitID: 2},
		{PrerequisiteID: 1, UnitID: 3},
		{PrerequisiteID: 2, UnitID: 4},
		{PrerequisiteID: 3, UnitID: 4},
		{PrerequisiteID: 4, UnitID: 5},
		{PrerequisiteID: 6, UnitID: 5},
		{PrerequisiteID: 1, UnitID: 4},
		{PrerequisiteID: 1, UnitID: 5},
		{PrerequisiteID: 3, UnitID: 5},
	}
	graph := &curriculumgraph.CurriculumGraph{
		Units:        []curriculumgraph.Unit{{ID: 5}, {ID: 4}, {ID: 6}, {ID: 1}, {ID: 3}, {ID: 2}},
		Dependencies: slices.Clone(edges),
	}
	view := SimplifyLearningGraph(graph)
	if !slices.Equal(view.Dependencies, edges[:6]) || len(view.Units) != len(graph.Units) {
		t.Fatalf("unexpected reduced graph: %+v", view)
	}
	path := learning.CurriculumPathFromIndex(curriculumgraph.IndexCurriculumGraph(graph), []int64{4})
	reduced := ReducedPath(path, curriculumgraph.IndexCurriculumGraph(view))
	if len(reduced.Units) != 4 || !slices.Equal(reduced.Dependencies, edges[:4]) || !path.HasDependency(4, 1) {
		t.Fatalf("cached reduction leaked unrelated units or changed the path: %+v", reduced)
	}
	targets, _ := LearningTargetGraph(path, map[int64]bool{1: true, 4: true})
	if !SimplifyLearningGraph(targets).HasDependency(4, 1) {
		t.Fatal("targets-only view lost the only visible route")
	}
	if !slices.Equal(graph.Dependencies, edges) {
		t.Fatal("simplifying the view changed declared prerequisites")
	}
}

func TestLearningNeighborhoodSharesOneBudgetAcrossDepths(t *testing.T) {
	graph := &curriculumgraph.CurriculumGraph{
		Units: []curriculumgraph.Unit{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}, {ID: 5}, {ID: 6}, {ID: 7}},
		Dependencies: []curriculumgraph.UnitDependency{
			{PrerequisiteID: 1, UnitID: 2}, {PrerequisiteID: 2, UnitID: 3},
			{PrerequisiteID: 3, UnitID: 4}, {PrerequisiteID: 3, UnitID: 5},
			{PrerequisiteID: 4, UnitID: 6}, {PrerequisiteID: 7, UnitID: 4},
		},
	}
	options := DefaultNeighborhood()
	options.Priorities = map[int64]float64{1: 1.2, 2: 2, 4: 1.8, 5: 1, 6: 2.1, 7: 2.5}
	// 2 and 4 open both branches. Distant 6 and shared requirement 7
	// outrank direct 5, but distance makes 1 less relevant than 5.
	for _, order := range [][]int64{{3, 2, 4, 6, 7, 5, 1}, {3, 2, 4, 5, 1, 6, 7}} {
		for size := 1; size <= len(order); size++ {
			options.MaxVisible = size
			view, _, _, err := options.Select(curriculumgraph.IndexCurriculumGraph(graph), 3)
			if err != nil {
				t.Fatal(err)
			}
			if len(view.Units) != size {
				t.Fatalf("budget %d: %+v", size, view.Units)
			}
			for _, id := range order[:size] {
				if view.Unit(id) == nil {
					t.Fatalf("budget %d: missing %d in %+v", size, id, view.Units)
				}
			}
		}
		options.Priorities = nil
	}
}

func TestLearningNeighborhoodPrefersSpecificSharedConnections(t *testing.T) {
	// 1 shares a broad prerequisite with 6 and 7, a specific one with 8,
	// and both a prerequisite and a dependent with 9.
	graph := &curriculumgraph.CurriculumGraph{
		Units: []curriculumgraph.Unit{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}, {ID: 5}, {ID: 6}, {ID: 7}, {ID: 8}, {ID: 9}},
		Dependencies: []curriculumgraph.UnitDependency{
			{PrerequisiteID: 2, UnitID: 1}, {PrerequisiteID: 2, UnitID: 6}, {PrerequisiteID: 2, UnitID: 7},
			{PrerequisiteID: 3, UnitID: 1}, {PrerequisiteID: 3, UnitID: 8},
			{PrerequisiteID: 4, UnitID: 1}, {PrerequisiteID: 4, UnitID: 9},
			{PrerequisiteID: 1, UnitID: 5}, {PrerequisiteID: 9, UnitID: 5},
		},
	}
	options := DefaultNeighborhood()
	for _, size := range []int{6, 7} {
		options.MaxVisible = size
		view, _, _, err := options.Select(curriculumgraph.IndexCurriculumGraph(graph), 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(view.Units) != size || view.Unit(9) == nil || (view.Unit(8) != nil) != (size == 7) || view.Unit(6) != nil || view.Unit(7) != nil {
			t.Fatalf("budget %d: unexpected shared connections %+v", size, view.Units)
		}
	}
	options.SharedConnections = false
	view, _, boundaries, err := options.Select(curriculumgraph.IndexCurriculumGraph(graph), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Units) != 5 || view.Unit(9) != nil || len(boundaries) == 0 {
		t.Fatalf("expected only ancestors and descendants: %+v", view.Units)
	}
}
