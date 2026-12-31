# Source-Triangle Pattern Evidence for Feature Detection

Deterministic source-triangle tessellation evidence integrated into `research/meshfeatures` (`pattern.go`, `segment.go`, `features.go`) and exposed as compact region-level diagnostics in `cmd/cadgraph discover` (`report.json` via `research/cad/solve/pattern_diag.go`) and `cmd/meshfeatures` (`-no-pattern` opt-out for geometry-only A/B comparison).

Feature detection and pattern diagnostics inform downstream BRepJS local composition and review; they are **not** a native CAD solve and never replace independent native replay / audit QA.

For freeform surface subtype classification (`near_planar`, `quadratic_*`, `cubic`, `extruded_profile`, `ruled_loft`, `axisymmetric`, `blend_ribbon`, `transition_ribbon`, `stitch_ribbon`, `unresolved_freeform`) and per-face viewer output built on top of this detector, see [`SURFACE_SUBTYPES.md`](SURFACE_SUBTYPES.md).

## Signals Computed (`TrianglePattern`, `RegionSeam`, `PatternStats`)

All metrics are deterministic and invariant to uniform scale, rigid SO(3) rotation, translation, and triangle/vertex ordering:
- **Normalized density & consistency**: `normAreaMedian` (`median(area)/diag²`), `normEdgeMedian` (`median(maxEdge)/diag`), `relativeDensity` (`meshMedianArea / regionMedianArea`), `areaSpread` (`P90(logArea) - P10(logArea)`).
- **Aspect ratio**: `aspectMedian`, `aspectP90`, `elongatedFraction` (`aspect >= 3.0`, where equilateral `= 1.0`).
- **Orientation coherence**: area- and elongation-weighted 3×3 nematic structure tensor `coherence = (3λ_max - 1)/2 ∈ [0, 1]` and canonicalized `principalAxis`.
- **Arrangement, strips, fans & periodicity**: `quadStripFraction` (matched-area shared longest-edge quad pairs), `fanVertices` / `fanFraction` (vertices with valence `>= 8`), `periodicity = 1/(1 + CV(transverseStep))`, `arrangement` (`structured_strip`, `structured_grid`, `periodic_band`, `fan_cap`, `stitch_band`, `coarse_planar`, `irregular`).
- **Abrupt pattern shifts & seams**: per-edge area ratio, aspect jump, elongated direction shift, dihedral continuity (`G0_crease`, `G1_tangent`, `G1_weak`), curvature sign flips, `boundaryContrast`, `stitchScore`, and `boundaryConfidence`.

## Evidence-Driven Rank / Split / Merge (Not Universal Truth)

Enabled by default (`Options.DisablePatternEvidence == false`); degrades gracefully on irregular, retessellated, or decimated meshes because every analytic primitive still requires the exact existing `patch.verify(model)` tolerance (`Model.MaxError <= Options.Tolerance`) and normal RMS gates:
1. **Fragmented strip-chain recovery (`recoverStripSurfaces`)**: identifies smooth-adjacent chains of narrow plane strips aligned with their dihedral fold axis (excluding oversized/half-angle tangent flat walls), recovers verified `cylinder`/`cone`/`sphere`/`torus` primitives where geometry passes `verify()`, and consolidates genuine non-circular constant-axis curved ribbons (`>=5` narrow strips, turns `0.4°..16°`) into coherent `freeform` regions with measured `LocalRadius`.
2. **Pattern-guided smooth splitting (`patternRounds`, `hasStrongInternalSeam`, `splitMixedFreeform`)**: prevents 3-ring bevel+cone profiles with abrupt internal pattern+turn seams from collapsing into spurious tori; seeds both coarse and fine sides of density/aspect/orientation barriers before geometric growth; splits large multi-regime freeform blobs only across abrupt boundaries with adaptive turn threshold `max(12°, 4 × regionMedianTurn)`.
3. **Pattern-assisted support ranking (`features.go`)**: ranks competing fillet/chamfer parent pairs to down-weight narrow `stitch_band` neighbors, and allows strong strip/periodic pattern evidence (`coherence >= 0.72`, `boundaryContrast >= 0.45`) to relax tangent contact from `13°` to `18°` while retaining full geometric support and fit checks.

## Benchmark Results

### 1. Synthetic Labeled Surfaces (`TestPatternSyntheticLabeledBenchmark` & `TestPatternTransformAndRetessellationInvariance`)

