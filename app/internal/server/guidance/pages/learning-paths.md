A learning path is a private, goal-oriented selection of target units over the shared curriculum. It does not create a separate curriculum or impose an order on other learners.

The prerequisite graph expands those targets into the knowledge required to reach them and determines what the learner can study next.

## Weighted targets

Set a manual unit's weight between 0 and 1. One gives it full importance.
Zero removes its contribution. You can also describe a goal in your own words.
The configured embedding provider processes descriptions and search terms.
Only editors can read descriptions. A shared copy keeps today's published
targets and weights. Following a path keeps its future matches too.

Use **Preview target weights** to inspect indexed units. Raise the threshold
to narrow a goal. Gain controls the maximum weight. With a threshold of 0.5
and a gain of 0.8, a similarity of 0.75 contributes 0.4. Similarities at or
below the threshold contribute zero. Each unit keeps its strongest match.
Indexing runs in the background, so new matches can appear later.

Prerequisites inherit the highest weight of the targets they support. To
rank next steps, the platform multiplies each target's weight by the number
of pending units on the route to it. The highest score wins.
