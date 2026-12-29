# Continuous rolling-ball rail and parent intersection — Dec 29, 2026

Classic CC0 3DBenchy, original 225,706 triangle STL. Research prototypes,
not production defaults. All source-derived files here are Benchy-only.

## Recover longitudinal support sketch

The user hypothesized strips and fillets instead of offset cross sections.
Exact contact graph between hull region 576 and blend 324 yields four paths,
longest 108.304 mm. Adding verified planar hull supports 31, 38, 39 extends
the graph to two paths, 112.862 and 54.082 mm (gaps are classification cuts).
Four front ledge regions 561/598/599/601 share one plane, common plane P95
.000500 mm, max .000747. Top region 43 is parallel, 1.699965 mm away.
A 56.063 mm continuous nonplanar guide generated 91 local normal-plane
probes; support-only radius search optimum .201688 mm; fixed .2 mm
section P95 .001553 mm, all <=.1. These are numerical probes, not stored
parallel drawings.

The actual S and aft top points fit a 103.083244 mm rear circular arc,
straight ramp slope 1.415270, straight bow slope .299856, and two circular
blends measured 2.00446 and 1.98972 mm. Predict both blends from tangency
constraints with shared 2 mm candidate radius. The tangent top recipe fits
552 measured points to .0003885 mm vertical P95, .0021495 max.
Independent underside support data (647 triangle centroids within chart)
match a 1.7 mm normal offset at .0008026 mm P95, .08684 max. Earlier free
cubic offset had 36 nonmonotonic steps near upper bend. Exact analytic
offset has none; the 2 mm upper blend leaves radius .3 mm at underside
and .1 mm at rolling-center offset 1.9 mm. See top-profile-tangent-recipe.json
and Benchy-rail-primitive-sketch.png.

## One full 3D rolling-ball guide

Predict local hull tangencies with exact offset support, without fitting
region 324 target triangles. Use analytic plane for planar hull supports
rather than forcing a quadratic cut. 278 combined probes:
- chain 0, 188 probes: normal-plane comparison P95 .015350 mm, 99.9333%
  within .1; S .034244 P95, forward .003545 P95.
- chain 1, 90 probes: .003828 P95, 99.9414% within .1; stern recovered
  from planar support.
Worst local projections remain around S contacts and classifier trim
ambiguity. Section-distance score is not whole-surface error.

Forward unmirrored spline: 22 controls and angle law, 800 tris, bidirectional
P95 .006663/.014197 mm. Symmetric polar guide with seven control pairs,
960 tris, .012009/.012649 P95; 11 pairs .009355/.008543 P95.
Full closed-loop: cosine-parameter radial fit with greedy knots fails
strict coverage (best ~.094 reverse P95, ~95.4% within .1). Absolute angle/π
parameter, mirrored endpoint derivatives and finer knot spacing improved
to 36 radial controls + 22 angle controls. Adaptive sagitta .012 mm,
5 cross-arc vertices, 200 longitudinal nodes. 1,600 triangles forward
.032731 and reverse .028964 mm P95; 99.8594% / 99.8762% within .1.
Max .16347/.14843 mm, not a strict Hausdorff guarantee. Original reverse
blend samples 46,868. Topology: 1,000 verts, 2,600 edges, 400 intended
open attachment edges (two closed loops), zero nonmanifold/degenerate/
duplicate/proper triangle crossings, one component, Euler 0.
Source-free mesh replay SHA256:
8d25e092e27326954efd9b1d7f817a45bfc14a9c0713cd15dc85b9bf1ac06447.

Generated reflection max distance 4.1e-15 mm. Independent original
sample reflection against whole source (not split classifier regions):
hull P95 .000664 max .001969 mm; blend P95 .000547 max .001218; outer
lip P95 .000632 max .047879. Classifier-only comparison exaggerates
asymmetry. First top illustration was tilted; corrected true overhead and
grid overlay included.

## Virtual parent intersections

Extend local tangent hull support through unrounded underside. All 200
stations find positive intersection, extension range .12278–.18199 mm,
solve residual <1.6e-14 mm. At bow virtual corner (30.43280,0,25.64746)
matches independent one-knot stem extrapolation (30.44398,0,25.65073)
within ~.0117 mm. Closed outline mirrored by construction, max reflected
XY residual 3.2e-13 mm. This is local tangent hull continuation and exact
underside intersection, not proof of original CAD history or globally
solved parent hull. See Benchy-virtual-rail-intersection.png and
Benchy-intersection-symmetry-grid.png. Generate parent hull and cap from
this virtual intersection, then trim both to exact two contact loops.

## Bottom boundary / whole-hull loft trials (not accepted)

