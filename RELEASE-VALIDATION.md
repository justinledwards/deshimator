# 0.3.9 candidate verification

Existing v0.3.8 default and guarded CLI paths: all 68 frozen runs (34 models × two modes) reproduce the exact prior output hashes and return codes. See [regression ledger](research/assembly-ui/release-v039-regression.jsonl).

Independent frozen component cohort: 34 identical input hashes, zero
partition mismatches. Complete independently valid, raw-fit part sets 30/34
(previous component experiment 28/34); joint independently valid raw-fit STLs
23/34 (previous 21/34). All complete sets smaller; three aggressive target
passes. Four deliberate defective/open controls refuse/partial, not falsely
closed. Teapot 4002 faces and three goblets 8478 faces are the two extra wins.
Component benchmark evidence is recorded in the [sanitized ledger](research/assembly-ui/release-v039-components.jsonl).

Mac/Linux native merge: five accepted public overlapping mesh fixtures
produce bit-identical written STLs; exact topology and occupancy gates pass.
Bananas refused because an individual shell is invalid. Windows x64 Go and
native companion cross-builds are packaging-only; no Windows runtime test.
The final packaged macOS Go executable and the portable static musl Linux
companion reproduced all five independently verified STL hashes exactly;
no host C++ runtime dependency on Linux. Windows companion imports system
UCRT and Kernel32; Windows 10/11 runtime test remains pending.

Actual macOS browser smoke on a three-shell public fish: detected two
intersecting pairs; keep-separate produced 3/3 verified parts, 3864 to 3124
triangles, multipart 3MF and separate STLs, no invalid joint STL. Explicit
merge preview produced one verified boundary shell at 3900 triangles;
accepting merge and reduce produced 3000 triangles with valid source-detail
fallback, zero crossings and nonmanifold edges. Original unchanged.

Real circular interior alignment on Benchy accepted all three actual
structured strips; 30k output independently valid/fit. Forward P95
0.001776058 (prior 0.001776511), reverse 0.001783706 (prior 0.001764534).
Comparable, not a demonstrated accuracy improvement. General cubic and
B-spline planners and synthetic strip topology tests pass; automatic
arbitrary mesh feature discovery/trim replacement not yet verified.

# 0.3.8 release verification

Independent candidate: `9c939d4ffed5b3f881f0879c0e61e9d7f9f58751`.
The release adds documentation and the viewer version label only after this
geometry qualification. The independent Linux binary SHA-256 was
`fb81eeb51d66d2aa8273dfafaca0ef79fa38173c9b47d5f3c5bc961837fb4a57`.
The [sanitized actual run ledger](research/circular-fillets/data/release-v038-qualification.jsonl)
contains all 272 rows and input/output hashes.

- All 272 input hashes verified. All outputs match the DSH final candidate
  byte-for-byte; all 204 earlier candidate rows and all 136 previous-release
  mode rows match both hashes and numerical metrics. No previously valid
  guarded output became invalid in either newly selected mode.
- Independent Linux AMD64 Go tests and vet passed. Mac ARM64 unit tests, vet,
  JavaScript syntax, 24 real CLI checks and 13 real loopback HTTP checks passed.
  Further actual HTTP checks exercised each of the three new options on a
  closed cube and rejected the invalid mixed/primitive combination and missing
  circular flat cap. Staticcheck retained the existing 31 findings, no new ones.
- Independent written-STL circular audit: six real models with detected
  features, final and guarded measurements agreed 16/16 each; all six
  measurements of actually written all-structured candidates agreed.
  Four structured outputs are guarded fallbacks, not all-structured
  candidate evidence. No false requested-cap pass, false selected improvement,
  or incomplete selected witness. Classic Benchy corrected P95 on its three
  selected bands changes from 0.004379/0.004122/0.003677 to
  0.002230/0.002513/0.002066 in source units at 30k triangles.
- Fixed-trim mixed synthetic cohort: 18/18 positives selected and passed
  geometry and target; 15/15 closed cases independently valid, three
  intentional open cases remained open and passed geometry. Three negatives
  and one partial open-seam case correctly fall back. Shared-boundary topology
  is verified; this does not solve arbitrary irregular trims with holes.
