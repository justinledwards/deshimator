# Automatically detected plane constraints for curve-only reduction
Fixed 17 clean closed inputs, inferred sign occupancy (no persisted
grid), same lattice and curve measurement, extrema + crease-protected
QEM, edge 5.0 and error .11, input triangle target 30% (4 to 30k).
Plane measurements are additional geometric parameters, not samples
or source triangles. At most 12 planes, normalized band .2,
minimum area .005, normal dot .97, planar max edge 27 and error .04.
Compare direct plane-aware collapse and staged planar-only postpass.

| Result | Base | Plane-aware | Staged planar post |
|---|---:|---:|---:|
| Geometry | 9/17 | 10/17 | 9/17 |
| Strict count + geometry | 2/17 | 2/17 | 1/17 |
| Topology, closure, components/Euler | 17/17 | 17/17 | 17/17 |
| Exact standalone replay; no stored sign mask | 17/17 | 17/17 | 17/17 |
| Actual reduction vs input and full geometry | 4/17 | 4/17 | 4/17 |
| Median triangles | 3976 | 3966 | 3976 |
| Median compressed bytes | 431515 | 431720 | 431720 |

Direct plane-aware recovers the annular bore's geometry pass but no
new strict count wins. The staged pass removes substantial redundant
interior geometry on box (2710 to 728 tris) and protrusion (2132 to
770), both still far above their strict tiny budgets and much worse
than an exact analytic structural representation. It also loses the
Rocker Arm strict count success (6026 to 6508) and annular bore
accuracy. Do not use staged by default. The current near-planar
detector sees 12 candidate planes even in smooth organic shapes; the
band constraints restrict application, but model selection must
distinguish genuine broad planar/ruled features from locally flat
patches. No universal reduction win. Keep experimental flags and
document results, preserve existing organic solver. See
PLANAR-PROTOCOL.md and planar-reduction.jsonl.
