# Deshimator 0.3.9 — general mesh reconstruction (research preview)

A standalone, native Go tool for fitting compact oriented cubic spline
measurements to a mesh and regenerating a new triangle surface. Version 0.3.9
also offers optional source-preserving STL simplification. No anatomical
assumptions, training data, GPU inference, external service, or bundled
source mesh. The examples are analytic surfaces generated on demand.

See [release notes](RELEASE-NOTES.md) and [release verification](RELEASE-VALIDATION.md) for scoped changes, independent test results and limitations.

## Run the local app

Install Go 1.24+ (tested on Go 1.27.4 on macOS ARM64). Extract the archive,
open a terminal in the folder, then:

```sh
go run ./cmd/deshimator
```

Open **http://127.0.0.1:48921/**. Choose or drag an OBJ, binary/ASCII STL,
ASCII PLY or indexed mesh JSON into the app, set a triangle target or
leave it at automatic, and click Reconstruct. The app also imports
self-contained `.dsh` / `.dsh.gz` files, exports a binary STL, exports the
curve file and exports its validation report. It shows a side-by-side
original/reconstruction view for source meshes up to 150k triangles
(250k in preserve-source-detail mode).
A browser with WebGPU or WebGL2 is needed for the viewer; the solver is CPU-only.
No Node, Python, Blender or network calls are required.

Build a single native executable with the HTML, JS and vendor renderer embedded
inside it (no external web assets needed at runtime):

```sh
go build -o deshimator ./cmd/deshimator
./deshimator serve
```

Windows PowerShell: `go build -o deshimator.exe ./cmd/deshimator`
then `./deshimator.exe serve`. It binds only to localhost. The local upload
server uses a temporary file which is removed after the job, limits mesh
uploads to 128 MiB and DSH uploads to 64 MiB, and handles one job at a time.

## Keep parts separate or merge

Version 0.3.9 adds explicit multipart inspection in the local app. When
multiple components are detected, choose **Keep parts separate & solve**,
**Preview merge of overlapping solids** (when available), or cancel. Neither
choice silently alters the input file. Independently verified parts retain
their original positions. An overlapping separate-parts assembly is exported
as distinct mesh objects in a single 3MF plus individual STL files; a joint
STL is only emitted when certified. 3MF uses the conventional millimeter
unit label while retaining original coordinates.

```sh
./deshimator components -in assembly.stl -out separate -relative-goal .00277
./deshimator merge -in assembly.stl -out merged.stl
```

The optional merge command uses the companion `deshimator-union` executable
(`.exe` on Windows), packaged next to the Go executable; it is a native
Manifold-based C++ Boolean kernel, not a pure-Go Boolean implementation.
The Go program controls eligibility, preview, topology, material-occupancy,
and sampled exterior checks. Touch-only, nested/cavity ambiguity or invalid
individual shells can be refused. The original is never overwritten; a
merged result can be reduced afterward. No Python, MeshLab or network is
required at runtime. macOS/Linux native outputs were verified; Windows is a
cross-build preview and has not been run on Windows.

The component route prioritizes verified geometry even when triangle targets
are missed; it labels defective raw references, reports partial outputs,
and does not claim strict raw reproduction. It does not yet automatically
split intentional or accidental welded feature seams within a single shell.

## Optional circular feature constraints

In **Preserve source detail**, open **Advanced goals & parameters** and enable
**Preserve circular fillets and inspect stock/output facets**. The solver
detects complete circular tangent loops and connected coaxial rounded profiles,
protects shared measured loops, and audits the longest sampled circumferential
chord. Enter **Max circular flat** in source units, as a percentage of each
feature's measured stock maximum, or both (the stricter wins). A value of zero
disables that bound; 100% requests the measured stock size and 200% permits
twice it. Orange/cyan overlays show the measured source/output chord endpoints.

```sh
./deshimator pack -in model.stl -out circular -source-detail \
  -source-heap-simplify -source-optimal-qem -source-circular-max-flat .25 \
  -target 30000 -relative-goal .00277
```

The percentage equivalent is `-source-circular-flat-percent 200`; detection
without a requested limit is `-source-coaxial-fillets`. Results are STL-only.
The sampled circular constraint is separate from topology, bidirectional
geometry errors and triangle target. An unmet or unevaluated requested flat
limit is reported and withholds strict acceptance, including when no complete
circle is detected. Limits may be missed at a tight budget, and not all
rounds or arbitrary sweeping fillets are detected. Seven sections per
detected fillet are sampled, not an analytic guarantee over every section.
User-editable per-feature override limits remain research. The optional
automatic feature selection introduced in 0.3.8 is described below.

