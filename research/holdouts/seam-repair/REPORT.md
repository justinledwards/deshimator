# Bounded source repair for folded triangle fans

Use `deshimator source -unfold` on a copy of the source, check exit zero and `folds.Verified`, then pass the written STL to the solver. This is opt-in research on top of `7e46923`. The solver and CLI change is `0e9749f`. The standalone audit and repeat runner are `a3d025d`. Regular source repair, GF1 gates, DSH formats and release defaults are unchanged.

**The classic source is repairable.** The repaired 225,154-facet STL retains the stern and bottom lettering. Ordinary GF1 subsequently met its 30,000 target and replayed byte for byte. The stern inscription disappears in that reconstruction. For a legible 30,000-facet STL the existing source-derived `-source-detail` path worked substantially better. It emits no DSH. None of these experiments recovers the original design history.

## What was wrong

The frozen 225,706-facet STL has SHA-256 `6ab57f1c3f8e86bc3cbd302c6fa6270acf06277c6335454e922419c25d42e97e`. Binary STL contains no original CAD indices. Exact coordinate welding gives 112,569 vertices, one vertex and one edge component, 558 opposite-edge manifold islands, 502 nonmanifold edges, 388 bad fans, 489 winding findings and 563 degenerate facets by the legacy test. The 558 islands are an incidence symptom, insufficient evidence for separate solids.

The ordinary pass removes nine duplicate copies, resolves eleven collinear T markers over multiple passes and deletes 543 collapsed facets. The transformed copy retains the eleven now noncollinear facets. Both prepasses have one closed oriented component with Euler −8. Raw Euler 277 is invalid for inferring genus. Legacy diagnosis still sees 147 / 155 proper crossings. On the original, another 64 nonincident pairs have exact contacts. A detector that skips all shared indices misses 100 additional crossings, 34 contacts and **16 positive-area coplanar overlaps**, including eleven across a common edge. The transformed prepass adds 110 shared-vertex crossings.

## Procedure and limits

1. Run the existing coordinate-preserving prepass. Prove every raw face survives up to duplicates, orientation, exact subdivision and collapsed intervals still covered by edges. An alternate proof handles isolated two-face diagonal swaps at thin T markers. Match both faces and all four boundary edges. The old diagonal's projected point corresponds to the nearby apex on the new diagonal. Interpolating four matching fans bounds the surface change in both directions. Require unchanged topology apart from degeneracy, preserved signed volume and a height under one millionth of intrinsic extent for that alternate proof. An unproven discarded fragment causes refusal.
2. Require closed oriented manifold fans, valid shell nesting and coordinates representable in float32. Test every overlapping pair, including neighbors. Filtered 2D and 3D signs fall back to exact rational determinants. Exact chord intervals distinguish straddling contacts from positive-length crossings. A separate floating near-contact guard uses one billionth of the bounding diagonal. Proximity alone cannot initiate unfolding. Require a shared vertex or one intervening face in the vertex adjacency graph. For multiple shells require disjointness and a gap over twice the movement limit. Nested cavities may pass unchanged. Ambiguous shell edits, open charts and boolean unions are outside this method.
3. Search only around conflicts. Use an opposing neighbor, neighboring normal consensus or the reversed sliver normal to propose small positive altitudes. Move one apex or share the shift with its closest endpoint. Round before testing, lock extrema and limit final movement from the original vertex to 45% of its shortest incident edge and a scale-dependent cap. Preserve initially healthy face orientations locally. Require a strict subset of the incident conflicts and a decrease in squared excess normal reversal. Rank by eliminated pairs, then smaller maximum displacement, with stable face and proposal order. The original BVH plus an ordered changed-face list handles trial intersections.
4. Rebuild the acceleration structure, check every pair again, recheck topology and each shell's placement and signed-volume change, and compare sampled errors to the original. No face connectivity changes during unfolding. Matching barycentric coordinates proves a two-way whole-surface bound of prepass bound plus maximum vertex shift. The total cap is 12 millionths of twice the maximum radius about the area centroid, with per-component limits on motion. Volume after unfolding must stay within 10 ppm of the prepass per shell and overall. Signed volume on a defective input is an algebraic diagnostic. It does not establish material equivalence.
5. Exit 2 on refusal returns the ordinary diagnostic prepass, explicitly labeled. Original coordinates and proposed positions are retained in the JSON edit ledger. The candidate is discarded as a unit on failure. Use a fresh prefix. The research API limits inputs to one million triangles, 2,048 conflicts plus a truncation sentinel, eight passes and 100,000 proposals. The legacy absolute degeneracy threshold still affects extremely small models. No cross-architecture, arbitrary triangle permutation or CAD-intent guarantee.

## Complete regression results

This is a known development set with related transforms. There was no training. [All 25 cases](matrix.jsonl) and [independent written-file audits](matrix-audit.jsonl) include failures. There were **13 clean, 4 repaired, 8 refused**. All 17 verified files had zero illegal intersections, duplicate or degenerate faces, boundary or nonmanifold edges, fan or winding errors in the separate checker. Three of the four repairs required new vertex unfolding. The fourth already passed ordinary source cleanup and received a new bounded coverage check.

