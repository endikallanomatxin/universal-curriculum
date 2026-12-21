# Learning paths

Authenticated users can maintain several personal learning paths. A path stores
a name, weighted manual unit IDs and optional semantic descriptions.
Each semantic goal selects indexed published units in its vector space with
cosine similarity s above threshold t. For saturation a and weight g, its contribution is
g × min(1, (s−t)/(a−t)). Require 0 ≤ t < a ≤ 1. Omitted saturation defaults
to 1, preserving existing paths. REST and MCP retain the field name gain
for the goal weight.
Take the maximum across goals and manual assignments. Omitted legacy weights
default to one. Zero contributions never select units. Thresholds must be
below one. A semantic goal can survive periods with no current matches.
See [embedding operations](embeddings.md) for indexing and provider changes.

Readers can inspect descriptions and parameters. Only editors can request
raw similarity scores. Following preserves live matches and source edits.
Copying creates independent goal rows under the source lock, retaining any
indexed vectors and all settings, including goals still awaiting indexing.
Only published manual assignments are copied at their own weights.
A model or curriculum change can change matches without changing the editable
definition or revision.

The default graph for a path is the induced subgraph containing its targets and
every published prerequisite that can lead to them. Focusing a unit applies the
same local-neighbourhood navigation used by the full curriculum, but never
escapes the path subgraph.

Learning paths reference the stable ID of each unit's creation change rather
than the current `units` projection. Retiring a unit therefore preserves it as a
path target and marks it unavailable unless an accepted recognition migrates
that target. A later creation receives a distinct identity rather than silently
inheriting a retired target without an explicit recognition.

When a proposal is accepted, each manual path target matching any recognition source
adds every target of that recognition at the highest applicable weight. An active source remains selected; a
source is removed from the path only if the proposal also deletes its unit. A
path containing any one source activates the target migration even when progress
recognition would require evidence for every source. All mappings in the
proposal read the same pre-publication target set, preventing recognitions
accepted together from feeding one another. Primary-key deduplication gives
splits, merges and overlapping rules their natural set semantics.

Progress uses the same durable unit identity and also records the accepted
proposal that was current when the completion was marked. Rebuilding or retiring
the current projection does not erase that record.

Individual and bulk progress writes take the shared projection lock followed
by a transaction advisory lock for the learner. Bulk confirmation recomputes
the affected units under those locks and checks the submitted digest of the
starting unit, direction and affected IDs. Traversal continues through units
already in the requested state. Returning units to pending prunes unsupported
recognitions once after removing the selected evidence.

Creating or updating a path takes a shared lock on
`curriculum_projection_state` before validating targets against the published
units and writing the path, all in one transaction. Publication holds the
exclusive lock while reading and migrating targets. A path change that starts
first is included in the migration; one that waits for publication validates
against the new curriculum and cannot reintroduce a retired target.

## Initial path view

Individual and combined personal paths and the full curriculum open on their
learning frontier. The full curriculum uses all published units and the
current user’s progress; visitors without a session start with no recorded
completions. The
canonical `AvailableLearningPathUnits` rule supplies pending units whose
prerequisites are complete, including recognized mastery. Presentation shows
up to twelve available units, with a count when the list is truncated. Blocked context units stay hidden, while boundary arrows
count omitted prerequisites and dependents, including completed prerequisites. Search still covers the entire path; selecting a unit
exposes its neighborhood when the student wants context.

Score pending units by the greatest product of target weight and unfinished
chain length, including both endpoints. Routes ending at distinct weights
can change order as the path grows. Process all targets together in reverse topological order. Keep
only the heaviest target per pending length. After a unit is processed, pass
the winning route and any heavier contenders to its prerequisites and release
its route table. A lower-scoring route with equal or lower weight cannot
overtake the winner as the same number of steps is added to both. On a tie,
prefer the candidate that immediately unlocks more pending units, then sort
by name and ID. Apply the order before selecting the twelve visible units and
reuse it for the path frontier, REST and MCP recommendations. Display the same priorities
computed before filtering the graph. Completed nodes have no priority.
For connected views, seed the topological order by priority and prefer
earlier high-priority nodes when crossings,
movement and edge span tie. Full-curriculum exploration keeps its neutral order.

Outside next steps, Learn applies transitive reduction before neighborhood selection and layout.
For targets only, reduce the induced target graph so a hidden intermediate
unit cannot erase a direct link between targets. The `dependencies=all` query
parameter disables reduction throughout graph navigation.

`view=targets` shows published targets only, including completed targets.
Search and unit navigation stay within those targets. Boundary arrows preserve
context about adjacent units that are hidden.

Selecting a unit from next steps or search opens its bounded neighborhood.
After reduction, the local view explores shared connections by default.
The `shared=off` option restricts traversal to a single direction per branch.
The `limit` parameter caps the whole neighborhood at 1–30 units (default 16).
All branches compete by distance-adjusted path priority as described in
[graph navigation](graph-navigation.md). Graph settings also offer the complete path (`view=full`).
Back to next steps clears focus and keeps the graph preferences.
Completed paths
show a completion state while retaining full-path access. Progress mutations
emit `learning-progress-changed` after their HTMX swap; the explorer reloads its
current view so frontier, counts and recognition-dependent state stay current.
These views suggest available alternatives without requiring an order.

## Sharing

Paths start private. Owners can create and revoke a read-only link. The
database stores an opaque token so the owner can retrieve the same link until
it is revoked. Share responses suppress caching, indexing and referrer
information. The shared viewer uses the current name and targets and the
viewer's own progress. A signed-in viewer can copy the goals into
a private path. Retired targets are identified before copying and are omitted.

An owner can create multiple single-use invitation links to edit one path.
Each expires after seven days and can be copied or cancelled while pending.
The first signed-in account that confirms redeems the invitation and gains
membership in the same transaction. The confirmation page does not grant
access by itself. Existing members and the owner cannot consume an invitation.
Collaborators can copy the goals into a private path without a
read-only link or leave collaboration and continue following the path. Owners can remove access or delete the path.

Edits acquire the shared projection lock before locking the path. Membership
changes serialize on that same path row. Shared-path edits require the revision
returned by the last read. A concurrent edit or a publication that migrates
targets advances the revision and causes a stale save to conflict. REST and MCP
expose the revision and can edit paths the account owns or collaborates on.
Sharing controls are available in Learn.


Following a read-only link stores a membership in the follower's path list.
Combined paths include these targets. Following grants read access and
permission to copy goals, while editing checks owner or collaborator
access. Following and revocation serialize on the path row. Revocation
invalidates the URL and preserves existing follower records. Owners manage
followers and collaborators separately. Removing a collaborator clears both
memberships in the same transaction.
