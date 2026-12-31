# Freeform Surface Subtypes on Triangle-Pattern Evidence

Freeform surface subtype classification layered onto the deterministic triangle-pattern detector (`research/meshfeatures/subtypes.go`, `analyze.go`, `viewer/viewer.html`, `cmd/meshfeatures/main.go`, and `research/cad/solve/pattern_diag.go`).

Inspired by the empirical holdout evidence in `research/hull-spline-sweeps/REPORT.md` and `b72b0fe`, generalized with **zero** Benchy/Trenchy-specific names, regions, axes, or tolerances. All strict analytic fit contracts (`Region.Surface`, `Region.Model`, `Model.MaxError <= Options.Tolerance`) and all 21 existing `cmd/cadgraph` qualification tests are preserved untouched.

Subtype fits are confidence-ranked geometric hypotheses for downstream BRepJS local composition and visual inspection; they do **not** claim design intent or substitute for verified native CAD reconstruction.

## Subtype Vocabulary & Visualizable Per-Face Output

Canonical `Report.SubtypeNames` (indexed per triangle by `Report.FaceSubtype []int` and rendered in the standalone WebGL viewer's **`Subtypes`** tab via `meshfeatures -view out.html`):

- Strict passthrough: `analytic`, `unresolved`
- Height / swept / revolved parents (ranked with 80/20 held-out residuals):
  - `near_planar` (3 params)
  - `quadratic_elliptic`, `quadratic_hyperbolic`, `quadratic_parabolic` (6 params, Hessian eigenvalue ratio `0.15`)
  - `extruded_profile` (4-param 1D cubic profile along multi-direction + pattern-guided axis, refined to `0.2°`)
  - `axisymmetric` (Plücker 3×3 Schur-complement revolution axis + 4-param cubic / 5-param quartic meridian `r(z)`, works on 360° overhangs and hollow/multi-band revolved shells)
  - `ruled_loft` (8-param linearly blended cubic sections along best ruling direction)
  - `cubic` (10-param bivariate cubic)
- Smooth joins & narrow ribbons: `blend_ribbon` (verified `Feature=="blend"`, G1 narrow ribbon bridging larger angled supports, or ribbon-shaped `LocalRadius`), `transition_ribbon` (competing frozen-model overlap or thin parent-bridging strip), `stitch_ribbon` (`stitch_band` arrangement)
- Honest negative: `unresolved_freeform`

## Overfit Prevention & Multi-Surface Decomposition

1. **Invariance**: `buildLocalFrame` uses tangent-plane PCA + 3rd-moment sign canonicalization; 80/20 train/holdout vertex splits sort quantized `(u²+v², z, u, v)` (rotation-, translation-, uniform-scale-, and triangle/vertex-order-invariant).
2. **Independent Held-Out Gates**: Every height/revolved candidate trains on 80% of vertices, evaluates area-weighted held-out RMS/P95 on the 20% held-out vertices (avoiding chordal face-centroid sagitta bias on coarse curved meshes), checks all-vertex `MaxError <= 4×patchGoal`, and requires all-face `NormalAgreement >= 0.88` within `14°`. `patchGoal = max(2×Tolerance, min(0.00085×diag, 0.008×patchScale))`.
3. **Parsimony**: Matches `REPORT.md`'s shallow-quadratic preference (`planeP95 > 0.02×goal && quadP95 < 0.50×planeP95`), prefers `axisymmetric` / `extruded_profile` / `quadratic_*` / `ruled_loft` over higher-DOF models unless held-out P95 improves substantially, and records top-3 ranked `Hypotheses` with `SimplerGain`.
4. **Broad Freeform Decomposition (`decomposeFreeformRegion`)**:
   - Pass 0: shared Plücker revolution-axis meridian band splitting (`eigRatio <= 0.015, sweep >= 90°`) for hollow/multi-zone revolved shells.
   - Stage A: multi-scale quiet-core seeding (pattern-coherent `4.5°/42°`, `8°/55°`, then tessellation-agnostic `3.5°/36°`, `7.5°/50°`), with immediate frozen-model adjacency expansion (`d <= goal`, `normal <= 14°`; multi-owner overlap → `transition_ribbon`) and a 1-level 4-axis outer-core probe (`U, V, (U±V)/√2`) when a large smooth C1 seed fails a single model.
   - Stage B: held-out-verified merging of adjacent (or overlap-bridged) parents to eliminate oversegmentation and recover unified `cubic` / `ruled_loft` / `axisymmetric` parents.
   - Stage C: anti-overfragmentation guard rejects normal-only micro-tiling on smooth organic negatives (`0%` false positives on undulating multi-harmonic meshes).

## Measured Benchmarks

### 1. Synthetic Labeled Surfaces (`TestFreeformSubtypeSyntheticSuite`, 44/44 pass, 0.60 s)

Tested across 4 variants each: **structured** grid, **irregular** skewed 1→4 surface-exact retessellation, **xform** (3D rotation + translation + `2.37×` scale + vertex/triangle shuffle), and **decimated** (~4× fewer triangles):

| Ground-Truth Subtype | Structured FFSubAcc | Irregular FFSubAcc | Xform FFSubAcc | Decimated FFSubAcc | Subpatches | False Pos | Typical P95Rel |
|---|---:|---:|---:|---:|---:|---:|---:|
| `near_planar` | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 0 | 0.0000 | 0.00038–0.00054 |
| `quadratic_elliptic` | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 0 | 0.0000 | 0.00000 |
| `quadratic_hyperbolic` | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 0 | 0.0000 | 0.00000 |
| `quadratic_parabolic` | 1.0000 | 0.9956 | 1.0000 | 1.0000 | 0 | 0.0000 | 0.00000 |
| `extruded_profile` (33° oblique) | 1.0000 | 0.9655 | 1.0000 | 1.0000 | 0 | 0.0000 | 0.00028–0.00053 |
| `ruled_loft` (27° oblique) | 1.0000 | 0.9956 | 1.0000 | 1.0000 | 0 | 0.0000 | 0.00012–0.00018 |
| `cubic` | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 0 | 0.0000 | 0.00012–0.00017 |
| `axisymmetric` (360° cubic vase) | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 0 | 0.0000 | 0.00000 |
| `blend_ribbon` (variable-radius fillet) | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 0 | 0.0000 | — |
| `unresolved_freeform` (multi-harmonic negative) | 1.0000 | 1.0000 | 1.0000 | 1.0000 | **0** | **0.0000** | 0.021–0.055 (rej) |
| `compound_multi_parent` (C1 quad + cubic + transition) | 99.58% cov | 99.49% cov | 100.00% cov | 100.00% cov | 2–4 | 0.0000 | — |

### 2. Native BRepJS End-to-End CLI (`TestBRepJSFreeformSubtypeDiagnostics`, `cadgraph discover`)

- `smooth-curved-loft` (canonical, native BRepJS `20.33.18` / OCCT `5.31.0`): **98.58%** of freeform classified (`cubic 34.5%`, `quadratic_elliptic 27.2%`, `transition_ribbon 13.2%`, `unresolved_freeform 1.07%`; top region `p95Rel = 0.000690`, compact frame + 10 coefficients + 3 hypotheses).
- `smooth-curved-loft` (rigid rotated + scaled + shuffled): **91.08%** classified (`cubic 34.5%`, `quadratic_elliptic 25.1%`, `transition_ribbon 8.4%`; top region `p95Rel = 0.000683`).
- `unsupported-freeform` (organic blob negative): **0.00%** falsely classified (`0` subpatches, `unresolved_freeform 98.59%`).

### 3. Local Public Fixtures (`TestPublicFixturesSubtypeBenchmark`, Trenchy Body Prioritized)

| Fixture | Tris | Freeform % | Classified % of FF | Total Analytic+Subtype % of Mesh | Dominant Freeform Subtypes (% of FF) | Subpatches | Time (ms) |
|---|---:|---:|---:|---:|---|---:|---:|
| `3DTrenchy.stl` [body/4] | 235,398 | 64.58% | **89.38%** | **93.12%** | `cubic 18.0%`, `ruled_loft 16.3%`, `stitch_ribbon 14.9%`, `quad_* 17.2%`, `extruded 7.3%`, `blend 7.0%`, `transition 4.5%`, `axisym 2.8%`, `near_planar 1.3%` | 70 | 3,948 |
| `LowPoly_Trenchy.stl` [body/3] | 60,044 | 64.51% | **83.32%** | **89.21%** | `cubic 32.7%`, `quad_* 19.7%`, `extruded 8.2%`, `ruled_loft 5.8%`, `blend 5.2%`, `transition 4.0%`, `axisym 2.7%`, `near_planar 2.7%`, `stitch 2.4%` | 85 | 977 |
| `3DBenchy.stl` | 225,706 | 33.74% | **98.66%** | **99.54%** | `cubic 38.4%`, `quad_parabolic 19.7%`, `quad_elliptic 15.2%`, `blend 12.0%`, `stitch 4.9%`, `extruded 2.9%`, `transition 2.5%`, `quad_hyp 2.0%` | 14 | 3,308 |
| `utah-teapot-solid.stl` | 9,438 | 96.77% | **92.39%** | **92.58%** | `axisymmetric 81.2%`, `quad_elliptic 3.6%`, `blend 2.7%`, `ruled_loft 1.7%`, `cubic 1.4%`, `extruded 1.0%` | 18 | 137 |
| `ceramic-pot.stl` | 3,592 | 85.35% | **50.62%** | **57.84%** | `quad_elliptic 41.3%`, `axisym 4.2%`, `cubic 2.6%`, `quad_parabolic 1.8%` (`49.4%` honestly unresolved: `p95Rel = 0.0012–0.0045 > 0.00085`) | 13 | 56 |
| `simple-gear-wheel.stl` | 3,072 | 0.00% | — | 100.00% | (100% strict analytic) | 0 | 6 |
| `spacer.stl` | 1,280 | 0.00% | — | 100.00% | (100% strict analytic) | 0 | 3 |

Highlights on **Trenchy body** (`3DTrenchy.stl` component 0):
- `R581` (9,382 tris, 9.03% of body, `structured_grid`): **98%** covered (`ruled_loft` + `cubic`).
- `R600` (10,954 tris, 5.22% of body): **100%** covered by 4 merged parents (`3× cubic` + `1× ruled_loft`).
- `R571` (5,100 tris, 2.52% of body): **100%** covered by a single `quadratic_elliptic` (`p95Rel = 0.00072`, `na = 0.989`).
- `R573` (8,374 tris, 1.73% of body): **100%** covered by 4 parents (`cubic` + `quadratic_elliptic` + `2× near_planar`).
- `R572` (50,952 tris, 15.13% of body, irregular sculpted/compound shell): **71%** covered (`cubic`, `axisymmetric`, `ruled_loft`, `quadratic_*`); remaining 29% stays honestly `unresolved_freeform`.

Highlights on **3DBenchy**:
- `R670` (54,589 tris, 19.74% hull): **99%** covered with symmetric port/starboard `cubic` parents (`17,051` vs `17,011` faces, `0.243` vs `0.242` area fraction, `na = 1.000`) plus `quadratic_parabolic` and `transition_ribbon` bands.
- `R485` & `R523` (mirror-symmetric flanks, 2.6% each): **98–100%** covered in 2 subpatches each.

## Compact DSH Handoff Schema & Limitations

- `cmd/cadgraph discover` writes compact per-component `Patterns` in `report.json` (`freeformClassifiedFraction`, `subtypeAreaFraction`, `subpatchCount`, and per-top-region `subtype`, `subtypeConfidence`, `subtypeCoveredFraction`, `subtypeHeldOutP95Rel`, `subtypeSubpatches`, `subtypeFrame`, `subtypeCoefficients`, `subtypeHypotheses`). For 60k-tri `LowPoly_Trenchy.stl` (3 components), the complete `report.json` is ~122 KB.
- **Limitations**:
  1. **No design-intent guarantee**: Low-order polynomial/revolved fits certify geometric proximity within `0.00085 × diag` (held-out vertex P95) and `14°` normal agreement; a `cubic` or `ruled_loft` patch on a smooth sculpted mesh (e.g., Trenchy `R572`) is a candidate local loft/skin approximation, not proof of original CAD feature history.
  2. **Overhanging/high-curvature freeform shells**: Single-valued height frames reject overhangs (`dot(n_face, n_mean) < 0.30`); non-axisymmetric tubes/handles (e.g., teapot spout/handle junctions `R70`) remain mostly `unresolved_freeform` unless locally decomposed into smooth patches.
  3. **Slightly non-ideal/hand-thrown surfaces (`ceramic-pot.stl`)**: Surfaces whose true vertex deviation exceeds `0.00085 × diag` (e.g., `p95Rel = 0.0012–0.0045` on `ceramic-pot`) remain `unresolved_freeform` rather than loosening acceptance gates.
  4. **Runtime overhead**: On 235k-tri `3DTrenchy` body, total analysis runs in ~3.95 s (vs ~1.94 s pattern-only without subtype decomposition); on 60k-tri `LowPoly_Trenchy` body ~0.98 s; on 226k-tri `3DBenchy` ~3.31 s.

## Commands to Reproduce

```sh
# Synthetic 44-case subtype accuracy/invariance/negative suite + viewer test:
go test ./research/meshfeatures ./research/meshfeatures/viewer -run 'TestFreeformSubtypeSyntheticSuite|TestReportBytes' -v -count=1

# Public STL fixtures benchmark (Trenchy body, Benchy, teapot, pot, gear, spacer):
CADIR_FIXTURES_DIR="$PWD/.dsh-scratch/agy-regression/fixtures" \
  go test ./research/meshfeatures -run TestPublicFixturesSubtypeBenchmark -v -count=1

# Visualizable standalone HTML viewer with per-face Subtypes tab:
go run ./research/meshfeatures/cmd/meshfeatures \
  -in /path/to/mesh.stl -out cad-work/out.json -view cad-work/out.html

# Native BRepJS end-to-end CLI diagnostics + full 21-run qualification suite:
CADIR_BREPJS_NODE_MODULES="$PWD/research/cad/node_modules" \
  go test ./cmd/cadgraph -v -count=1
```
