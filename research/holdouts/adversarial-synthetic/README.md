# Independent Hermes adversarial test and automated structural response
Hermes (independent local DeepSeek Flash reviewer) cloned research checkpoint 83a42f3. It generated clean analytic binary-STL annulus, box, and two disjoint boxes plus 7 rigid/scale variants each. Baseline field reconstruction failed 21/21; even a 12-triangle box grew to 400–1004 triangles with open edges and orientation-dependent Euler errors. The 12 hinge-lid tests reproduced source-free DSH byte-identical positions and indices, but layout/triangle counts and local errors varied under rotation. Without triangle cap, accuracy still failed; reducing the lattice resolution alone isn't a general fix. Relative old axis-aligned extent also changed under rotation. Raw independent fixture generator and results included here; input hashes for the 21 synthetic fixtures are recorded in extrusion-validation.json.

## Confirmed validator bugs
- Public Validate compared to exactly one connected component, counted unused vertices, and omitted boundary check. It now compares with actual source components and Euler, checks source/output closed boundary relationship, counts only referenced vertices, validates duplicate faces/fans/winding, and uses deterministic forward probes if no external held-out set is supplied. Two-component identity with an unused vertex passes; deleting a face fails.
- Strict geometry, target budget, reduction, source-free status, and accepted flags are independent.
- New optional intrinsic relative goal uses enclosing-sphere diameter around area-weighted surface centroid rather than AABB extent; tested against rotation/scale/translation. Default normalization for the existing field remains axis-aligned, so general orientation-dependent solver quality is not yet fixed (#8).
- Added strict source/output per-axis minima/maxima/span and conditional enclosed signed volume checks; P95 distance alone is insufficient. Volume allowed absolute error is source area times distance goal; relative difference is also reported. Source/candidate self-intersections or invalid topology make volume inapplicable. Two-grid, three-axis sampled occupancy separately estimates added/missing material and uncertainty (diagnostic only, not exact Boolean). Translation of equal-volume cube shows added/missing, open mesh cannot claim physical volume. Issues #5–#7.

## Structure-aware extrusion prototype
Native Go candidate axis discovery from area-weighted cap normals; test every triangle for exact cap surface or straight side parallel to inferred axis, both matched extremal caps. Extract one connected interior section. Remove collinear vertices, identify enclosure/holes, fit complete circles checking both vertices and chord midpoints; generate caps and sides with shared index vertices. Supports simple polygons and one concentric circular hole, multi-component profiles. Unsupported steps, draft, general holes, fillets and compound forms are declined; do not silently fill them.

Re-run:
```sh
python3 research/holdouts/adversarial-synthetic/gen_synth.py /tmp/Deshimator-synth
for f in /tmp/Deshimator-synth/*.stl; do go run ./cmd/extrudebench -in "$f" -relative .00277 -recipe /tmp/profile.json -out /tmp/extrusion.stl -report /tmp/extrusion-report.json; done
go run ./cmd/extrudebench -recipe /tmp/profile.json -out /tmp/extrusion-replay.stl
go test ./solver ./cmd/...
```
Actual: 21/21 pass full geometry, dimensions, enclosed volume and topology gates, including rotation/scale/translation. 14 boxes/two-boxes exact minimum topology (12/24 triangles), no pointless triangle expansion; a 319/369-byte source-free analytic recipe. All seven annulus variants 768→360 triangles (53.1% reduction) with a 387-byte base recipe; base worst .02358 mm, max dimension error .02436 mm, volume −0.2534%, occupancy equivalent discrepancy .002752 mm. All strict 30% face targets missed, deliberately do not mark accepted. A 12-triangle box cannot meet a 4-face target without losing its exact surface. The analytic route is an opt-in research prototype; its output is not a general field rebuild. Unit tests cover rotated/scaled box/annulus/disconnected geometry and exact recipe replay.

General freeform reconstruction and compound CAD operation discovery remain open. This is the first reliable structural candidate, not a general solver acceptance claim.
