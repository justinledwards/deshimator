# Extrema and crease protection in experimental QEM
Fixed 17 eligible clean closed references, same sign+MLS field as
REPORT.md; fixed 30% budget (min 4, max 30,000), edge 5.0 normalized,
QEM .11, no manual/model-specific settings. Neither option changes the
mesh gate or normal DSH mode. Pin the deterministic first referenced
vertex at each of six AABB extrema (ties retain traversal order);
candidate endpoints/midpoints cannot produce greater extents.
Additionally test existing crease quadrics at 25 degrees, weight .2.

| Result | Unpinned edge 5 | Pinned extrema | Pinned + crease |
|---|---:|---:|---:|
| Valid topology, components and Euler, closed | 17/17 | 17/17 | 17/17 |
| Full geometry | 9/17 | 9/17 | 11/17 |
| Strict geometry + count target | 3/17 | 3/17 | 3/17 |
| Actual reduction vs input and full geometry | 4/17 | 5/17 | 5/17 |
| Exact standalone replay | 17/17 | 17/17 | 17/17 |
| Median triangles | 3936 | 3970 | 3994 |
| Median recipe size | see REDUCTION.md | 474574 B | 474582 B |

Extremum preservation cures dimension drift for carved elephant and
Spot at negligible aggregate triangle cost. It preserves the **unreduced
reconstruction** AABB, not the input AABB if the reconstruction was
already wrong: croissant and apple still fail. On the small protrusion
and annular bore, plain pinning perturbs the collapse sequence enough
to fail local geometry; crease quadrics restore their acceptance.
The gear, thin sheet, cavity, disconnected solids and two existing
dimension failures still miss the gate. No new strict budget wins.
On Fandisk, Rocker Arm, Armadillo, the three strict budget successes
are retained. All results are in bounds-features.jsonl.

The useful conclusion is a bounded, deterministic opt-in constraint,
not a generally successful reduction method. TestPreserveBoundsCollapse
confirms exact AABB equality through a real reducible dense box.
The sign-witness replay accepts -preserve-bounds and -feature
(feature requires bounds). Normal CLI and DSH binary encoding remain
unchanged; do not enable either by default. The next major need is an
accuracy-feedback controller that retains local fine detail while
eliminating planar interiors, especially for low-triangle input meshes.
