# Independent feature-guide audit and classical baselines

**Publication note:** The original isolated benchmark commit was `5eefdef`. Only code and aggregate prose are included here; raw feature coordinates and full JSON metrics (which can include externally owned model geometry) remain on the test machine. Reproduce the results using legally obtained inputs and the commands below.

Branch `dsh/feature-bench` (based on `6338275`), **benchmark + honest audit**.
This work does not upgrade the solver, does not tune thresholds per model, and
does not force joins.  Existing solver/CLI tests stay green; field/simplify/
repair/classifier/sign-witness were not touched.  No push and no
`main`/`research` edits.

## 1. Headline findings (read this first)

1. **The only independent real-CAD truth available (ABC sample 00000050)
   exposes a real preprocessing failure of our extractor.**  The raw OBJ is
   closed-manifold with 3 shell components (22,335 vertices / 44,694 faces),
   but it contains three pairs of duplicated vertex positions
   (`v4/v1612`, `v61/v428`, `v427/v1613`).  `Normalize` exact-welds identical
   positions (22,332 vertices) and this merges two closed shells along a seam,
   creating **2 non-manifold edges** (`(4,427)` and `(61,427)`, each incident
   to 4 faces).  `ExtractFeatureGuides` therefore returns
   `supported=false`, `rejection_reason=nonmanifold_or_ambiguous_vertex_graph`,
   **0 guides, 0 length, recall 0, precision 0**, while the truth has 77 sharp
   curves (13 closed, 64 open) of total length 1,876.85 (13.91× diagonal).
   This is reported as a failure, not hidden or repaired.
2. **On that same ABC truth the classical dihedral chain baselines are strong**
   (fixed 20°: P/R/F1 = 0.983/1.000/0.991 at 0.5%, 0.998/1.000/0.999 at 1%,
   1.000/1.000/1.000 at 2%; fixed 30°: 0.990/1.000/0.995 at 0.5%), while the
   CGAL crest-line baseline is noisy over-dense (4,173 guides; P/R/F1 =
   0.222/0.470/0.301 at 0.5%, 0.285/0.652/0.397 at 1%, 0.682/1.000/0.811 at
   2%).  Our method cannot participate positively on real CAD truth until the
   weld/rejection issue is addressed.
3. **On the repo's own synthetic fixtures (self-consistency, not independent
   truth)** our method scores P/R/F1 = 1.000 at all three tolerances with
   208/208 GT curves matched, 56/56 junctions exact-degree matched, 104/104
   closed GT loops matched by closed guides, 104 mutual open endpoint pairs,
   median endpoint error ≈1.29e-8 D and median tangent error ≈4.74e-6° (max 2.81°);
   FP=FN=0.  It uses 208 compact guides (652 control points, 69,724 serialized
   compact bytes) versus 4 dihedral guides and 852 ridge guides.
4. **Router ablation:** `-router=false` disables the bounded candidate-join
   stage; guide geometry is identical with router on/off on all 22 benchmark
   models (22/22), and **join acceptance is 0 on every model** (router-on
   evaluated 768 candidate anchors total, 179 alternative paths, accepted 0).
   The routing stage costs a median 0.108 ms/model; it is currently an
   evidence/rejection profiler, not a source of extra guides.
5. **Default output byte-identity:** the new binary's default stdout (without
   `-profile`) is byte-identical to the `6338275` binary on all 22 models
   (22/22).
6. **CC0 runtime/compactness (11 actual files, no truth labels):** our solver
   supports 8/11 (refuses `3DBenchy`, `3DTrenchy`, `LowPoly_Trenchy` with
   `nonmanifold_or_ambiguous_vertex_graph`); dihedral20 supports 11/11; CGAL
   crest supports 10/11 (refuses `3DBenchy` because `Surface_mesh` cannot add
   552 faces after exact weld).  On supported CC0 models our median wall is
   160 ms (total supported wall 1,639 ms), vs dihedral20 3,230 ms / ridge
   5,688 ms; compactness is much lower (1,361 guides / 4,538 control points /
   364,716 compact bytes vs dihedral20 12,196 guides / 66,143 points and ridge
   24,703 guides / 112,714 points).  No geometry/truth claim is made for CC0.
7. **Lu-style neighboring-surface filter/extension experiment:** naive local
   quadric residual filtering raises ridge precision on ABC from 0.285 to
   0.941 at 1% but collapses recall 0.652→0.110 and F1 0.397→0.197; extension
   recovers some recall (F1 0.255 at 1%, 0.447 at 2%, still below unfiltered
   ridge 0.811 at 2%).  On synthetic fixtures the same filter drops 12/208
   true guides of our perfect extractor (recall 1.000→0.900 at 1%).  Details
   in §8.

## 2. Datasets, hashes and licences (external files read-only, not committed)

Diagonal used everywhere is the **source mesh vertex AABB diagonal** `D`
(identical to the normalization used by the solver); tolerances are exact
fractions of this `D`: `0.5% = 0.005D`, `1% = 0.01D`, `2% = 0.02D`.