Both banana cases had ambiguous intersecting or touching shells. The teapot trial reduced 24 conflicts to 18 and rolled back. Some folded patches cover appreciable area. Removing them or separating layers without evidence could change the surface. The four closed standard OBJ files have coordinates that would round on STL export. The Bunny is open. Those five are explicit refusals. The procedure does not silently quantize them.

| Input | Prepass legacy crossings | Exact illegal pairs + near | Moves / distinct vertices | Max two-way bound | Components / Euler | Repair seconds |
|---|---:|---:|---:|---:|---:|---:|
| Classic | 147 | 361 + 2 | 53 / 103 | 0.000690281 | 1 / −8 | 11.429 |
| Transformed | 155 | 265 + 1 | 49 / 94 | 0.002557157 | 1 / −8 | 29.718 |
| 3DTrenchy | 0 | 0 + 0 | 0 / 0 | 0.000010059 | 4 / 4 | 5.418 |
| LowPoly_Trenchy | 4 | 116 + 0 | 18 / 35 | 0.000033420 | 3 / 2 | 2.470 |

All four preserved each prepass shell's min, max, spans, Euler, face indices and component count during unfolding. The original classic spans are [60.00100136, 31.00399971, 48]. Its algebraic volume changed from 15550.531015103 to 15550.531001078. The largest edge-relative shift was 36.63%. The classic prepass matched exactly. The two other boat families required respectively one and four bounded diagonal swaps. See [operation counts and trials](repairs.jsonl).

The [separate Go validator](audit) reads actual binary STL with no solver imports. It checks oriented vertex links and shared edges, uses separating axes on disjoint-index faces, a cone null-space test on a shared vertex and projected planar tests. Filtered determinants fall back to integer arithmetic on float32 dyadics. Its straddling category includes point-sized endpoint contacts. Total exact pairs agree on every repaired case and its prepass. The ordinary intersections command also reports zero proper crossings, contacts and near contacts on all four repaired and all four GF1 files.

On the original, grouping all 529 changed facets by vertex incidence gives 30 sites. Testing 91 barycentric samples per facet gives forward / reverse maxima 0.000549242 / 0.000503143 and worst site P95 0.000365846 / 0.000326576. On the transformed copy the 485 changed facets give 30 sites and maxima 0.002038386 / 0.001867111. Additional whole-file vertex and centroid probes compare both directions against raw and repaired references. These are samples. The fixed-index bound above also covers unsampled points.

## GF1, replay and detail

Every `repaired` entry was run through ordinary `pack -geometry-first` with relative goal 0.00277 and target min(30,000, floor(0.30 × original triangle count)). The other 21 cases were source-path tests only. [Complete GF1 and QA records](verified.jsonl) contain the reference hashes, all-axis errors, signed-volume comparisons, output metrics, distances, replay and timings. The raw classic and transformed inputs both still return exit 1 and a defective-reference refusal when passed directly to GF1.

| Repaired reference | GF1 / target | Goal | Area / reverse P95 | High / worst local P95 | Max bounds error | Recipe bytes | Pack / unpack seconds | GF1 verdict |
|---|---:|---:|---:|---:|---:|---:|---:|---|
| Classic | 30000 / 30000 | .18064 | .06288 / .04689 | .11354 / .15829 | .05325 | 840737 | 17.363 / 3.162 | strict |
| Transformed | 30000 / 30000 | .66837 | .21390 / .16151 | .39826 / .51324 | .10162 | 1200215 | 30.432 / 4.629 | strict |
| 3DTrenchy | 234508 / 30000 | .27358 | .04626 / .03781 | .19549 / .23523 | .21133 | 604423 | 13.782 / 1.748 | provisional |
| LowPoly_Trenchy | 23988 / 23989 | .21336 | .04242 / .03625 | .18360 / .14319 | .12135 | 714608 | 14.233 / 2.877 | strict |

**3/4 GF1 geometry passes, 3/4 strict, 4/4 exact replays.** 3DTrenchy failed the stricter per-shell check at 0.523468 versus 0.273579. The archived general evaluator passed all four against repaired references because it uses whole-mesh checks. That difference does not overrule the failed shell. Both repair and GF1 passed its quantitative fit test against all four raw inputs, but raw-reference geometry passes were **0/4 for each path** because the originals were invalid. A DSH generated from a repaired measurement is source-free at replay. Repair itself always requires the source.

The classic GF1 output reached vertex/centroid distance maxima of 0.38081 forward and 0.21461 reverse against both references. The rotated maxima were 1.38760 and 0.69205. A percentile goal is not a pointwise guarantee. For comparison the classic source-derived 30,000 STL scored area / reverse / high / local P95 0.01018 / 0.01034 / 0.03822 / 0.05744 and sampled maxima 0.14566 / 0.12687 against the repair. Both source-derived 30,000 controls passed independent topology, intersection and fit checks. They have no replay recipe and are excluded from GF1 counts.

