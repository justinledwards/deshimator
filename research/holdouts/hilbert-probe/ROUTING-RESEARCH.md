# Routing ideas for deterministic geometric feature graphs (2026-12-29)

Justin suggested Hilbert-like 3D probes and graph routing to discover
intersections, followed by modern shortest-path / multiobjective routing
techniques.

Useful publications (primary sources):
- Dibbelt, Strasser, Wagner, Customizable Contraction Hierarchies (2014),
  https://arxiv.org/abs/1402.0402 : separate topology preprocessing and
  frequent weight customization. 2025 survey,
  https://arxiv.org/abs/2502.10519 , includes engineering and completeness.
  Hypothesis: build sparse feature graph once, then update weights for
  curvature, continuity, thickness and error evidence.
- Customizable Contraction Hierarchies with Turn Costs (2020),
  https://drops.dagstuhl.de/entities/document/10.4230/OASIcs.ATMOS.2020.9 :
  encode directional/turn penalties, but edge-based-expanded networks can
  substantially increase preprocessing/customization costs. Try native
  sparse directional states first rather than importing road assumptions.
- Separator-Based Alternative Paths in Customizable Contraction Hierarchies
  (2025), https://drops.dagstuhl.de/entities/document/10.4230/OASIcs.ATMOS.2025.12 :
  retain competing routes and score each for geometric support, constraint
  compatibility, compactness and reconstruction residuals.
- Multi-Criteria Route Planning with Little Regret (2025),
  https://drops.dagstuhl.de/entities/document/10.4230/OASIcs.ATMOS.2025.13 :
  route selection with quality guarantees in multi-objective preference
  space. Hypothesis: filter alternative guide paths by fit vs length vs
  curvature/turns before costly surface solves.
- Pawellek et al., Distance-Based Smoothing of Curves on Surface Meshes
  (2024), https://vc.cs.ovgu.de/assets/publications/2024/Pawellek_2024_CGF.pdf :
  transform jagged shortest paths into smoother intrinsic paths, using
  distance to original curve and a modified metric. Good fit to smooth
  guide curves without creating shortcuts across thin folds.
- Ma, Wang, Hou, Reducing Search Regions for Fast Detection of Exact
  Point-to-Point Geodesic Paths on Meshes (2025),
  https://doi.org/10.1109/TVCG.2024.3466242 :
  coarse simplified mesh path predicts a narrow search corridor; their
  reported speedups apply to their tests, not yet Deshimator. Use a
  coarse-to-fine path hierarchy and measure actual acceleration.
- Differentiable Geodesic Distance for Intrinsic Minimization on Triangle
  Meshes (2024), https://arxiv.org/abs/2404.18610 : Newton-type distance
  minimization, joint curves/network/surface; potential continuous
  refinement after sparse graph routing, not a drop-in fast global solver.

Proposed order, not measured yet: exact mesh adjacency + feature evidence
-> sparse seed graph and graph components/cycles -> multi-source
Dijkstra/A* with nonnegative length/tangent/curvature weights -> candidate
alternative routes with turn-state and bounded uncertainty -> spline fit
plus surface-distance, topology and geometry holdout -> coarse-to-fine
corridor or CCH only if profiling shows repeated query cost dominates.
Never infer that proximity across a fold means connection. Keep source
triangle/feature graph as discovery evidence; serialize only the compact
validated geometric recipe. Benchmark on rotated meshes and previously
unseen cases, including ambiguous intersections.
