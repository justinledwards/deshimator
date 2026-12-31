# Circular fillet-aware source reduction — staged experiment

Dec 30, 2026. Base release commit `761c279` (v0.3.5). No main or release change. This is an opt-in research extension to source-detail, not source-free reconstruction, and not a universal rounded-surface detector.

## Motivation and method

Justin observed a clean circular tangent line at the chimney lip in the stock mesh, but not in the 30k output. Source wireframe evidence motivates preserving construction cues before QEM discards them.

1. On a normalized, verified working source, group adjacent nearly coplanar faces and check their aggregate plane. Trace complete connected directed boundary loops. Fit full circles in a local frame, check angular coverage/monotonicity, and reject non-circular/partial/branching candidates. Inspect adjacent face normals and several connected non-cap rows. For a planar tangent circle, a quarter-round meridian with radial displacement (q), depth (h), and radius (R_f) satisfies (q^2+h^2=2R_fh). Require consistent signs, several angular levels, residual and independent radius estimates; shallow and ordinary chamfers must not pass.
2. The coaxial expansion uses *all* confirmed planar circular loops as axis seeds, not only rounded caps. Cluster actual vertices into full nearly coplanar concentric rows. Require shared source edges and mutually dominant links between layers. Fit open circular meridian arcs over connected sections (no fictitious closing chord). Separate arcs at changing curvature; reject inconsistent radii, long straight cones and disconnected geometry. This discovers cylinder-to-cylinder shoulders, but cannot guarantee finding an axis with no measured circular seed.
3. Protect the observed tangent loop and evenly distributed angular/profile source anchors. Directional chord error `e` on radius `R` implies angular step `2 acos(1-e/R)`. A maximum chord `L` implies `2 asin(L/(2R))` (clamp ratio). For a 3.5 mm radius, L=.25 mm needs 88 equal circumferential segments. The more restrictive angular step wins. A cap on total pinned source vertices (target/8) prevents over-reserving small budgets. A request finer than stock cannot be guaranteed by collapse alone; report unresolved rather than fabricate.
4. Anchor-only preservation is **not sufficient** to bound actual facet width. With a requested flat limit, classify source faces in each detected curved strip; heap contractions check the surviving face's angular span against the measured feature limit. Existing wider source faces cannot be refined by a contraction; do not allow them to become worse. All existing topology/geometry, repair, dimensions, volume and accuracy gates remain. After float32 STL round-trip, independent cross-section audit reports measured actual max chord, not simply the intended sampling density.
5. Sample seven off-grid axial sections per feature at fractions .0033, .0167, .131, .317, .503, .731, .971 of its measured span. Keep section segments close to the inferred circular contour, require full angular coverage, merge contiguous collinear segments (triangle diagonals must not falsely imply extra resolution). Compute the largest straight chord and its 3D endpoints on both the working stock and actual output. A requested target is verified only if all sampled sections of every detected feature are complete and within limit. `Accepted` stays false if a requested circular limit fails; topology/ordinary geometry flags are separately visible. It is **a sampled circumferential bound**, not a proof of global maximum or complete feature recall.
6. Advanced UI accepts an absolute input-unit limit and a percentage of the measured maximum for each stock feature; stricter wins when both are nonzero. Orange/cyan X-ray markers show real measured endpoints and per-feature numerical results. Working source is the verified repaired reference if repair was necessary. The original stock still appears on the left. For this regression, the measured chimney geometry is effectively unchanged by repair.

## Runs: actual stock Benchy

Raw CC0 classic input SHA256 `6ab57f1c3f8e86bc3cbd302c6fa6270acf06277c6335454e922419c25d42e97e`. Original 225,706 triangles with known defects; automatic verified repair used. Every compared output is 30,000 triangles, one closed manifold component, Euler -8. Independent QA found zero proper crossings, illegal contacts, open edges, nonmanifold edges, pinched fans, winding violations, degenerates and duplicates on the tested main candidates. Defective-original strict acceptance remains withheld. [Run ledger](data/runs.json).

- Cap: 186 stock tangent vertices; fitted lip R_f=.29646 mm, top ring major radius 3.199995 mm. Original strict-lip face count ~5,334, release 363 (same-platform rerun 368), no exact source tangent-circle vertices in either baseline. Loop-only retained all 186. Adaptive bands restored 186 + 360 profile anchors, 1,498 strip triangles. All six independently sampled cap sections improve versus base with bands. Near top (z=47.999) P95 radial difference from stock .08346 mm (Mac base) -> .00710 mm. Release Linux reference .07768 mm.
- Lower shoulder: two connected opposite-curvature arcs, axial 44.722–45.006 and 45.006–45.300 mm. Radii .300460 and .299394 mm, measured meridian max residual .000323 and .000305 mm. The earlier loose fit included an extra row at 45.015 mm; it was refined by the residual threshold. Six candidate circle seeds, three detected arcs total. No feature coordinates hard-coded in the solver. Expanding to all six detected seed loops found no additional confident arcs on Benchy. General noncircular sweeps and isolated/partially hidden circles remain future work.
- Expanded coaxial anchors retained 1,872 source samples at 30k faces. Raw area P95 .001763 mm vs .001446 baseline; several lower shoulder slice errors fell, but one worsened slightly. This is a deliberate budget trade-off, not universal improvement.

