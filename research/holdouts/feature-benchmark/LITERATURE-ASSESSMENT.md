# Short assessment: reproducibility, dependencies/licences, and algorithm lessons

## Practical reproducibility and cost of this benchmark

- **Our method (`cmd/feature-guides`)**: Go 1.26.8, module `deshimator`, no
  third-party Go dependencies.  A separate CLI process costs roughly
  5–12 ms of process/JSON overhead on supported meshes; the extraction itself
  ran in 0.6–600 ms per model on this host (median 79 ms internal on the 22
  benchmark models).  Output is deterministic geometry: the new binary's
  default (no `-profile`) stdout matched the binary built from commit
  `6338275` byte-for-byte on all 22 models (22/22).  The `-router=false`
  ablation is a pure config switch and produced identical guide geometry on
  all 22 models (0 accepted joins).
- **Classical dihedral baseline (`baseline_dihedral.py`)**: Python standard
  library only, written from scratch; no solver imports.  As a separate
  Python process it pays about 35–46 ms of interpreter/JSON startup overhead,
  which dominates its 0.2–29 ms internal geometry time on small meshes but
  is small beside 0.8–1.2 s internal time on large STL meshes.  It is easy to
  reproduce and inspect, and applies fixed 20°/30° thresholds identically to
  every model.
- **CGAL ridge/crest baseline (`ridge_cgal.cpp`)**: The source is small, but
  its dependency/licence cost is high: CGAL 6.1.1 `Ridges_3` and
  `Jet_fitting_3`, Boost headers, Eigen, and GMP/MPFR headers/libraries.  On
  this host those were extracted from Ubuntu `.deb` packages under
  `.bench-tmp` (not committed).  CGAL `Ridges_3`/`Jet_fitting_3` are
  GPL-3.0-or-later or commercial; a separately built binary has negligible
  process overhead (~2–4 ms) but internal time ranges from 0.03 s to 3.7 s
  on the CC0 meshes.  CGAL's `Surface_mesh` refused the non-manifold
  `3DBenchy.stl` after exact welding (552 faces), and CGAL's ridge
  postcondition required a documented deterministic floor on exactly zero
  third-order extremalities (`abs(b) < 1e-12 * max|b|`).  This makes the
  CGAL baseline useful as a classical reference but materially heavier and
  less transparent than the dihedral or our Go implementation.
- **Metrics harness (`metrics.py`, `run_benchmark.py`)**: Python standard
  library only; all methods are invoked as separate processes and every
  metric uses the same source-coordinate polyline representation and
  bounding-box-diagonal normalization.  Raw JSON is reproducible from
  read-only external paths; external datasets were not copied into the
  repository.  Main limitations are the absence of public SHREC'19
  annotations and the refusal of our solver on the only available real-CAD
  truth model (ABC sample 00000050), so the independent-supervision result is
  currently a failure audit of that refusal plus baseline numbers on the
  same truth, not a positive real-CAD result for our method.  Synthetic
  fixtures are self-generated (self-consistency only), and CC0 meshes have
  no truth labels (runtime/compactness only).

## Algorithm lessons from related work

