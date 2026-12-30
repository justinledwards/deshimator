# Hull-only spline reconstruction, orientation/phase and Hilbert probes

Dec 30, 2026. Tests use the **actual repaired stock CC0 classic Benchy**, not the earlier hand-guided CAD rebuild. Exact source SHA-256 `eb5b805285e97658d80811e707a65a4cda2df3cfe34c455fb6eafd00b82a6e93`. Clip source triangles at z=.4 and 8.2 mm and retain the largest connected exterior component (33,879 triangles; intentional open annular band, one component, Euler 0, two measured boundary loops). Clipping exposes two small interior components, excluded as interior, not exterior. Independent QA: zero defects on the exterior reference. It is a lower outer hull band, not the entire boat or a closed solid.

## Direct comparison, ~4k triangles

The v0.3.6 heap+optimal source-detail route returns 3,999 triangles, P95 .003350 mm / reverse .003361 / worst local .006193, clean topology. The default organic source-free spline route with boundary trim initially returned 4k triangles, .019256 P95, but an extra boundary loop. Fine and coarse settings also failed topology; no pass claimed.

**Successful source-free spline:** use a single Cartesian measurement frame, section spacing .25 normalized units, fit tolerance .005, grid .24, support .45 (the last is crucial near the close stern fold), quantization 256, padding 1.2, Hermite and slab, boundary trim, target 4000, goal .1 mm. Actual file 4,000 triangles, Euler 0 and two intended boundary loops, one component, zero independent illegal intersections/nonmanifold/pinches/winding/degenerates. Independent forward P95 .016870 mm, reverse .013943, worst local .079394. 224,995-byte recipe, 29,614 control points, approx 4.2 s measured pack; **byte-identical replay with the released v0.3.6 unpacker** (2.4 s). Direct reduction is much more accurate at this budget; the spline recipe is a different source-free representation, not a smaller file than an uncompressed 200,084-byte STL for this particular test.

## Angle sweeps

20 fixed frames: identity plus 19 reproducible Fibonacci-hemisphere directions (each frame has three orthogonal section families). Fixed spacing .5, fit .025, grid .30, support .9, fixed candidate offset, one solve per frame. All 20 hit ~4k; P95 .015587–.020908, local .067953–.098268. All fail exact intended topology; extra loops persisted. The best frame locates the source-absent hole near x -24.7, y=0, z≈.6 mm (low stern compound bend, perimeter 1.46 mm). This proves orientation affects accuracy but is not sufficient alone. Full [ledger](data/angle-sweep.json).

Combining independent measured curves before one solve (not choosing only a best frame) at same section spacing:

| Frames | P95 mm | Output loops | Compressed recipe |
|---:|---:|---:|---:|
| 1 | .018262 | 3 | 105491 |
| 3 | .015357 | 3 | 330101 |
| 5 | .016027 | 3 | 564800 |
| 10 | .019312 | 3 | 1161698 |
| 20 | .017350 | 3 | 2329793 |

All fail the two-loop geometry gate; indiscriminate union isn't a win.

## Knots, lattice and local support

Justin asked whether too few knots caused the hole. At fixed grid/support, tightening fit tolerance .025→.005 increased controls 36,814→45,368 without fixing it. Denser sections doubled controls; tighter grid also didn't fix the extra loop by itself. The first pass with all 92,123 controls and support reduced .9→.45 achieved 3,999 triangles, .017399 P95, two loops/Euler 0, zero independent defects and exact v0.3.6 replay (720,098-byte recipe). Reducing to one frame, still tight knots, grid and support, achieved the compact successful result above. One frame with only 24,082 controls failed; 29,614 passed. Both support locality and curve representation mattered. See [knot study](data/knot-study.json), [compact study](data/compact-local.json). No automatic per-region support learned yet.

## Start-phase and segment-length sweeps

The existing measurement starts at normalized min+.37 and divides fitted paths at arc length >15 (max 40 controls). The isolated experiment exposes section-plane phase (fraction of spacing), initial arc segmentation phase, segment size and maximum controls. Nine preset candidates at matched ~4k, local support .45, fit .005. Legacy and 87.5% phase pass; 12.5%, 37.5%, 62.5% fail boundaries (3–5 loops), though forward P95 similar. Short (7.5) and long (30) staggered segmentation and two naive half-spacing phase unions failed. See [ledger](data/phase-study.json). Supports Justin's idea to select complementary curves using local geometric residual, topology and coverage, not blindly union all phases. Next step: score each candidate curve/group against held-out source witness bins, add only useful curves where coverage or residual improves, re-evaluate intersecting curves and whole topology, retain a sparse coverage ledger.