See [measured circular-fillet experiment](research/circular-fillets/REPORT.md)
for the positive/negative controls and rejected attempts.

## Experimental feature-specific routes (0.3.8)

These three source-detail options are **off by default**. Each can refuse
unsupported geometry or retain the guarded source-detail result. They do
not emit a source-free DSH recipe or reconstruct a CAD operation history.

- **Select individual circular strips** (`-source-circular-select`) compares
  per-strip chord-corrected residuals and verified flat caps against the
  guarded route. It requires an absolute or percent circular flat limit.
  Unselected verified features are protected by a final audit as well.
- **Canonical isolated primitive routing** (`-source-primitive-route`)
  proposes isolated plane, cylinder or cone replay with held-out geometry
  and topology gates. The fit tolerance is a fraction of intrinsic extent
  (`-source-primitive-tol`, 0 = automatic 0.00085); the chord constraint is
  a percent of maximum radius (`-source-primitive-chord-percent`, 0 = automatic 8%).
- **Fixed-trim mixed primitive routing** (`-source-mixed-trim`) is an independent
  experiment. It attempts planar and full cylindrical/conical interior
  retessellation with immutable shared boundary vertices, then guarded
  simplification. It cannot be combined with the other primitive/circular
  routing options. A geometry-valid result may have worse sampled error
  than an invalid guarded candidate; review the actual report.

Example (separate experiments, not flags to combine):

```sh
./deshimator pack -in model.stl -out selected -source-detail \
  -source-heap-simplify -source-optimal-qem -source-circular-flat-percent 300 \
  -source-circular-select -target 30000 -relative-goal .00277

./deshimator pack -in model.stl -out primitive -source-detail \
  -source-heap-simplify -source-optimal-qem -source-primitive-route -target 30000

./deshimator pack -in model.stl -out mixed -source-detail \
  -source-heap-simplify -source-optimal-qem -source-mixed-trim -target 30000
```

Advanced settings expose these options and the applied/fallback result.
The reported chord-corrected errors are sampled measurements, not global
analytic guarantees; raw bidirectional and local errors remain separate.
See [0.3.8 qualification](RELEASE-VALIDATION.md) for successes, misses, and
the 3DTrenchy quality tradeoff.

## Safer source processing

Choose **Inspect & repair source topology** in the browser (or use
`deshimator source -in model.stl -out repaired`). This mode removes
supported duplicate/degenerate seam artifacts, corrects exact
T-junctions and unambiguous winding, and reports remaining problems.
It preserves the source surface, does not decimate, and exports STL
and a separate repair JSON, never a DSH recipe. It does not fill holes
or repair arbitrary geometric intersections, merge shells, or invent
missing geometry. Intentional planar open sheets are preserved, and
ambiguous nested orientation is explicitly flagged. The CLI exits 2
for provisional partial repairs; use their report before printing.
Choose a fresh prefix; a pre-existing DSH recipe is not overwritten
or silently reused.

**Keep source if reconstruction fails geometry** is on by default in
the browser (uncheck to inspect failed reconstruction candidates); CLI
pack/batch uses opt-in `-safe-fallback`: first try the selected reconstruction
mode; if it errors or fails geometry validation, try the existing source-detail
simplifier with the same goals and denser validation. If that also fails,
return a separately labeled source-only repair result. Neither emits DSH;
only a verified source-detail result may claim reduction. Geometry
passes that merely miss the triangle target are retained and clearly
labeled. If even source repair is ambiguous, its output remains
provisional. No default change to the organic curve path.

## Advanced goals and parameters
Open **Advanced goals & parameters** in the sidebar. Settings persist in
the browser; Reset defaults restores the previous conservative defaults.
The Precision preset is an experimental starting point, not a guaranteed
0.1 mm result. Absolute P95 in source units overrides relative percent
of longest extent. STL commonly uses millimeters but contains no units.
Area, reverse, high-curvature and populated local-bin P95 must meet the
goal along with axis endpoints/span and applicable material volume; P95 is not a maximum or pointwise guarantee.

