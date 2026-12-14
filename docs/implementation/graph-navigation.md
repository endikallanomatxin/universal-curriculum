# Graph navigation

The graph is rendered from a server-selected local neighbourhood rather than
loading every curriculum unit into the client. Selecting a unit requests a new
neighbourhood through HTMX and replaces the workspace while preserving normal
links as a non-JavaScript fallback.

Layout hints from small graphs are sent with navigation
requests. The server uses the previous order and lanes as starting hints for
the next layout, and stable view-transition names let shared nodes move between
their old and new positions.

## Layout optimization

A priority queue orders available units by previous position, most recent
prerequisite, name and ID. Only a view with previous positions and an active
search needs a second, canonical topological order. Removed dependencies
participate in neighbourhood selection and are drawn as annotations after
layout, so reversing a dependency does not introduce a structural cycle.

Adjacent independent units may swap within a shared budget of up to 128
expanded states. The budget decreases with the number of nodes copied and
the number of edge interval comparisons. Large or dense views use the
initial topological order directly. Lane assignment sweeps rows in order,
tracking occupied intervals and the last node on each lane to prevent a
new straight segment from passing through an existing node.

Candidates first establish the minimum crossing count and edge span. Orders
with that crossing count and an edge span within a small deterministic quality
band remain eligible; continuity chooses among them. This means:

1. avoidable crossings are never preserved for continuity;
2. a clearly shorter graph wins over historical positioning; and
3. nearly equivalent arrangements minimize movement from the previous view.

Structural clarity therefore wins over preserving a poor historical layout,
while equivalent arrangements retain continuity. The fixed budget is
intentionally sized for the small neighbourhoods rendered by the application
rather than the complete curriculum.

When navigation has a focused unit, continuity is anchored around it. Movement
of that unit has weight four, movement of its immediate prerequisites and
dependents has weight two, and every other persistent unit has weight one.
Newly visible units have no previous position to preserve. These weights only
break ties inside the existing structural quality bands, so an anchor cannot
justify extra crossings, width or excessive bends.

The optimized order is then handed to the lane allocator to produce three
cheap candidates: one from a fresh state, one seeded by previous lanes and a
hybrid that keeps the fresh routing while moving persistent nodes towards a
previous lane only when that lane is clear at their row. Minimum width is
mandatory, bend distance has a small quality band, and movement breaks the
remaining tie. Ordering and routing deliberately remain separate, preserving
breathing room without allowing stale lane hints to dictate the result.

The browser groups dependencies into short shared trunks when at least two
edges with more than two intervening units share a source or target. Each edge
remains an independent SVG path for highlighting and proposal styling.

All graphs use the same obstacle routing. Each base Bézier segment moves
monotonically between its endpoints. The renderer looks only at intervening
node rows and solves for the curve's horizontal position above and below each
potential obstacle. If that range intersects a node's clearance area, it adds
a waypoint beside the node centre with room for the curve to round the
obstacle. Bézier segments connect the waypoints with a continuous tangent
that can lean in the direction of travel. Arrowheads retain a vertical
arrival. The first segment is trimmed at the source circle's rim and the
paths are built in one batch beneath the node circles.

On the initial draw, graphs with at most 80 nodes and 160 edges can swap two
adjacent node lanes. The renderer samples its Bézier curves numerically and
counts changes in their relative horizontal order. It evaluates up to eight
pairs, prioritizing lanes whose edges contribute most to the crossings. An
exchange must remove at least two estimated crossings and at least three
percent of the original score. Unit rows and lane membership are preserved,
and resizing retains the selected lane order.

Graphs with more than 40 nodes or 64 edges skip per-row view transitions and
navigate using the server's deterministic layout without sending previous
positions in the URL.

Learn and Curriculum Modification render the same `curriculum-graph` and
`unit-navigation-search` templates. Server view models prepare consumer-specific
navigation and content URLs, current state and optional path targets; the
shared templates own the SVG markers, node and edge contract consumed by
`curriculum_graph.js`. The node body navigates to a new neighbourhood. Its
document action opens the unit content as a separate, explicit intent; one
interaction must not imply the other.

Navigation preserves the current workspace tools. When the content viewer is
closed, selecting another node only changes the focused neighbourhood. When
the viewer is already open, the same navigation keeps it open and synchronizes
its content with the newly focused unit. The shared server-side URL builder
applies this rule to graph nodes and search results without mobile-specific
client logic.

Edges that continue beyond the visible neighbourhood are represented by
boundary arrows. Incoming boundaries connect to the left of a node and outgoing
boundaries connect to its right; their labels report how many adjacent units
are omitted.

## Search and neighbourhood scope

Learn and Curriculum Modification expose a client-filtered unit search above
the graph. Results are ordinary HTMX-enhanced links: selecting one updates the
URL, focuses that unit and loads its local neighbourhood without opening its
content.
Search within a personal path is limited to units in that path; curriculum
editing searches the proposal's resulting curriculum.

The current focused neighbourhood includes one prerequisite level and two
dependent levels, with at most four neighbors selected at each traversal step.
Immediate co-prerequisites of direct dependents are included when there are no
more than three. Boundary arrows expose omitted relationships without loading
the missing nodes.

An unfocused full-curriculum view uses the same bounded learning frontier as
personal paths, based on recorded progress. Without recorded progress its
available units are entry points. `view=full` explicitly renders the complete
curriculum; see `learning-paths.md`.

An open proposal instead starts in a proposal overview. Every unit touched by
one of its changes is included, including both dependency endpoints and every
recognition member. The extra context ceiling grows logarithmically from 8 to
30 units. The overview does not try to fill it. Immediate neighbours linking changes in both directions rank first,
then neighbours touching more changes, with stable IDs breaking ties.
Only neighbours touching at least two affected units qualify. For changes
still isolated after that selection, include at most one prerequisite and
one dependent within the remaining budget. Never expand those neighbours.
Selecting a unit switches to its bounded local neighbourhood. Changed units
have priority when choosing between direct neighbours. Unrelated changes
remain accessible in the overview and the proposal change list.
Returning to `Proposal overview` removes the focus from
the URL and restores the initial context. A proposal without changes retains
the entry-point view so its author can still navigate the curriculum.

## Graph and label width

The shared graph reserves 14rem for unit names, in addition to row padding and
the document action. Lane spacing compresses to fit the remaining width; node circles retain their
normal size. The layout must not introduce horizontal
overflow. Exceptionally narrow panels use the space left after the node and boundary
gutters for names when 14rem cannot fit; names wrap within that space. The renderer observes
the graph viewport so resizing panes recalculates the geometry.

Boundary arrows reserve equal gutters on both sides of the graph. In a
single-lane frontier, nodes are centered between the incoming and outgoing
arrow endpoints, including when only one direction has hidden relations.
