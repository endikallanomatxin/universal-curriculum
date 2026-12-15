# Curriculum publishing

## Source of truth

Accepted curriculum proposals and their declarative changes are the source of truth
for published curriculum state. Each proposal points to the accepted proposal
on which it was based, forming the canonical publication lineage without a
separate version number. The `units` and `unit_dependencies` tables are a
rebuildable projection used to serve the current graph efficiently.

Proposal authorship is a many-to-many relation. New drafts currently
start with their creator as their sole author, while the storage model allows
later composition workflows to retain every contributing author.

Every change has a common header that owns its proposal and kind. Its
payload lives in a type-specific table for unit creation, rename, content
update, deletion or dependency mutation. Database constraints require exactly
one payload of the declared kind.

The globally unique ID of a unit's creation change is also the unit's stable ID.
This makes the creation event the durable identity and provenance of the unit,
without a second identifier. Later changes, learning paths and progress all
reference that creation even while it is hypothetical or after it has been
retired. Storage does not restrict such references to the same proposal,
publication lineage or acceptance status.

## Following proposal activity

The proposal list, workspace and content panels share one refresh session.
The first check establishes a baseline. Subsequent HTMX requests send the
last workspace version and author activity timestamp. The server compares
proposal headers before loading a snapshot or laying out a graph. A match
returns HTTP 204. The timestamp selects a new destination only when following
the list and a newer authored draft or submission exists. Permissions are
checked on each request.

Draft mutations must update `authored_at` in the same transaction, including
edits to a unit creation that leave the change ID intact. Use `commitDraftEdit`
for multi-step edits. Automatic rebases and other contributors' decisions
can invalidate a view without drawing the user into a different proposal.

## Drafts and publication

The curriculum editor works on one explicit draft proposal at a time. Unit
creations, renames, deletions and dependency changes accumulate in that draft
without mutating the published projection. A hypothetical unit receives its
stable ID as soon as its creation change is stored, so subsequent changes in the
draft can refer to it normally.

Submission freezes every change in the proposal for contributor review.
Acceptance applies every change atomically. It succeeds only when the
proposal's base is still the current accepted proposal. The normal publication
path applies only that proposal's canonical changes to the current materialized
projection and advances its head in the same transaction. Full lineage replay
remains available as a recovery and verification operation, not as part of
ordinary acceptance.
Published graph reads fetch units, dependencies and the projection head in one
PostgreSQL statement. REST and MCP use that same snapshot's head in their
responses, so a concurrent publication cannot mix graph versions or attach a
new publication identity to an older graph. An empty graph still retains its
publication identity.
Recognition changes also materialize the progress they grant from the evidence
that predates the proposal before the transaction commits.
PostgreSQL also enforces that proposal bases are accepted, that publication
extends the locked projection head, and that the projection advances to that
direct successor before commit. These constraints keep the canonical history
linear even if persistence is called outside the normal service workflow.
Before acceptance, changes are applied in a canonical order independent of how
the author entered them: unit creations; name and content edits; dependency
removals; dependency additions; recognitions; and unit deletions. Unit and
prerequisite IDs, followed by the change ID, provide deterministic tie-breaks
within a phase. Every operation must affect the state it declares, all
referenced units must be valid for its phase, and the resulting graph must
satisfy the product invariants. Previous values and deleted-unit snapshots are
derived by applying the same canonical order over the proposal's frozen base
rather than duplicated in change storage.

Draft editing keeps the proposal as a normalized diff from its base. Reversing a
dependency change removes that change instead of recording the opposite change.
Discarding a unit created by the draft removes its creation and every change in
that draft which references it. Deleting a published unit similarly drops draft
name, content and outgoing-dependency changes that the deletion supersedes.

## Rebasing drafts

Acceptance does not scan or mutate other drafts. A stale draft is identified
cheaply by comparing its frozen base with the current projection head. Only
when that draft is opened for inspection or used again does the system follow
the accepted lineage to the new head and calculate the unit footprint of both
lines of work. Unit changes touch
their unit, dependency changes touch both endpoints, and recognitions touch all
sources and targets.

If the footprints are disjoint and replaying the complete draft over the new
head passes publication validation, its base is advanced automatically before
the next mutation or publication. Proposal lists report current or outdated
state without calculating a complete plan for every draft; the full plan is
loaded only for the opened draft.