- Triangle target, candidate attempts and independent validation sample count.
- Optional intrinsic relative goal (`-relative-goal`), a fraction rather than percentage. Absolute source-unit goal overrides it.
- Optional verified straight extrusion/through-hole reconstruction (`-auto-structural`) and measured intentional open-boundary trim (`-boundary-trim`); both are off by default. Unsupported trim is explicitly skipped.
- Section spacing, cubic fit tolerance and quantization.
- Fixed section-frame rotations or bounded global orientation search; the
  selected rotation is reported. The curve file stores world-space controls.
- Parallel constraint models: translated/normal-offset pairs, partially
  overlapping straight segments, and conservative shared normals. Each
  proposed geometry change is checked against original triangles. With at
  least two attempts, paired and unpaired candidates compete; the report
  identifies whether a paired candidate was selected. Pair selection does
  not yet compress the controls into a single shared profile.
- Lattice spacing, support, padding, bounded Hermite QEF corner placement,
  rolling slabs, collapse error and normal-dot guard.
- Optional near-planar triangle allocation: detect area-dominant planar
  regions, reserve triangles for curved detail, then coarsen only their
  protected interiors. This preserves near-planar surface variation rather
  than replacing a patch with an ideal flat plane. A separate source-unit
  planar P95 goal and per-region distance report are available.
- Optional exact invalid-face measurement cleanup and bounded closure repair.
  Repair is only offered for closed measurement references; small detached
  components are kept unless a threshold is explicitly set. Review
  topology and source-error reports because closure does not prove that
  all intended geometric features were preserved.

For example, to request a source-unit precision goal on a model with a
suitable extent and CPU/memory budget:

```sh
go run ./cmd/deshimator pack -in model.stl -out results/precision -target 16000 -goal-units 0.1 -spacing .5 -fit-tolerance .025 -grid .3 -support .9 -quantization 256 -padding 1.2 -hermite -slab -angle-search -attempts 6 -pair-mode 2
```

Add `-repair` only for closed references, and inspect the final result.
The experiment may stop above the triangle target or fail the tolerance
or topology gates. All CLI options can be listed with
`go run ./cmd/deshimator pack -h`. The exported DSH retains the exact
winning reconstruction settings, including opt-in repair. Old DSH files
regenerate with the same default geometry.

## CLI / batch

```sh
# Convert your own mesh into a self-contained DSH, STL and report JSON:
go run ./cmd/deshimator pack -in model.stl -out results/model -target 5000

# All supported mesh files in a folder:
go run ./cmd/deshimator batch -in models -out results -target 5000

# Reconstruct from a compact curve file without the original mesh:
go run ./cmd/deshimator unpack -in results/model.dsh.gz -out restored.stl

# Test without any external files:
go run ./cmd/deshimator demo -kind torus -out results/torus

# Regression tests:
go test ./...
```

Input JSON uses flat `position` and `index` arrays. OBJ polygon faces are
fan-triangulated, so triangulate nonconvex polygons before using it. ASCII
PLY expects the first three vertex properties to be x/y/z and face indices.
The pipeline treats geometry only: it does not preserve UVs, colors,
textures, materials, animation, or rigging. Meshes with textures/rigging
should be tested separately, not assumed equivalent to the input asset.

## How it works

1. Normalize the longest bounding-box extent to 100 internal units and
   weld exactly coincident positions. No approximate weld is applied.
2. Intersect the mesh with interleaved planes in three directions. Fit
   connected cubic splines to measured positions and normals; keep odd
   sections independent. Sparse source triangles are subdivided only in
   the measurement copy.
3. Quantize curve controls, reconstruct a single oriented field with
   manifold-aware dual cells, then simplify adaptively with guarded
   quadric error contractions. The stored recipe has no original triangles.
4. Validate independent area samples, high-curvature points, reverse area
   distance and populated local bins. For closed sources the component count,
   Euler characteristic and closure must match; reject nonmanifold,
   degenerate, duplicate or proper intersecting output triangles.
5. Store the curve-only DSHM2 container (gzip + delta-coded integers), or DSHM3 for measured trim; DSHX1 stores analytic extrusions,
   including exact solver settings, original scale and center. Reconstruction
   restores original dimensions / position. Import exports the same binary
   STL when using the same solver version and settings.

