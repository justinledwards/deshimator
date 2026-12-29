# External outcomes

40 cases, 164 measured attempts, 164 exact DSH replays.

Each error is in multiples of the declared surface tolerance. F and R are area P95, H is high-curvature P95, and L is worst local P95. B is maximum bounds or span error. V is volume-equivalent displacement for applicable cases only. The peak is the largest of these ratios on a case. Times sum the selected builds, diagnostics and replays. The oracle has hindsight access to all tested actions.

## Equal candidate slots

| Policy | Strict | Geometry | Topology | Budget | Bounds | V pass / applicable | Replay | Late | Mean F | Mean R | Mean H | Mean L | Mean B | Mean V | Median peak | Wall s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| stock3 | 2 | 10 | 18 | 14 | 11 | 17/18 | 40 | 0 | 3.122 | 2.748 | 4.739 | 9.354 | 5.618 | 0.254 | 3.165 | 61.952 |
| probe | 2 | 10 | 18 | 14 | 11 | 17/18 | 40 | 0 | 3.134 | 2.74 | 4.774 | 9.308 | 5.455 | 0.254 | 3.165 | 38.614 |
| rule | 2 | 10 | 20 | 15 | 14 | 21/22 | 40 | 0 | 3.056 | 2.687 | 4.721 | 9.273 | 5.112 | 0.232 | 3.165 | 49.456 |
| source | 2 | 10 | 19 | 16 | 14 | 21/22 | 40 | 0 | 3.121 | 2.724 | 4.86 | 9.352 | 5.077 | 0.212 | 3.165 | 51.348 |
| unsigned | 2 | 11 | 19 | 14 | 15 | 21/21 | 40 | 0 | 3.04 | 2.646 | 4.707 | 9.258 | 5.088 | 0.151 | 3.165 | 51.631 |
| learned | 2 | 11 | 20 | 14 | 15 | 21/22 | 40 | 0 | 2.916 | 2.56 | 4.5 | 9.2 | 4.56 | 0.16 | 3.165 | 53.498 |
| oracle | 2 | 11 | 22 | 14 | 14 | 22/22 | 40 | 0 | 2.96 | 2.599 | 4.662 | 9.23 | 4.406 | 0.145 | 3.165 | 51.567 |
| fixed-edge | 2 | 10 | 18 | 14 | 11 | 17/18 | 40 | 0 | 3.135 | 2.74 | 4.776 | 9.308 | 5.455 | 0.254 | 3.165 | 47.786 |
| fixed-move | 2 | 10 | 18 | 14 | 12 | 18/18 | 40 | 0 | 3.014 | 2.618 | 4.781 | 9.277 | 5.232 | 0.152 | 3.165 | 47.122 |
| fixed-joint | 2 | 10 | 18 | 14 | 12 | 18/18 | 40 | 0 | 3.039 | 2.64 | 4.774 | 9.235 | 5.274 | 0.151 | 3.165 | 47.925 |
| fixed-fine | 2 | 11 | 20 | 14 | 15 | 22/22 | 40 | 0 | 2.884 | 2.529 | 4.476 | 9.183 | 4.333 | 0.119 | 3.165 | 53.548 |
| fixed-guides | 2 | 10 | 22 | 16 | 13 | 23/24 | 40 | 0 | 3.178 | 2.78 | 4.976 | 9.537 | 5.182 | 0.254 | 3.165 | 50.99 |
| fixed-budget | 2 | 10 | 18 | 17 | 14 | 18/19 | 40 | 0 | 3.14 | 2.745 | 4.949 | 9.531 | 5.12 | 0.248 | 3.165 | 46.638 |

All rows count late or missing outputs as failures. Error averages use available measurements only. A direct row is a single specified build. A fixed row uses that retry behind the common initial build. The stock three-attempt reference has a separate search budget.

## Retrospective elapsed-time limit

| Policy | Strict | Geometry | Topology | Budget | Bounds | V pass / applicable | Replay | Late | Mean F | Mean R | Mean H | Mean L | Mean B | Mean V | Median peak | Wall s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| stock3 | 2 | 10 | 18 | 14 | 11 | 17/18 | 40 | 0 | 3.122 | 2.748 | 4.739 | 9.354 | 5.618 | 0.254 | 3.165 | 61.952 |
| probe | 2 | 10 | 18 | 14 | 11 | 17/18 | 40 | 0 | 3.134 | 2.74 | 4.774 | 9.308 | 5.455 | 0.254 | 3.165 | 38.614 |
| rule | 2 | 10 | 20 | 15 | 14 | 21/22 | 40 | 0 | 3.056 | 2.687 | 4.721 | 9.273 | 5.112 | 0.232 | 3.165 | 49.456 |
| source | 2 | 10 | 19 | 16 | 14 | 21/22 | 40 | 0 | 3.121 | 2.724 | 4.86 | 9.352 | 5.077 | 0.212 | 3.165 | 51.348 |
| unsigned | 2 | 11 | 19 | 14 | 15 | 21/21 | 40 | 0 | 3.04 | 2.646 | 4.707 | 9.258 | 5.088 | 0.151 | 3.165 | 51.631 |
| learned | 2 | 11 | 20 | 14 | 15 | 21/22 | 40 | 0 | 2.916 | 2.56 | 4.5 | 9.2 | 4.56 | 0.16 | 3.165 | 53.498 |
| oracle | 2 | 11 | 22 | 14 | 14 | 22/22 | 40 | 0 | 2.96 | 2.599 | 4.662 | 9.23 | 4.406 | 0.145 | 3.165 | 51.567 |
| fixed-edge | 2 | 10 | 18 | 14 | 11 | 17/18 | 40 | 0 | 3.135 | 2.74 | 4.776 | 9.308 | 5.455 | 0.254 | 3.165 | 47.786 |
| fixed-move | 2 | 10 | 18 | 14 | 12 | 18/18 | 40 | 0 | 3.014 | 2.618 | 4.781 | 9.277 | 5.232 | 0.152 | 3.165 | 47.122 |
| fixed-joint | 2 | 10 | 18 | 14 | 12 | 18/18 | 40 | 0 | 3.039 | 2.64 | 4.774 | 9.235 | 5.274 | 0.151 | 3.165 | 47.925 |
| fixed-fine | 2 | 11 | 20 | 14 | 15 | 22/22 | 40 | 0 | 2.884 | 2.529 | 4.476 | 9.183 | 4.333 | 0.119 | 3.165 | 53.548 |
| fixed-guides | 2 | 10 | 22 | 16 | 13 | 23/24 | 40 | 0 | 3.178 | 2.78 | 4.976 | 9.537 | 5.182 | 0.254 | 3.165 | 50.99 |
| fixed-budget | 2 | 10 | 18 | 17 | 14 | 18/19 | 40 | 0 | 3.14 | 2.745 | 4.949 | 9.531 | 5.12 | 0.248 | 3.165 | 46.638 |

All rows count late or missing outputs as failures. Error averages use available measurements only. A direct row is a single specified build. A fixed row uses that retry behind the common initial build. The stock three-attempt reference has a separate search budget.
