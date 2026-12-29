# Test outcomes

32 cases, 288 measured attempts, 288 exact DSH replays.

Each error is in multiples of the declared surface tolerance. F and R are area P95, H is high-curvature P95, and L is worst local P95. B is maximum bounds or span error. V is volume-equivalent displacement for applicable cases only. The peak is the largest of these ratios on a case. Times sum the selected builds, diagnostics and replays. The oracle has hindsight access to all tested actions.

## Equal candidate slots

| Policy | Strict | Geometry | Topology | Budget | Bounds | V pass / applicable | Replay | Late | Mean F | Mean R | Mean H | Mean L | Mean B | Mean V | Median peak | Wall s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| stock3 | 5 | 12 | 29 | 15 | 16 | 26/29 | 32 | 0 | 0.817 | 0.797 | 1.506 | 1.763 | 1.812 | 0.35 | 1.236 | 31.999 |
| probe | 4 | 9 | 26 | 15 | 11 | 23/26 | 32 | 0 | 0.821 | 0.805 | 1.496 | 1.752 | 1.899 | 0.384 | 1.236 | 19.664 |
| rule | 12 | 14 | 32 | 25 | 17 | 31/32 | 32 | 0 | 0.632 | 0.622 | 1.221 | 1.532 | 1.358 | 0.194 | 1.185 | 37.81 |
| source | 11 | 16 | 31 | 23 | 18 | 31/31 | 32 | 0 | 0.554 | 0.542 | 1.159 | 1.465 | 1.232 | 0.149 | 1.011 | 41.947 |
| unsigned | 12 | 16 | 32 | 25 | 17 | 32/32 | 32 | 0 | 0.559 | 0.55 | 1.126 | 1.453 | 1.248 | 0.15 | 0.987 | 42.799 |
| learned | 12 | 18 | 32 | 24 | 18 | 32/32 | 32 | 0 | 0.555 | 0.545 | 1.107 | 1.433 | 1.245 | 0.151 | 0.873 | 42.911 |
| oracle | 13 | 18 | 32 | 24 | 20 | 32/32 | 32 | 0 | 0.532 | 0.522 | 1.082 | 1.357 | 1.194 | 0.14 | 0.9 | 40.71 |
| fixed-edge | 5 | 11 | 26 | 15 | 13 | 23/26 | 32 | 0 | 0.815 | 0.794 | 1.501 | 1.732 | 1.739 | 0.357 | 1.18 | 34.16 |
| fixed-move | 7 | 12 | 26 | 17 | 17 | 26/26 | 32 | 0 | 0.559 | 0.541 | 1.321 | 1.599 | 1.35 | 0.156 | 1.064 | 33.355 |
| fixed-joint | 7 | 12 | 26 | 18 | 18 | 26/26 | 32 | 0 | 0.57 | 0.547 | 1.34 | 1.645 | 1.421 | 0.147 | 1.129 | 34.893 |
| fixed-fine | 11 | 18 | 32 | 22 | 18 | 31/32 | 32 | 0 | 0.573 | 0.564 | 1.099 | 1.362 | 1.246 | 0.175 | 0.853 | 42.183 |
| fixed-guides | 10 | 12 | 30 | 24 | 15 | 29/30 | 32 | 0 | 0.691 | 0.668 | 1.424 | 1.705 | 1.554 | 0.222 | 1.35 | 46.945 |
| fixed-budget | 8 | 11 | 30 | 23 | 14 | 29/30 | 32 | 0 | 0.773 | 0.736 | 1.501 | 1.764 | 1.85 | 0.249 | 1.264 | 31.883 |
| qem | 4 | 9 | 26 | 15 | 11 | 23/26 | 32 | 0 | 0.821 | 0.805 | 1.496 | 1.752 | 1.899 | 0.384 | 1.236 | 14.812 |
| direct-probe | 4 | 9 | 26 | 15 | 11 | 23/26 | 32 | 0 | 0.821 | 0.805 | 1.496 | 1.752 | 1.899 | 0.384 | 1.236 | 19.391 |
| direct-edge | 5 | 10 | 26 | 16 | 12 | 23/26 | 32 | 0 | 0.807 | 0.787 | 1.499 | 1.754 | 1.753 | 0.347 | 1.18 | 16.543 |
| direct-move | 7 | 12 | 26 | 17 | 17 | 26/26 | 32 | 0 | 0.538 | 0.521 | 1.302 | 1.58 | 1.333 | 0.14 | 1.064 | 15.656 |
| direct-joint | 7 | 12 | 26 | 18 | 18 | 26/26 | 32 | 0 | 0.547 | 0.523 | 1.319 | 1.627 | 1.384 | 0.13 | 1.129 | 17.495 |
| direct-fine | 11 | 18 | 32 | 22 | 18 | 32/32 | 32 | 0 | 0.519 | 0.51 | 1.03 | 1.315 | 1.313 | 0.126 | 0.853 | 25.55 |
| direct-guides | 10 | 10 | 30 | 27 | 15 | 29/30 | 32 | 0 | 0.678 | 0.643 | 1.495 | 1.858 | 1.489 | 0.166 | 1.48 | 32.205 |
| direct-budget | 7 | 7 | 29 | 28 | 13 | 28/29 | 32 | 0 | 0.809 | 0.756 | 1.63 | 2.135 | 2.182 | 0.196 | 1.392 | 13.886 |

