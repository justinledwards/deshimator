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
request for assembly-choice=merge returns 422 unless a backend is configured.
On the public barramundi fish, preflight found three parts and two
intersecting pairs; Keep returned 3/3 verified parts, 3864 -> 3124 triangles,
and no joint STL. Full solver and CLI Go tests passed; JS syntax checked.

## Go follow-through

- Pure Go three-axis union occupancy witness: 49,152 rays/model, 10–23 ms
  on the three public fixtures; no odd rays, exact unchanged bounds, measured
  XOR below 0.000003% for the exact-kernel outputs. The sampled witness is
  not a substitute for exact topology checks.
- Pinned Manifold native kernel 748bc174f1c4a79d77ab24cb67f0f47837d6bfce
  compiled with system GCC 15. Its written STL on the fish passed, but two
  brass-pot STLs retained 5 and 8 exact proper crossings after float32
  conversion (one also a degenerate). The occupancy check alone passed all
  three. Do not ship the candidate or claim the native library guarantees
  a valid STL after serialization. A portable Go-integrated Boolean
  backend is still unqualified.
- Pure Go crossed four-ring repair: on the failed public goblet, 128 -> 0
  crossings, exactly 3264 faces, L1 displacement bound 0.000800908 below
  0.000913422 goal. Independent QA confirms actual STL and raw fit. Full
  goblet assembly 9600 -> 8478 triangles, 3/3 verified parts, joined STL
  independently passes geometry/topology; budget missed. No full 34 rerun.
- Pure Go concentric planner: minimize compatible nested angular segment
  counts, common phase, repeat symmetry, each ring's chord or sagitta cap.
  Fivefold synthetic rings choose 20/40/80, reject impossible caps and
  report budget miss. Wired opt-in to measured uniform matching rim phases
  in existing circular structured route; shared trim unchanged and
  actual output geometry gates still required. Test on actual generated
  round-cap mesh passed topology and chord audit. Cross-feature coordinated
  global allocation remains research.
- Pure Go general cubic Bezier / existing clamped B-spline facet planner:
  common knot partition and dyadic stations, per-curve chord length and
  convex-hull deviation bound, refuses impossible limits. Independently
  sampled actual splines meet test bounds. Not yet integrated into a
  general surface retessellation route; sample planning alone cannot
  guarantee final triangle edge lengths on arbitrary meshes.

## Explicit native-backed merge prototype

The float32-aware Manifold input/output API solved the two failed pot exports.
All three initial public test meshes passed exact stored STL topology after
using MeshGL rather than MeshGL64. The Go orchestration now performs an
explicit intersecting-shell group union, preserves disjoint groups, rejects
touching/nested/invalid inputs, checks actual float32 topology, verifies
sampled material occupancy and unchanged bounds, and checks sampled
reverse exterior distance. The new web preview requires a distinct click,
and accepting/downloading/reducing the preview is also explicit.
Five of six tested real models pass: the two pots, fish, tea set, olives.
Bananas refuses an invalid individual shell. This is not general union
coverage or a released build.

Build the optional statically linked native companion with:
`cmake -S native/union -B build/union && cmake --build build/union --config Release`.
Use system compiler compatible with the host C/C++ headers. The kernel is
pinned to the tested Apache-2.0 upstream commit. Package the executable
`deshimator-union` (or .exe) alongside the Go executable, or specify
`-union-helper` for serve and `-helper` for merge. The Go executable will
discover only a sibling named deshimator-union. No runtime Python,
MeshLab, Go compiler or system package manager is needed.
Linux actual verification complete; macOS/Windows native builds and
packaged browser smoke remain outstanding. The core is Go while the
proven native Boolean implementation remains C++; do not claim a pure-Go
Boolean algorithm.

The keep-separate path also writes one multipart 3MF for all independently
verified parts, with separate mesh objects and a composite parent at identity
transforms, preserving source coordinate values without merging. Unitless
STL/OBJ source gets an explicit conventional millimeter label; individual
STL exports still exist. A ZIP/XML round-trip test verifies exact coordinates
and identities. No combined STL is emitted for intersecting parts.

Second exact frozen-set qualification (same 34 input hashes, no mismatched
part partitions): 30/34 complete independently valid raw-fit sets, up from
28; 23/34 independently valid raw-fit joint STLs, up from 21. Teapot and
goblets are the two gained cases. All 30 complete sets smaller, three met
the aggressive original triangle target. Four deliberate negatives remain
partial/refused; no prior passes regressed. Explicit Boolean unions are
separate from this tally.

General spline strip candidate now tessellates actual shared-station cubic
guides, deterministically choosing shorter diagonals and auditing topology
and intersections. Synthetic multi-guide surface passes measured chord
and sagitta tests; duplicate-guide degeneracy is refused. Automatic detection,
trim-preserving replacement and general mesh qualification are still needed.

Real circular alignment test on frozen Benchy: all three detected
structured strips accepted (interior counts 62 / 60 / 62, irregular
existing rim samples preserved unchanged; no claim of rim alignment).
30,000 triangles, independent exact output and raw-reference gates pass.
Independent forward P95 0.001776058 vs prior 0.001776511 source units;
reverse P95 0.001783706 vs prior 0.001764534. Comparable, not a demonstrated
accuracy improvement. Use only opt-in until broader comparative evidence.

Native helper build recipe verified on Linux x86_64 (system GCC 15) and
Apple silicon (Apple Clang 21). All five successful real union STL
outputs match by SHA-256 across the two machines; both refuse the same
invalid bananas input. Independent Linux exact topology audit confirms
zero open/nonmanifold/degenerate/winding/fan/crossing/contact defects for
all five. Mac Go executable loads sibling helper automatically and
retains the same occupancy and exterior checks. Windows native package
remains untested.