| Source | Path (read-only) | SHA256 / notes | Licence / use |
|---|---|---|---|
| ABC sample 00000050 mesh | `/mnt/allflash/deshimator-qa/datasets/abc/sample_00000050/00000050_80d90bfdd2e74e709956122a_trimesh_000.obj` | `dfe53057f79d895b69025eed376ad8b759fb4d8224b8d4c9369036496b1733be` (5,079,522 B; 22,335 v / 44,694 f; AABB diagonal `D=134.9337744085778`) | Only directly available real-CAD annotated sample; model owned by creator, Onshape Terms of Use 1.g.ii; ABC dataset code MIT. Committed nowhere. |
| ABC sharp truth | `...features_000.yml` | `4c15e5263c10276e4aa38bfca0a1b2b71af82e83241c7e71125ce46dcf459cd7` (1,658,268 B) | Truth = `sharp: true` curves: 77 total = 47 Circle (13 full 360° closed, 34 partial arcs) + 30 Line; `vert_indices` are 1-based OBJ vertex indices. |
| ABC step/metadata/stats | `...step_000.step`, `...metadata_000.yml`, `...stats_000.yml` | `579e4b3e...a60c`, `9ab35367...662c`, `c472729b...aed9` (full hashes in `results/benchmark_results.json`) | Provenance only; no geometry truth from STEP. `stats`/`bbox` diag is not used for normalization; mesh AABB diag is. |
| SHREC'19 sample | `/mnt/allflash/deshimator-qa/datasets/shrec19/sh19FC_samples.zip` | `44ac5223c67cf603c15bca40a91324a8f61c291506414ade76ad4c5ed5b62dfe` (4,274,569 B; `ex1.off` 25,396 v / 49,999 f, `ex2.off`, **no labels**) | Annotated dataset is registration/email-only; public sample unannotated. **Not used as truth; not ingested into scores** (current CLI has no OFF reader; optional runtime use skipped). |
| Synthetic fixtures | `research/holdouts/feature-routes/fixtures/` (10 STL + GT JSON) | Self-generated repo fixtures; manifest hashes in fixture `manifest.json` | Not independent external truth; used as separate self-consistency check. `close_folds` has empty GT guides (fold-bridge sanity only) and is excluded from P/R aggregates. |
| CC0 meshes (11 files, not 20) | `/mnt/allflash/deshimator-qa/inputs/cc0/` | `3DBenchy.stl` `6ab57f1c...e97e`, `3DTrenchy.stl` `44c42574...4941`, `LowPoly_Trenchy.stl` `2f3c1498...a7af`, `bananas.stl` `1b0225fc...19b0`, `carved-wooden-elephant.stl` `31602fe1...07ff`, `ceramic-pot.stl` `bb73367b...5327`, `croissant.stl` `0a453406...bd52`, `food-apple-01.stl` `99e9876f...c226`, `rubber-duck-toy.stl` `c832cda1...54f2`, `simple-gear-wheel.stl` `59e3ef9b...1150`, `utah-teapot-solid.stl` `0ba068b3...ce15` (full hashes in results JSON) | No ground-truth feature curves; runtime/compactness only. Directory actually contains 11 meshes on monolith (not 20). |
| CGAL baseline deps | Ubuntu `libcgal-dev 6.1.1-2`, Boost headers 1.90, Eigen 3.4, GMP/MPFR dev debs extracted under `.bench-tmp` | Not committed; downloaded via `apt-get download` on monolith | CGAL `Ridges_3`/`Jet_fitting_3` are **GPL-3.0-or-later or commercial**; separate process binary compiled locally only. |

ABC note: the raw OBJ is closed 2-manifold with 3 connected components
(25,496 / 17,756 / 1,442 faces).  The solver's exact-position welding creates
the 2 non-manifold edges described in §1; the independent metric diagonal is
`D=134.9337744085778` from the raw vertex AABB.  Truth normalization/sampling
uses `vert_indices` directly (no welding).

## 3. Methods, ablations and exact commands

### 3.1 Our extractor and ablation flag

Changed only:
- `solver/feature_routes.go`: added `FeatureRouteConfig.DisableRouter bool`
  (default false) and wrapped the existing candidate-join block
  (`frRouteCandidateJoins`) with `if !cfg.DisableRouter { ... }`.
- `cmd/feature-guides/main.go`: added `-router` flag (default `true`), sets
  `cfg.DisableRouter = !*router`.

No thresholds, fitting, caps, routing logic, or output fields were changed.

Build and byte-identity check used:

```bash
# new binary from this branch
TMPDIR=$PWD/.bench-tmp/tmp TMP=$PWD/.bench-tmp/tmp TEMP=$PWD/.bench-tmp/tmp \
GOCACHE=$PWD/.bench-tmp/gocache GOPATH=$PWD/.bench-tmp/gopath \
  go build -o .bench-tmp/bin/feature-guides-new ./cmd/feature-guides

# baseline binary built from 6338275 before any edits (archive-based recipe)
mkdir -p .bench-tmp/src-6338275
git archive 6338275 | tar -x -C .bench-tmp/src-6338275
( cd .bench-tmp/src-6338275 && TMPDIR=$PWD/../tmp TMP=$PWD/../tmp TEMP=$PWD/../tmp \
  GOCACHE=$PWD/../gocache GOPATH=$PWD/../gopath \
  go build -o ../bin/feature-guides-6338275 ./cmd/feature-guides )

# tests/vet
go test ./solver ./cmd/... -count=1
go vet ./solver ./cmd/feature-guides
```

Byte-identity and ablation are verified programmatically by the harness
(`--baseline-feature-guides-bin` and `-router=false` runs); result:
22/22 default stdout SHA256 identical to 6338275; 22/22 router-on/off guide
lists identical; join acceptance 0.

### 3.2 Classical dihedral-chain baseline (separate Python process)

`baseline_dihedral.py` (stdlib only; never imports solver code).  Fixed rules
identical for every model, no per-model tuning, no smoothing, no min-length
filter:
- Load STL with exact position weld (no epsilon), or OBJ by file vertex
  indices (no position weld; preserves ABC annotation indices).
- Unit face normals; shared edge of exactly 2 faces is a feature edge iff
  normal angle is **strictly greater** than fixed threshold **20°** or **30°**.
  Boundary edges (1 face) and non-manifold edges (>2 faces) are excluded and
  counted.
- Link feature edges by vertex adjacency; vertices with feature-graph degree
  != 2 terminate/split chains (degree 1 free end, degree >2 junction); remaining
  all-degree-2 cycles are emitted closed.  No kink splitting, no smoothing.
- Emit raw polylines with per-stage timings.

Command per model: `python3 research/holdouts/feature-benchmark/baseline_dihedral.py --in <mesh> --threshold-deg <20|30> --out <json>`.

### 3.3 CGAL ridge/crest-line baseline (separate C++17 process)

`ridge_cgal.cpp` + `build_ridge.sh` (standard library + CGAL 6.1.1).  Never
links/imports solver code.  Fixed parameters all models:
- Load OBJ by indices or STL exact weld; build `CGAL::Surface_mesh` (manifold
  only; if `add_face` fails, report `supported=false` with skipped face count).
- Area-weighted vertex normals; for each vertex fit a local Monge jet
  (`CGAL::Monge_via_jet_fitting`, degree 3, Monge order 3) on its **2-ring**
  graph neighborhood, expanded one ring at a time only until ≥10 points or
  component exhausted; <10 points or non-finite fit marked skipped; a
  deterministic tangent frame fallback is used only for zero principal
  directions.
- Orient maximal principal direction field by BFS sign propagation over mesh
  edges (flipping `d1,d2` and negating `b0,b3` together).
- `CGAL::Ridge_approximation` mode `crest` (`compute_crest_ridges`,
  `Ridge_order_3`), no strength/length filtering, no smoothing beyond jet-fit.