The editor reads the selected proposal, published graph and rebase plan in
one read-only repeatable-read transaction. A recursive query follows the
accepted lineage through the draft base. Batch queries fetch the changes
and recognition members for that lineage. The planner loads published
documents for renamed and edited units to compare versions and show conflicts.
Submission checks all published documents. Both paths check the base graph
for cycles in one topological pass and reuse the dependency index when
checking proposed edges individually.

An overlapping draft remains unchanged on its historical base. Its workspace
shows the accepted proposals responsible for each overlap and asks the author
to resolve every conflicting draft change. Content conflicts use one editable
merge document initialized to the proposal's intended result. Unchanged source
appears once; each differing passage shows the editable resolved result beside
the accepted alternative and an immutable copy of the proposal's intended
passage. Either reference can replace that local passage directly, so editing
never removes the author's original proposed version. A single unrestricted
source field is the canonical client-side result. The browser regenerates the
comparison from its latest value whenever that view opens; the backend supplies
the two references and receives only the resolved content. Other changes can
be kept or dropped. Dependency changes that already have their desired result
become no-ops. The normalized proposal is validated as a whole
before its base moves. Until then ordinary curriculum edits and publication are
blocked, while proposal metadata and draft deletion remain available.

The proposal workspace combines metadata, changes, submission and rebase
resolution. Accepted proposals form a single publication line in the history
view, with current drafts rendered as branches from their recorded bases.
Proposal title and rationale are document-like inline fields which autosave
after a short input delay; their list and breadcrumb mirrors update immediately
without replacing the workspace or moving focus. Status, author and change
count precede the rationale as a compact vertical definition list. Submission
and deletion are terminal draft actions and therefore remain at the end of the
full proposal workspace rather than alongside frequently edited metadata.

The workspace builds navigation, proposal previews and graph diffs from unit
summaries and dependencies. Opening a document loads the selected unit.
Current content comes from the published projection; proposal content
is resolved over its frozen base; and historical content follows the accepted
lineage while replaying only changes for the requested unit. A content update
loads that same focused base unit to produce its previous-content diff.

Editor renders taking at least 500 ms emit a `slow curriculum editor` log
entry with phase durations and graph size. The snapshot duration includes
rebase planning. The graph duration includes historical reconstruction and
layout. Render time includes writing the response.

Dependency and recognition pickers do not embed the curriculum catalog in the
workspace HTML. Debounced HTMX searches return at most 20 name matches. Searches
against the current projection are evaluated in PostgreSQL over the draft's
effective names and membership, including creations, renames and deletions.
Recognition sources search the frozen base instead, while dependency candidates
and recognition targets search the proposal's resulting curriculum. Historical
bases retain the same semantics by searching their reconstructed lightweight
structure.

## Concurrency

Draft mutations lock the published projection state for shared access and then
lock their own proposal row for exclusive access. This lets different drafts be
edited concurrently, serializes read-modify-write operations on the same draft,
and keeps validation against the published projection stable until the mutation
commits. Readiness checks and automatic rebases run inside that same transaction.

Accepting a proposal takes the projection lock exclusively before locking the
proposal row and incrementally applying its changes. All workflows that need both locks
must preserve this projection-then-proposal order. Rebase planning is a read-only
repeatable-read snapshot and takes neither lock, so rendering proposal state does
not wait for draft mutations or publication. Web, REST and MCP adapters pass
their request context through this planning read, and every query in the snapshot
uses that context so abandoned requests cancel work in PostgreSQL.

The application database pool is deliberately bounded. The health endpoint
also reports open, in-use and cumulative waiting connection counts in response
headers so saturation can be observed without adding work to curriculum paths.

## Accepted and rejected proposals

Submitted, accepted and rejected proposals and their changes are permanently
immutable. Rejection does not change the curriculum. Rejected proposals remain
readable by their authors and administrators as historical reference. Mistakes
in the published curriculum are corrected through a subsequent proposal based
on the current accepted state, preserving the complete publication history.

A deleted unit is not restored by a new change type. Creating similar curriculum
later creates a new unit identity; replacement and equivalence relationships
will be designed separately when those workflows are defined.