## Mapped chart and Hilbert experiment (rejected)

A cylindrical radial chart fails the star-shaped check near z=.766 (multiple intersections differing 5.37 mm). Perimeter-arc-length mapping fails single-loop sections higher up due to subtle features; on a separately clipped smoother band (.4–5.8 mm; 15,115 verified reference triangles), it can produce 4k triangles but is inaccurate because correspondence of extrema across z is unstable. Six aligned ratios, staggered row intervals, and Hilbert-ordered adaptive refinement at 64² / 128² probe size were tested. Existing QEM on the SAME narrower band .001276 P95; existing source-free field .008125 P95 but 4 loops. Aligned chart best forward ~.074 mm, reverse ~2.2 mm; staggered .104184 forward / 2.212575 reverse, clean topology but wrong fit. Both fine Hilbert and greedy chart Delaunay candidates fold badly (thousands of intersections). None accepted. This does not disprove Hilbert-guided discovery: it demonstrates the unresolved correspondence problem in the underlying chart. Reuse reliable section anchors and measured local curvature before more Hilbert probing. No recipe claims for rejected outputs.

## Reproduce

Use public release source at commit `4212334` to apply `git apply --unidiff-zero measure-experiment-v036.patch` into an isolated checkout; this is NOT integrated into release code. Original `clip-hull.py`, `exterior.py`, measurement sweep scripts and mapped-chart diagnostic scripts retained here. Inputs named stock-hull-exterior.stl etc generated locally from verified stock. All actual input/output binaries withheld from git; only code and aggregate numerical results. Scripts use numpy/scipy for research chart experiment, Go for actual organic solver and exact replay. No private scans. All tested modes and failures preserved. The direct path remains preferable at this hull budget; the source-free result merits adaptive curve/phase selection and a compact representation, then independent holdouts.

## Cached complementary curve selection (research only)

One immutable source BVH and sparse spatial/oriented centroid-witness index; area-weighted marginal coverage per control; sparse sorted candidate-to-witness links and inverse lists, lazy heap updates. The current three-witness eligibility filter is a proxy, **not** a connected three-triangle path proof. Sampling/near-source estimates and selection happen before solving. Initial aggressive multiplicity 2 discarded unscored curves; conservative multiplicity 8 retains them. At the same .24 grid/.45 support/.005 fit/4k target:

| Case | Input → selected curves | Scan + selection ms | Output triangles | Loops | Area P95 mm | Pass |
|---|---:|---:|---:|---:|---:|---|
| Dense one frame, aggressive | 3412 → 1403 | 406 | 5212 | 341 | .042764 | No |
| Three-frame pool, aggressive | 5214 → 1387 | 362 | 6725 | 374 | .049288 | No |
| Dense one frame, conservative | 3412 → 3412 | 222 | 4000 | 2 | .016869 | Yes (no pruning) |
| Three-frame pool, conservative | 5214 → 5119 | 339 | 4000 | 6 | .018920 | No |

The 5214-candidate search itself took 337 ms indexing/scanning and 26 ms selection in the aggressive run. The fast proposal stage is promising but **no curve reduction validated**. Actual STL visualization shows the holes cluster into bands on relatively low-curvature sides rather than exclusively on complex sharp bends. This implies a coverage count does not guarantee continuous field support across adjacent curves, even under high witness coverage. Next measure every connected source face/path crossing, orientation and spacing gap along neighboring strips or control-cell support, with independent held-out surface/field witnesses; keep paths spanning 3+ distinct adjacent faces, solve candidate angle/length, merge redundant segments only when local support and revalidated topology are retained. Favor connected paths with coherent normal/tangent rather than arbitrary shortest straight cuts. Do not use the cheap heuristic as a geometric acceptance test or ship it by default.

