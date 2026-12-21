# Graph navigation

The graph is rendered from a server-selected local neighbourhood rather than
loading every curriculum unit into the client. Selecting a unit requests a new
neighbourhood through HTMX and replaces the workspace while preserving normal
links as a non-JavaScript fallback.

Layout hints from small graphs are sent with navigation
requests. The server uses the previous order as starting hints for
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
the number of edge interval comparisons. When this budget falls to zero,
graphs of up to 256 units use a bounded beam search over topological prefixes.
It keeps up to 64 distinct sets of placed units at each step, reducing the
width as the graph grows. It minimizes the sum of squared counts of edges
crossing each row boundary to favour shorter links and fewer busy rows.
The initial order survives ties and is used directly above 256 units.

For each prefix, legal next units rank by the change in open links because
the resulting count is nonnegative. The search sorts units once by that
change and uses a priority queue to merge the prefixes' choices until the
next row is full. Only the current and next rows need complete placement
states. Earlier rows retain parent references and unit indices for reconstruction.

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

## Flow layout

The server matches each unit to at most one continuation and each continuation
to at most one predecessor. Shorter row spans take precedence. Chains occupy
a single column, with overlapping chains placed in separate columns. A column
can be reused after a gap of at least one row. Removed edges never determine
these matches.

The browser measures the actual node centres after wrapping labels and routes
short connections first. Adjacent units connect directly. Longer connections
may use a vertical track between two straight approaches. The router scores
candidate tracks for length, clearance, crossings, overlapping segments and
angular separation at shared endpoints. It samples at most 48 earlier routes
per row gap and reduces the number of candidate tracks above 160 edges.
When more than ten links pass a row, the browser uses spare horizontal space
while reserving 18rem for labels before expanding. Long unchanged links can
share a track from the same source. Their middle sections fade, and highlighting
restores each complete route independently.
Reversed annotations take a detour to keep both directions visible.

Only the bends are rounded. The terminals remain straight and radial, with
space left for the arrowhead. Each dependency has its own SVG path for
highlighting. Existing edges are subdued when proposed edges are present.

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

## Published graph cache

Each server retains one immutable published graph and its adjacency index for
Learn and the REST curriculum overview. On a hit, check the current proposal
ID in PostgreSQL. On a miss, one reader reloads both graph and identity from
the same statement. Swap the whole entry atomically, allowing in-flight readers
to finish on the older snapshot. Fail the read if the database check fails.

Compute and index the transitive reduction once on first use per publication.
Every learning path includes all ancestors of its targets, so any alternate
route ending in a path unit lies entirely within that path. Filter the path's
edges against the reduced index. Targets-only views can omit intermediate
units and must reduce their own visible graph. Keep progress, permissions,
path membership, priorities and layout local to each request. Transactional
validation continues to read the locked database projection.

## Search and neighbourhood scope

Learn and Curriculum Modification expose a client-filtered unit search above
the graph. Results are ordinary HTMX-enhanced links: selecting one updates the
URL, focuses that unit and loads its local neighbourhood without opening its
content.
Search within a personal path is limited to units in that path; curriculum
editing searches the proposal's resulting curriculum.

Learn grows the local graph from the focused unit using a priority queue.
Only visible units expose candidates, keeping the view connected. Each unit
counts once, including the focus. With shared connections disabled, branches
continue in their original direction. Otherwise, each turn multiplies route
strength by `0.675 / sqrt(k - 1)`, where `k` counts the connectors in the
outgoing direction at that turn, including the unit just visited. This gives
less weight to a shared foundation with many dependents. Divide the cumulative
turn factor by `1 + 0.5 * (distance - 1)`.

Each distinct visible neighbor contributes once. Multiply the strongest
route strength by `1 + (total - strongest) / total` to reward corroborating
connections without doubling the score. Only the strongest route continues
when the candidate is selected. Rank by path priority times this relevance,
then relevance alone, shorter distance and discovery order. Unweighted views
therefore use structural relevance. Displayed priorities stay unchanged.

Proposal views keep their change-first ordering and separate per-level limits.
Boundary arrows expose omitted relationships without loading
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

Flow reserves between 7rem and 9rem for labels where possible, plus row
padding and the document action. When space is tight it compresses column
spacing while preserving node size. A resize observer recalculates geometry
and routes for the available panel width.

Boundary arrows reserve equal gutters on both sides of the graph. In a
single-lane frontier, nodes are centered between the incoming and outgoing
arrow endpoints, including when only one direction has hidden relations.