| Case | Mode | Surf Acc (area) | Analytic P / R | Fillet Rec | Boundary P / R / F1 | False Pos Area | Regions | Time (ms) |
|---|---|---:|---|---:|---|---:|---:|---:|
| `subdivided-fillet-walls(12,10)` | base (`-no-pattern`) | 0.8360 | 0.8360 / 0.8360 | 0.0000 | 0.1538 / 1.0000 / 0.2667 | 0.0000 | 14 | 1.59 |
| `subdivided-fillet-walls(12,10)` | **pattern-aware** | **1.0000** | **1.0000 / 1.0000** | **1.0000** | **1.0000 / 1.0000 / 1.0000** | 0.0000 | **3** | 2.01 |
| `fine-ribbon-coarse-parents` | base (`-no-pattern`) | 0.8946 | 0.8946 / 0.8946 | 0.0000 | 0.0952 / 1.0000 / 0.1739 | 0.0000 | 22 | 1.58 |
| `fine-ribbon-coarse-parents` | **pattern-aware** | **1.0000** | **1.0000 / 1.0000** | **1.0000** | **1.0000 / 1.0000 / 1.0000** | 0.0000 | **3** | 2.33 |
| `revolved-fan-cap-chamfer(36)` | base (`-no-pattern`) | 0.7122 | 0.7122 / 0.7122 | 1.0000 | 1.0000 / 0.7440 / 0.8532 | 0.0000 | 4 | 0.85 |
| `revolved-fan-cap-chamfer(36)` | **pattern-aware** | **1.0000** | **1.0000 / 1.0000** | **1.0000** | **1.0000 / 1.0000 / 1.0000** | 0.0000 | **5** | 1.46 |
| `mixed-freeform-seam` | base (`-no-pattern`) | 1.0000 | 1.0000 / 1.0000 | 1.0000 | 1.0000 / 0.0000 / 0.0000 | 0.0000 | 1 | 9.95 |
| `mixed-freeform-seam` | **pattern-aware** | 1.0000 | 1.0000 / 1.0000 | 1.0000 | **1.0000 / 1.0000 / 1.0000** | 0.0000 | **2** | 11.30 |
| `smooth-freeform-negative` | base / **pattern-aware** | 1.0000 | 1.0000 / 1.0000 | 1.0000 | 1.0000 / 1.0000 / 1.0000 | **0.0000** | 1 | 9.66 |
| `irregular-retessellation` (45% 1→3 skewed splits) | base → **pattern-aware** | 0.8360 → **1.0000** | — | — | F1: 0.2667 → **1.0000** | 0.0000 | 14 → **3** | — |
| `coarse-decimated` (6-seg fillet) | base → **pattern-aware** | 1.0000 → **1.0000** | — | — | F1: 1.0000 → **1.0000** | 0.0000 | 3 → **3** | — |

Rotated + scaled (`1.73×`) + translated + shuffled/cyclic-reordered variants matched canonical accuracy, boundary F1, region counts, and `ArrangementCounts` identically.

### 2. Local Public Fixtures (`TestPublicFixturesPatternBenchmark`, Trenchy Body Prioritized)

| Fixture | Mode | Tris | Regions | Planes | Cyls | Cones | Fillets | Blends | Bores | Freeform % | Analytic % | Stitch Bands | Shift Seams | Time (ms) |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| `3DTrenchy.stl` [body/4] | base | 235,398 | 886 | 588 | 9 | 4 | 0 | 18 | 0 | 59.32% | 40.65% | 148 | 852 | 1,814.3 |
| `3DTrenchy.stl` [body/4] | **pat** | 235,398 | **777** | **448** | **23** | 4 | **2** | **24** | 0 | 64.58% | 35.40% | **102** | 682 | 1,935.4 (+6.7%) |
| `LowPoly_Trenchy.stl` [body/3] | base | 60,044 | 415 | 195 | 4 | 4 | 0 | 9 | 0 | 63.72% | 36.25% | 97 | 547 | 466.2 |
| `LowPoly_Trenchy.stl` [body/3] | **pat** | 60,044 | 417 | **178** | **14** | **6** | **6** | **14** | 0 | 64.51% | 35.46% | 103 | 539 | 495.2 (+6.2%) |
| `3DBenchy.stl` | base | 225,706 | 1,355 | 375 | 112 | 2 | 35 | 9 | 7 | 34.61% | 65.38% | 665 | 2,464 | 1,590.6 |
| `3DBenchy.stl` | **pat** | 225,706 | 1,417 | **408** | **143** | 2 | **43** | **13** | 7 | **33.74%** | **66.25%** | 708 | 2,649 | 1,734.8 (+9.1%) |
| `simple-gear-wheel.stl` | base / **pat** | 3,072 | 147 | 146 | 1 | 0 | 0 | 0 | 1 | 0.00% | 100.00% | 0 | 338 | 6.0 / 6.1 |
| `ceramic-pot.stl` | base → **pat** | 3,592 | 47 → 56 | 24 | 0 | 1 | 0 | 0 | 0 | 85.35% | 14.64% | 2 → 3 | 35 → 39 | 36.9 / 45.8 |
| `utah-teapot-solid.stl` | base → **pat** | 9,438 | 73 → 75 | 18 | 2 | 12 | 0 | 3 | 0 | 96.77% | 3.17% | 19 | 71 → 72 | 92.6 / 105.1 |
| `spacer.stl` | base / **pat** | 1,280 | 4 | 2 | 1 | 1 | 0 | 0 | 1 | 0.00% | 100.00% | 0 | 4 | 3.3 / 3.4 |