All rows count late or missing outputs as failures. Error averages use available measurements only. A direct row is a single specified build. A fixed row uses that retry behind the common initial build. The stock three-attempt reference has a separate search budget.

## Retrospective elapsed-time limit

| Policy | Strict | Geometry | Topology | Budget | Bounds | V pass / applicable | Replay | Late | Mean F | Mean R | Mean H | Mean L | Mean B | Mean V | Median peak | Wall s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| stock3 | 5 | 12 | 29 | 15 | 16 | 26/29 | 32 | 0 | 0.817 | 0.797 | 1.506 | 1.763 | 1.812 | 0.35 | 1.236 | 31.999 |
| probe | 4 | 9 | 26 | 15 | 11 | 23/26 | 32 | 0 | 0.821 | 0.805 | 1.496 | 1.752 | 1.899 | 0.384 | 1.236 | 19.664 |
| rule | 12 | 14 | 32 | 25 | 17 | 31/32 | 32 | 0 | 0.632 | 0.622 | 1.221 | 1.532 | 1.358 | 0.194 | 1.185 | 37.81 |
| source | 11 | 16 | 31 | 23 | 18 | 31/31 | 32 | 0 | 0.554 | 0.542 | 1.159 | 1.465 | 1.232 | 0.149 | 1.011 | 41.947 |
| unsigned | 12 | 16 | 32 | 25 | 17 | 32/32 | 32 | 0 | 0.559 | 0.55 | 1.126 | 1.453 | 1.248 | 0.15 | 0.987 | 42.799 |
| learned | 12 | 18 | 32 | 24 | 18 | 32/32 | 32 | 0 | 0.555 | 0.545 | 1.107 | 1.433 | 1.245 | 0.151 | 0.873 | 42.911 |
| oracle | 13 | 18 | 32 | 24 | 20 | 32/32 | 32 | 0 | 0.532 | 0.522 | 1.082 | 1.357 | 1.194 | 0.14 | 0.9 | 40.71 |
| fixed-edge | 5 | 11 | 26 | 15 | 13 | 23/26 | 32 | 0 | 0.815 | 0.794 | 1.501 | 1.732 | 1.739 | 0.357 | 1.18 | 34.16 |
| fixed-move | 7 | 12 | 26 | 17 | 17 | 26/26 | 32 | 0 | 0.559 | 0.541 | 1.321 | 1.599 | 1.35 | 0.156 | 1.064 | 33.355 |
| fixed-joint | 7 | 12 | 26 | 18 | 18 | 26/26 | 32 | 0 | 0.57 | 0.547 | 1.34 | 1.645 | 1.421 | 0.147 | 1.129 | 34.893 |
| fixed-fine | 11 | 18 | 32 | 22 | 18 | 31/32 | 32 | 0 | 0.573 | 0.564 | 1.099 | 1.362 | 1.246 | 0.175 | 0.853 | 42.183 |
| fixed-guides | 10 | 12 | 30 | 24 | 15 | 29/30 | 32 | 0 | 0.691 | 0.668 | 1.424 | 1.705 | 1.554 | 0.222 | 1.35 | 46.945 |
| fixed-budget | 8 | 11 | 30 | 23 | 14 | 29/30 | 32 | 0 | 0.773 | 0.736 | 1.501 | 1.764 | 1.85 | 0.249 | 1.264 | 31.883 |

All rows count late or missing outputs as failures. Error averages use available measurements only. A direct row is a single specified build. A fixed row uses that retry behind the common initial build. The stock three-attempt reference has a separate search budget.