- Mixed real-model qualification selected simple gear and 3DTrenchy out of 34;
  the remaining 32 retained the guarded route. The latter preserves all four
  original components and removes 3 boundary edges, 2 degenerate faces and
  10 illegal contacts found in the guarded output, but independent forward
  P95 worsens 0.006253 → 0.021590 and worst local error 0.011960 → 0.053960
  (source units); signed volume delta changes from -6.623 to -37.531 cubic
  source units. The original is flagged for one degenerate triangle, not
  for its four separate components. This is not an accuracy win.

The frozen 34-model cohort counts below distinguish independent output
validity, internal geometry passes, reaching the triangle target, and
strict acceptance (including source provenance and requested feature limits).
They are not counts of universal reconstruction success.

| Mode | Independent QA valid | Internal geometry passed | Target met | Strict accepted |
|---|---:|---:|---:|---:|
| Default | 20 | 17 | 9 | 1 |
| Guard | 21 | 19 | 9 | 1 |
| Circular | 21 | 19 | 9 | 0 |
| Structured | 21 | 19 | 9 | 0 |
| Feature graph | 22 | 20 | 9 | 0 |
| Isolated primitive | 21 | 19 | 9 | 1 |
| Circular selection | 21 | 19 | 9 | 0 |
| Mixed fixed trim | 22 | 20 | 9 | 1 |

All new options default off. Mac ARM64 and Linux AMD64 are tested;
Windows AMD64 is cross-compiled, not runtime-tested. No private paths,
human scans or raw benchmark geometries are included in the promoted
code or aggregate ledger.

Earlier validations are historical results for their corresponding releases.

# 0.3.7 release verification

- Final Linux AMD64 test of 34 frozen inputs × four modes = 136 actual CLI/written-STL runs. Prior v0.3.6 default and circle modes match byte-for-byte on all 34 each. Independent QA valid outputs: default 20/34, existing circle 21/34, structured 21/34, feature graph 22/34. Geometry and budget pass counts 3/4/4/5 respectively; raw strict acceptance additionally requires verified requested circular constraint and valid original reference. Target overshoots remain 25/34 each. No new invalid previously valid outputs. [Machine ledger](research/circular-fillets/data/release-v037-qualification.jsonl).
- Existing circle mode uses heap+optimal and 300% stock sampled flank cap for this cohort. Structured mode is identical to that existing mode on 32/34; feature graph identical on 30/34. New outputs retain independent topology gates, and no undetected feature is certified. LowPolyTrenchy automatically returns the exact previously guarded output when the structured candidate worsens forward P95. The graph's extra 3DTrenchy valid output still has an unverified requested flat target.
- Ordinary Benchy (repaired source, raw-reference strict acceptance withheld): 30k valid, all detected sampled caps met, structured forward P95 .00177651 and guarded .00181013 mm; graph .00178957 mm. Rotated/scaled version: forward .00665639→.00651722, reverse .00658615→.00650966. Independent raw worst bin .013159→.016668 in transformed units is at the chimney; the prior highest non-circular bin stays .013159. Actual written-STL circular section audit, seven complete sections per feature: corrected rim P95 .015629→.007362, shoulder1 .014936→.009251, shoulder2 .013770→.006029. This is a feature fidelity tradeoff, not zero raw error.
- Local Mac ARM64 actual embedded HTTP API: both new control options correctly parsed; rotated synthetic 7,920-triangle rounded input produces accepted 1,800-triangle closed STL, zero independently audited illegal contacts; comparison selects guarded path when structured forward P95 worsens. Go tests and vet and JS syntax check pass, including structured strip/zipper and negative controls, feature estimator/allocator and local witness tests, and comparison fallback guard.
- No asset/scan or private paths in the promoted code/aggregate ledger. Standalone native builds for macOS ARM64, Linux AMD64, Windows AMD64 (Windows cross-compiled, not run).

Earlier validations below are historical context, not newly repeated tests.

# 0.3.6 release verification

