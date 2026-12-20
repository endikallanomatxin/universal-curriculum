A learning path is a private, goal-oriented selection of target units over the shared curriculum. It does not create a separate curriculum or impose an order on other learners.

The prerequisite graph expands those targets into the knowledge required to reach them and determines what the learner can study next.

## Weighted targets

Set a manual unit's weight between 0 and 1. One gives it full importance.
Zero removes its contribution. You can also describe a goal in your own words.
The configured embedding provider processes descriptions and search terms.
Only editors can read descriptions. A shared copy keeps today's published
targets and weights. Following a path keeps its future matches too.

Open **Matching units** under a semantic goal to see its individual weights.
**Target units** combines all your goals automatically. Raise the threshold
to narrow a goal. Set saturation to the similarity that earns the full weight.
For example, with a threshold of 0.4, saturation of 0.7 and weight of 0.8,
similarity 0.55 contributes 0.4. At or above 0.7 it contributes 0.8. At or
below 0.4 it contributes zero. Each unit keeps its strongest match.
Indexing runs in the background, so new matches can appear later.

The graph shows priority for each pending unit. Multiply the target weight
by the number of pending units along the route, including both ends.
The highest score wins. For a target weighted 0.8, a chain of three
pending units shows 2.4, 1.6 and 0.8 in study order.