**Visual control.** Matched orthographic ray samples of the written classic files show unchanged legible stern and underside lettering after unfolding. All 121,334 occupied side-profile pixels at the camera below were unchanged in coverage, including the bow opening and cabin. The largest common-ray depth change in the stern view was 0.000849. Ray depth may exceed nearest-surface distance at a grazing angle. GF1 already blurs the stamp at 291,312 triangles with reduction deferred. The inscription is unreadable after reduction to 30,000. Ordinary source-detail keeps both inscriptions readable at 30,000. Future source-free work should measure small relief contours and test local depth contrast before simplification. The evidence does not establish correspondence of every interior tunnel or machining feature.

## Trial ledger

* Free diagonal swaps improved local normal alignment but left 152/361 illegal pairs on classic. Rejected.
* Single-apex motion cleared exact conflicts but left two legacy near contacts and moved some vertices farther than an incident edge. Tightening the local cap alone left 13 conflicts on each model. Rejected.
* Joint local displacement, explicit near-contact screening and rollback passed both versions. Exact prepass coverage alone refused two other boat meshes. Auditing the thin T-marker swaps allowed one through. Requiring disjoint shells with their own movement, extent and volume checks resolved the second. No test-specific branch, radius or part ID enters the solver.
* Same-host repeated repair and reprocessing the repaired file were byte-identical for 4/4. Both classic variants' GF1 STL and compressed DSH hashes repeated with GOMAXPROCS 5 and 2. Raw replay was checked in a separate process. Apple arm64, Go 1.27.4. One timed run with macOS `/usr/bin/time -l` recorded peak RSS of 295,501,824 / 273,924,096 bytes for classic / transformed unfolding and 437,501,952 / 561,627,136 for GF1 pack. Wall times above are from the second validation run and can vary with other jobs.
* Root-module tests, vet, race tests on the new solver cases and five shuffled repetitions passed. Synthetic roofs include planar and sloped folds at arbitrary rotations and scales 0.25 to 128. Tests also cover incidence, two cuts on one seam, a bounded swap, component isolation, rollback, disjoint overlapping bounds, pinches, shared faces, deep folds, nested signs, open sheets, duplicate facets and orphan intervals. Base and new ordinary `source` output matched on classic. A generated legacy organic open-saddle recipe from the base binary replayed byte-identically and repacked with the same recipe and STL hashes. No private scans or private archived recipes were accessed. Cross-host replay and the private regression corpus remain unverified.

## Reproduction

Run from the repository root using a new output directory. Set `MANIFEST` to the frozen JSON containing local paths and SHA-256 values. Set `INPUT` to the original binary STL. No download or external service is required.

```sh
set -eu
export GOWORK=off GOMAXPROCS=5
D=research/holdouts/seam-repair
O=$(mktemp -d)
go test ./... -count=1
go vet ./...
go test -race -run 'Test(Unfold|Fold)' ./solver
go build -o "$O/deshimator" ./cmd/deshimator
go build -o "$O/eval" ./research/holdouts/general-geometry/cmd/eval
go build -o "$O/audit" "./$D/audit"

"$O/deshimator" source -unfold -in "$INPUT" -out "$O/fixed" -detail 20000
"$O/deshimator" pack -geometry-first -in "$O/fixed.stl" -relative-goal .00277 -target 30000 -out "$O/reduced"
"$O/deshimator" unpack -in "$O/reduced.dsh.gz" -out "$O/replay.stl"
cmp "$O/reduced.stl" "$O/replay.stl"
"$O/audit" "$O/fixed.stl" "$O/reduced.stl"
"$O/audit" compare "$INPUT" "$O/fixed.stl"

python3 "$D/matrix.py" "$O/deshimator" "$MANIFEST" "$O/matrix" >"$O/matrix.jsonl"
"$O/audit" "$O"/matrix/*.stl >"$O/matrix-audit.jsonl"
GOMAXPROCS=2 python3 "$D/verify.py" "$MANIFEST" "$O" >"$O/verified.jsonl"

# Optional controls and visual inspection. Camera coordinates only affect the views.
"$O/deshimator" pack -geometry-first -in "$O/fixed.stl" -relative-goal .00277 -out "$O/full"
"$O/deshimator" pack -source-detail -in "$O/fixed.stl" -relative-goal .00277 -target 30000 -out "$O/surface"
"$O/eval" compare "$O/fixed.stl" "$O/full.stl" "$O/surface.stl"
"$O/audit" "$O/full.stl" "$O/surface.stl"
"$O/audit" view "$O/stern.png" -1 0 0 6.85 16 .245 "$INPUT" "$O/fixed.stl" "$O/reduced.stl"
"$O/audit" view "$O/profile.png" 2 1 0 24 66 .82 "$INPUT" "$O/fixed.stl" "$O/reduced.stl"
"$O/audit" view "$O/keel.png" -3 2 -2 0 56 .31 "$INPUT" "$O/fixed.stl" "$O/reduced.stl"
```

The source CLI prints a verification flag. The failure STL is a diagnostic only. For GF1 always read `GeometryPassed`, `TargetMet`, `Reduced` and `Accepted` in its JSON, including when a provisional artifact exists. Per-case reports contain the reversible fold edits. The numeric ledgers omit mesh data and local paths.