- **Documented CGAL workaround:** exact zero third-order extremalities
  (`b0/b3`) at planar/umbilic vertices violate CGAL's 0-or-2-crossed-edge
  postcondition (one-crossed-edge facets of two zero-b + one non-zero-b
  vertex).  We floor `|b| < 1e-12*max|b|` to ±floor (29,414 b-values on ABC
  affected).  This is fixed, not per-model tuning, and is recorded in output.
- Closed loop detected only if ≥3 points and endpoint gap ≤1e-6 D.

Build used on monolith (no root; packages downloaded locally, not committed):

```bash
mkdir -p .bench-tmp/debs .bench-tmp/cgal .bench-tmp/deps
( cd .bench-tmp/debs && apt-get download libcgal-dev libboost-dev libboost1.90-dev \
    libboost-serialization-dev libboost-thread-dev libgmp-dev libmpfr-dev libeigen3-dev )
dpkg-deb -x .bench-tmp/libcgal-dev_6.1.1-2_amd64.deb .bench-tmp/cgal
for f in .bench-tmp/debs/*.deb; do dpkg-deb -x "$f" .bench-tmp/deps; done
CGAL_INC="$PWD/.bench-tmp/cgal/usr/include" \
DEPS_INC="$PWD/.bench-tmp/deps/usr/include" \
EIGEN_INC="$PWD/.bench-tmp/deps/usr/include/eigen3" \
DEPS_LIB="$PWD/.bench-tmp/deps/usr/lib/x86_64-linux-gnu" \
  bash research/holdouts/feature-benchmark/build_ridge.sh "$PWD/.bench-tmp/bin/ridge_cgal"
```

(With system apt packages, simply `apt-get install libcgal-dev libboost-dev
libeigen3-dev libgmp-dev libmpfr-dev` and run `build_ridge.sh`.)

Command per model: `.bench-tmp/bin/ridge_cgal --in <mesh> --mode crest --out <json>`.

### 3.4 Full harness and optional Lu experiment

```bash
python3 research/holdouts/feature-benchmark/run_benchmark.py \
  --reps 3 \
  --out research/holdouts/feature-benchmark/results/benchmark_results.json \
  --raw-dir research/holdouts/feature-benchmark/raw
# default binary paths are .bench-tmp/bin/feature-guides-new,
# .bench-tmp/bin/feature-guides-6338275, .bench-tmp/bin/ridge_cgal,
# ABC /mnt/allflash/deshimator-qa/datasets/abc/sample_00000050,
# fixtures research/holdouts/feature-routes/fixtures,
# CC0 /mnt/allflash/deshimator-qa/inputs/cc0.

python3 research/holdouts/feature-benchmark/run_lu_experiment.py \
  --out research/holdouts/feature-benchmark/results/lu_filter_extend_results.json
```

Raw JSON stored in `raw/` (45 files; 8.6 MB): ABC + 8 synthetic GT models ×
5 outputs (`ours_router_on_profile.json`, `ours_router_off_profile.json`,
`dihedral20.json`, `dihedral30.json`, `ridge_crest.json`).  CC0 raw outputs
are not committed (large); their timings/compactness/counts are in
`results/benchmark_results.json`.  The full machine-readable metrics,
per-model timings, abbreviations and ablation details are in
`results/benchmark_results.json` and `results/lu_filter_extend_results.json`.
Total committed additions exclude all external datasets and `.bench-tmp`.

## 4. Metrics definitions (fixed before evaluation)

Implemented in `metrics.py` (stdlib only).  All methods are converted to the
same polyline representation in source coordinates; distances and errors are
fractions of source mesh AABB diagonal `D`; exact tolerances are 0.5%, 1%, 2%
of `D`.

- **Length sampling:** each polyline segment split into `ceil(L/step)` equal
  pieces with `step = 0.00125*D` (0.125% D, i.e. ≤tol/4 at the tightest
  tolerance); piece midpoint distance tested, weighted by piece length; closed
  polylines include implicit last→first segment.  Coverage is a sampled
  approximation with this fixed step.
- **Precision / Recall / FP / FN:** precision = covered extracted length /
  extracted total length; recall = covered truth length / truth total length;
  FP length = extracted total − covered extracted; FN length = truth total −
  covered truth.  Empty predictions give P=R=F1=0 when truth is nonempty.
- **Per-curve match:** a GT curve matches when ≥50% of its length is within
  tol of the union of extracted guides; extracted guide match uses symmetric
  ≥50% of its own length within tol.  Rates = matched / total.
- **Junction fidelity:** open-curve endpoints clustered within the tolerance
  radius (union-find).  Degree = number of endpoint incidences in the cluster;
  clusters with degree≥2 are junctions.  GT/detected junctions greedily matched
  one-to-one by nearest center within the same radius; report any-degree and
  exact-degree match; degree histograms, free endpoints and center errors.
  Interior T-junctions are not counted.  (On ABC at 0.5% D radius=0.675,
  small features merge; 54 GT clusters vs 53 at 1%/2%.)
- **Loop fidelity:** closed GT vs closed detected guide mutual ≥50% coverage
  (each curve ≥50% within tol of the other), assigned greedily one-to-one by
  descending min coverage score; also union ≥50% coverage of closed GT
  curves, closed detected counts/rates.
- **Endpoint/tangent error:** for open GT curves mutually matched (≥50% both
  ways) one-to-one to an open extracted guide (greedy descending min coverage
  score), orientation-agnostic endpoint error =
  min(max(start-start,end-end), max(start-end,end-start))/D; tangent error =
  angle between corresponding endpoint tangents (degrees).  Explicit
  start/end/tangent fields are used when present, else first/last non-zero
  polyline segment.
- **Size matching (pairwise ours vs baseline):** (a) equal guide count
  `N=min(countA,countB)`, longest-first whole guides; (b) equal total guide
  length `L=min(total_lenA,total_lenB)`, longest-first whole guides with the
  final crossing guide cut by prefix arc length to exactly `L` (geometric
  comparison only; not a valid compact primitive).  No partial cutting in (a).
- **Compactness:** guide count, control points (ours = solver control-point
  count; baselines = polyline vertices), polyline vertices, segments, solver
  `compact_bytes` sum, polyline double-xyz bytes (24*vertices), canonical
  polyline geometry JSON bytes (points rounded 12 decimals, separators
  `(",",":")`).

## 5. Independent truth results: ABC sample 00000050