Outer bottom plane boundary region 104: 95.806 mm closed loop; smaller
lettering holes distinguished. Greedy polar fit concentrated knots in one
area and failed (.232 mm P95 even 48 controls). Uniform seed + interval
residual refinement gets 26 controls, .01030 mm heldout radial P95,
.02381 max. Natural radial chart using exact top attachment and bottom
guide, global tensor-product cross-profile fit with shared boundaries
pinned: best 186 coefficients heldout radial P95 .20393 mm. Not adopted.
It failed to capture simpler nonplanar relationships. Direct principal flow
guides 6 and 10, fit to exact rail and one-knot stem endpoints, get
independent curve P95 .01636/.00605 mm. Coons panel bounded by these
curves and rail/stem raw P95 1.059 mm; bounded global correction improves
to .405 P95 but still fails (holes and parametrization matter). No surface
credit for either trial. Next solve meaningful oblique/nonplanar guide
correspondences and whole parent loft, then shared seams and hole trims.
Do not substitute dense offset families or stitch patches and claim
completed model.

## Reproduce

Numeric scripts use Blender background NumPy/mathutils; rendering uses
Python/Pillow. Set BENCHY_STL and optional BENCHY_REPORT for the public
copies. Source-free replay:
blender -b --factory-startup --python replay-closed-rail.py -- closed-rail-angular-recipe.json /tmp/rail.json
cmp closed-rail-angular-mesh.json /tmp/rail.json

The source-free recipe embeds exact parent profile and spline controls.

## Connected parent reconstruction and operation ordering (Dec 29, 11:28 ET)

The previous independent regional surface ledger is 89.93256% source area.
These connected experiments do not automatically add coverage to that
ledger. The remaining interior, cabin, roof, windows, chimney and transom
relief have not yet been assembled into a complete solid.

* Tangent-constrained parent loft: 130 coefficients, exact common rail
  tangent and boundary, withheld forward/reverse P95 .0644/.0390 mm.
  Untrimmed geometry incorrectly covers openings; rejected as a final mesh.
* Hawse: solve actual parent intersection, radius 1.999964 mm. Annulus
  and outer-wall radial/axial polynomial plus angle harmonics fit withheld
  data to .000735 and .001585 mm P95. Predicted trim ring distances
  .01112/.01166 mm; generated collars 1008 triangles each, .00871/.00669
  P95. Mirror validated against source, not presumed for all models.
* Constrained Delaunay parent chart trims the two collar intersections and
  the stern shaft (radius 1, center Z=1.6, blind cap X=-20); shares rail
  and attachment vertices. Initial trimmed hull 11934 triangles,
  .04206/.03270 P95, .9867/.9941 within .1 mm.
* Rear wall parent: ruled cubic x(z), independently validated .0038/.00398
  P95. Side parent linear in x, cubic in z, .00082 withheld P95.
  Circle fit to rear wall is weaker (.0164 P95 for radius 62.5).
  Intersect untrimmed parent surfaces, then solve the rolling-ball
  center via two-variable Newton iteration. Fifteen normal sections
  recover radius 1.996–2.002. A sweep across radii 1.9,1.95,2,2.05,2.1
  selects 2 mm (.00415/.00310 P95 for independently checked mid-stern
  patch). This supports the user's predicted cut/trim/fillet order,
  but does not uniquely prove original CAD history. Radius must be
  searched, not assumed a universal millimeter value.
* Stern-aware mesh initially still rippled because triangles crossed
  the two tangent curves and the old bottom guide pinned a wrong edge.
  Insert the tangent paths as CDT constraints and replace the aft
  bottom spline with the analytic parent/fillet intersection at z=0.
  Independent stern outline P95 improves .02423 -> .001956 mm.
  Latest trimmed hull: 12234 tris, 6387 vertices, .036659/.026951
  P95 and 99.2533%/99.6133% <= .1 mm, one component, 544 intended
  open edges, zero proper crossings.
* Bottom relief: reconstruct nine recessed contours on the bottom
  plane from the .3 mm raised floor, simplify 1791 -> 937 contour
  vertices with .004 mm tolerance, extrude walls and triangulate
  planar face using the exact shared perimeter. Bottom P95 forward
  .00160, reverse .00388 mm. Reverse region includes some side-wall
  triangles below .3 mm, so its 95.7% within .1 is not an isolated
  underside coverage score. Combined hull+bottom 16180 tris, 8261
  vertices, 344 boundary edges, zero crossings. Preserve float64
  constrained inputs to avoid artificial seam cracks from rounding.
* Cap top uses independent top-support height and normal, 712/721
  valid angular probes. Ledge width must be positive: unconstrained
  cap had 18 crossings; corrected by enforcing minimum .012 width
  on 20 ambiguous stations (inferred, not measured). Cap retains
  1.7 mm wall thickness, .2 corner rounds, 8400 tris and P95
  .04344/.03902. Reverse coverage slightly below 99%; not final.
  Combined cap + analytic bottom + hull: 24580 triangles, 12461
  vertices, 37042 edges, 344 intended boundary edges (200 cap-inner
  ring + 2 x 72 bores), Euler -1, one connected component, zero
  nonmanifold, degenerate, duplicate or proper crossing triangles.