- **Hildebrandt, Polthier, Wardetzky, “Smooth Feature Lines on Surface
  Meshes”, SGP 2005**
  ([ACM DL](https://dl.acm.org/doi/abs/10.5555/1281920.1281935#1)):
  stable feature-line extraction comes from principal-curvature extrema plus
  filtering of higher-order derivatives, not from raw local thresholds.
  Lesson for this work: our crease/plane-transition thresholds and sparse
  curvature tracing are sensitive to tessellation and to curvature
  estimation noise; the Lu-style experiment showed that a naive local
  quadric residual filter can drop genuine low-curvature guides (12/208
  synthetic guides lost).  Higher-order derivative filtering and
  scale-aware curvature estimation are the right direction rather than
  lowering thresholds per model.
- **Lu, Guo, Xiao, Wang, Zhang, Yan, “Extracting Cycle-aware Feature Curve
  Networks from 3D Models”, Computer-Aided Design 131 (2021) 102949**
  ([DOI](https://doi.org/10.1016/j.cad.2020.102949)):
  uses quadric surface fitting on neighboring regions to extract complete
  feature-curve networks, discover cycles, and produce segmentation.  Lesson:
  neighboring-surface fits are useful for precision (in our experiment they
  raised ridge precision on ABC from 0.285 to 0.941 at 1% tolerance) but a
  residual threshold alone is too blunt: recall fell from 0.652 to 0.110 and
  F1 dropped; extension recovered some length (F1 0.397→0.255 at 1%, still
  below unfiltered ridge) but not enough.  Cycle/topology constraints should
  accompany fitting; our route-join stage currently accepts zero joins and
  cannot substitute for cycle-aware completion.
- **Gehre, Lim, Kobbelt, “Adapting Feature Curve Networks to a Prescribed
  Scale”, Computer Graphics Forum 2016**
  ([Wiley](https://onlinelibrary.wiley.com/doi/10.1111/cgf.12834#1)):
  treats meaningfulness of a feature network as a global scale problem and
  uses constrained global optimization to remove segments that represent
  features below a prescribed scale.  Lesson: our fixed minimum length
  (1.5% diagonal) and 192-guide cap are local heuristics; on dense CC0 meshes
  4,532 CC0 candidate sections were truncated in earlier audits (M3 audit),
  and our CC0 runs still report hundreds of truncations per mesh.  A scale-conforming global selection objective is needed
  before compactness numbers can be read as intelligent pruning rather than
  a cap effect.
- **Cao, Xu, Wu, Koo, “Shape Aware Wireframe Generation for Meshes”,
  Computer-Aided Design and Applications 2023 (online 2022)**
  ([Semantic Scholar](https://www.semanticscholar.org/paper/Shape-Aware-Wireframe-Generation-for-Meshes-Cao-Xu/d1611b43c8dd2d54d617800149c0788eaab58c9d#1)):
  wireframe-oriented generation emphasizes compact, shape-aware line
  structures rather than raw dense edge soups.  Lesson: our size-matched
  comparison (equal guide count / equal total length) is the relevant way to
  compare compact splines against dense polylines; full-output precision is
  confounded by guide count (on ABC ridge emits 4,173 guides / 14,675
  polyline vertices vs dihedral20's 213 guides / 2,459 vertices).  Even when
  size-matched, compactness should be judged together with junction/loop
  fidelity, not only total length.
- **Xu et al., “RFEPS: Reconstructing Feature-line Equipped Polygonal
  Surface”, SIGGRAPH Asia 2022** ([arXiv](https://arxiv.org/abs/2212.03600);
  [project page](https://www.cse.wustl.edu/~taoju/research/rfeps.pdf)):
  multistage point-cloud reconstruction using local planarity denoising,
  feature-line extraction, and feature-preserving surface reconstruction.
  Lesson: feature-line extraction is an intermediate step; evaluation should
  include surface/patch coverage and retained features after reconstruction,
  not only guide P/R.  Our output is guides-only/source-derived and makes no
  surface-reconstruction or CAD-intent claim; ABC's refusal is a preprocessing
  failure that must be fixed before any real-CAD reconstruction evaluation.
- **Cai, Ye, Cao, Chen, “FACE: Feature-preserving CAD model surface
  reconstruction”, Graphical Models 136 (2024) 101230**
  ([ACM DL](https://dl.acm.org/doi/10.1016/j.gmod.2024.101230#1)):
  couples feature-region detection (discrete optimal transport), dense
  feature-line points, and advancing-front reconstruction.  Lesson: feature
  extraction and reconstruction are coupled; downstream feature retention is
  a stronger test than standalone curve precision.  Equal patch oriented
  coverage and recognized-feature retention should be measured once a
  reconstruction stage exists.
- **Guo et al., “ComplexGen: CAD Reconstruction by B-Rep Chain Complex
  Generation”, ACM TOG (SIGGRAPH 2022)** ([arXiv](https://arxiv.org/abs/2205.14573)):
  learns global B-rep chain complexes (vertices, edges, loops, faces) rather
  than isolated edges.  Lesson: junction/loop/topology consistency is
  central to CAD reconstruction; our metrics now report junction degrees and
  closed-loop fidelity, but our solver still needs complete cycles/patch
  structure.  Learned approaches also need external annotated data that is
  not publicly available here.
- **ABRA-CAD (Ramanathan, Muthuganapathy, arXiv:2611.37420)**
  ([arXiv](https://browse-export.arxiv.org/pdf/2611.37420)):
  geometry-guided CAD solid/construction-program reconstruction; the
  benchmark facts supplied for this audit are 274/748 mesh boundary passes
  and 338 s search alone.  It is **not** a lightweight baseline.  Lesson:
  compare at the level of equal patch oriented coverage and recognized
  feature retention rather than mesh boundary pass counts; our benchmark
  therefore sticks to explicit feature-guide metrics and labels any
  reconstruction claim as future work.
- **QuadWild / xfield_tracer** ([GitHub](https://github.com/nicopietroni/xfield_tracer#1)):
  feature-line-driven quad remeshing defines a feature-aligned cross field
  and coarse patch layout where all feature lines are represented as patch
  boundaries.  Lesson: feature lines must be complete and topologically
  consistent to drive field tracing; missing loops/junctions (as in our ABC
  refusal and dihedral-kink endpoint errors) would break quad patch layout.
  This is a natural downstream test for our compact spline guides, but it
  requires additional heavy dependencies and is not a lightweight comparison
  here.

## Bottom line

The most actionable lesson is that a local geometric detector alone is not
enough: our source-derived guides fit synthetic analytic truth extremely
well and compactly, but the solver's exact-weld preprocessing rejects the
only independent real-CAD annotated mesh we could obtain, and simple
neighbor-surface filtering/extension helps precision at a large recall cost.
The next engineering steps should be (1) diagnose/fix the welding-induced
non-manifold rejection without relaxing the manifold gate, (2) test on a
larger directly downloadable annotated CAD cohort, and (3) evaluate
patch/surface retention (RFEPS/FACE/QuadWild-style) once reconstruction is in
scope.