| Limit mode | Stock maxima (cap / lower / upper shoulder), mm | Actual output max sampled chord, mm | All three pass? | Raw area P95, mm |
|---|---|---|---|---|
| Absolute 0.25, **with direct collapse guards** | .118330 / .113208 / .118457 | .236272 / .245215 / .229438 | yes | .002036 |
| Absolute 0.50, with guards | same | .424285 / .437908 / .425077 | yes | .001785 |
| 200% stock, with guards | same | .221922 / .236565 / .230723 | no, middle target .226416 | .002095 |
| Absolute .25, earlier anchor-only attempt | same | .405687 / .375839 / .376889 | no | .001893 |
| 200% stock, earlier anchor-only attempt | same | .508137 / .409349 / .585307 | no | .001919 |
| 100% stock, earlier anchor-only attempt | same | .781207 / .684332 / .717870 | no | .002040 |

All seven sample sections per detected feature are complete in these runs. Independent QA on the three guarded STLs: all closed, one component, Euler -8, zero illegal conflict pairs. With .25 mm guard, all 16 independent stock-profile slices improve over the same-platform released algorithm, 720 offset radial directions each. Examples: z45.005 .013041→.000652 mm, z45.007 .014385→.000659, z47.995 .041666→.002917, z47.999 .083458→.006970. Full [radial ledger](data/guard-abs025-radial.json). Source-derived reduction is still a loss of original tessellation; full raw whole-model area P95 rises by ~41% at fixed 30k to pay for local detail.

## Independent procedural controls

Frozen generator `fixtures.py`: three convex circular cap sizes/poses, rounded inward bore, sharp circle, ordinary chamfer, shallow chamfer and elliptic cap. Source -> actual binary STL through CLI and external topology/intersection QA. All eight matched 1,800 faces after limiting anchor budget. Four rounded positives detected and four negatives ignored; the negative outputs are byte-identical to baseline when no feature detected. Additional rotated/unrotated synthetic two-arc cylinder shoulder and conical negative unit tests pass; radius estimates within 0.08 model units of known 2.2, no invented shoulder on the cone.

Anchor-only unbounded band mode missed 1,800 budget in 3/4 positive fixtures (2,026 / 2,326 / 2,960 triangles). Budget-aware cap fixed counts but local fidelity was mixed; exact top tangent retained in all four, some other slices worse. At strict 300% of stock with direct face-width guards, all four positive fixtures meet requested sampled maximum, all eight hit 1,800 and are independently closed with zero illegal contacts. Negative controls report feature constraint not evaluated instead of certifying undetected features. [Run ledger](data/runs.json), [fixture radial check](data/fixture-radial.json). These small synthetic checks and one familiar real model justify further qualification, **not a general default switch**.

## Reproducibility and release limits

```sh
go test ./...
go vet ./...
go build -o /tmp/desh-circular ./cmd/deshimator
/tmp/desh-circular pack -in STOCK.stl -out results/circular025 -source-detail \
  -source-heap-simplify -source-optimal-qem -source-circular-max-flat .25 \
  -target 30000 -relative-goal .00277 -detail 25000
# Or -source-circular-flat-percent 200; -source-coaxial-fillets enables detection
# and stock/output reporting without a requested cap.
python3 research/circular-fillets/fixtures.py results/inputs
```

`ben-audit.py` and `ben-audit-expanded.py` compare stock to output using a predeclared diagnostic frame only; that frame is never fed into detection. `fixture-audit.py` inverts each independent fixture pose. `chimney-render.py` and `flat-overlay.py` use the measured actual STL and endpoint data for same-camera screenshots. No private scans, third-party model assets, full meshes, or secrets committed.

Go unit/integration tests, vet, JS syntax and actual compiled HTTP endpoint smoke passed; exact reported source-relative/absolute values were accepted by the API. Browser visual wiring was implemented but a live WebGPU rendering session was not inspected; static visual overlays were rendered from actual STLs separately. With no request, existing v0.3.5 behaviors are unchanged. Publication should follow broader unrelated CC0 and primitive holdouts, robust local guard fallback/selection, cross-platform replay, and live viewer validation. Stronger 200% pass may warrant a bounded conservative retry; do not lower quality silently or mislabel a failed cap.

Future feature request: [#10 per-circle overrides](https://github.com/justinledwards/deshimator/issues/10). Each feature should have stable ID, clickable highlight, shared global default plus local absolute or stock-relative override, and independently audited limit; support noncircular ruled/rolling fillets later.
