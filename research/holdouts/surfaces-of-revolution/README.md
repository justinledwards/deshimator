# Closed surfaces of revolution (opt-in structural prototype)

Branch `dsh/surfaces-of-revolution` (created from `origin/research` `f953184`). This is a source-free structural candidate for closed solids of revolution, integrated only as an optional candidate after straight extrusion in `-auto-structural`. The generic curve-field solver is unchanged; there is no source-detail substitution.

## Detector and model

1. **Axis detection, arbitrary orientation.** Candidate rotation axes come from eigenvectors of the area-weighted face-normal tensor, the unit-normal tensor, area-weighted face-centroid covariance, and referenced-vertex covariance. Degenerate tensors (e.g. a sphere) contribute arbitrary candidates; these are never trusted without geometric validation. The axis origin is the area-weighted surface centroid, and the meridian half-plane frame is rotated deterministically to a source vertex angular spoke.
2. **Meridian extraction.** The closed mesh is intersected with the half-plane through the axis (`r >= 0`). Shared mesh edges are cached so intersection nodes weld exactly. Only one simple meridian profile is supported: an open profile with both endpoints on the axis (genus 0: sphere, capped shaft, cone/frustum, vase/cup with inner wall), or a closed loop away from the axis (genus 1: torus, axisymmetric pipe). Multiple profiles/components, open shells, branches/singularities, profiles touching the axis internally, and self-intersecting profiles are declined without inventing caps.
3. **Models and held-out ranking.** Candidate models are fitted to the meridian polyline:
   - analytic **sphere**, **torus** (ring torus only, major > minor), and **cylinder/cone/frustum** primitives;
   - a compact piecewise cubic Hermite **spline** profile, adaptively split at the worst parametric and interior-chord residual until the meridian fit tolerance (`0.12 * goal`) is met (max 512 segments).
   Model selection evaluates each candidate on 1024 deterministic source surface-area samples projected to the meridian half-plane (held-out relative to the plane-cut profile fit), plus an all-source-vertex axisymmetry check. Score is `P95 + 0.05*Max + 0.35*goal` for the spline tier, so an exact analytic primitive wins unless a spline lowers the held-out residual by more than the compactness margin; non-primitive axisymmetric profiles (ellipsoid, vase, filleted shaft) pick spline. Selected candidates must also pass `vertexMax <= 1.5*goal` and held-out `P95 <= 1.25*goal` before full validation.
4. **Recipe and byte-identical replay.** The recipe is a compressed `DSHR1` container (normal `.dsh.gz` file) containing only: axis frame/origin, model kind, primitive parameters or cubic Hermite segments in `(z,r)`, and deterministic tessellation controls (angular segments, sphere latitude bands / torus tube segments / spline flattening tolerance). No source triangles, positions, or indices are stored. The normal `unpack` path (`SolveDeshimator` -> `GenerateSurfaceOfRevolution`) rebuilds the mesh and STL byte-identically.
5. **Tessellation and gates.** Angular/meridian chord tolerance is derived from the normalized goal (0.20/0.15 factors), then a coarsened tessellation is tried if the conservative candidate exceeds the triangle target. Coarsened candidates are kept only if they pass every existing independent gate; otherwise the geometry-valid conservative candidate is reported with `TargetMet=false` and a budget warning. `GeometryPassed`, `TargetMet`, `Reduced`, `Accepted`, and `SourceFree` remain computed independently by `finalizeBuildFlags`. Dimensions (per-axis minima, maxima, spans), signed-material volume, component count, Euler characteristic, manifold/pinch/winding/crossing checks, and worst local bin P95 must pass before a candidate is returned.
6. **CLI integration.** `Build(auto-structural)` order is: verified straight extrusion -> verified surface of revolution -> explicit warning and generic curve-field fallback. If both structural candidates fail, the warning names both rejections and ends with `trying general curve field.`; no source-detail fallback is used. `cmd/revolutionbench` is a research-only helper that runs the revolution candidate directly (useful for negative controls that the normal CLI routes to straight extrusion first).

