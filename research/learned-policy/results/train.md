# Train outcomes

40 cases, 280 measured attempts, 280 exact DSH replays.

Each error is in multiples of the declared surface tolerance. F and R are area P95, H is high-curvature P95, and L is worst local P95. B is maximum bounds or span error. V is volume-equivalent displacement for applicable cases only. The peak is the largest of these ratios on a case. Times sum the selected builds, diagnostics and replays. The oracle has hindsight access to all tested actions.

## Equal candidate slots

| Policy | Strict | Geometry | Topology | Budget | Bounds | V pass / applicable | Replay | Late | Mean F | Mean R | Mean H | Mean L | Mean B | Mean V | Median peak | Wall s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| probe | 12 | 23 | 40 | 19 | 25 | 36/40 | 40 | 0 | 0.776 | 0.768 | 1.228 | 1.552 | 1.669 | 0.33 | 0.915 | 26.455 |
| rule | 22 | 27 | 40 | 29 | 30 | 38/40 | 40 | 0 | 0.657 | 0.652 | 1.057 | 1.335 | 1.377 | 0.241 | 0.847 | 42.695 |
| source | 24 | 29 | 40 | 31 | 32 | 39/40 | 40 | 0 | 0.589 | 0.587 | 1.005 | 1.253 | 1.234 | 0.174 | 0.784 | 52.422 |
| unsigned | 24 | 30 | 40 | 29 | 32 | 40/40 | 40 | 0 | 0.571 | 0.568 | 0.944 | 1.22 | 1.126 | 0.176 | 0.825 | 52.063 |
| learned | 24 | 30 | 40 | 30 | 32 | 38/40 | 40 | 0 | 0.608 | 0.603 | 0.992 | 1.248 | 1.209 | 0.202 | 0.825 | 53.325 |
| oracle | 24 | 30 | 40 | 29 | 31 | 40/40 | 40 | 0 | 0.561 | 0.557 | 0.953 | 1.2 | 1.059 | 0.16 | 0.725 | 47.102 |
| fixed-edge | 13 | 24 | 40 | 19 | 26 | 36/40 | 40 | 0 | 0.774 | 0.766 | 1.214 | 1.527 | 1.631 | 0.324 | 0.873 | 42.277 |
| fixed-move | 17 | 28 | 40 | 23 | 28 | 40/40 | 40 | 0 | 0.558 | 0.55 | 1.039 | 1.304 | 1.313 | 0.161 | 0.756 | 41.255 |
| fixed-joint | 17 | 28 | 40 | 23 | 28 | 40/40 | 40 | 0 | 0.579 | 0.573 | 1.046 | 1.296 | 1.249 | 0.162 | 0.786 | 43.038 |
| fixed-fine | 22 | 29 | 40 | 28 | 32 | 39/40 | 40 | 0 | 0.575 | 0.571 | 0.928 | 1.251 | 1.075 | 0.176 | 0.784 | 50.305 |
| fixed-guides | 22 | 25 | 40 | 32 | 26 | 38/40 | 40 | 0 | 0.691 | 0.681 | 1.182 | 1.477 | 1.39 | 0.219 | 0.889 | 58.009 |
| fixed-budget | 21 | 25 | 40 | 30 | 28 | 38/40 | 40 | 0 | 0.715 | 0.706 | 1.206 | 1.527 | 1.406 | 0.261 | 0.915 | 39.651 |
| direct-probe | 12 | 23 | 40 | 19 | 25 | 36/40 | 40 | 0 | 0.776 | 0.768 | 1.228 | 1.552 | 1.669 | 0.33 | 0.915 | 26.111 |
| direct-edge | 12 | 21 | 40 | 19 | 23 | 36/40 | 40 | 0 | 0.77 | 0.759 | 1.218 | 1.558 | 1.763 | 0.309 | 0.966 | 22.394 |
| direct-move | 17 | 28 | 40 | 23 | 28 | 40/40 | 40 | 0 | 0.506 | 0.499 | 0.988 | 1.236 | 1.239 | 0.129 | 0.654 | 21.027 |
| direct-joint | 17 | 28 | 40 | 23 | 28 | 40/40 | 40 | 0 | 0.512 | 0.505 | 0.991 | 1.245 | 1.18 | 0.121 | 0.69 | 23.491 |
| direct-fine | 22 | 29 | 40 | 28 | 32 | 39/40 | 40 | 0 | 0.519 | 0.515 | 0.856 | 1.171 | 1.011 | 0.14 | 0.733 | 33.214 |
| direct-guides | 20 | 20 | 40 | 33 | 25 | 39/40 | 40 | 0 | 0.656 | 0.644 | 1.177 | 1.618 | 1.454 | 0.159 | 1.01 | 46.926 |
| direct-budget | 19 | 19 | 40 | 35 | 26 | 38/40 | 40 | 0 | 0.761 | 0.744 | 1.331 | 1.857 | 1.679 | 0.193 | 1.162 | 18.525 |

All rows count late or missing outputs as failures. Error averages use available measurements only. A direct row is a single specified build. A fixed row uses that retry behind the common initial build. The stock three-attempt reference has a separate search budget.
