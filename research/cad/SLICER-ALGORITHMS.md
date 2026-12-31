# Slicer-derived geometry evidence for CAD recovery (2026-12-31)

Status: **implemented and tested interval-bucket slicing and open contour provenance**. This is measurement infrastructure, not a claim that a new complete CAD body has been recovered. Do not introduce an external slicer dependency or copy GPL/AGPL source into a differently licensed project. The Go implementation is based on published algorithm descriptions, reusing our existing indexed-edge graph. Direct raw source retrieval was unavailable; the cited official source/documentation and paper are the references inspected.

## 1. Fast section extraction (implemented)

[Minetto et al., An Optimal Algorithm for 3D Triangle Mesh Slicing](https://pessoal.dainf.ct.utfpr.edu.br/rminetto/projects/slicing/) (Computer-Aided Design 92, 2017) describes sorting/scheduling triangles by their intervals along the slicing normal rather than scanning all triangles for every plane. For irregular planes the slicing stage is O(n log k + k + m), for regular planes the paper's direct interval indexing reaches O(n+k+m), where m is the number of actual triangle-plane intersections.

Our earlier `section` in `research/cad/solve/prism.go` scans all faces each time. Implemented `sectionBatch` / `sectionBatchFaces` in `section_sweep.go`:
- project each vertex once per arbitrary direction, not just X/Y/Z;
- binary-search the sorted stations for each face's min/max projection (strict-positive half-space convention means min <= h < max);
- append its original triangle ID only to intersecting station buckets; reuse the source indexed-edge stitcher;
- retain both closed loops and open paths, plus face IDs per segment; do not weld gaps;
- keep full loops, islands, holes or explicit failures; `measureSections` is used by `coarseHullBase` instead of independent full scans. The existing bounded exact-ring retry remains unchanged for the coarse route.

The implementation's interval scheduling is O(n log k + k + m) with O(m) buckets; contour stitching also has existing per-loop start selection overhead. The benchmark is end-to-end section extraction only, not the full CAD solve.

## 2. Source contour graph (implemented)

[CuraEngine slicing description](https://github.com/Ultimaker/CuraEngine/wiki/Slicing) and [slicer.cpp](https://github.com/Ultimaker/CuraEngine/blob/main/src/slicer.cpp): connect original triangle intersection segments into polygons, retain broken/open contours rather than confusing them with valid closed print regions, optionally stitch gaps. For CAD discovery we must retain open curves on isolated feature patches, not artificially close them into slabs. `sectionTraces` carries one original face ID per directed segment, detects branching and returns explicit open/closed status. Frozen subpatch faces can be passed to `sectionBatchFaces` without losing their original IDs. `closedSectionLoops` continues to refuse open chains for native solid composition.

[CGAL Polygon_mesh_slicer](https://doc.cgal.org/latest/PMP_Boolean_operations/classCGAL_1_1Polygon__mesh__slicer.html) supports arbitrary planes and reusable AABB trees; our direction batches are the no-new-dependency Go equivalent for repeated parallel sections. It also documents orientation and how coplanar surfaces are handled. For isolated exact support planes, use the existing source silhouette/edge boundary rather than arbitrarily treating every coplanar triangle as a contour.

## 3. Axis and feature selection (next integration, no external code needed)

Do **not** make one global loft, increasingly dense. Use DSH's Neon-derived frozen subpatches and 18 angle probes / curvature / triangle-pattern axes already implemented at 5d78323; use `sectionBatchFaces` on those face memberships with distinct local axes. Hold out intervening planes to rank hypotheses. Cut at detected support levels, boundaries, changes in island and hole counts, major section curvature changes and candidate fillet tangency. Increase sampling only where the between-section prediction exceeds relative tolerance.

Existing `compose.go` already contains containment classification (nested holes and islands), Hungarian correspondence, loop resampling and section comparisons. Reuse those functions; do not rewrite them or force 1:1 correspondence across a split/merge. For local open chains, derive the curve orientation and endpoints from source edge/face adjacency instead of nearest global-axis station. A section family has the following evidence:
- translated copies of a planarly oriented outline, low aligned residual: extrusion;
- axis-fixed radial profile independent of angle, coaxial arcs: revolution;
- varying contours with shared matched landmarks and measured tangent guides: loft;
- narrow ribbon with tangent/normal rotation along a shared parent join: fillet/chamfer;
- repeated concentric/profile offsets: thickness/shell; do not mistake inner/outer loops for separate independent bodies.

Report the contour births/deaths/split/merge as candidates for operation boundaries rather than failing the whole part or forcing them into the dominant outline. The contour correspondence and branching problem is separately described in [Klein et al., Reconstruction and Simplification of Surfaces from Contours](https://cg.cs.uni-bonn.de/backend/v2/files/publications/klein-2000-reconstruction/pdf/klein_2000_reconstruction_a5388e38ac.pdf). No claim of recovering original authoring history from contours alone.

## 4. Thickness / offset evidence

[Kuipers et al., adaptive-width contour-parallel toolpaths (Arachne)](https://doi.org/10.1016/j.cad.2020.102907): cross-sectional medial-axis / skeletal structure and local width, not the nozzle path, is useful here. Fit centerline/width across matching adjacent contours, use the existing measured shell evidence; check whether offsets maintain width along several section planes. A variable width or branching skeleton should trigger additional local samples instead of automatic fixed-offset classification. Do not copy the AGPL implementation.

[OrcaSlicer precision settings](https://github.com/OrcaSlicer/OrcaSlicer/wiki/quality_settings_precision): arc-fitting replaces linear segments within a declared approximation tolerance; in CAD recovery use the original source contour, existing circle fitter, chord bound and held-out residual to choose lines/arcs/freeform profiles, not slicer G-code or arbitrary smoothing. Fillets whose tessellation is too coarse must remain hypotheses.

## 5. Native shared edges, not independent thick slabs

[OCCT GeomAPI_IntSS](https://dev.opencascade.org/doc/refman/html/class_geom_a_p_i___int_s_s.html) returns intersection curves of parent surfaces. [BRepBuilderAPI_Sewing](https://dev.opencascade.org/doc/refman/html/class_b_rep_builder_a_p_i___sewing.html) joins faces with specified tolerance and reports free and multiple edges. Check the pinned BRepJS/OCCT adapter for available equivalents before writing bindings. Fit neighboring original parent surfaces using frozen chart evidence; extend them, calculate the common edge once, trim both parent faces to that edge, sew and validate; only then build the fillet or chamfer hypothesis. This is not solved by making the current native slab thicker, increasing fuse tolerance or reducing triangle count. Export the adapter's intermediate/native face results for inspection.

## Regression and measurement

- Run `go test ./cmd/cadgraph ./research/cad/solve ./research/cad/operations ./research/cadir/... ./research/cad/connectivity -count=1`.
- `TestSectionBatchParity`: exact ring seams, inside/outside levels, arbitrary normals and invalid order.
- `TestSectionBatchOpenGuide`: open patch retains original face attribution, including strict subset.
- `CADIR_CASE=/path/model.stl go test ./research/cad/solve -run '^TestSectionBatchRealMesh$' -v -count=1`: 41 planes in each of X/Y/Z/oblique; compare complete contour geometry and measure scan timings.
- `go test ./research/cad/solve -run '^$' -bench BenchmarkSectionBatch -benchtime=3x`: 131,328 triangles, 128 planes; 9.91 ms interval buckets vs 200.62 ms full scans on Apple M3 (20.2x). This is not a solver end-to-end speedup.
- Next acceptance: rigidly rotate synthetic extrusion/loft/fillet/concave split fixtures, preserve corresponding contour graph and score; then run same measurements on Benchy/Trenchy, produce source-vs-reconstruction section overlays at both sampled and held-out planes, retain best valid native solid and report unsolved features.

Real-model results (final open-trace implementation, largest connected component, 41 stations per direction, single timing run per axis; all 328 section geometry comparisons passed):

| Body | Axis | Batched ms | Independent ms |
|---|---|---:|---:|
| Trenchy | X | 17.41 | 126.46 |
| Trenchy | Y | 10.36 | 120.34 |
| Trenchy | Z | 20.35 | 128.94 |
| Trenchy | oblique | 13.24 | 121.28 |
| Benchy | X | 8.52 | 80.86 |
| Benchy | Y | 11.44 | 61.71 |
| Benchy | Z | 7.96 | 82.13 |
| Benchy | oblique | 6.49 | 62.04 |

Measured real-section extraction speedup 5.4–11.6x, with no full-body fit accuracy claim. No production/reduction defaults were changed.
