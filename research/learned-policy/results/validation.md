# Validation outcomes

12 cases, 84 measured attempts, 84 exact DSH replays.

Each error is in multiples of the declared surface tolerance. F and R are area P95, H is high-curvature P95, and L is worst local P95. B is maximum bounds or span error. V is volume-equivalent displacement for applicable cases only. The peak is the largest of these ratios on a case. Times sum the selected builds, diagnostics and replays. The oracle has hindsight access to all tested actions.

## Equal candidate slots

| Policy | Strict | Geometry | Topology | Budget | Bounds | V pass / applicable | Replay | Late | Mean F | Mean R | Mean H | Mean L | Mean B | Mean V | Median peak | Wall s |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| probe | 2 | 6 | 11 | 5 | 6 | 10/11 | 12 | 0 | 1.007 | 0.902 | 2.688 | 2.843 | 5.376 | 0.37 | 1.134 | 8.656 |
| rule | 3 | 6 | 12 | 8 | 6 | 12/12 | 12 | 0 | 0.698 | 0.672 | 1.909 | 2.037 | 3.078 | 0.198 | 1.071 | 15.087 |
| source | 3 | 6 | 12 | 8 | 6 | 12/12 | 12 | 0 | 0.617 | 0.588 | 1.772 | 1.856 | 2.92 | 0.163 | 1.071 | 16.655 |
| unsigned | 3 | 6 | 12 | 8 | 6 | 12/12 | 12 | 0 | 0.635 | 0.606 | 1.756 | 1.887 | 2.967 | 0.186 | 1.075 | 18.601 |
| learned | 3 | 6 | 12 | 8 | 6 | 12/12 | 12 | 0 | 0.635 | 0.606 | 1.756 | 1.887 | 2.967 | 0.186 | 1.075 | 18.601 |
| oracle | 3 | 6 | 12 | 7 | 6 | 12/12 | 12 | 0 | 0.58 | 0.553 | 1.723 | 1.816 | 2.845 | 0.145 | 0.973 | 16.307 |
| fixed-edge | 2 | 6 | 11 | 5 | 6 | 10/11 | 12 | 0 | 1.007 | 0.903 | 2.687 | 2.834 | 5.358 | 0.364 | 1.134 | 14.32 |
| fixed-move | 3 | 6 | 11 | 6 | 6 | 11/11 | 12 | 0 | 0.764 | 0.632 | 2.531 | 2.673 | 4.921 | 0.178 | 0.972 | 14.06 |
| fixed-joint | 3 | 6 | 11 | 6 | 6 | 11/11 | 12 | 0 | 0.793 | 0.639 | 2.582 | 2.653 | 5.103 | 0.169 | 0.955 | 14.751 |
| fixed-fine | 3 | 6 | 12 | 8 | 6 | 12/12 | 12 | 0 | 0.603 | 0.576 | 1.729 | 1.844 | 2.87 | 0.157 | 1.038 | 17.682 |
| fixed-guides | 3 | 6 | 12 | 7 | 6 | 11/12 | 12 | 0 | 1.05 | 0.845 | 2.776 | 3.182 | 5.343 | 0.303 | 1.071 | 19.269 |
| fixed-budget | 3 | 6 | 11 | 8 | 6 | 11/11 | 12 | 0 | 0.895 | 0.784 | 2.693 | 2.827 | 5.296 | 0.264 | 1.174 | 13.38 |
| direct-probe | 2 | 6 | 11 | 5 | 6 | 10/11 | 12 | 0 | 1.007 | 0.902 | 2.688 | 2.843 | 5.376 | 0.37 | 1.134 | 8.556 |
| direct-edge | 2 | 5 | 11 | 5 | 5 | 10/11 | 12 | 0 | 0.985 | 0.87 | 2.696 | 2.894 | 5.524 | 0.325 | 1.168 | 6.857 |
| direct-move | 3 | 6 | 11 | 6 | 6 | 11/11 | 12 | 0 | 0.73 | 0.599 | 2.503 | 2.627 | 4.865 | 0.152 | 0.972 | 6.544 |
| direct-joint | 3 | 6 | 11 | 6 | 6 | 11/11 | 12 | 0 | 0.757 | 0.603 | 2.551 | 2.607 | 5.045 | 0.141 | 0.955 | 7.341 |
| direct-fine | 3 | 5 | 12 | 8 | 6 | 12/12 | 12 | 0 | 0.562 | 0.534 | 1.688 | 1.825 | 2.783 | 0.127 | 1.126 | 10.725 |
| direct-guides | 3 | 3 | 12 | 9 | 5 | 12/12 | 12 | 0 | 0.922 | 0.713 | 2.701 | 3.118 | 5.709 | 0.166 | 1.533 | 13.589 |
| direct-budget | 3 | 3 | 10 | 9 | 5 | 10/10 | 12 | 0 | 1.364 | 1.08 | 3.303 | 3.749 | 5.342 | 0.177 | 1.581 | 5.658 |

All rows count late or missing outputs as failures. Error averages use available measurements only. A direct row is a single specified build. A fixed row uses that retry behind the common initial build. The stock three-attempt reference has a separate search budget.