* Deck identified three planar parents with 1 mm tangent bends.
  Lower and upper bends independently fit P95 .000906/.000687.
  Constant 2 mm inner-wall offset is supported by source thickness
  medians, but the attempted construction fails near stern/front
  (P95 .154/.347 and cap attachment P95 .819); reject until improved
  parent surfaces and proper inner/outer corner operations are used.
* Stem apex: fit cross sections normal to local 3D tangent, not
  horizontal slices. Narrow .6 mm windows yield radius 1.98–2.016,
  P95 .0003–.0008. Predict sharp parent intersection and roll a 2 mm
  arc, independent quadratic profiles usually .0003–.002 mm arc
  errors at z=3–18. Near z=19–23 holes/transition contamination makes
  extrapolation unstable; leave flagged. Need robust global guide
  with observed contour evidence and explicit operation order.
* Extra S transition test, not adopted: localize normal residual to
  top-guide x=10.62, sweep narrow correction width .06. Heldout proxy
  max .2604 -> .1123, P95 .03267 -> .03207, <=.1 99.825 -> 99.975%.
  Evidence supports a localized guide-dependent transition, not a
  reason to silently add a Gaussian correction or call it solved.

See Benchy-bottom-plane-comparison.png for the matched true underside
and magnified aft corners (gold reference, pink earlier spline, cyan
analytic prediction). See operation-graph.json for the provisional
construction dependencies and rejected proposals. Full-solid validation
and independent surface coverage still required.

## Boundary gate correction (Dec 29, 11:34 ET)

The user identified a remaining wrong cut at both bottom rear corners.
Although the analytic fillet prediction had .001956 mm P95, the actual
tessellated bottom reused angles from the rail and skipped almost the entire
rear arc: straight chord (-23.3336,6.6005) to (-25.0017,4.6204). The
measured source-to-polyline worst error was .570555 mm, and P95 .569531 mm.
Global area statistics had hidden this local failure. Consequently all
future operation fits must validate the final output boundary and actual
surface normals, not just the underlying continuous model.

Independent original bottom support fits extend x=-25 and
y=±(.06x+8) to virtual corners (-25,±6.5). Unconstrained horizontal
circle fit radius 1.692/1.693 mm, P95 ~.0027; forced planar tangent
circle radius ~1.727 mm, P95 ~.0075. Neither is the actual rolling
radius. The independent 3D normal cuts show 2.0 mm as reported above,
and the horizontal cross-section is oblique.

New experiment: choose actual bottom and intermediate tessellation
independently from the upper rail, refine only aft intervals to .005 mm
sag, add the actual projected tangent curve crossing at z=0 rather than
snapping to a nearest old vertex. Bottom nodes 200 -> 232. Actual
rear arc source-to-output-edge P95 .0039513, max .0047306 mm. Whole
trimmed hull 13118 triangles, bidirectional P95 .03351/.02455,
99.61%/99.9867% within .1 mm. With bottom relief 17096 triangles,
8719 vertices, 344 intended open edges, one component, zero proper
crossings/nonmanifold/degenerate/duplicate faces. Still visible
faceting on the stern wall: address longitudinal fillet tessellation,
rather than declare a visually finished wall. See
Benchy-bottom-corrected-cut.png, compare actual previous chord (pink),
original (gold), and new actual boundary (cyan).

## Generating-coordinate fillets, native CAD replay and bow parent (Dec 29, 11:48 ET)

**Rear wall puckering:** the independent bottom edge was correct, but
arbitrary angular CDT rows still zigzagged across the long rolling fillet.
Rebuild the actual fillet's generating-coordinate (arc-u, longitudinal-v)
lattice and explicitly constrain its cell edges. Remove unrelated hull-grid
points inside the fillet. All shared boundary indices are retained;
terminate the lattice at v=.985 for the existing rail trim.
The earlier aft corner had forward/reverse geometry P95 .08231/.08035 mm
and normal discrepancy P95 40.21/38.67 degrees. New aligned fillet:
.00826/.00871 mm and 2.99/2.93 degrees, measured on 15,000 independently
sampled area points in each direction. Actual bottom rear curve maximum
error .00473 -> .001634; 250 outline nodes. With bottom: 21,592 triangles,
10,967 vertices, 344 intentional boundary edges, zero nonmanifold,
degenerate, duplicate, proper intersections. Actual faceted normals are
rendered; no cosmetic vertex-normal averaging. A few adjacent seam
artifacts persist in three-quarter view. See Benchy-fillet-flow-compare.png.

**Native BRepJS validation:** tested installed 20.1.4/occt-wasm 5.6.0 and
isolated current registry version 20.33.18/occt-wasm 5.31.0. No updates to
the existing printer CAD project. Nine generated sharp trapezoidal
profiles from the fitted cubic rear and ruled-height side supports,
native smooth loft, then select two rear longitudinal edges geometrically
and roll radius 2. Both versions produce valid one-solid results,
fillet execution approximately 76–77 ms after initial kernel startup.
Current native CAD result tessellated:
- coarse tolerance .05 / angle .25: 530 triangles, corner fwd/rev P95
  .02612/.02740 mm, normals 8.67/8.91 degrees.