Defaults: normalized curve spacing 2, grid 1.3, error tolerance 0.5% of
largest extent. Triangle target is a goal, not a guarantee. If guards
reject further contractions output can be above the target. Try a smaller
grid or curve spacing for detail; processing time and recipe size increase.
Rolling slabs automatically reduce lattice memory on larger grids.
The sampling / output mesh are still held in memory; not an unbounded
out-of-core tool.

## Important limits
This is an experimental surface reconstruction tool, not a certified
mesh repair or CAD-manufacturing simplifier. Smooth dense models are the
main strength of the current implementation. Sharp hard-surface edges,
very thin features, intersecting surfaces, open scans and highly
disconnected geometry can fail. The included hard-edged cube stress
test is deliberately flagged provisional, and is not a valid reduction
of a 12-triangle box. Do not use provisional or unverified outputs for
printing critical parts. Proper intersection detection does not certify
coplanar overlap absence or every possible geometric defect. P95 is not
a maximum error bound. Always inspect a critical mesh.

The sphere, torus and wavy analytic test surfaces pass the strict
independent/topology validation with ~87% triangle reduction using
automatic settings. A torus retains its hole (Euler characteristic 0).
STL/DSH roundtrips and source-coordinate restoration are tested. The
generic tool is unrelated to a particular scan dataset.

## DSHM2 file format
Eight-byte magic DSHM2, little-endian uint32 JSON settings length, settings
JSON, then DSHM1 curve stream: eight-byte DSHM1 magic, six float64 bounds,
two float64 quantization scales, uvarint curve count. Each curve has
axis/closed flag byte, float64 length and offset, uvarint control count,
and signed delta/zigzag-varint position/normal controls. The previous
value resets for each array. Positions and normals are integer quantized.
No triangle connectivity is stored. The generic settings include
`OutputScale` and `OutputCenter` to restore original coordinate system.
Gzip is detected automatically on import. Files require a compatible
reader; DSHM1 without embedded settings requires its original config
and is not accepted by this standalone app.

Three.js renderer and OrbitControls are MIT-licensed (see web/vendor/LICENSE).
The project is provided for research testing, not a production certification.


### 0.3 validation
The local HTTP API was tested with orientation search, an absolute
goal, paired candidates, Hermite placement and the bounded repair
option. The torus reconstructed from 25,920 to 3,000 triangles, passed
its gates, and its DSH imported to a byte-identical STL. A separate
forced paired candidate accepted 21 pairs and passed. The unit tests
include partial parallel correspondence and bounded closure on a simple
tetrahedron. Experimental pairing may improve or worsen accuracy,
so it defaults off. Complex hard-edged meshes remain provisional unless
all gates pass.


### 0.3.1 near-planar optimization
Enable **Reclaim triangles from flat interiors** in Advanced or pass
`-planar-optimize`. The orientation and offset of large near-planar areas
are detected from source triangle geometry and stored in the DSH settings.
The second simplification pass only collapses edges whose entire incident
neighborhood belongs to the same measured region. The rim is protected,
and surface positions are not projected onto a perfect plane. Example
flags: `-planar-optimize -planar-goal-units .1 -planar-band .2
-planar-min-area .02 -planar-max-edge 27 -planar-max-error .014`.
Triangle reserve is automatic by default, or can be set with
`-planar-reserve`. P95 source/reverse checks are reported per detected
region. In a measured irregular planar termination, the new constrained
method reclaimed about 500 triangles at an unchanged 15,000 total,
with planar-region P95 around 0.053 source units and closed topology.
This is a statistical result, not a maximum-error guarantee.

## Preserve source detail (0.3.2 preview)

When fidelity of very small CAD relief, fillets and sharp edges matters more than producing a self-contained curve recipe, select **Preserve source detail (STL only)** in the viewer. Drop an STL, OBJ, PLY or indexed mesh JSON; choose triangle target and desired P95 accuracy in the original units; click **Preserve detail**. Download the STL and validation JSON. The unselected default is still the curve-only pipeline with DSH export.

CLI equivalent:
```sh
go run ./cmd/deshimator pack -source-detail -in model.stl -out result -target 25000 -goal-units 0.1
```

This branch operates on the normalized original surface with area-weighted quadric simplification, not a spline field. Exact duplicate/repeated-index faces are removed, and collinear T-junction seam faces guide edge subdivision rather than leaving holes. A bounded optional vertex search repairs detected proper intersections without flipping neighboring triangles; the source surface is retained as the distance reference. Pinched vertices, winding, component count, boundary count and Euler topology are checked, including after float32 STL roundtrip. Repair is limited; arbitrary holes or touching shells are not silently bridged. The accuracy goal is a sampled percentile, not a maximum-distance guarantee. Unmet gates are prominently provisional.