## Fixtures and validation

`gen_revolution_fixtures.py` is an independent stdlib-only generator (does not call Go solver/generator code). It writes 24 binary STL fixtures plus `manifest.json`: 18 positive fixtures (sphere, torus, tapered/rounded shaft with convex/concave fillets, vase/pot with open mouth and inner wall, plus ellipsoid, cone, frustum) with base and arbitrary 3-axis rotated/scaled/translated variants, and 6 negative controls (freeform box, eccentric off-axis through-hole disk, deformed/wavy sphere, two unequal side-cavity sphere, open tube shell, nested two-component shells).

Positive fixtures are validated through both `cmd/revolutionbench` (direct candidate + internal DSH replay audit) and normal `deshimator pack -auto-structural` + `deshimator unpack` with SHA-256 comparison. Negative controls are validated directly (must decline with clear error) and through the normal CLI to confirm extrusion priority or the explicit fallback warning.

### Exact commands run

In this sandbox `/tmp` was not persistent across shell invocations, so the same commands were run with a workspace `results/` scratch directory and writable Go caches:

```sh
mkdir -p results/tmp results/go-cache results/gopath results/bin
export TMPDIR="$PWD/results/tmp" GOCACHE="$PWD/results/go-cache" GOPATH="$PWD/results/gopath"
python3 research/holdouts/surfaces-of-revolution/gen_revolution_fixtures.py "$PWD/results/rev-fixtures"
go build -o results/bin/deshimator ./cmd/deshimator
go build -o results/bin/revolutionbench ./cmd/revolutionbench
python3 research/holdouts/surfaces-of-revolution/validate_revolution.py \
  --fixtures "$PWD/results/rev-fixtures" \
  --output research/holdouts/surfaces-of-revolution/validation.json \
  --build-dir "$PWD/results/bin"
```

Normal environments can substitute `/tmp/Deshimator-revolution-fixtures` and `--output` as shown by `--help` in `validate_revolution.py`.

### Independent validation results (`validation.json`)

Summary: **24 fixtures** generated (hashes and transforms recorded in `validation.json`).

- **18/18 positive fixtures** selected `analytic-revolution` through both direct candidate and normal `-auto-structural` CLI.
- **18/18** passed geometry, dimensions, applicable signed volume, manifold/Euler/component/topology gates; all were source-free and accepted under the 75%-of-input test target.
- **18/18** direct DSH replay byte-identical (`packSTL`/`replay` SHA-256 match); **18/18** normal CLI `pack.stl` vs `unpack` STL SHA-256 match.
- **6/6 negative fixtures** declined by the direct revolution candidate with explicit errors.
- **2/2** extrusion-shaped negatives kept `analytic-extrusion` priority in normal CLI; **4/4** freeform/open negatives emitted the explicit `Surface of revolution candidate rejected ... trying general curve field.` warning and fell back to the curve field (not source-detail).

Selected positive metrics from `validation.json` (direct candidate; CLI output counts/recipe sizes are identical):

