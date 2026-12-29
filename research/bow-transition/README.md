# Bow rail radius and guide geometry (Dec 29, 2026)

Justin hypothesized the loft extended beyond the rail and a very small fillet was applied. Measured actual source horizontal-axis center-plane sections, then planes perpendicular to the rail's *3D* local tangent. All tests use original CC0 Benchy and the existing classifier source-face IDs. Do not infer unique original construction history.

At y≈0:
- main hull region 576 ends/splits into blend region at x=30.43749, z=25.52113 mm;
- region 324 hull-to-rail blend runs through x=30.578, z=25.69069 mm;
- planar ledge region 598 runs to x=30.683, z=25.722 mm;
- lower rail round region 322 runs to outer lip x=30.825 and z≈25.9; outer wall region 521 goes up/back into top round. Max rail X is .38751 mm farther than the hull-blend start, .247mm farther than the blend end.
- circle fits using true center plane give radii 0.2008, 0.1998, 0.1998 mm for hull-to-rail, lower rail, upper rail respectively. Chord midpoint radial P95 is 0.00048, .00059, .00059 mm. Arc turn ≈66.5°, 88.8°, 90°. Circle trace source points are independent of analytic source classifier primitive label.
- Fixed Y slices falsely make cross-sectional radius appear larger toward sides. In cuts perpendicular to actual 3D rail guide tangent, at y≈0, .1, .25, .5,1,1.5,2,3,4,5 mm, both lower and upper rail rounds stay .1973–.2023 mm; hull blend .1979–.2185 with larger fit uncertainty at y=1,4. This strongly supports constant ≈.2 mm normal-plane arcs swept along the rail, not arbitrary variable radius. Fit residuals generally ~.0004–.0025 mm, with source triangle sampling and local tangent estimate limitations.
- Scripts measure-bow.py, fit-fillet.py, fit-normal-sections.py and JSON results saved. No new coverage claimed. Use these arcs as cross-section constraints along a common rail spine and loft boundaries. User clarified desired end state is unified lines/splines, planar/cross-section drawings and surfaces between them; no manual reconstruction of inferred original CAD history. 84.31% earlier output is independently replayable surface patches only, not unified watertight whole. Next: closed/shared curve network and simultaneous surface generation/continuity constraints rather than patch-by-patch seam guessing.

## Independent extrapolation test from sparse stem (10:01)
`extrapolate-stem.py` extends the already-fitted single-knot cubic past its
measured end and intersects the independently measured straight ledge.
Virtual corner at (x,z)=(30.44398,25.65073) mm: continuation 0.12960 mm
higher and 0.00649 mm farther forward than the measured first arc point.
A 0.2 mm tangent fillet predicted using ONLY the extended spline and ledge
has center (30.63565,25.49918) mm, 0.00130 mm from the independently fitted
source arc center. Predicted vs measured first/last arc points differ by
0.01037/0.00052 mm; measured endpoint angular discrepancy 3.16/0.38 deg,
likely affected by endpoint sampling and spline derivative. This supports
the loft-then-round hypothesis, but does not establish the original CAD
operation/history or the across-hull loft.

## Support-only swept fillet, validation against withheld rounded facets (10:14)
`predict-fillet-sweep.py` fits the hull and straight ledge supports independently,
extracts the local guide tangent from the ledge itself (regions 598/599), and
predicts the offset-center intersection for a candidate radius. Region 324
fillet segments are used only for scoring. Its true 3D normal-plane cross
sections act as numerical probes, not a stored bank of offset drawings.
Fixed 0.2 mm over 10 probes: symmetric section P95 .001478 mm, max .04882 mm.
A coarse sweep .10–.30 and refined .0005 search found a training RMS minimum
at .206 mm but heldout error was worse; do not overfit that radius. On
other models the radius search must be scaled by feature size and calibrated
against independent samples rather than set to this model's 0.2 mm.
`validate-predicted-sweep.py` generates a continuous swept surface from
five support-derived guide frames (center, arc direction, orientation, sweep
angle), with interpolated orthonormal frames and shared fixed radius.
A 12×5 tessellation produces 88 triangles on the positive-Y bow portion;
forward P95 .009141 mm, reverse P95 .009684 mm over 2,601 independent
original triangle barycentric samples in the conservative swept interior;
all samples within .1 mm. The 10-frame version with 4,800 tris achieved
.003675/.004015 mm, but is not necessary for this tolerance.
The compact recipe and mesh are saved separately. This is a local open
strip; no claim that all remaining hull transitions are solved or manifold.