Truth: 77 sharp curves (47 Circle, 30 Line), 13 closed, 64 open, total length
1876.85 = 13.909×D; `D=134.9337744085778`.  Our method: unsupported
(`nonmanifold_or_ambiguous_vertex_graph`), **0 guides**, all metrics P=R=F1=0,
FN=1876.85 (100% missed), 0/77 GT curves, 0/54 junctions, 0/13 loops.

At each tolerance (P/R/F1; FP/FN length; GT curves matched; exact-degree
junctions matched; closed loops matched by closed guide; endpoint/tangent):

| Method | Tol | P / R / F1 | FP / FN length | GT curves | Junctions exact | Closed loops | Open pairs | Endpoint med / max (frac D) | Tangent med / max (°) |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
| **ours_router_on** | 0.5% | 0/0/0 | 0 / 1876.85 | 0/77 | 0/54 | 0/13 | 0 | – | – |
| **ours_router_on** | 1% | 0/0/0 | 0 / 1876.85 | 0/77 | 0/53 | 0/13 | 0 | – | – |
| **ours_router_on** | 2% | 0/0/0 | 0 / 1876.85 | 0/77 | 0/53 | 0/13 | 0 | – | – |
| dihedral20 | 0.5% | 0.983 / 1.000 / 0.991 | 33.97 / 0.00 | 77/77 | 4/54 | 8/13 | 26 | 0.01664 / 0.01664 | 75.00 / 135.00 |
| dihedral20 | 1% | 0.998 / 1.000 / 0.999 | 3.52 / 0.00 | 77/77 | 4/53 | 8/13 | 26 | 0.01664 / 0.01664 | 75.00 / 180.00 |
| dihedral20 | 2% | 1.000 / 1.000 / 1.000 | 0.00 / 0.00 | 77/77 | 4/53 | 8/13 | 28 | 0.01664 / 0.02934 | 75.00 / 180.00 |
| dihedral30 | 0.5% | 0.990 / 1.000 / 0.995 | 19.09 / 0.00 | 77/77 | 5/54 | 8/13 | 6 | 0 / 0.00870 | 0 / 135.00 |
| dihedral30 | 1% | 0.999 / 1.000 / 0.999 | 2.43 / 0.00 | 77/77 | 4/53 | 8/13 | 6 | 0 / 0.00666 | 0 / 180.00 |
| dihedral30 | 2% | 1.000 / 1.000 / 1.000 | 0.00 / 0.00 | 77/77 | 4/53 | 8/13 | 6 | 0 / 0.00666 | 0 / 180.00 |
| ridge_crest | 0.5% | 0.222 / 0.470 / 0.301 | 3135.25 / 994.92 | 30/77 | 11/54 | 2/13 | 7 | 0.00615 / 0.01514 | 63.32 / 128.87 |
| ridge_crest | 1% | 0.285 / 0.652 / 0.397 | 2880.63 / 652.35 | 62/77 | 9/53 | 2/13 | 22 | 0.02072 / 0.02932 | 84.11 / 159.46 |
| ridge_crest | 2% | 0.682 / 1.000 / 0.811 | 1282.28 / 0.00 | 77/77 | 0/53 | 4/13 | 54 | 0.02097 / 0.08257 | 57.66 / 171.14 |

Notes: dihedral20/30 capture the CAD sharp seams well (recall 1.0 at 0.5%),
but the baseline does not split at kinks (only degree≠2 junctions), so chains
run through corners: 26/28 open-pair endpoint errors ~1.66–2.93% D and most
tangent errors ~75° (max 180° at corner/end mismatches); dihedral30 has only
6 matched open pairs, median endpoint/tangent error 0 but max endpoint
0.0067–0.0087 D and max tangent 180° on one mismatched pair.  Junction fidelity is low for all baselines because
they do not split/reproduce GT endpoint junctions consistently.  Loops:
8/13 GT closed circles are matched; the rest are partial arcs/closed circles
whose polylines are not mutually matched by the exact ≥50% rule (ridge only
2/13).  Small-feature junction clustering tolerance merges clusters (54→53).

## 6. Synthetic fixtures (self-consistency only, not independent truth)

Truth aggregate over 8 GT models (4 shapes × base + `rot37_scale_trans`);
`close_folds` has no guide labels and is excluded.  All tolerances: 0.5%,
1%, 2%.

| Method | Tol | P / R / F1 | FP / FN length | GT curves | Junctions exact | Closed loops | Open pairs | Endpoint med / max (frac D) | Tangent med / max (°) |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
| **ours_router_on** | all 3 | 1.000 / 1.000 / 1.000 | 0 / 0 | 208/208 | 56/56 | 104/104 | 104 | 1.29e-8 / 2.44e-8 | 4.74e-6 / 2.81 |
| dihedral20 | all 3 | 1.000 / 0.103 / 0.186 | 0 / 1134.60 | 4/208 | 0/56 | 4/104 | 0 | – | – |
| dihedral30 | all 3 | 1.000 / 0.103 / 0.186 | 0 / 1134.60 | 4/208 | 0/56 | 4/104 | 0 | – | – |
| ridge_crest | 0.5% | 0.068 / 0.050 / 0.058 | 590.11 / 1200.54 | 1/208 | 0/56 | 0/104 | 0 | – | – |
| ridge_crest | 1% | 0.121 / 0.090 / 0.103 | 556.51 / 1150.64 | 4/208 | 0/56 | 0/104 | 0 | – | – |
| ridge_crest | 2% | 0.205 / 0.147 / 0.171 | 503.63 / 1078.21 | 37/208 | 0/56 | 0/104 | 8 | 0.03005 / 0.03005 | 42.36 / 42.36 |

`ours_router_off` has identical metrics (geometry identical).  For torus
circles, our fitted circles have median/max center error ~2.4e-9 / 2.0e-8 D
and radius error ~1.5e-9 / 9.5e-9 D.  Per-model at 1% tolerance:

| Model | ours guides; P/R; FP/FN | dihedral20 guides; P/R; FP/FN | dihedral30 guides; P/R; FP/FN | ridge guides; P/R; FP/FN |
|---|---|---|---|---|
| cylinder__base | 4; 1.000/1.000; 0/0 | 0; 0/0; 0/32.70 | 0; 0/0; 0/32.70 | 1; 0.006/0.004; 12.41/32.56 |
| cylinder__rot37_scale_trans | 4; 1.000/1.000; 0/0 | 0; 0/0; 0/55.60 | 0; 0/0; 0/55.60 | 5; 0.032/0.023; 21.18/54.32 |
| gear__base | 2; 1.000/1.000; 0/0 | 2; 1.000/1.000; 0/0 | 2; 1.000/1.000; 0/0 | 310; 0.102/0.407; 99.59/28.49 |
| gear__rot37_scale_trans | 2; 1.000/1.000; 0/0 | 2; 1.000/1.000; 0/0 | 2; 1.000/1.000; 0/0 | 307; 0.111/0.450; 173.16/44.87 |
| rounded_box__base | 48; 1.000/1.000; 0/0 | 0; 0/0; 0/145.35 | 0; 0/0; 0/145.35 | 104; 0.102/0.095; 97.02/131.55 |
| rounded_box__rot37_scale_trans | 48; 1.000/1.000; 0/0 | 0; 0/0; 0/247.09 | 0; 0/0; 0/247.09 | 105; 0.144/0.131; 149.37/214.67 |
| torus__base | 50; 1.000/1.000; 0/0 | 0; 0/0; 0/242.17 | 0; 0/0; 0/242.17 | 10; 0.645/0.015; 1.40/238.61 |
| torus__rot37_scale_trans | 50; 1.000/1.000; 0/0 | 0; 0/0; 0/411.69 | 0; 0/0; 0/411.69 | 10; 0.644/0.015; 2.38/405.55 |

`close_folds` sanity (GT guide list empty; excluded from P/R): ours emits 24
guides per variant (12 per box, 0 cross-component guides, 0 fold bridges),
identical to dihedral; ridge emits 0 guides.

### Compactness (guide count / control points / segments / canonical JSON
bytes / solver compact bytes) at full output

All synthetic models: ours 208 guides / 652 control points / 396 segments /
648,779 canonical polyline JSON bytes / **69,724 solver compact bytes**
(13,468 sampled polyline vertices); dihedral20 4 guides / 2,048 points /
2,048 segments / 99,238 bytes; dihedral30 same; ridge 852 guides / 3,372
points / 2,533 segments / 184,689 bytes.  Per base fixture:

| Model | ours (guides/cp/seg/JSON/compact) | dh20 | dh30 | ridge |
|---|---|---|---|---|
| rounded_box__base | 48 / 120 / 48 / 78901 / 11628 | 0/0/0/2/– | 0/0/0/2/– | 104 / 617 / 515 / 32232 / – |
| rounded_box__rot37_scale_trans | 48 / 120 / 48 / 80019 / 12995 | 0/0/0/2/– | 0/0/0/2/– | 105 / 613 / 508 / 32913 / – |
| cylinder__base | 4 / 10 / 4 / 5024 / 908 | 0/0/0/2/– | 0/0/0/2/– | 1 / 91 / 90 / 4450 / – |
| cylinder__rot37_scale_trans | 4 / 10 / 4 / 6634 / 1074 | 0/0/0/2/– | 0/0/0/2/– | 5 / 95 / 91 / 4740 / – |
| torus__base | 50 / 100 / 50 / 224758 / 15477 | 0/0/0/2/– | 0/0/0/2/– | 10 / 42 / 32 / 2248 / – |
| torus__rot37_scale_trans | 50 / 100 / 50 / 234793 / 16152 | 0/0/0/2/– | 0/0/0/2/– | 10 / 42 / 32 / 2322 / – |
| gear__base | 2 / 96 / 96 / 9267 / 5825 | 2 / 1024 / 1024 / 49347 / – | 2 / 1024 / 1024 / 49347 / – | 310 / 937 / 633 / 51766 / – |
| gear__rot37_scale_trans | 2 / 96 / 96 / 9383 / 5665 | 2 / 1024 / 1024 / 49879 / – | 2 / 1024 / 1024 / 49879 / – | 307 / 935 / 632 / 54018 / – |

ABC full-output compactness (ours refused): dihedral20 213 guides / 2,459 cp
/ 2,254 seg / 77,156 JSON bytes; dihedral30 91 / 2,238 / 2,167 / 67,176;
ridge 4,173 / 14,720 / 10,597 / 658,374.  CC0 11 models: ours (8 supported)
1,361 guides / 4,538 cp / 2,043 seg / 1,564,355 JSON bytes / 364,716 solver
compact bytes / 30,799 polyline vertices; dh20 12,196 guides / 66,143 cp /
54,163 seg / 3,562,873 JSON; dh30 5,435 / 48,870 / 43,670 / 2,522,968; ridge
24,703 / 112,714 / 88,049 / 6,319,087.

### Size-matched comparison (1% tolerance; pairwise, applicable cases)

Equal guide count (longest-first) and equal total length (longest-first with
final guide prefix-cut to exact common length).  Full results (including 0.5%
and 2%) are in `results/benchmark_results.json`.

