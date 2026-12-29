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
