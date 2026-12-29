# FlowLoops baseline — 2026-12-29

Comparison, not an accepted reconstruction. Upstream FlowLoops commit
771f0c4f705fa655a1db5af977abde2aa686cefd. The local headless patch only
bypasses GUI startup in batch mode. Input is the 25k detail Benchy, with
coordinates rotated so the symmetry plane is X=0. Command:
`./build/loop_weaver ../inputs/benchy-25k-rot.obj -batch -symm -error .003 -normal_error 20 -angle 35 -bezier .2`
(actual paths relative to build working directory; consult log).

Field: 59 ms; tracing: 58,240 ms; surfacing: 21,121 ms; total 79,420 ms.
1,236 saved paths, 422 sharp. 26 non-input-border holes skipped.
Surfacing reported flipped normals and reverted to iteration zero.
Maximum reported symmetric distance 0.04465 and 0.03159 times bounding-box
diagonal; normal errors up to 180 degrees. Also reported inability to write/read
normal-curve exchange file; therefore this is a failed baseline run, not a
fair conclusive assessment of the upstream algorithm. See the retained log.
The rendered path network is the actual exported path file, not a conceptual
illustration. The Go curvature tracer independently produced 20 hull guides
in 169 ms, of which 18 reach boundaries; these are candidates, not a solved
surface. We need sparse guide selection with independent surface tests.

## Bow stem, direct origin sketch

The reflection plane is a justified sketch plane, not an arbitrary plane family.
`bow-stem.py` takes its front envelope from connected triangle-plane
intersections from the original rotated mesh (inverse rotation applied), then
fits a C2 cubic spline with free internal knot locations. The measured range
is z=.01–25.51 mm, ending just below the rail fillet. Both endpoints are
fixed to evidence. Training points are spaced along this single profile;
evaluation points are disjoint, though adjacent samples are correlated.
Single unbroken cubic P95 .19564 mm; one internal knot at 38%: .003144 mm
(max .003513 mm); two knots 38%,50%: .001963 mm; three knots .002102 mm,
less accurate on held-out points. The one-knot recipe is the preferred
sparse sketch for a .01mm target. This is not yet a complete bow loft.
`score-pruning.py` records conditional block-bootstrap support for removing
knots, comparing the paired errors against a tolerance and a permitted
marginal increase; this is not a calibrated probability of original design
intent. Curve-level validation cannot authorize pruning a guide from the
full surface without an independent surface replay and topology test.