| Model | Baseline | Mode | N or L | Ours P/R; FP/FN; cp/JSON | Baseline P/R; FP/FN; cp/JSON |
|---|---|---|---:|---|---|
| cylinder__base | ridge | equal count | N=1 | 1.000/0.382; 0/20.21; 3/2465 | 0.006/0.004; 12.41/32.56; 91/4450 |
| cylinder__base | ridge | equal length | L=12.48 | 1.000/0.390; 0/19.95; 5/2567 | 0.006/0.004; 12.41/32.56; 91/4450 |
| cylinder__rot37_scale_trans | ridge | equal count | N=4 | 1.000/1.000; 0/0; 10/6634 | 0.032/0.018; 21.18/54.61; 93/4616 |
| cylinder__rot37_scale_trans | ridge | equal length | L=21.89 | 1.000/0.404; 0/33.13; 7/3400 | 0.032/0.023; 21.18/54.32; 95/4740 |
| gear__base | dihedral20 | equal count | N=2 | 1.000/1.000; 0/0; 96/9267 | 1.000/1.000; 0/0; 1024/49347 |
| gear__base | dihedral20 | equal length | L=47.59 | 1.000/1.000; 0/0; 96/9267 | 1.000/0.994; 0/0.26; 1017/49007 |
| gear__base | dihedral30 | equal count | N=2 | 1.000/1.000; 0/0; 96/9267 | 1.000/1.000; 0/0; 1024/49347 |
| gear__base | dihedral30 | equal length | L=47.59 | 1.000/1.000; 0/0; 96/9267 | 1.000/0.994; 0/0.26; 1017/49007 |
| gear__base | ridge | equal count | N=2 | 1.000/1.000; 0/0; 96/9267 | 0.067/0.022; 9.33/46.98; 33/1440 |
| gear__base | ridge | equal length | L=47.59 | 1.000/1.000; 0/0; 96/9267 | 0.072/0.109; 44.18/42.77; 172/7673 |
| gear__rot37_scale_trans | dihedral20/30 | equal count | N=2 | 1.000/1.000; 0/0; 96/9383 | 1.000/1.000; 0/0; 1024/49879 |
| gear__rot37_scale_trans | dihedral20/30 | equal length | L=80.90 | 1.000/1.000; 0/0; 96/9383 | 1.000/0.995; 0/0.41; 1017/49539 |
| gear__rot37_scale_trans | ridge | equal count | N=2 | 1.000/1.000; 0/0; 96/9383 | 0.062/0.025; 20.84/79.56; 39/1956 |
| gear__rot37_scale_trans | ridge | equal length | L=80.90 | 1.000/1.000; 0/0; 96/9383 | 0.081/0.121; 74.33/71.80; 164/8387 |
| rounded_box__base | ridge | equal count | N=48 | 1.000/1.000; 0/0; 120/78901 | 0.110/0.088; 84.95/132.50; 455/23091 |
| rounded_box__base | ridge | equal length | L=108.09 | 1.000/0.778; 0/32.22; 46/2878 | 0.102/0.095; 97.02/131.55; 613/32081 |
| rounded_box__rot37_scale_trans | ridge | equal count | N=48 | 1.000/1.000; 0/0; 120/80019 | 0.145/0.125; 136.75/216.22; 430/22383 |
| rounded_box__rot37_scale_trans | ridge | equal length | L=174.41 | 1.000/0.760; 0/59.37; 44/2779 | 0.144/0.131; 149.37/214.67; 613/32913 |
| torus__base | ridge | equal count | N=10 | 1.000/0.335; 0/161.01; 20/39514 | 0.645/0.015; 1.40/238.61; 42/2248 |
| torus__base | ridge | equal length | L=3.94 | 1.000/0.025; 0/236.22; 20/754 | 0.645/0.015; 1.40/238.61; 42/2248 |
| torus__rot37_scale_trans | ridge | equal count | N=10 | 1.000/0.335; 0/273.72; 20/46988 | 0.644/0.015; 2.38/405.55; 42/2322 |
| torus__rot37_scale_trans | ridge | equal length | L=6.70 | 1.000/0.025; 0/401.56; 20/1002 | 0.644/0.015; 2.38/405.55; 42/2322 |

Not applicable on ABC because ours emits 0 guides after refusal; dihedral20/30
emit 0 guides on rounded_box/cylinder/torus because their smooth fillets/rims
have dihedral <20°, so those pairs have no positive-size common target.  On
gear (the only fixture where all methods have guides) our compact splines match
dihedral's perfect P/R with 96 control points vs 1,024, and beat ridge at equal
count/length.  Equal-length `L` is sometimes very small when a baseline emits
many tiny fragments (torus ridge total 3.94), so interpret it alongside equal
count.

## 7. Runtime (3 repetitions, medians; separate processes; exact fields in results JSON)

Breakdown definitions:
- **ours**: external wall (subprocess launch + LoadScan + extraction + JSON
  encode); JSON `total_ms`; `input_check_ms` covers `Normalize` exact
  weld/orientation + `TopologyOf` + `ManifoldFans`; then `route_graph_ms`,
  `chain_prep_ms`, `evidence_ms`, `section_ms`, `smooth_ms`, `routing_ms`,
  `fit_ms`; `process_and_io_overhead_ms_median = external_wall − total_ms`
  (Go startup + `LoadScan` file read/parse + JSON serialization; reported
  separately because `LoadScan` is outside `ExtractFeatureGuides`).
- **dihedral**: `load_weld_ms`, `edge_dihedral_chain_ms`, internal total;
  external wall minus internal includes Python startup + JSON output.
- **CGAL ridge**: `load_weld_ms`, `surface_mesh_build_ms`,
  `normals_adjacency_ms`, `monge_jet_fit_ms`, `fallback_frames_ms`,
  `orient_field_ms`, `ridge_extract_ms`, `output_build_ms`, internal total;
  external wall minus internal includes process/JSON overhead.
- **Retries/alternatives:** feature-guides JSON has **no literal
  `retry`/`retries` field**; the closest fields reported are
  `candidate_joins`, `join_accepted`, rejection counters,
  `join_alternative_evaluated`, `join_alternative_accepted`,
  `join_popped_nodes`, `join_alternative_popped`.  Router-on sums across all
  22 models: candidate_joins 768 (288 synthetic + 384 CC0 supported + 96
  close_folds), alternative evaluated 179, alternative accepted 0, accepted 0.
  Fit candidate search inside `fitRouteCurve` is not instrumented as a counter.

Per-model medians (ms): `wall` = external wall median; `total` = JSON
`total_ms`, or internal total for baselines; `in`/`ev`/`fit`/`route` are our
`input_check_ms` / `evidence_ms` / `fit_ms` / `routing_ms`; guide counts are
ours/dh20/dh30/ridge.  Full stage values for every model are in results JSON.

