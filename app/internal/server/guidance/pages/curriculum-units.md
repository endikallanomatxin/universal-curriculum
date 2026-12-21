# Curriculum units

**Organize knowledge according to how understanding develops.** Start with a
learner encountering the concept for the first time. What could they usefully
understand or do next? A system's parts, an algorithm's mathematical tools
and a theory's formal foundations need not all be mastered before the learner
can understand the central idea.

A curriculum unit teaches one concrete, reusable concept. It should be small
enough to have clear prerequisites and combine into different learning paths,
yet complete enough to be a self-contained microlesson for a learner who has
mastered those prerequisites. It is neither a broad chapter nor a thin outline.
Write the unit's canonical name and content in English. Other languages belong
to the translation layer rather than the canonical curriculum source.

Give each unit a clear educational responsibility. Before creating one, search
the published curriculum carefully for the concept and closely related units.
Do not create a duplicate or a partially overlapping alternative. If candidate
units overlap, find the conceptual boundary that gives each one a distinct
purpose; if several branches need the same knowledge, reuse one shared unit.

When a project, profession or technology motivates a learning path, identify
the transferable concepts. Use the application to illustrate them. Keep
project-specific priorities in the path so other branches can reuse the units.

## Progressive understanding

Distinguish what a system does, how it works, how to implement or train it,
and why it works mathematically. Each question may require different prior
knowledge. Split them only when each resulting unit teaches something useful
in its own right and has a distinct purpose.

When the full explanation requires extensive preparation, consider whether
learners could first build a useful mental model with substantially fewer
prerequisites. Explain the purpose, basic mechanism and limitations. Describe
what selected components contribute while leaving their internals for later.
Keep reusable components independent of the introduction. A later unit can
combine both perspectives.

For example, learners who know attention and neural networks can explore how
a Transformer builds context-sensitive representations. They can explain why
attention alone needs a signal about word order before studying how to encode
position. One possible graph, with arrows from prerequisite to lesson, is:

```text
Attention + Neural networks → Introduction to Transformers
Attention                   → Multi-head attention
Attention                   → Positional encodings
Neural networks             → Residual connections
Neural networks             → Layer normalization

Introduction to Transformers + Multi-head attention + Positional encodings
    + Residual connections + Layer normalization → Transformer architecture
```

A lesson that only uses the mental model can require the introduction.
Reserve the architecture prerequisite for lessons that need those details.

Use [Writing content](curriculum://documentation/writing-content) for the
editorial quality contract and [Dependencies](curriculum://documentation/dependencies)
to represent what the learner must already know.