This release promotes the qualified circular-fillets experiment prefix a153a45 (geometry-equivalent cherry-pick), with reporting/UI fixes only. The later chord-residual allocation experiments are on a separate research branch and are intentionally not compiled into the release.

- Independent Linux AMD64 frozen qualification: 34 inputs, two arms, 68 runs; all 34 default STLs byte-identical against v0.3.5. Circle arm is heap + optimal + 300%-of-stock requested flat; 28 of 34 outputs are byte-identical to the equivalent v0.3.5 heap+optimal run (no confident fillet detected). All 21 previously independently valid heap+optimal cases remain valid. No new invalid output among previously valid ones. See [sanitized run ledger](research/circular-fillets/data/release-qualification.jsonl).
- Six real cases had detections. Valid geometry, triangle budget and reported flat constraint all pass on classic Benchy, LowPoly_Trenchy, and transformed/scaled/translated Benchy. Three existing defective/provisional cases (tea_set_01, neg_drill_press_01, 3DTrenchy) remain provisional, including extra conflicts in two; no newly invalid accepted result. The remaining 28 did not have a confidently detected feature and are not reported as a verified flat-constraint pass. Strict acceptance for the circle arm is zero on this cohort, including defective source provenance; 21/34 independent geometry-valid and 4/34 ordinary geometry+triangle-target pass, irrespective of requested flat status.
- Classic Benchy at 30k faces, absolute .25 limit: three detected chimney arcs, actual sampled maxima .236272/.245215/.229438 mm, all 21 sampled sections complete. Independent written-STL audit found one closed manifold component, Euler -8, zero open/nonmanifold edges, windings, pinches, duplicate/degenerate faces, crossings or illegal contacts. All 16 separate radial check sections improve; whole-model raw error tradeoff honestly retained. Eight procedural CLI controls at 1,800 faces pass topology, four rounded positives pass 300% stock, four non-fillets ignored.
- macOS ARM64 Go unit/integration tests, vet, and JavaScript syntax pass. Actual native candidate HTTP reconstruction of a rotated/rounded synthetic fixture (1,800 triangles) verified both absolute and percent settings, and returned a detected feature with a passing sampled-flat limit. Chrome rendered the local app and ran the built-in Torus with the requested circular limit; the no-detection condition visibly reported “circular flat limit not verified.” Actual fixture upload verified via HTTP; browser file chooser could not be automated under the installed extension's existing permissions, so positive overlay visual verification uses the separately rendered actual STL diagnostic.
- All new options default off. Sampled maximum chord is not an analytic all-surface bound, and detection does not certify undetected curves. No source-free format change, no assets/scan data or credentials included. Linux AMD64, macOS ARM64 and Windows AMD64 native packages built; Windows executable cross-compiled, not runtime tested.

Earlier validation follows as history and applies to those releases.

# 0.3.5 release verification

This update promotes the already-qualified source-detail speed improvements; quality and planar modes remain opt-in. The source-free recipe format and default behavior are not changed intentionally.

- DSH experiment commit a118ab0 independently qualified on Linux/AMD64: 34 frozen input hashes, five modes, 170 runs. All 34 default binary STLs are byte-identical to previous main bc5846e. Independent validation examines written meshes, including topology, bounds, local and bidirectional surface error. See [qualification](research/optimization-direct/QUALIFICATION.md) for all aggregate results and failures.
- The maximum geometry-and-budget pass count is 5/34 (optimal placement), including three independently verified repaired inputs; strict raw-reference acceptance is 2/34. Many valid outputs exceed the triangle target. A refusal or unchanged output is not a successful reduction.
- Benchy at 30,000 triangles: heap plus optimal placement 0.001446 mm independent forward P95 and 0.001423 mm reverse P95; strict geometry validation found no crossings, open/nonmanifold edges, duplicate or degenerate faces. Prior default was 0.009207 mm; strict MeshLab QEM was 0.0020 mm with recorded intersections. This is not a general comparative claim.
- Same-raster text-region audit: stern, bottom and cabin error and shape metrics improve in heap+optimal; the cabin high-pass correlation increases from 0.749 to 0.855. Not an OCR test.
- macOS ARM64: Go unit/integration tests, go vet, JavaScript syntax checks, and HTTP smoke test of the actual compiled local app all pass. Both default and combined optional settings reached the source-detail endpoint with correct report/provenance. Existing tests cover planar holes and near-planar negative/control cases, robust exact predicates and simplification.
- Native executable builds succeed for macOS ARM64, Linux AMD64 and Windows AMD64. The actual Linux release candidate reproduced both default and heap+optimal 30,000-triangle Benchy STLs byte-for-byte against the independently audited qualification. Windows is cross-compiled and not runtime tested.
- No raw benchmark meshes, private head/ear scans, credentials, or instrumented scratch artifacts are published.