- fine .005 / angle .05: 8062 triangles, corner fwd/rev P95
  .004189/.004237 mm, normals 2.82/2.88 degrees.
- very fine .001 / angle .025: 35874 triangles, corner fwd/rev P95
  .004669/.004715 mm, normals 2.11/2.10 degrees; excessive density
  does not improve underlying fitted parent shape.
The reverse max ~.053 includes a few samples at the artificially
limited test-piece end; the test piece has no bore or transom lettering.
BRepJS yields a notably cleaner edge-to-parent join, validating the
advantage of native CAD operations. Native STEP export is generated
from the recovered parameters, not from STL conversion. See
Benchy-brepjs-stern-comparison.png and brepjs-stern-fillet.mjs. We use our
solver for inverse geometry, CAD kernel for operations it handles well.
Install in an isolated folder: npm install brepjs@20.33.18 occt-wasm@5.31.0;
run with BREPJS_QUICK pointing to its node_modules/brepjs/dist/quick.js,
or install dependencies alongside the script to resolve brepjs/quick.

**Side/bow join:** original continuous classifier region 576 has a smooth
profile, not the thin crease given by the former rail-angle correction.
Worst join follows x=7.3 at z=1 to x=10.7 at z=19. Independently fit a
physical-coordinate whole-sheet graph y(x,z), mirrored in y. Compare
compact bivariate Chebyshev degrees on independent area-sampled train and
test points: world x,z 5x8 degree (54 coefficients) achieves P95 .00105 mm;
same size radial/guide parameterization is .02318 mm. No dense stored
offset family or Gaussian patch. Restricted to measured support (x 4–17,
|y| >2); solve ray-parent intersection, blend only at legitimate parent
overlap; correct small rail mismatch near v>.8. Initial experiment without
|y| domain gate distorted the bottom tip .156 mm; rejected. Gated version
removes previous .27 mm spike, actual generated hull has fwd/rev
P95 .016771/.013536, maximum .095147/.068649, 100% of 30k samples each
direction <=.1 mm. Vertices also all <=.1 mm, max .09349, concentrated
on rear parent. This is sampled hull-region error, not a global Hausdorff
guarantee. With bottom and rail cap: 29,992 triangles, 15,167 vertices,
344 intentional boundary edges, zero proper crossings/nonmanifold/
degenerate/duplicates and one component. Inner shell and cabin not yet
connected. See Benchy-bow-parent-comparison.png, old vertical scar
removed without hiding it with smooth shading.

**Native bow face:** BRepJS surfaceFromGrid converts evaluation points
from the same 54 fitted parameters to one valid B-spline face. Test
13x19 generated interpolation points (not stored offsets), build ~2 ms,
tessellation .002 deflection/.05 rad, 12289 triangles, 3351 withheld
source points P95 .00169 mm, max .00388, P95 normal discrepancy .678
degrees. 9x13 and 21x29 have similar accuracy (.00208/.00188 P95).
This is the untrimmed support, not yet joined to a solid; parent intersection
and trimming must follow. Native CAD result gives strong support for
using a geometry kernel to replay recovered operations.

## Tessellation quality independent of fitting (Dec 29, 11:52 ET)

User observed visible broad panel facets after the bow parent correction.
Keep all fitted parameters unchanged and adapt output chord deflection
and tangent angular variation. The rail attachment nodes stay exactly
shared, fillet generating-coordinate lattice stays separate, and
non-fillet interior and bottom angles are chosen by geometric deflection.
New quality script exposes HULL_DEFLECTION, HULL_ANGLE_DEGREES and
HULL_OUTPUT. Scale deflection targets relative to input size for other
models; these particular values are millimeters in the Benchy example.
Actual output, not cosmetic smooth normals:
- Original corrected flow: 17,596 trimmed-hull tris, 29,992 with bottom
  and cap. Local bow heldout distance P95 .01204, normal angle 2.735 deg.
- High .004 target / 1.5 degrees: 38 vertical stations, 2,994 extra
  non-fillet points. Trimmed hull 29,798 tris, 42,210 assembled. Local
  bow distance P95 .006529, normal angle 1.875 deg. Hull area sampled
  fwd/rev P95 .01353/.01120. 100% within .1.
- Ultra .001 / .65 degrees: 76 vertical stations, 21,656 extra points.
  Trimmed hull 80,720 tris, 93,204 assembled. Local bow P95 .005113,
  normal angle 1.312 deg. Hull area sampled P95 .01410/.01093; all
  sampled and vertex distances <=.1. Max .0942. Higher density makes
  surface look closer to original but global geometry error plateaus.
  Remaining fit discrepancies are concentrated on the rear support and
  rail transitions, not fixed merely by adding triangles.