| fixture | model | input -> output tris | recipe bytes | runtime ms | CLI accepted | replay SHA match |
| --- | --- | ---: | ---: | ---: | :---: | :---: |
| sphere__base | sphere | 5040 -> 3410 | 372 | 174.3 | true | true |
| sphere__rot_scale_small | sphere | 5040 -> 3410 | 420 | 173.3 | true | true |
| sphere__rot_scale_large | sphere | 5040 -> 3410 | 419 | 175.6 | true | true |
| torus__base | torus | 5184 -> 3604 | 379 | 194.2 | true | true |
| torus__rot_scale_small | torus | 5184 -> 3604 | 424 | 187.1 | true | true |
| torus__rot_scale_large | torus | 5184 -> 3604 | 424 | 182.1 | true | true |
| rounded_shaft__base | spline | 7200 -> 4640 | 1549 | 122.9 | true | true |
| rounded_shaft__rot_scale_small | spline | 7200 -> 4560 | 1701 | 177.2 | true | true |
| rounded_shaft__rot_scale_large | spline | 7200 -> 4560 | 1687 | 176.2 | true | true |
| vase_pot__base | spline | 1920 -> 1260 | 726 | 84.7 | true | true |
| vase_pot__rot_scale_small | spline | 1920 -> 1260 | 934 | 115.8 | true | true |
| vase_pot__rot_scale_large | spline | 1920 -> 1260 | 937 | 109.9 | true | true |
| ellipsoid__base | spline | 5040 -> 3744 | 1263 | 171.3 | true | true |
| ellipsoid__rot_scale_small | spline | 5040 -> 3666 | 1596 | 183.3 | true | true |
| cone__base | cone | 192 -> 86 | 361 | 54.2 | true | true |
| cone__rot_scale_small | cone | 192 -> 86 | 409 | 118.9 | true | true |
| frustum__base | frustum | 384 -> 192 | 360 | 79.0 | true | true |
| frustum__rot_scale_small | frustum | 384 -> 192 | 422 | 176.4 | true | true |

Across the 18 positives, direct runtime was 54.2–194.2 ms and compressed recipe size was 360–1701 bytes. Base fixture maxima: sphere area P95 0.0763 normalized, worst local bin P95 0.1013; torus 0.0668 / 0.0893; shaft 0.0416 / 0.0550; vase 0.0429 / 0.0578; ellipsoid 0.0481 / 0.0551; cone 0.0584 / 0.0675; frustum 0.0540 / 0.0665 (goals ~0.277–0.449 normalized depending on intrinsic extent).

Negative control outcomes:

| fixture | direct revolution result | CLI `-auto-structural` outcome |
| --- | --- | --- |
| box_freeform | declined: held-out residual 11.1513 > tolerance 0.2861 | analytic-extrusion (existing priority preserved) |
| off_axis_hole_disk | declined: held-out residual 29.9982 > tolerance 0.2832 | analytic-extrusion (existing priority preserved) |
| deformed_sphere | declined: held-out residual 4.2165 > tolerance 0.2876 | curve-field fallback + explicit revolution rejection warning |
| side_cavity_sphere | declined: held-out residual 0.7613 > tolerance 0.2776 | curve-field fallback + explicit revolution rejection warning |
| open_shell | declined: requires clean single-component closed source | curve-field fallback + warning (no invented caps) |
| nested_shells | declined: requires clean single-component closed source | curve-field fallback + warning (generic field result separate) |

Unit tests (`solver/revolution_test.go`) additionally cover: independent Go tessellation fixtures for sphere/torus/rounded shaft/vase/ellipsoid/cone/frustum across arbitrary 3-axis rotations/scales/translations; STL float32 round-trip; held-out ranking ordering and exact primitive fits; all negative controls including impossible-tolerance decline and open/multi-component rejection; strict-target flag independence (`GeometryPassed=true`, `TargetMet=false`, `Accepted=false`); malformed/degenerate recipe rejection and malformed `DSHR1` containers; byte-identical replay and source-free container contents.

## Existing suites and Go tests

Commands and actual results on this branch:

```sh
# full unit suite
go test ./solver ./cmd/... -count=1
# -> ok deshimator/solver 13.883s; cmd/operationdiscover 0.005s; all other cmd packages build cleanly

# through-hole extrusion suite (included above, run explicitly)
go test ./solver -run 'TestThroughHole|TestRejectsInvalidHoleRecipes' -v -count=1
# -> PASS: TestThroughHoleExtrusions, TestThroughHolePolygonVolumeSubtractsMaterial,
#    TestThroughHoleTransformedVariants, TestRejectsInvalidHoleRecipes (all subtests); ok 1.686s

# boundary-trim suite (included above, run explicitly)
go test ./solver -run 'TestMeasuredBoundaryTrimsAndReplays|TestBoundaryValidationRejectsMalformedRecipe' -v -count=1
# -> PASS both; ok 0.199s; trim report: 1000 triangles, dimensions 0.015116 mm, accepted true

# independent 21-fixture extrusion regression (generator from adversarial-synthetic)
python3 research/holdouts/adversarial-synthetic/gen_synth.py "$PWD/results/synth"
for f in results/synth/*.stl; do
  base=$(basename "$f" .stl)
  results/bin/extrudebench -in "$f" -relative .00277 -recipe "results/extrusion-out/${base}.json" \
    -out "results/extrusion-out/${base}.stl" -report "results/extrusion-out/${base}-report.json"
done
results/bin/extrudebench -recipe results/extrusion-out/annulus__base.json -out results/extrusion-out/annulus-replay.stl
# -> 21/21 geometryPass, 21/21 dimensionsPassed and volumePassed
# -> 7/7 annulus variants reduced (base 768 -> 292 triangles; all 21/21 geometry-valid)
# -> 14/14 boxes/two-boxes stay at exact minimum topology (12 / 24 triangles, not reduced)
# -> base annulus recipe replay SHA-256 matches: 0f1f3322fe1e16bf9b7765792573e2f09b40f4741772a8a7cc48c586ae3f0efc
#    (exact replay hash is in results/extrusion-out/; validation JSON for this research task is validation.json)
```

`go vet ./solver ./cmd/...` also passes.

## Limits / declined cases

- Only clean, single-component, closed manifold sources with no self-intersections. Open shells, disconnected/nested components, and axisymmetric solids with separate enclosed cavity shells are declined rather than capped.
- One simple meridian profile only: open arc with axis endpoints or single closed loop away from the axis. No branched profiles, self-intersections, nested loops, side cavities, off-axis or non-axisymmetric holes, or freeform asymmetric shapes.
- Torus model is ring torus only (`major > minor`); horn/spindle torus is declined.
- Primitive selection is for exact analytic sphere/torus/cylinder/cone/frustum profiles; other profiles use a compact C0 cubic Hermite spline (max 512 segments, 4M output triangle ceiling) and fillet transitions are supported only when the spline fit and full independent gates pass.
- Axis detection relies on global rotational second moments; a shape with no valid axis/profile/geometry-gate pass is declined (e.g. coarse source with impossible goal). Very coarse source tessellations can fail the geometry gate because the source surface itself is farther from the ideal revolution surface than the declared goal.
- Triangle budget is a strict independent gate. If coarsening to the target fails any geometry gate, the verified conservative candidate is returned with `TargetMet=false` and `Accepted=false` (and a budget warning), never a deliberately invalid mesh.
- Spline recipe size grows with profile complexity (360–1701 compressed bytes for these fixtures; 19–35 segments for filleted/curved profiles).

## Integrated research branch checks
The current research route tries extrusion, stepped solids, revolution, constant arc and variable arc in that order. Placing revolution before arc hypotheses avoided excessive cap-pair probing for a sphere; the variable sweep now also has a bounded section-fit budget. Normal CLI integration gives 18/18 geometry and exact replay, with all six negative controls declined by the direct revolution solver. This test uses the original 75% target; it is not a 70% reduction claim.

A second audit at the benchmark's 30%-of-input triangle target (0.00277 intrinsic-extent tolerance) tested seven base solids. All seven passed geometry and exact replay after a new budget search allocated angular counts from actual meridian ring counts, testing multiple resolutions at the same target, then probing intermediate budgets if necessary. Three passed the strict reduction target: cone 192→58, frustum 384→112, rounded shaft 7200→2100. The sphere, torus, ellipsoid and vase still exceeded the target. Compare [initial](strict30-initial.json) to [improved](strict30-budget-search.json); both preserve failures honestly. At 75%, all 18 worker cases were already accepted, and the independent integrated rerun is in [validation-integrated.json](validation-integrated.json). No original CAD history is assumed.