### Optional source-detail quality modes

The default source-detail path uses faster bounded repair, deterministic BVH partitioning and immutable-tree reuse. These changes preserved all 34 frozen benchmark outputs byte-for-byte compared with the previous main commit.

In **Advanced goals & parameters → Source-detail settings**, or on the CLI, enable optimal vertex placement and the incremental priority queue for a higher-quality candidate. They remain opt-in; not every mesh benefits.

```sh
deshimator pack -source-detail -source-optimal-qem -source-heap-simplify -in model.stl -out result -target 25000 -goal-units 0.1
```

Optional `-source-planar-regions` retriangulates exact planar patches while retaining shared boundaries and holes; `-source-planar-near` additionally enables tolerance-bounded near-planar patches. Neither is a universal speedup. All options use the same validation and separate triangle target from geometry acceptance. These are source-derived STL modes, not source-free CAD reconstruction.

For closed inputs with detected defects, source-detail automatically tries a bounded local unfolding repair, verifies the repaired reference, then checks the reduced result against both the repaired surface and the original source (including all three axes). Clean inputs and intentional open surfaces use the existing reduction path. Failed or ambiguous repairs remain diagnostic only; the original defective reference is not called strictly accepted. The report includes the repair and original-reference error records. This default also applies to the optional safe source-detail fallback, not to source-free curve reconstruction. Use `-skip-source-unfold` to bypass it. To inspect repair without reducing, run `deshimator source -unfold -in model.stl -out repaired`; exit 2 is a diagnostic refusal. Repair only moves supported local folded slivers within scale-relative and local edge-length bounds. It does not union intersecting shells, fill holes, or reconstruct missing geometry.

Advanced source-only options include collapse error, maximum untangle movement (0 disables), crease angle and optional weight. A positive alternate crease weight tests another candidate and retains the one with the better validated result; it is not always beneficial. Curve parameters are ignored in this mode. Source-detail does not emit a DSH recipe. Geometry-only, no textures or rigging.

## 0.3.7 experimental feature-aware candidates

In source-detail mode, `-source-circular-structured` independently retessellates verified circular/toric strips using shared measured rim boundaries and angular/profile stations. Set the desired chord cap with the existing flat controls; optional `-source-circular-profile-tol` sets the meridional tolerance in source units (0 auto). `-source-feature-graph` also tries exact planar regions and reports a deterministic feature budget estimate and sampled local witnesses. These controls are available under Advanced settings. For an actual feature candidate, compare against the established guarded reducer: keep a verified result without materially increasing measured whole-mesh/source/reverse/high-curvature/worst-local error or losing geometry, triangle-goal or verified flat constraints. Reports disclose actual selection/fallback. Optional only; not full CAD recovery or guaranteed global/per-feature accuracy. Per-feature user overrides and adaptive candidate combinations remain research.

### LOD sets (game assets)

Use the browser’s **☰ Tools → LOD Generator**, or the native CLI:

```sh
./deshimator lod -in model.stl -out model-lods.zip -targets 10000,5000,2000,1000,600,300
```

The ZIP contains each successful STL and `manifest.json` with actual triangle
counts, source-unit bidirectional P95 distances, dimension drift, volume change
(relative to the verified/repaired reference), and selected geometry method.
Budgets are hard upper bounds, not guarantees of an exact count. Failed levels
are listed without an STL; the CLI returns nonzero for a partial set. Source
scale and position are retained. Accuracy limits are deliberately disabled in
this mode; this is not a fabrication-accuracy claim.

Automatic selection compares QEM candidates with uniformly spaced coaxial ring
profiles when independent sections support a closed rotational shell. The
coarsest budgets give a measured, bounded preference to evenly spaced primitive
silhouettes. Complete analytic capped cylinders and cones also compete with generic reduction. `-strategy qem` uses only generic reduction; `-strategy revolve`
requires a detected rotational profile. Closed manifold inputs (including
bounded verified fold repair) are supported; ambiguous and open inputs are
refused. The browser runs locally in WASM with a bound on the combined output
size and emits validated level previews while subsequent levels are generated.
