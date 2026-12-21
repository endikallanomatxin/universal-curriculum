# Dependencies

A dependency states that one unit is an actual conceptual prerequisite for
understanding another. Add it when the learner needs that knowledge first, not
merely because studying it earlier would be convenient. Learning paths express
goals and alternatives; dependencies express required prior knowledge.

The content and graph must agree. A unit may assume everything taught by its
dependencies and should explain other knowledge it introduces. If substantial
required knowledge is reusable, make it an explicit unit and dependency rather
than hiding its teaching inside the dependent unit.

When several branches require the same concept, point them to one shared
prerequisite instead of embedding parallel explanations.

## Direct conceptual prerequisites

Read the unit and its proposed prerequisites. Which concepts must the learner
reason about to follow the explanation or meet the learning objectives?
Declare those concepts directly at the unit’s level of abstraction. Omit
knowledge needed only to understand an intermediate unit and elementary
operations used incidentally.

For example, a lesson that derives attention scores from dot products and
explains how softmax turns them into weights requires both concepts directly.
Multiplying real numbers is incidental at this level.

Preserve a direct prerequisite even when another path already supplies it.
If B requires A and C requires B, ask whether C itself relies on A. If it
does, keep A → C even if B currently covers A. A later revision of B could
otherwise silently remove C’s prerequisite.

Never omit or remove a dependency solely because it is transitively redundant.
For each proposed removal, explain why the unit no longer needs that concept
directly, citing the content or learning objectives. Transitive reduction
belongs in visualization and navigation, not in curriculum edits.

See [Curriculum units](curriculum://documentation/curriculum-units) for unit
boundaries and [Writing content](curriculum://documentation/writing-content)
for the final learner-content standard.
