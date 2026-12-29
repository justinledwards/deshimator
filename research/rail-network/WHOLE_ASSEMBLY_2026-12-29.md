# Whole-object assembly audit, 2026-12-29
The direct native upper construction is 64 operations; the generated hull uses a shared-boundary parametric reconstruction. A separate tessellated Boolean stage assembles them (manifold-3d 4.0.0); this is not a native all-BRep model, nor a claim of exact CAD history. Source STL triangles are used only for measurement and independent validation. The measured source surface area is 9431.09 mm². Three interior probes per source and candidate triangle, area weighted. Results:
| Trial | Source within 0.1 mm | Reverse within 0.1 mm | Source P95 | Reverse P95 | Independent components | BVH nonadjacent overlaps |
|---|---:|---:|---:|---:|---:|---:|
| Initial assembly | 99.9232% | 96.1001% | .007387 | .033596 | 6 | 441 |
| Trim-first (rejected) | 98.9185% | 96.1998% | see JSON | see JSON | see JSON | 228 |
| Overlap-only (best current) | 99.9232% | 99.8977% | .007387 | .007344 | 6 | 222 |
| Socket rolling wedges (rejected) | 99.9232% | 99.8973% | .007369 | .007336 | 7 | 346 |
All overlap-only edges have exactly two faces, but independent geometric topology checks are not yet clean; no final release claim. Tiny exact-coordinate seam slivers and overlapping triangle pairs remain. Kernel reports one manifold component; independent check reports six, so retain both results.
## Rear lower rail
Source-region boundary endpoints led to a false inference of varying ledge offset: region classification had actually stopped partway through the radius. Fit complete rolling arcs in 75 transverse sections, independent radius and fixed-radius held-out test. The center of the stern attachment is x≈-28.8977, projected outer width ≈.276 mm. Current geometry matches the central rear attachment to <.001 mm; at y≈9 mm drift ≈.0095 mm. Do not move the entire rear ledge on the evidence of partial feature boundaries. Use actual support intersections before evaluating fillet radii; local corner transitions need their own fits.
## Socket
Tilted cylindrical socket, independent plane/cylinder intersections. 33 of 35 supported deck sections favor .2 mm; 24 longitudinal sections favor .2 mm; transitions require a separate triple-junction solve. Trial additions of generated rolling wedges were rejected due to worse independent overlap and component counts despite near-identical signed distances. Next solve parent alignment around regions 321/711, then joint rolling trim instead of independent unions. No fillet repair is promoted.