The earlier validation is retained below as historical context. It applies to the earlier version, not as a newly rerun test of v0.3.5.

# 0.3.4 release verification

This research preview adds safer processing and reporting, **not** a
universal new simplification algorithm. The earlier organic recipe path
is preserved; the browser's safe fallback is on by default and can be
disabled. Existing CLI reconstruction behavior is unchanged unless
`-safe-fallback` or `-source-repair` is selected.

## Release gates exercised on macOS ARM64

- `go test ./...` and JavaScript syntax check pass.
- Independent replay of 110 existing organic curve recipes: old
  0.3.2 and 0.3.4 both accepted all 110; all 110 regenerated binary
  STL files were byte-identical. No private recipe, mesh, participant
  name or per-person report is included in this release.
- 25 frozen public/synthetic mesh references, 30% target (4..30,000),
  one candidate attempt, common absolute geometry goals. Existing
  ordinary curve and source-detail modes: **all 50 paired 0.3.2/0.3.4
  STL hashes identical**. Independent geometry passes unchanged
  (0/25 ordinary curves at this particular challenging fixed setup;
  18/25 explicit source-detail). No numerical geometry regression
  in this comparison. This does not establish general reconstruction
  success.
- Independent source repair harness: 16/16 synthetic fixture checks
  pass, all idempotent; 7/7 defective CC0 input diagnosis/repair checks
  pass. 3DTrenchy fully repaired, six remain partial/unsupported
  (four with exact local repairs, two ambiguous interpenetrating
  shell cases retained). Bounds and source geometry checked independently.
- Final automatic fallback at same fixed goals: all 25 produced an STL;
  18 source-detail geometry passes (all independent full geometry
  pass, 14 actually smaller than input, 2 meet the strict 30% target);
  one fully repaired source (3DTrenchy), six provisional source repairs
  (exit 2). 19/25 output meshes valid, 18/25 full independent geometry
  pass; no DSH emitted. An unresolved defective reference is not
  certified merely because a source-derived output is usable.
- Browser smoke test on actual embedded app: source repair checkbox,
  clean hard-edge demo, uploaded defective open-boundary fixture,
  metrics, report and download labels. Default safe fallback on
  a difficult hard-edge target produced the correctly labeled
  source-detail geometry pass / budget miss. No recipe download in
  either source-only mode. The only browser console error was an
  unrelated missing favicon.
- CLI clean, exact duplicate repair, partial exit 2, source-only
  fallback, output-prefix collision (existing DSH kept unchanged),
  malformed/unsupported options. Explicit source-detail Benchy
  output retains geometry pass against cleaned reference but reports
  original defective and withholds strict accepted status.

The six partial cases are Benchy and rotated Benchy (real crossings
remain), LowPoly Trenchy, Utah teapot (remaining self-intersections),
and bananas + rotated bananas (intersecting/ambiguous shells).
The source repair command is not a general Boolean or hole filler.

No private scan content, experimental graph/Hilbert/witness tools,
learned policies, or research-only data is promoted with this branch.
The 0.3.3 opt-in analytic/trim support and strengthened report gates
are included. Cross-platform binary compilation does not establish
cross-machine deterministic fitting or all-platform runtime tests.

Packaging: native Go builds succeeded for macOS ARM64, Linux AMD64,
and Windows AMD64. The actual packaged Mac and Linux executables
both repaired the same synthetic duplicate-face input (13 → 12),
emitting byte-identical binary STL on those two machines. Windows was
cross-compiled, not runtime-tested.
