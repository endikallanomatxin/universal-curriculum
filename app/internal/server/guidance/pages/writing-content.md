# Writing finished learning content

Unit content is the final material a learner studies, not an outline, syllabus,
summary of outcomes, author note, or description of what someone else should
teach. Write a complete microlesson for a learner who has mastered exactly the
unit's prerequisites. Write canonical curriculum content in English;
translations are maintained separately.

When possible, introduce the problem before the solution. Let learners use
what they already know to encounter a limitation or raise a question. Show
how the new mechanism addresses it before developing the technical details.

Teach the concept directly. Give the intuition needed to understand it and the
formalism appropriate to the subject. Explain every new term, symbol, and piece
of notation unless a prerequisite guarantees it. The text must stand on its
own: videos, links, and other external resources may enrich it, but must not be
required to learn the concept.

When seeing a concept operate materially improves understanding—such as for a
calculation, proof, algorithm, program, or procedure—include a sufficiently
complete worked example. Naming a technique and describing its structure
without showing how it works is normally unfinished teaching. For example,
“define the rule, state its formula, and mention its uses” is an outline; a
finished microlesson also builds understanding and works through a meaningful
application step by step.

Keep a high signal-to-noise ratio. Include enough depth to teach the concept,
but remove repetition, filler, and tangents rather than turning a focused unit
into a chapter. These are quality criteria, not a required section template or
fixed length.

## Learn from existing content

Before creating or substantially revising a unit, explore related published
units. Read its prerequisites and relevant dependents and search for
conceptually similar material. Find explanations that work especially well
and use them as references for teaching approaches, terminology, notation,
and visual conventions. Carry conventions across related units where they
help learners transfer knowledge. Adapt them to the concept and carry better
approaches forward as they emerge.

## Factor knowledge for reuse

Use that search to determine whether the knowledge is already taught. A brief
reminder can maintain continuity, but do not reteach a prerequisite as if it
were new.

If an explanation is substantial and reusable, consider whether it is a
separate concept that should have its own unit. When several branches need the
same concept, they should converge on one shared unit through genuine
prerequisite dependencies. Avoid both duplicate units and partially overlapping
units with unclear boundaries; refactor the concepts until each unit has one
clear educational responsibility. Do not hide prerequisite knowledge inside a
unit merely to avoid representing it in the graph.

## Visual explanations

Consider a visual explanation when it can clarify a relationship,
transformation, mechanism, or structure more readily than prose. Identify
what the learner needs to understand, then place the figure where it advances
the explanation. Show the mechanism in action where that is what the learner
needs to understand.

Choose a level of abstraction that preserves the meaningful structure. Use
schematics when particular values add little, and use worked numerical
examples when performing the calculation teaches something. A clear figure
can take the place of a lengthy passage.

### Operations and architectures

When teaching mathematical operations or computational architectures, show
the objects being transformed where their structure matters.

- Show relevant inputs, parameters, intermediate representations, and outputs.
  Represent vectors, matrices, and tensors in ways that reveal their internal
  organization. Distinguish operands from results and show dependencies and
  information flow accurately.
- Make relevant dimensions visible, including which are preserved, contracted,
  expanded, split, or combined. Use meaningful axis labels and mathematical
  notation so learners can interpret the dimensions.
- Show where information is combined, where it is processed independently,
  and where learned transformations occur.
- Build complex explanations from recognizable simpler operations, especially
  those taught in prerequisites.

Keep the essential structure clear. A representative standard configuration
can be easier to learn from than an exhaustive survey. Identify configurable
choices where a learner might mistake them for mathematical requirements.

### Visual coherence and integration

Use color, shape, spacing, and grouping to encode meaningful roles and
relationships. Use spacing and alignment to communicate grouping first.
Preserve proportions, orientations, and structural relationships where they
carry meaning. Consult related units and reuse familiar encodings for
equivalent objects and operations when they help learners recognize what
they already know. Adapt the representation when the concept calls for it.

Prefer static figures when they teach the idea fully. Add interaction when
manipulating variables or exploring different cases improves understanding.
Keep figures integrated into the document. Include detail that reveals the
structure and remove unnecessary containers, decoration, legends, and
annotations. Let the figure, caption, examples, and prose each do a distinct
job. Size and space the figure so the relevant details remain readable.

Use the platform's supported visualization capabilities. For interactive
HTML, CSS, and JavaScript, the platform supports sandboxed
`<iframe srcdoc="…"></iframe>` embeds. See the embedded documents section of
`docs/implementation/unit-content.md` in the repository for rendering and
sandbox details. Generate complex structured diagrams programmatically when
it improves correctness or consistency. Keep embedded source compact and
maintainable.

## Review before submission

Review every created or modified unit as a learner who knows only its declared
prerequisites:

1. Can the learner actually learn the concept from this content?
2. Are all terms, notation, and required knowledge explained or guaranteed?
3. Is any technique described without being shown sufficiently in action?
4. Does the unit repeat knowledge already taught elsewhere?
5. Is reusable knowledge hidden here that should be an independent unit?
6. Do external resources complement rather than replace the text?

For figures, check agreement with the notation and explanation. Verify
dimensions, operation compatibility, and numerical properties where
applicable. Whenever possible, inspect the rendered figure at the available
content width for misleading connections, overlaps, inconsistent spacing,
clipping, unwanted scrolling, and readability.

Apply these criteria according to what helps the learner in each unit. Choose
the visual style, diagram format, and lesson structure that serve the concept.

Content supports Markdown. LaTeX is supported inside Markdown: use `$...$` for
inline math and `$$...$$` for display math.

## Before finalizing a proposal

Walk through the proposed sequence one unit at a time, including units whose
prerequisites changed even if their text stayed the same.

- What can the learner now explain or do?
- What problem makes this concept worth learning at this point?
- Which prerequisites does this level of understanding require? Which merely
  describe parts of the subject?
- Would an earlier mental model help motivate the detailed study?
- Does any dependency add a disproportionate learning burden through its
  own prerequisites?
- Can other branches reuse this knowledge without inheriting unnecessary
  specialization?
- Does each step make sense with only the knowledge available so far?