Both full assembled variants one connected component, 344 intended
boundary edges (inner cap and bores), zero nonmanifold/degenerate/
duplicate/proper triangle crossings. These are quality settings, not
changes to the compact surface recipe. See Benchy-hull-quality-comparison
and Benchy-hull-ultra-comparison. Default high quality is a useful
tradeoff; keep ultra optional. Native BRepJS parent-face comparison
suggests future direct CAD tessellation can do better still.

## Automatic shell/deck discovery and native operation-order tests (Dec 29, 12:13 ET)

This work moves from Benchy-specific hypothesis exploration to an
independently executable module. The goal is to discover what operation
was probably used, not merely reproduce the triangles. User explicitly
requested that this process eventually solve without manual intervention.

### Self-contained discovery -> deck replay

`discover-shell-operations.py` takes a binary STL plus the corresponding
meshfeatures region/adjacency report. It selects broad candidate surfaces,
casts rays inward along source normals, checks opposed normals and a
scale-normalized modal distance, groups compatible inner faces, ranks
shared shell transitions, derives base orientation from adjacent planar
supports, and finds linked deck planes and cylinder fillets. Source
region numbers are outputs, not constants. It also detects through-wall
cylindrical bores adjacent to the discovered inner supports. There are
other candidate wall pairs (including cabin planes and bottom/deck
thickness); ambiguity remains visible in discovery.json.

Benchy best pair: outer region 576, inner regions 404 and 441, thickness
1.9999801256 mm. Shared blend 321, gunwale blend 322, base 104. Linked
deck plane groups {20}, {19,32}, {21,22}; rolling transitions from
neighbor graph, not predefined IDs. Detected full through-wall bores
51 and 52, radius ~2 mm. The original coordinate system is not assumed.

`solve-discovered-deck.py` infers an orthonormal frame from base normal,
recovered planar support normals and cylinder axes, orders the connected
planes, extrapolates their sharp intersections, predicts both possible
rolling-offset centers, fits radius against independent arc samples, and
selects the best signed solution. Cylinder-only frame fit was less stable;
large plane normals refined the longitudinal frame. Final radii
1.002263 and 1.003008 mm; heldout arc P95 .000819/.000619 mm;
profile P95 .000907, max .699 from other detail included by segmentation.
`brepjs-auto-deck.mjs` replays exact line/arc profile and extrudes it
across derived support bounds, producing a valid native support solid,
348 triangles, build ~24 ms. This is the untrimmed stop-face solid,
not the final hull floor.

`auto-shell-pipeline.py STL REPORT OUTPUT --blender <executable>
--brepjs-quick <installed brepjs quick.js>` runs discovery, deck fit,
and native STEP export without hand-edited parameters. The manifest
explicitly says full hull/cavity/bores are not yet automatically assembled.
Tested on original and a rotated/translated/1.7x-scaled input with randomly
permuted region IDs. The latter recovered the same regions after inverse
mapping, thickness 3.399966 mm (1.999980 in original units), the same
deck chain and two bores. Native replay completed in 3.74 seconds.
The upstream classifier segmentation was transformed with the mesh:
this is an invariance test of **operation discovery**, not an end-to-end
test of reclassification from raw STL. See shell-invariance-validation.json.

### Interior shell and alternative construction

The improved **untrimmed** exterior parent normal-offset prior predicts
the automatically identified inner wall. Source inner sample P projected
by measured wall thickness opposite its normal lies on the predicted
outer parent with 20,000 sampled normal-distance P95 .02318 mm;
99.99% <= .1. This is evidence for an inward-thickened face, not
proof of unique CAD history. The wall-to-deck blend radius estimator
from samples of the shared blend had noisy normal-based votes near 1 mm
(mode .9876, median across plane groups ~1.005). Source face normals
are quantized by tessellation, so geometry-based candidate sweep follows.

Earlier inner wall squeezed to the wrong cap boundary: new offset
prior reduces top mismatch P95 to .114 but worst 1.87 mm.
Predicting the cap tangent from intersection of the inward-offset
parent and the downward-offset gunwale support instead makes actual
inner-wall reverse P95 .0205, 100% of 12000 samples <= .1.
However the repeated offset around a 2 mm convex round collapses or
loops at the ends, and the holes are uncut. Candidate cap/inner shell
has 2071/4591 proper crossings, respectively: **rejected for assembly**.
This is why the diagnostic picture labels the candidate untrimmed.
Do not heal by arbitrarily welding crossing mesh triangles.

