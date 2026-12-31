# Go CAD integration checkpoint — 2026-12-31

Experimental branch, not a main release. The ordinary Go entry point now constructs
and replays versioned editable CAD graphs with the pinned BRepJS/OCCT adapter.
Detection and reconstruction decisions are in Go; the emitted JavaScript is the
kernel bridge. The existing Python studies remain research evidence, not the Go
entry point.

```sh
npm ci --prefix research/cad
export CADIR_BREPJS_NODE_MODULES="$PWD/research/cad/node_modules"
go test ./cmd/cadgraph ./research/cad/solve ./research/cadir/... ./research/cad/operations ./research/cad/connectivity -count=1
go run ./cmd/cadgraph discover -in /path/to/source.stl -out /path/to/new-output
go run ./cmd/cadgraph replay -in /path/to/new-output/graph.json -out /path/to/new-replay
# Optional actual corpus gate, with local licensed test meshes:
CADIR_CASE=/path/to/source.stl CADIR_TRANSFORM=1 go test ./cmd/cadgraph -run TestRecoveryCorpus -v -count=1
```

A partial or uncertified result exits 2 in the compiled CLI (go run reports exit
status 2). Inspect its report.json and typed graph questions. Do not equate a
valid STEP/STL with faithful reconstruction.

## Measured checkpoint
- Benchy automatic candidate: 90,938 triangles, 1 closed manifold, zero
  boundary/nonmanifold edges, degenerate/duplicate faces, crossings.
  ~95.9% source surface within 0.1 mm; independent bidirectional P95
  0.08826/0.08575 mm; local worst P95 0.4435 mm; volume difference -0.28%.
  Uncertified due to original topology and fidelity uncertainty. Not the
  earlier manually guided 0.0045 mm replay.
- Trenchy: 3/4 components verified (two radial-pocket axle/wheel parts and
  separate flag and pole); 28.246% total source surface area. The body is
  unresolved. Transformed/reordered Trenchy also verified 3/4, with byte-identical
  replay for emitted parts.
- Unrelated turned spacer verified, independent P95 ~0.00067 mm.
- Focused Go tests pass. Corpus tests use externally supplied fixtures; no
  private scans, fixture meshes, temporary outputs or machine-specific paths
  are included.

## The generalization blocker (confirmed on the 235,398-triangle Trenchy body)
Fresh body-only discovery found 886 regions; 18 analytic primitives, 23 outer
profiles, 15 apertures, 10 projected outer profiles, four shallow engravings
and four fillet candidates. Model-supported detected area 40.65%. No output
was emitted: the four whole-part routes require a turned part, radial pattern,
simple prismatic section sweep or a closed hull/enclosure chain.

The prismatic path has a 50k-triangle early return, but removing it in an
isolated Go build overlay produced exactly the same missing result in 4.31s.
All 20 tested plane directions exceeded the eight-station limit. It also
requires single-loop sections with aligned corners and near-linear
interpolation. Simply increasing caps is not a general reconstruction method.
The hull-specific path depends on a deck, opposed bottom, paired inner walls
and lip/rail topology; this is not a generic freeform solid solution.

Next: use local region-level hypotheses and fit/trim/projected intersections,
then infer an operation/dependency graph to assemble solid geometry. Preserve
valid local work without counting unfinished patches as solved. Replace
whole-part template gates with evidence-driven composition. Use multiple
independent, diverse inputs with blind held-out cases, transformed/reordered
variants, unrelated synthetic features, and existing Benchy/Trenchy/spacer
as regression floors. Never hardcode model names, dimensions, feature IDs,
or special-case expected geometry. Report native validity, independent
bidirectional error, topology, volume, bounds, and replay reproducibility.
