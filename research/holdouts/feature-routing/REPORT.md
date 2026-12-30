# Fast graph feasibility decisions before expensive feature solving
Justin requested a fast decision branch inspired by modern routing and
trip planning. Reuse exact local mesh connectivity, rather than fitting
every candidate spline. The experiment constructs a normalized welded
vertex graph, strong-feature subgraph (dihedral >20 degrees or boundary),
nonnegative length-plus-feature cost, and component membership. Candidate
join budgets are fixed at 1.35x or 2x Euclidean chord. This is a
feasibility decision, not a demonstration that its chosen routes are
true design features; accepted joins must subsequently be fitted,
compared to source and checked against other geometry.

Compare full exact Dijkstra with three-stage decision:
1. Different connected components: reject without search.
2. Admissible geometric lower bound (optionally landmark distances
   precomputed on the length-only metric): reject when above budget.
3. Try bounded A* on strong-feature graph, then on full graph if
   no restricted path fits. A restricted-path failure is not a full
   graph rejection.
This is a lightweight precursor to CCH, not a full CCH implementation.

## Fixed corpus
21/25 have locally unambiguous vertex adjacency (4 rejected due local
nonmanifold/degenerate/fan/winding defects: Benchy and rotated, 3DTrenchy,
LowPoly_Trenchy). It can route on existing open surfaces and on
locally manifold but geometrically intersecting shells, without
certifying solid validity. Each supported mesh supplies 48
deterministic candidate joins (1008 total), including near and
longer queries, same cases across all arms.

| Result | No landmarks | Four landmarks | No landmarks + chain index |
|---|---:|---:|---:|
| Exact decision mismatches | 0/1008 | 0/1008 | 0/1008 |
| Feasible | 348 | 348 | 348 |
| Component rejections | 76 | 76 | 76 |
| Additional lower-bound rejections | 0 | 34 | 0 |
| Strong feature route accepted | 329 | 329 | 286 + 43 chain |
| Bounded full graph accepted | 19 | 19 | 19 |
| Full Dijkstra nodes popped | 961889 | 961889 | 961889 |
| Decision branch nodes popped | 130113 | 104256 | 129932 |
| Dijkstra total query ms | 162.25 | 157.07 | 165.70 |
| Branch total query ms | 23.37 | 20.18 | 23.79 |
| Common graph prep ms | 115.60 | 119.64 | 120.67 |
| Landmark prep ms | 1.58 | 90.60 | ~1.6 |
| Chain prep ms | 0 | 0 | 2.72 |

The lightweight branch yielded a 6.94x aggregate query speedup and 86.5%
fewer popped nodes, excluding common input validation/graph creation.
Median of per-model median query latency: 7.50→0.875 microseconds.
Median of per-model P95: 215.83→38.0 microseconds. Common input check
was 172.79ms total, so full pipeline including common graph prep is
about 1.45x faster for this batch, not 7x. Four landmarks help queries
slightly, but their 90ms preparation is not justified for 48 per model.
Use no landmarks for short batches; consider reusable CCH-style
hierarchies only when repeated searches and cost changes amortize setup.

## Nonbranching strong feature chain contraction
Inspired by reducing an existing routing graph, index components in
which every active vertex has degree 1 or 2. A chain uses a prefix
cost difference; a cycle uses the smaller of the two directional
distances. A valid restricted route below budget accepts immediately;
if too long, fallback to full bounded search. Values close to a
floating-point threshold use original search. This covered 17,564 of
44,038 strong vertices and 5,233 chains/cycles; 43 joins accepted
in O(1), 35/48 on annular bore. No overall speed gain in the fixed
batch (setup plus similar query time). Keep it opt-in for rings,
repeated queries or richer graph contraction.

These measurements are on the fixed diagnostic corpus, not
independent blind feature labels, and no spline path is yet exported.
Future work should route alternative hypotheses, preserve direction
and turn states, fit/smooth the on-surface curves, compare continuous
surface error and reject low-evidence paths. Separate geometry-fit
and topology gates remain authoritative. Literature in
../hilbert-probe/ROUTING-RESEARCH.md. See PROTOCOL.md and
CHAIN-PROTOCOL.md and both JSONL files. Tests include exact feasible
decision agreement and path/cycle prefix distances.