[Full machine ledger](data/coverage-probe.json). The updated release-base patch includes conservative selection under `-measure-coverage-select`; aggressive run reproduced by changing `min(8, len(reverse[i]))` to `min(2, len(reverse[i]))` and removing `|| cands[i].cost == 0` from the output-selection condition. Run `pack -in stock-hull-exterior.stl -out probe -boundary-trim -target 4000 -goal-units .1 -spacing .25 -fit-tolerance .005 -grid .24 -support .45 -quantization 256 -padding 1.2 -attempts 1 -hermite -slab -detail 25000 -multi-angle-sweeps 1 -measure-coverage-select`; pool uses spacing .5 and 3 frames.

## Hybrid section guides (flat-compatible runs, curved transitions)

On original connected triangle section crossings (not the decimated mesh), try long chord-aligned runs of 3+ raw segments. Every raw point must be within 0.8× fit tolerance, normals must be within 2° of interpolated normal and 4° of start normal. Encode accepted lines as exact linear cubic control sequences and preserve endpoint tangency; fit remaining curved portions with ordinary splines. Keep the proven section density to maintain continuous field support. This is a heuristic, not proof of a planar surface (shallow curved surfaces can pass). Tuned minimum run length in normalized units 0.8→6; the first generates too many short pieces. At .25 spacing, .005 fit, .24 grid and .45 support:
- Prior valid 4000 faces: 29,614 controls, 224,995 recipe bytes, forward/reverse/worst region P95 .016869/.013943/.079394 mm.
- Hybrid length 6: 4000 faces, 28,134 controls, 219,181 recipe bytes, forward/reverse/worst region .016433/.014426/.065049 mm, measured 3.67 s versus 4.17 s single run. Small forward/worst-region win; reverse slightly worse. Independent actual float32 STL audit finds one component, Euler 0, 174 boundary edges in two intended loops, zero nonmanifold, degenerate, duplicate, winding, pinched vertices or illegal contacts. Exact byte replay using released v0.3.6 unpacker, hash ce6a02f51268cbf9bee989c2942281d40fe2a93c778ffb4133d08468a6b74fbc. Looser .35/.5 spacing still fails topology, not accepted. No production defaults changed.
- Reproduce with prior command and `-measure-hybrid-guides` instead of `-measure-coverage-select`. Tests check one exact long straight and rejection of false straight on curved source. [Ledger](data/hybrid-guides.json).

## Triangle adjacency as a clue to parent surfaces

Original triangle order and actual shared edges; build adjacency once. Compare sorted edge-length ratios (1.3,1.7,2.3) and local face-normal difference (4°,12°,25°). Connected components are candidate CAD tessellation groups, not asserted CAD features. For groups >=30 triangles, use area-weighted normal and center, locally normalized tangent coordinates, fit linear/quadratic/cubic graph height models on 80% of unique vertices; evaluate held-out vertices and all triangle centroids. Reject overhangs, require sampled P95 <=.05mm, all sampled max <=.1mm; not a guarantee of bidirectional patch coverage or continuous topology. More complex fits only when simpler fail; distinguish shallow quadratics where plane passes but quadratic P95 at least halves with plane error >.001. 1.3 and 4°:
- 27 large components, 77.44% area accounted for by seeds: 0.27% plane-compatible, 2.83% shallow quadratic (7/8 plane-compatible groups), 51.15% quadratic, 23.19% cubic (two broad mirrored bow groups). The top two bow groups were .148–.150 mm P95 as quadratic, so rejected until cubic. Area-coverage, not count of triangles.
- Expansion through original face adjacency with frozen accepted models, all 3 vertices, 3 edge midpoints and centroid within .05 mm and model/source normal agreement within 12°: 4.11% uniquely explainable extra, 4.44% ambiguous competing models, 13.99% still unresolved (notably transom relief). ~11 ms for grouping/fit/expansion after shared adjacency; no claim of 11 ms total IO or mesh solve.
- Actual source triangle overlay confirms large fit groups align with stock tessellation bands; fragmented overlap boundaries remain. No triangles regenerated and no original construction order solved. Prefer parent model intersections extrapolated past fillets, then solve shared trim boundaries and validate every patch seam; no fit-family guarantee solely from tessellation.
- Reproduce with `DSH_GROUP_PROBE_INPUT=.../stock-hull-exterior.stl go test ./solver -run TestResearchTriangleGroups -v -count=1`. Optional DSH_GROUP_PROBE_LABELS writes per-source-face class for visualization. [Nine-run ledger](data/triangle-groups.json).
