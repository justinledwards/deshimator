# Constant-section arc sweep inference (experimental, 21178f9)

This is a bounded proof of geometric feature recovery in Go, not a general claim about arbitrary sweeps or Benchy. No source triangles stored in the reconstructed packet. No private scans.

## Method

1. Require one closed disk-topology connected manifold, no degenerate faces, duplicate faces or inconsistent winding. Normalize via the existing tool. Candidate planar end caps are connected groups tested against an immutable seed plane, avoiding chained drift and float32 quantization bin splitting. Group face normals and centroids are area weighted. Extract one simple perimeter; refuse multiple loops.
2. Recover the bend axis from outward cap normals, path angle from tangents, radius and arc center from cap centroid displacement. No fixed world axis or provided fixture parameters. Candidate cap centroid geometry must agree to 10% of the error allowance, and transverse section boundaries must agree bidirectionally within 15%.
3. Transport the constant section in the radial/negative-binormal frame. Polygon retains corner vertices only; a circle is accepted only when vertices AND chord midpoint samples support it. Sample arc and circle based on sagitta allowance. Triangulate both end caps; reduce only if actual triangle count <= requested budget and smaller than source.
4. Gate candidate by source/reverse/high-curvature and worst forward region independent area sample P95, dimension extrema and spans, signed volume, topology, winding, input and output crossings. Samples are not formal Hausdorff guarantees; accepted shape is geometrically validated to sampled tolerance, not proof of original CAD history.
5. DSHS1 is a standalone experimental JSON packet including explicit version magic, normalized curve/profile parameters, tessellation counts, plus physical coordinate transform. Source-free replay is deterministic including binary STL. Not yet integrated into stable CLI/DSH routing. Packet sizes below include full transform.

## Independent fixtures and measured binary STL results

Fixtures generated independently by ring arrays and independent triangulation, not the reconstruction function. Rotated in two axes, translated; reversed bend tested; float32 STL roundtrip through actual writer/reader. Goal is 0.277% of intrinsic extent; target strict <=30% of source triangles. P95 values below are **physical input units** (STL has no intrinsic unit; mm if source was in mm). Width/height/depth extrema and span errors checked after STL roundtrip. All accepted rows: one closed connected component, Euler=2, no boundary/non-manifold/degenerate/duplicate faces, winding or crossing errors; volume and dimensions pass. Full exact numbers and sample runtimes in sweep-test.log.

| Fixture | Source→output tris | Budget | Goal physical | Fwd P95 | Reverse P95 | Worst regional P95 | Bounds max | Vol change | Packet B |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Circle, oblique | 30912→1254 | 9273 | .074470 | .020133 | .020053 | .023193 | .020073 | -.51893% | 551 |
| Rectangle, oblique | 1288→132 | 386 | .070156 | .014559 | .014491 | .015832 | .004738 | -.09588% | 653 |
| Rectangle 0.08x, oblique | 1288→156 | 386 | .007537 | .001634 | .001622 | .001769 | .001549 | -.13270% | 661 |
| Reversed bend | 1288→148 | 386 | .087799 | .019331 | .019117 | .020932 | .000671 | -.12674% | 664 |
| Inward winding (global shell orientation repaired by Normalize) | 1288→148 | 386 | .088731 | .019793 | .019674 | .021422 | .007690 | -.12981% | 660 |

Elapsed full STL replay and validation ~69–250ms measured except fixture generation and first input STL import; normalized detection-only 32–102ms. Triangle reductions 87.9–95.9%; output STL sizes 6.7–62.8 kB. Strict lower target (100 triangles on round fixture) rejected. Taper 20%, rectangular twist 0.4rad, nonplanar drift whose end caps still agree, inconsistent cap winding all rejected. Testing also includes exact float64 fixtures with 100x scale and rotated pose.

Limitations: cap extraction requires near-planar connected caps of at least two faces and one simple solid cross-section; max 48 cap candidates. Requires arc <180deg and >~7deg, no holes or end-capping ambiguity, no internal cavities, no varying section, no twisting profile, no variable curvature / arbitrary spline centerline. A circular arc sweep is also representable as a partial revolution; need compare candidate families by fit/recipe complexity rather than claim unique intent. Polygon section may be non-convex if simple, but tested rectangular and round profiles only. No integrated generic mixed-solid segmentation or external holdout results. Worst region sampling is forward-only; reverse global P95 separately. Requires conservative fallback when fit, budget or post-export validation fails.

Next: derive intermediate cross-sections along recovered path for noncircular centerline, use transported frames and variable profile kernels; independent cross-section holdouts, candidate comparison against freeform/loft and other analytic solvers; add full DSH router and cross-format validation before launch.

## Research CLI integration

Normal opt-in `pack -auto-structural` now tries verified constant-profile arc sweeps after straight and stepped extrusion hypotheses, using a dedicated gzip DSHS1 header plus bounded packet, with float32 STL geometry revalidated at the requested sample count and native `unpack` byte-identical replay. Three CLI tests (two new asymmetric profiles and circle) all strictly accepted: asymmetric pentagon 1810→186, small trapezoid 1288→180, circular oblique 30912→1254; compressed recipes 461/443/379 bytes respectively. All physical area/worst-local/dimension/volume and topology gates passed; exact values in `integrated-cli-results.json`. `go test ./solver ./cmd/...` passes, plus JS syntax; export test fixtures via `DESHIMATOR_SWEEP_FIXTURES=/path/to/temp go test ./solver -run TestWriteSweepCLIFixtures -count=1`. No generated source STL included. Research only, not in current release candidate.
