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
