# Explicit assembly policy (experimental)

A raw mesh is inspected before reconstruction. A multi-part assembly prompts
the user; **Keep parts separate & solve** is the recommended action. Detected
intersections, touching, and ambiguous nested shells are reported. Where a
preview is available, orange markers locate observed conflicts (one witness per
pair, not a map of all overlap faces). Nested shells refuse the independent
component route because they may encode cavities. The verified part files stay
in the source coordinate frame; a concatenated drawing is only a preview, and
an assembly STL is emitted only with the existing exact topology and
clearance gates. No union occurs implicitly or through a persisted preference.

## Future merge action

Use a portable, robust Boolean mesh kernel. Only run on explicit **Preview
merge** choice. Join groups of actually intersecting, independently valid,
outward solid shells; disjoint and print-in-place parts remain separate.
Touch-only or ambiguous nested/cavity configurations are not auto-merged.
Allow deliberate contained outward-solid removal only on a clearly labeled
choice. Test source/output union occupancy and exposed source surface, not
raw bidirectional agreement with deliberately buried faces. Independently
verify exported float32 STL for manifold fans, winding, intersections,
contacts, degenerates, components, dimensions, and material volume. Provide
before/after visual with affected shell IDs, removed interior area, and
export/accept button. Cancel returns to original; no mesh overwrite.

## Initial exact Boolean kernel comparison (research, not runtime dependency)

PyMeshLab's exact Boolean union was tested on independently split raw parts.
Results refer to actual exported float32 STL and independent QA:
- Two overlapping 4-unit cubes, overlap volume 18: 46 triangles, one shell,
  exact union volume 110, all topology/contact checks zero.
- Contained outward cube: 12 triangles, positive union volume 64.
- Disjoint cube control: 24 triangles, two shells, volume 65.
- Point-touching control: 24 triangles, one welded pinched vertex. Reject.
- Brass pot 01: 4688 triangles, two connected boundary components; no open
  edges, nonmanifold edges/fans, winding errors, crossings, or illegal contacts.
- Brass pot 02: 3416 triangles, one component; same zero checks.
- Barramundi fish: 3900 triangles, one component; same zero checks.

The exact output topology is encouraging, but exterior area/occupancy and
portable kernel qualification are still outstanding. In particular, multiple
boundary components may be cavity boundaries. No geometry is published, and
no dependency on Python or MeshLab is added to the Go app.

## HTTP test

POST an indexed mesh, STL, OBJ, or PLY to
/api/reconstruct?name=mesh.stl&assembly-inspect=true.
For a multipart input, the returned preview supplies counts and witnesses.
POST same original with assembly-choice=keep and desired target/goal. A
request for assembly-choice=merge returns 422 until the kernel is qualified.
On the public barramundi fish, preflight found three parts and two
intersecting pairs; Keep returned 3/3 verified parts, 3864 -> 3124 triangles,
and no joint STL. Full solver and CLI Go tests passed; JS syntax checked.
