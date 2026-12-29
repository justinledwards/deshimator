# Measured variable-profile arc sweeps (experimental; base 6ae1acf)

Extends the constant-profile planar circular-arc reconstruction to changing radial/binormal scale and twist, inferred from mesh triangles rather than given generator parameters. Independent of constant DSHS1; proposed DSHS2 packet has not been publicly routed.

## Method

- Discover connected planar end-cap candidates, and infer arc center, radial direction and binormal from cap centroids/normals. Try both traversal directions (anisotropic scaling and twist do not commute on reversal).
- Slice actual triangles across planes normal to the recovered path tangent at eight non-grid fractions. Require each cross-plane to yield one closed loop. Project into the transported radial/binormal frame.
- Fit a single joint law: independent radial/binormal scales grow or shrink linearly from 1 to measured end factors; tangent-frame twist grows linearly from 0 to measured end angle. Fit on four intermediate sections plus ending cap, hold out four intermediate sections. A deterministic coarse bracket and coordinate minimizer evaluates bidirectional point-to-boundary segment residuals; no assumption of matching ordinal vertices. The model must fit every training and withheld section below 60% of the surface goal.
- Tessellate via a conservative estimate for changing profile/twist. Full independent area-sample, forward/reverse/high-curvature/worst-forward-bin P95 validation, bounding extrema/spans, volume, topology, consistency and input/output intersection tests must pass. Candidate must reduce triangles and meet strict budget. Constant-profile law does not qualify for DSHS2.
- DSHS2 standalone JSON stores version magic, normalized arc/section recipe, two ending scales, ending twist and physical transform. Deterministic source-free replay. DSHS1 unchanged. Existing stable build/unpack routing untouched.

## Independent float32 binary STL results

Every test regenerates the mesh through a separately written ring-based fixture, arbitrary 3D pose/translation and binary STL IO. Target <=30% source triangles; goal = 0.277% intrinsic model extent. All positive cases separately validate output *after re-reading actual float32 STL*, including 20k independent area samples, physical extrema/spans, signed volume, topology (one connected closed Euler 2 shell; no open/non-manifold/degenerate/duplicate triangles), zero input/output crossings, and byte-identical re-export from decoded DSHS2 without input. All numbers in physical source units (STL has no inherent unit).

| Fixture | Source→output | Fwd P95 | Reverse P95 | Local worst P95 | Goal | Held cross-section max | Max dimension error | Volume delta | DSHS2 bytes |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Uniform circular taper | 34752→2646 | .010216 | .010238 | .013223 | .087806 | .004398 | .003708 | -.15546% |619|
| Independent rectangular taper |1448→212 | .009863 | .009855 | .010519 | .088930 | .000197 | .002008 | -.06425% |735|
| Rectangular twist |1448→300 | .015483 | .015471 | .019178 | .089194 | .002840 | .004120 | +.82219% |746|
| Reversed bend, tapered + twisted 0.08x |1448→268 | .000844 | .000846 | .001003 | .006595 | .000142 | .000165 | -.54801% |755|
| Circle to ellipse |34752→2296 | .008926 | .008870 | .011685 | .079954 | .004342 | .004292 | -.20814% |616|

Recovered scales accurately track the independent generator (some reported reciprocals because candidate traversal is reversed). E.g. 1.45 uniform taper is recovered as .690266 = 1 / 1.45; 0.65 and 1.55 as 1.538444 and .645158 in reverse; 0.7-radian twist recovered as .70000. Circle-to-ellipse with radial 1.5 and axial .75 recovered as 1.50196 and .75017.

5/5 variable positives pass. Triangle reduction 79.3–93.4%, measured elapsed detector + packet/physical STL checks ~103–432ms. Negative nonplanar drift has two cap pair candidates and both are rejected on section laws; nonlinear localized taper has 72 cap pairs, all rejected by section fit; constant reference rejected from variable family (use DSHS1). No private dataset.

## Limits and follow-up

This is not arbitrary sweep detection: requires closed single simple profiles, usable planar caps, bend radius defined by cap centroids, planar circular arc ~7–175deg, no holes/path reversal, no arbitrary centerline, independent linear scales with limited factors, twist within ±90deg, and no shifting of section centroid from recovered centerline. In the polygon case base has <=48 vertices; round profile needs a credible circle fit. Smoothly varying anisotropic taper/twist may be supported when based on a centroid-centered profile; no guarantee of identifying original construction intent. Independent negative nonlinear/centerline examples show rejection rather than unrestricted claim. Dense candidate search can be slow on negative cases; use DSHS1 first and improve cap prioritization. Output gates are sampled, not a Hausdorff proof; worst-region checker is forward-only. No integrated mixed solids, external holdout models, production CLI/DSH router, or generalized multi-profile loft yet. Future work: parameterized path splines with transported frames, optional nonlinear scale/twist models selected by withheld cuts, and competing CAD surface hypotheses with global intersection-based assembly.

## Integrated verification (research)
The normal opt-in Build path now attempts DSHS1 constant sweeps before DSHS2 variable sweeps. Both use the same physical float32 STL gate and gzip container, with separate version headers; normal unpack replays exactly. Three additional integration cases passed:

| Fixture | Source/output triangles | Compressed recipe | Worst region / goal (source units) |
|---|---:|---:|---:|
| Combined taper and twist | 1448 / 236 | 479 B | 0.010944 / 0.098444 |
| Twisted rectangle | 1448 / 300 | 481 B | 0.019784 / 0.090126 |
| Circle-to-ellipse, 0.13x | 34752 / 2296 | 421 B | 0.001516 / 0.010394 |

A separately generated asymmetric trapezoid with combined taper/twist was rejected: changing area centroid offsets invalidate the current cap-center hypothesis. Do not claim that family is supported; infer the arc spine independently of centroid drift before adding it. No general mixed-feature claims.