Alternative projected profile hypothesis: automatically trace each
inner wall's top/bottom shared-edge guides with its adjacent cap/deck
blends; maintain gaps at through-bores and classification breaks.
Same-longitudinal ruled loft error P95 ~.208/.211, optimize
a smooth longitudinal correspondence law to .173/.171 mm. Still worse
than the shell-offset hypothesis. Fitted curved loft adds 26 cross-profile
coefficients and improves to .02964/.03225 P95, but boundary fits have
larger errors (.08–.18 P95) because segmentation is not exact tangency
and because of gaps. Curved loft plausible, but measured normal offset
is simpler and more accurate; no new whole-wall surface credit.

### Native construction order (local stern proof)

BRepJS shell AFTER exterior radius 2 fillet: 1.95 mm thickness succeeds
but excessive tessellation; measured ~2 mm thickness returns invalid.
Exact 2 mm native shell test stalled and was stopped. Shell BEFORE
exterior fillet: valid solid, shell ~335 ms, roll ~46 ms, 7130
triangles. This supports modeling the sharp parent first and applying
wall thickness before outer radiusing. User suggested cut-to-existing-
face / projected offset loft. Tested positive cavity solid obtained by
subtracting hollow shell from sharp parent, trim the cavity to the native
deck support, fillet the convex floor edges on the cavity, then subtract
the cavity from the native rounded outer parent. No manual triangles.

With 11 parent loft profiles, native cutter 3 true floor edges radius
.988/1.0 fails kernel validity; 0.968 mm succeeds, local native stern
inner P95 .007725, broad blend P95 .09655. Attempts to round the full
four-edge cavity or fillet after deck union were invalid, retained as
rejected. The fourth edge is an artificial test-piece closure.
Sweep **fewer parent profiles**: 4, 5, 7 profiles all succeed with
full radius thickness/2=0.999990; 9 and 11 fail. Four profiles wins
on inner-wall source validation (1580 withheld points P95 .004382,
max .00711; broad blend P95 .08808, median .00208, max .306 due to
the test-piece limits and end features; not a complete floor solve).
Native 4-profile specimen 31174 tessellated tris, one valid solid,
saved native STEP. Fewer generating profiles improved both accuracy
and kernel operation stability. `Benchy-native-stern-cavity.png`
shows the actual earlier valid local specimen, with artificial end
wall explicitly separate from whole hull. `Benchy-inner-shell-discovery.png`
shows source features, rejected untrimmed candidate and native deck
support. Next: construct the full sharp parent solid with shared
nonplanar guide curves, native cavity projected/trimmed against deck,
perform outer fillet after thickness, cut automatically detected bores,
then verify the complete closed solid instead of reporting partial fits
as a successful reconstruction. Research remains modular for Go port.

### Projected construction graph and source-free native replay (Dec 29)

`cmd/operationdiscover` takes a triangle STL and its aligned analytic classifier report. It extends adjacent support planes to virtual intersections; tests rolling-cylinder tangency even across a fragmented region; finds aperture loops, projected outlines, planar stops, cylindrical cuts, drafts, nested stepped cavities, enclosure supports, raised contours, open arch openings, trim surrounds, coaxial revolutions, roof plates, and axial stacks. It uses scale-relative geometric thresholds and the region adjacency graph, rather than fixed part names or region IDs. Latest Benchy run: 56 aperture loops, 26 projected outer profiles, 32 accepted of 57 fillet candidates (nine across fragmented gaps), one stepped cavity/enclosure, three open-arch candidates, four trim surrounds, two coaxial revolution candidates, one roof and one axial stack in approximately 1.6 seconds. The transformed STL and correspondingly rotated, translated, 1.7× scaled, randomly relabeled classifier report yield identical candidate counts (`projected-operations-invariance.json`). This verifies discovery with transformed input evidence, not independent reclassification. Unit tests cover support-plane projection and degenerate intersections.

The native BRepJS experiments validate candidate shapes against the mesh, not just native topology. The 9 mm blind pocket has sub-micrometre sampled P95 side error; the 2.3 mm window cut has ~0.00028 mm P95. A stepped inner cabin cavity reaches ~0.00029 mm P95; the unroofed outer cabin and inside wall P95 are ~0.00041 and 0.00109 mm. Four trim surrounds have <=0.00042 mm P95 on their validated top and reverse samples. The three-cylinder steering-wheel meridian achieves 0.00092 mm P95; the separate rear-window coaxial hypothesis was rejected (11.12 mm P95 despite a valid solid). The roof recovers a 3.008 mm plate, 1.400 mm corner fillets and 0.400 mm edge fillets (0.00081 mm P95). The chimney recovers a conical blank, circular rolling transitions, cylindrical lip and separate blind bore (0.00104 mm P95). The raised holder draft is independently validated but its Boolean attachment is not yet valid.

