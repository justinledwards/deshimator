# Independent witness stress tests, semantic guard, and cross-platform replay
Hermes generated 11 fresh synthetic references (sphere/capsule/torus,
inward cavity and thin-walled cavity, ambiguous nested outward shells,
two sub-resolution thin plates, three open shapes) and two existing
controls. Native Linux test, same fixed default settings and independent
geometry evaluation. Original raw 26 measured-witness and 13 curve-only
reports archived. Correct counts from raw rows, not the preliminary
summary:

| Original independent cases incl. controls | Measured signs | Measured distance | Curve-only signs |
|---|---:|---:|---:|
| Total | 13 | 13 | 13 |
| Emitted and exact same-machine replay | 9 | 9 | 9 |
| Full geometry | 7 | 6 | 7 |
| Refused | 4 | 4 | 4 |

Sphere, capsule, torus, two legitimate cavity shells, and exact box
pass all arms; own thin-sheet control additionally passes measured
signs and curve-only, but fails measured distances. 0.30mm on a
60mm plate (0.5% thickness) emits but fails local/dimension checks;
0.06mm (0.1%) has empty occupancy and refuses. Three open inputs
correctly refuse; retain the separate organic/open solver.
Nested outward shells are ambiguous: parity treated their inner
volume as an inward cavity, even though the supplied shell was
outward. Measured modes fail volume; curve-only also fails
non-manifold/Euler. Earlier geometric gates caught these but the
tool must not emit a supposedly valid option for this semantics.

New packing guard for multiple closed shells: use source containment
and oriented volume to identify immediate parent; positive outward
material/islands at even depth, negative inward cavities at odd
depth. Refuse inconsistent/non-nested inverted orientation, touching
or intersecting shell pairs and more than 256 shells requiring this
bounded pairwise diagnosis. Existing single-shell validation and
old artifact replay unchanged. Tests include inward cavity with
outward material island and ambiguous outward nesting.

## Actual cross-machine replay, same recipe bytes
Transferred two synthetic Linux-produced curve-only artifacts and
their original STL results to the M3 Mac. Both geometries pass
two-way/local, dimensions, topology and volume with errors near
1e-14. Raw binary hashes differed: box exact vertex set but 54
triangles differed (diagonal tie choices); torus exact canonical
triangle/vertex sets, seven facet normals differ by minute amounts.
Normal float32 arithmetic and near-equal diagonal comparisons explain
why hash inequality did not imply different geometric fidelity.

Experimental `-stable-replay` flag stores a replay choice in the
separate DSHW/DSHC JSON config; compare normalized diagonals using
1e-6 fixed-coordinate integer squared lengths and tie-break AC,
compute emitted STL normals from the actual float32 positions,
round components to 1e-6. Writes each binary facet as a buffer.
No old artifact default or ordinary DSH format change. Both recipes
modified with this flag identically, then replayed using same
experimental code on Linux and M3: **2/2 exact STL SHA256 match**.
Both geometries still pass against prior output. See crossplatform.json.
This does not establish cross-platform byte identity of *newly fitted*
recipes, or all complex/reduced outputs.

## Stable-mode regression after guard (M3)
Same frozen 25 and fresh 11 independent shapes with no per-model flags,
no reduction. 36 runs complete. Frozen: 17 emitted, 17 valid topology
and exact replay, 14 full geometry (same as prior curve-only). Eight
known open/dirty inputs refuse. Independent: 6 emitted, all 6 valid
topology and exact replay, 5 full geometry; the 0.30mm plate still
fails local/dimension accuracy. Five explicit refusals (nested
outward now refuses at depth 1, three open, ultra-thin plate).
All 23 emitted artifacts passed no-persisted-occupancy assertion and
standalone hash replay. 19/36 full geometry across the two sets;
13 explicit refusals, 4 emitted geometry misses. Do not count refusals
as solved. This is incremental reliable processing, not reduction or
a universal CAD or organic solution.

Only numeric diagnostic data/recipes hashes archived, no raw meshes
or personal scans. Further independent shape/rotation and reduction
tests, true guide networks, and wider cross-platform audit remain
necessary. See PROTOCOL.md and stable-regression.jsonl.