| Model | Group | ours wall | ours total | in | ev | fit | route | dh20 wall/total | dh30 wall/total | ridge wall/total | guides o/d20/d30/r |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| abc_sample_00000050 | abc_truth | 68.7 | 37.0 | 37.0 | 0.0 | 0.0 | 0.00 | 181.0/134.4 | 183.3/137.1 | 571.7/547.0 | 0/213/91/4173 |
| close_folds__base | close_folds | 2.3 | 0.6 | 0.0 | 0.2 | 0.3 | 0.05 | 34.9/0.2 | 38.2/0.2 | 1.7/0.1 | 24/24/24/0 |
| close_folds__rot37_scale_trans | close_folds | 2.2 | 0.5 | 0.0 | 0.1 | 0.3 | 0.04 | 34.5/0.2 | 36.6/0.2 | 1.6/0.1 | 24/24/24/0 |
| cylinder__base | synthetic | 8.3 | 6.0 | 0.3 | 1.6 | 3.3 | 0.15 | 36.5/1.0 | 37.3/1.0 | 6.5/4.6 | 4/0/0/1 |
| cylinder__rot37_scale_trans | synthetic | 8.2 | 6.0 | 0.3 | 1.7 | 3.2 | 0.15 | 37.3/1.0 | 35.7/1.0 | 6.8/4.7 | 4/0/0/5 |
| gear__base | synthetic | 491.0 | 485.7 | 2.7 | 11.7 | 467.1 | 0.88 | 46.8/9.1 | 47.4/8.9 | 220.7/217.2 | 2/2/2/310 |
| gear__rot37_scale_trans | synthetic | 493.9 | 488.9 | 2.7 | 13.2 | 468.4 | 1.00 | 45.9/8.6 | 49.2/9.1 | 220.3/216.5 | 2/2/2/307 |
| rounded_box__base | synthetic | 41.3 | 35.7 | 2.8 | 12.6 | 16.0 | 0.57 | 44.8/9.0 | 44.3/8.6 | 39.5/35.9 | 48/0/0/104 |
| rounded_box__rot37_scale_trans | synthetic | 41.9 | 36.3 | 2.8 | 13.6 | 16.0 | 0.57 | 45.4/8.8 | 47.0/9.7 | 37.8/35.0 | 48/0/0/105 |
| torus__base | synthetic | 84.3 | 78.7 | 1.4 | 7.6 | 63.1 | 0.00 | 41.6/5.6 | 41.4/5.5 | 24.2/22.0 | 50/0/0/10 |
| torus__rot37_scale_trans | synthetic | 84.6 | 79.2 | 1.5 | 7.7 | 63.2 | 0.00 | 41.2/5.5 | 42.8/5.7 | 23.9/21.6 | 50/0/0/10 |
| cc0_3DBenchy | cc0 | 412.5 | 216.4 | 216.4 | 0.0 | 0.0 | 0.00 | 976.9/809.3 | 962.7/802.5 | 141.0/– | 0/3880/1843/0 |
| cc0_3DTrenchy | cc0 | 625.8 | 358.0 | 358.0 | 0.0 | 0.0 | 0.00 | 1314.1/1151.3 | 1324.7/1162.6 | 3763.9/3676.3 | 0/769/399/13558 |
| cc0_LowPoly_Trenchy | cc0 | 133.9 | 64.6 | 64.6 | 0.0 | 0.0 | 0.00 | 330.6/250.5 | 318.2/244.3 | 955.7/923.3 | 0/1337/594/5353 |
| cc0_bananas | cc0 | 643.5 | 599.5 | 35.3 | 209.1 | 297.4 | 0.10 | 208.4/141.3 | 189.2/135.7 | 561.0/540.0 | 129/2591/857/3344 |
| cc0_carved-wooden-elephant | cc0 | 103.1 | 95.1 | 2.7 | 12.8 | 74.1 | 1.09 | 56.5/11.3 | 49.7/10.0 | 37.6/33.8 | 191/869/407/336 |
| cc0_ceramic-pot | cc0 | 155.8 | 148.1 | 3.4 | 15.6 | 123.8 | 0.08 | 52.6/13.6 | 49.1/12.0 | 46.9/43.1 | 138/189/60/272 |
| cc0_croissant | cc0 | 75.7 | 69.5 | 1.5 | 8.4 | 54.7 | 0.71 | 49.6/8.5 | 47.6/7.9 | 27.8/24.7 | 189/801/351/243 |
| cc0_food-apple-01 | cc0 | 183.0 | 171.4 | 5.5 | 31.4 | 124.6 | 0.16 | 67.8/22.8 | 62.2/22.5 | 90.4/84.4 | 192/1212/548/727 |
| cc0_rubber-duck-toy | cc0 | 159.9 | 150.2 | 3.4 | 17.7 | 124.8 | 0.06 | 53.7/14.9 | 50.9/14.2 | 54.0/50.1 | 183/127/41/306 |
| cc0_simple-gear-wheel | cc0 | 61.6 | 54.7 | 2.7 | 12.7 | 33.1 | 1.99 | 50.2/10.9 | 50.1/10.6 | 38.0/34.9 | 192/290/290/238 |
| cc0_utah-teapot-solid | cc0 | 256.6 | 244.1 | 6.6 | 39.5 | 188.1 | 0.12 | 69.2/28.9 | 72.4/29.8 | 112.7/108.6 | 147/131/45/326 |

Group medians/totals (ms): on the 8 synthetic GT models ours wall median 63.1,
total 1253.4, internal stages medians input_check 2.07 / evidence 9.67 / fit
39.58 / routing 0.36 / smooth 1.80 / route_graph 1.43; dh20 wall median 43.2
(sum 339.4), internal total sum 48.6; ridge wall median 31.0 (sum 579.6),
internal sum 557.6 (monge jet fit 546.0).  On CC0 11 models ours supports
8/11 (supported wall sum 1639.2, median 159.9; internal stage sums:
input_check 700.3 (includes 3 fast refusals), evidence 347.2, fit 1020.5,
routing 4.3, smooth 50.2, route_graph 41.0); dh20 11/11 wall sum 3229.7;
dh30 3176.8; ridge 10/11 wall sum 5828.9 (supported 5687.9).  All 22 models:
ours wall sum 4138.0 (supported 2897.2), dh20 3819.5, dh30 3780.1, ridge
6983.5 (supported 6842.5).  Process/IO overhead medians: ours ~6.5 ms, dh
~39 ms, ridge ~3.6 ms.

## 8. Optional Lu-style neighboring-surface fitting filter/extension experiment

`lu_postprocess.py` + `run_lu_experiment.py` implement an independent
separate-process post-processor on raw benchmark reports (no solver changes).
Fixed parameters for every model: 2-ring vertex neighborhood around nearest
mesh vertex; local PCA tangent-frame quadric height field fit; filter drops a
guide if median quadric RMS residual < 0.05% D, support fraction < 0.5, or
length < 0.5% D; extension (mode `filter_extend`) extends free open endpoints
(no other guide within 1% D) along the tangent projected to the fitted quadric,
0.5% D steps up to 2% D, while nearest mesh vertex stays within 1% D and no
other guide is within 0.5% D; no joins/merges.  (A first version using fixed
1.5% D radius neighborhoods found <6 vertices on coarse meshes and dropped all
guides; replaced by the topology ring rule before evaluation.)

Aggregate P/R/F1, FP/FN length, GT matched, and guide count:

| Group | Method | Variant | 0.5% P/R/F1; FP/FN; gt | 1% P/R/F1; FP/FN; gt | 2% P/R/F1; FP/FN; gt | Guides |
|---|---|---|---|---|---:|---:|
| ABC | dihedral20 | before | 0.983/1.000/0.991; 34.0/0.0; 77/77 | 0.998/1.000/0.999; 3.5/0.0; 77/77 | 1.000/1.000/1.000; 0/0; 77/77 | 213 |
| ABC | dihedral20 | filter | same | same | same | 202 |
| ABC | dihedral20 | filter_extend | same | same | same | 202 |
| ABC | dihedral30 | before / filter / filter_extend | 0.990/1.000/0.995; 19.1/0.0; 77/77 | 0.999/1.000/0.999; 2.4/0.0; 77/77 | 1.000/1.000/1.000; 0/0; 77/77 | 91 |
| ABC | ridge_crest | before | 0.222/0.470/0.301; 3135.2/994.9; 30/77 | 0.285/0.652/0.397; 2880.6/652.4; 62/77 | 0.682/1.000/0.811; 1282.3/0.0; 77/77 | 4173 |
| ABC | ridge_crest | filter | 0.595/0.055/0.100; 29.4/1774.0; 11/77 | 0.941/0.110/0.197; 4.2/1670.4; 21/77 | 1.000/0.229/0.373; 0/1447.2; 35/77 | 69 |
| ABC | ridge_crest | filter_extend | 0.414/0.085/0.141; 138.5/1717.1; 20/77 | 0.741/0.154/0.255; 61.3/1587.3; 29/77 | 0.979/0.290/0.447; 4.9/1332.6; 41/77 | 69 |
| synthetic | ours_router_on | before | 1.000/1.000/1.000; 0/0; 208/208 | same | same | 208 |
| synthetic | ours_router_on | filter / filter_extend | 1.000/0.882/0.937; 0/149.5; 196/208 | 1.000/0.900/0.948; 0/125.9; 198/208 | 1.000/0.925/0.961; 0/94.8; 200/208 | 196 |
| synthetic | dihedral20/30 | all variants | 1.000/0.103/0.186; 0/1134.6; 4/208 | same | same | 4 |
| synthetic | ridge_crest | before | 0.068/0.050/0.058; 590.1/1200.5; 1/208 | 0.121/0.090/0.103; 556.5/1150.6; 4/208 | 0.205/0.147/0.171; 503.6/1078.2; 37/208 | 852 |
| synthetic | ridge_crest | filter | 0.099/0.034/0.050; 261.8/1221.7; 0/208 | 0.172/0.062/0.091; 240.6/1186.4; 1/208 | 0.271/0.101/0.147; 211.7/1137.1; 6/208 | 306 |
| synthetic | ridge_crest | filter_extend | 0.107/0.036/0.054; 268.4/1218.9; 0/208 | 0.181/0.064/0.095; 246.4/1183.0; 2/208 | 0.282/0.105/0.153; 216.0/1131.7; 8/208 | 306 |

Filter counts: ABC dihedral20 dropped 10 short + 1 low residual (213→202);
ABC dihedral30 unchanged (91→91); ABC ridge dropped 2,459 short + 1,645 low
residual, extended 60 endpoints (+163.8 length); synthetic ours dropped 12
low-residual true guides (196/208 kept); synthetic ridge dropped 367 short +
179 low residual (852→306), extended 51 endpoints (+10.0 length).  Conclusion:
local quadric residual filtering boosts precision by deleting smooth-region
ridge clutter but is not selective enough to preserve genuine low-curvature
guides; extension helps only modestly and never beats the unfiltered ridge F1
on ABC.  This negative result is retained as evidence that surface-fitting
alone is not a drop-in replacement for cycle-aware/topological reasoning.

## 9. Failures, limitations and honest scope

- **Real-CAD failure:** our solver rejects ABC sample 00000050 at exact-weld
  non-manifold check; independent real-CAD metrics for our method are zero
  recall/precision on this dataset.  Root cause traced to 3 duplicate-position
  vertex pairs in a 3-component closed OBJ creating 2 non-manifold edges after
  welding.  No mesh repair, no input modification, no gate change was applied.
  Fixing this (or defining a documented weld rule that preserves component
  seams) is prerequisite work, not part of this benchmark.
- **One real annotated model only:** ABC chunk archives returned HTTP 503 and
  multi-GB chunks are out of scope; SHREC'19 annotations are registration-only
  and the public 4.1 MB sample is unlabeled.  Therefore no statistical
  real-CAD conclusion is possible from this run.
- **Synthetic truth is not independent:** it is produced by the repo's own
  `gen_guides.py`; it tests self-consistency and geometry/fit quality only.
  `close_folds` has no guide labels (only fold-bridge sanity; 0 cross-component
  guides for ours/dihedral).
- **CC0 path has 11 files, not 20, and no truth:** some meshes fail our solver
  and/or CGAL manifold loading; runtime/compactness results are only for
  supported models and are not feature-accuracy evidence.
- **Baseline limitations:** dihedral ignores boundary/non-manifold edges,
  splits only at degree≠2 (not kinks), and thresholds 20°/30° miss smooth
  fillets (0 guides on rounded_box/cylinder/torus).  CGAL ridge uses 2-ring
  Monge jets, BFS direction orientation, has a deterministic zero-extremality
  floor for CGAL's postcondition, refuses non-manifold Surface_mesh input
  (`3DBenchy` 552 skipped faces), and emits dense unfiltered fragments.
- **Metric approximations:** coverage uses fixed midpoint sampling at 0.125% D
  (≤tol/4); junction clustering uses endpoint incidence within tolerance
  radius (no interior T-junctions); loop matching requires mutual ≥50%
  coverage; endpoint/tangent metrics depend on explicit fields or end-segment
  polyline tangents; equal-length size matching uses prefix-cut geometry (not
  valid compact primitives).
- **Timing variability:** 3 repetitions per model/method; medians reported,
  but CSS/OS scheduling noise remains; Go `LoadScan` is not separately
  instrumented inside JSON (external wall − `total_ms` estimate includes
  startup, file read/parse and JSON serialization); Python baseline overhead
  ~35–46 ms is separated from internal geometry time; no retry counter exists
  in feature-guides JSON (join rejection/alternative/popped fields are
  reported instead).
- **Scope:** guides-only/source-derived; no CAD intent, no solid validity, no
  whole-model surface reconstruction, no DSH curve-field/sign-witness claim.
  `-router=false` only adds an ablation flag; default behavior and output
  bytes are unchanged (22/22 verified).

See `LITERATURE-ASSESSMENT.md` for the short reproducibility/dependency/
licence/separate-process cost and algorithm-lessons assessment (Hildebrandt,
Lu 2021, Gehre 2016, Shape Aware Wireframe Generation, RFEPS, FACE, ComplexGen,
ABRA-CAD, QuadWild/xfield_tracer).