The canonical **editable construction recipe** is `native-construction-recipe.json` (72,305 bytes JSON / 13,786 bytes gzip at this checkpoint). It describes 17 features and 33 ordered nodes; geometry is instantiated in memory by `native-recipe-replay.mjs`. The 31 successful nodes produce a single valid upper-assembly solid with 145,056 triangles at the default fine tessellation setting. Two nodes are explicitly deferred: holder union and its dependent pocket subtraction. The native full outer hull/inner shell connection, small embossed lettering, and graph alternative search remain unfinished. This graph is a validated candidate dependency ordering, not proof of the original designer's exact CAD history. Fine tessellation is an output choice rather than part of the recipe size. A clean-directory replay with only recipe and interpreter, plus the pinned geometry library, reproduced byte-identical vertex/triangle JSON; no source mesh, classifier, or STEP input was present. Native STEP is **optional**, not the canonical format or an intermediate.

Replay (Node.js, pinned BRepJS + OCCT dependencies):

```sh
mkdir -p /tmp/deshimator-native-replay
cp native-construction-recipe.json native-recipe-replay.mjs /tmp/deshimator-native-replay/
cp native-recipe-package.json /tmp/deshimator-native-replay/package.json
cd /tmp/deshimator-native-replay
npm install
node native-recipe-replay.mjs native-construction-recipe.json construction-replay
# Optional STEP interchange output:
node native-recipe-replay.mjs native-construction-recipe.json construction-replay --step
```

`RECIPE_DEFLECTION` and `RECIPE_ANGULAR` control mesh output resolution independently of the recovered design. The manifest lists every successful or deferred operation. The earlier individual replay/validation scripts remain as experimental evidence. `Benchy-projected-meeting-neon.png` and rear view render exclusively derived construction outlines and profiles, with 3× supersampling resolved to 2560×1600. Nearly parallel trim tangents sometimes meet outside the part: the diagnostic uses the validated rounded contour in those cases, rather than showing an extrapolation as a real edge. No text reconstruction is claimed in this diagnostic. Source is the public CC0 classic 3DBenchy; no head scans or anatomical source geometry are included.

#### Shallow engraving resolved independently (inside rear cabin)

The Go discovery now seeds connected shallow signed relief components at broad planar supports, tests depth against scale and local span, rejects non-planar floors and boundaries that do not close on the host plane, and preserves nested loops. On the classic Benchy this finds 29 distinct engraving components with 39 closed outlines (including counters and punctuation) on the inner rear cabin wall. The measured engraving is 8.662 × 0.513 mm, median signed depth −0.019905 mm. No text transcription or substituted font was used. A corrected rotation/translation/1.7× scale test (including torus major radius and other dimensional classifier statistics) preserves all discovery counts, 29 engravings and a scaled-back median depth of −0.019904 mm.

A dynamic-programming contour fitter accepts straight lines and circular arcs only after bidirectional geometric checks against the measured profile. It compresses 1,509 observed boundary vertices to 657 editable segments (205 arcs) with worst accepted deviation 0.000745 mm. The recipe extrudes closed planar contours with holes and batches the native engraving cuts; a clean source-free replay executes 61/63 operations, leaving only the previously deferred holder join and dependent pocket. The resulting upper assembly is a single valid solid. At explicit tessellation deflection 0.0005 it has 714,570 triangles; a second isolated replay generates byte-identical output. Independent validation against 24,000 area-weighted source samples reaches P95 0.000461 mm, maximum 0.001104 mm, all within 0.002 mm. Interior floor ray depth median −0.019907 mm, P95 depth difference 0.000153 mm. The enlarged cut contours in `Benchy-recovered-cabin-engraving.png` come from source geometry, not font recognition. The canonical JSON grows to 384,338 bytes (50,709 bytes gzip) with the 29 engraving feature recipes, excluding any triangle data. Exterior text and the global hull join still need native validation.

The neon diagnostic now includes all upper gunwale contact loops; `Deshimator-neon-palm-poster.png` is a stylized title treatment built from the actual projected-outline render, not a substitute model. The render scripts are included to reproduce it.

#### Visualization regression corrected; exterior stern plaque contour evidence

The previous poster accidentally selected the obsolete `parent-bottom-outline.json` and raw per-section virtual apex estimates, despite later improvements to the rolling corner and continuous hull evaluator. The current render consumes `validated-hull-outline-curves.json`: the latest ultra bottom boundary and a 401-point evaluation of the continuous hull generator at the bow centerline. On 157 independent stern corner samples, the obsolete outline had 0.56953 mm P95 error versus 0.00114 mm for the corrected curve. The continuous bow line joins the bottom within 0.000001 mm, with source P95 0.05165 mm (max 0.05320); no independent noisy section estimates are drawn. The resolved underside relief and native cabin engraving are now included. The neon poster layer uses screen blending to retain the actual outline bloom over the subdued palm backdrop.

An additional ROI-assisted experiment on the curved stern plaque recovers 15 closed boundary contours, zero open paths, from 3,043 source triangles on the offset plateau (median x displacement −0.10690 mm from the fitted quadratic host). The original #3DBenchy text, including its holes, is recognizable without OCR or font replacement. This is measured contour evidence (`stern-plaque-relief-contours.json`), not yet a validated native relief operation. It remains separately flagged in the construction research. Code: `discover-stern-plaque-relief.py`, `export-validated-hull-outlines.py`; render the 196 recovered/detected curves using the corrected `render-projected-meeting-outlines.py`; revised monochrome palms and neon typography are produced by `render-deshimator-poster.py`. The prior poster remains historical; use `Deshimator-neon-palm-poster-corrected.png`.