## Key Findings & Limitations

1. **Why Trenchy body analytic area dropped from `40.65%` → `35.40%` while real cylinders/fillets jumped (`9→23` cyls, `0→2` fillets, `18→24` blends)**:
   - Baseline `meshfeatures` falsely labeled **140 narrow curved facet strips** (5.3% of Trenchy body area — including 32-sided `11.25°` wheel-arch bands and extruded spline curves) as independent `"plane"` regions because `len(strip) > 8` bypassed `isFacet`. Consolidating those fake planes into coherent curved ribbons with measured `LocalRadius` removed false-positive plane counts (`588→448`) and false `stitch_band` counts (`148→102`) while exposing 14 newly verified analytic cylinders and the first 2 verified fillets (`R = 0.821 mm`) on Trenchy body.
2. **Chord-subdivided faceted cylinders (key limitation for DSH composition)**:
   - On Trenchy body, several 32-sided (`11.25°`, `R ≈ 8.98 mm`) wheel-arch cylinder strips contain interior vertices subdivided across the flat chord (~`0.043 mm` sagitta vs `0.0026 mm` strict vertex tolerance). Because `meshfeatures` enforces the invariant `Model.MaxError <= Options.Tolerance`, those bands are consolidated as coherent curved `freeform` ribbons with measured `LocalRadius` rather than relaxed into out-of-tolerance analytic cylinders. Downstream composition should treat multi-strip periodic ribbons with steady `LocalRadius` as chord-faceted cylinder/arc hypotheses verified against circumscribed seam vertices.
3. **Large smooth quad-grid body shells on Trenchy (`R572`, 50,952 tris, 15.13% area)**:
   - `98.6%` of Trenchy body's largest freeform region consists of uniform smooth quad-grid triangles with `internalShiftFraction = 0.004` — pattern jumps alone cannot segment a uniformly subdivided smooth NURBS/SubD shell without curvature-line / flow-guide tracing.
4. **Coarse revolved/smooth meshes (`ceramic-pot.stl`)**:
   - `ceramic-pot.stl` saw `freeform` regions rise modestly (`20 → 29`, zero false analytic fits) across sharp latitude ring aspect transitions; pattern evidence should remain advisory on uniformly coarse meshes.

## Commands to Reproduce

```sh
# Unit + synthetic labeled + invariance + Benchy + public fixture A/B benchmark:
BENCHY_STL="$PWD/.dsh-scratch/agy-regression/fixtures/3DBenchy.stl" \
CADIR_FIXTURES_DIR="$PWD/.dsh-scratch/agy-regression/fixtures" \
  go test ./research/meshfeatures -run 'TestPattern|TestPublicFixtures|TestBenchy' -v -count=1

# Direct CLI geometry-only vs pattern-aware A/B on any STL:
(cd research/meshfeatures && go run ./cmd/meshfeatures -no-pattern -in /path/to/mesh.stl)
(cd research/meshfeatures && go run ./cmd/meshfeatures -in /path/to/mesh.stl)

# Actual Go CAD discovery CLI (writes compact Patterns diagnostic in report.json):
CADIR_BREPJS_NODE_MODULES="$PWD/research/cad/node_modules" \
  go run ./cmd/cadgraph discover -in /path/to/mesh.stl -out cad-work/discover-out
```