### Whole-model audit and recovered missing features (Dec 29, afternoon)

The earlier local validation summaries were insufficient to establish whole-object coverage. `audit-whole-benchy.py` measures 3 quadrature samples from **every** source triangle (677,118 probes), weighted by original area, against regenerated components. It also measures reverse surface-to-source distances for every component. The first audit measured 82.66% of source area within 0.1 mm against accepted components, 89.59% when adding the problematic provisional inner shell. Deck voids, bow holes, omitted blind pocket/bore floors, and attachment transitions were explicitly recorded, not credited from recognition counts. Following deck and hawse reconstruction this reached 91.11% / 97.74%. Latest component results: 93.30% / 99.93%, source-side P95 0.00788 mm with provisional inner geometry, 6.80 mm² of source area outside 0.1 mm; the reverse check still exposes overlapping, internal, or provisional surfaces. **This is not a validated complete closed model.** The three audit images and JSON files are retained as checkpoints.

- Joined rectangular cargo-pocket parent to the untrimmed cabin **before** deck trim, by projecting the shared wall slightly into the hidden host volume and extending the base along its existing draft. The native kernel now succeeds at zero added fuzzy tolerance. All 64 operations in the upper assembly (including the latest roof junction) replay in one valid solid; the holder outer P95 is 0.000679 mm, above-deck pocket wall P95 below 0.000001 mm. Direct rectangular continuation to the independently detected 6.5 mm deep floor supplies the lower cavity surfaces, still to be integrated with the hull.
- Separate cylindrical flagpole socket detected automatically in Go: two coaxial partial outer cylinder regions, blind bore and rolling lip. Outer diameter 3.50035 mm, bore 2.00001 mm, depth 7.99990 mm, lip 0.09959 mm. Native replay independently validates the observed outer surface/lip to 0.00103 / 0.00092 mm P95, blind bore/floor 0.00298 mm P95. Positive sleeve and negative full bore remain separate hull operations. Lower-bore surfaces are regenerated from the same axis and measured stop.
- Exterior deck regenerated from the independently measured three-plane/two-arc support and recovered closed trim curve, plus separate flat interior cabin footprint extending to the true rear/forward lower cavity supports. 427 triangles; 50,000 independent source probes all within 0.01 mm, P95 0.000259 mm, max 0.001512 mm. The incorrect earlier exterior ramp inside the cabin is removed. Exact deck joining remains pending.
- Both bow passages directly extrude the existing outer trim rings along the fitted axes to the existing inner parent, with zero missed ray intersections and varying depth 2.303–2.439 mm. Source P95 distances 0.00197 / 0.00193 mm. `trim-inner-hawse.py` trims the corresponding inner parent chart before joining shared passage vertices: 544 singly incident edges (400 inner shell end-boundaries + 144 exterior hole rings), all other edges incident twice. With bottom/outer hull and cap attached, the remaining open boundary is the single 200-edge deck loop. However, the provisional offset parent has folded lower boundary and other crossings, so closure alone would not certify a valid model.
- The roof 0.75 mm junction had been recognized but rejected with wrong neighboring supports. The new Go support matcher compares actual cylinder axes and center distances to the recovered roof underside and cabin wall supports, identifies three consistent 0.7502 mm regions, and adds an eight-edge rolling fillet operation after roof union. Native fit P95 0.005–0.010 mm on the independently sampled junction regions.
- New global inner-wall fit uses a periodic B-spline angle coordinate and square-root normalized height between measured floor and previously fitted top guides; no independent local welded patches. Best candidate 64 angle controls × seven height terms; held-out inner wall P95 0.0111 mm, blended region 0.0943 mm. Upper guide accuracy and final shared topology are not yet validated, so it is not included in the audit as an accepted replacement. Native-loft trials were valid at construction but meshing stalled; they are not treated as an accuracy proof. The largest remaining miss in the current audit is the stern outside gunwale support (region 583); plane fitting yields 0.00675 mm P95, motivating a recovered planar parent and actual rolling edge joins.

The stern outside gunwale's missed freeform region (583) has a near-vertical planar support at x = −29.173 mm (held-out plane P95 0.00730 mm). The trial solves that support and the two 0.2 mm rolling intersections against the existing analytic top/underside profiles. The localized stern cap candidate reduces independent source P95 from 0.2215 to 0.00398 mm on the side support and from 0.1445 to 0.02717 mm over the broader rear cap regions. It is not yet integrated with a validated global inner wall; the experiment is retained in `solve-stern-rail-support.py` and `stern-rail-planar-cap-candidate.json`.
