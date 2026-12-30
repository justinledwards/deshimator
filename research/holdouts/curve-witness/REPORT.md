# Closed-solid occupancy inferred from spline sections
A source-independent **curve-only** replay experiment. The previous
measured sign witness carried a sampled occupancy bitset; this version
derives those signs entirely from the already fitted, quantized spline
controls and original recipe bounds. It serializes no sign bitset,
sampled SDF, point cloud, source triangles, or connectivity. It is an
experimental closed-solid curve path, not a replacement for the existing
open/organic curve solver. No reduction in this benchmark.

| Frozen eligible subset (17 clean closed references) | Fine curve-only field | Measured sign witness | Curve-inferred signs |
|---|---:|---:|---:|
| Valid topology, closure, component count and Euler preserved | 8/17 | 17/17 | 17/17 |
| Full geometry acceptance | 8/17 | 15/17 | 14/17 |
| Exact independent replay | 17/17 | 17/17 | 17/17 |
| Median triangles | See prior report | 121240 | 121684 |
| Median compressed recipe bytes | See prior report | 474566 | 431505 |

All 17 emitted artifacts independently verified the absence of a
serialized witness and byte-exact standalone STL regeneration. Eight
unclosed or defective inputs refused explicitly during packing.
The curve-only inference recovers topology on the same inputs as
source-measured parity; it falls short on Armadillo (local error 1.15x
goal), croissant (dimension 1.13x), and apple (local 1.18x, dimensions
1.28x). The latter two also failed measured signs. No omitted failures.
Median pack wall time 4.675 seconds on M3; unoptimized, not a speed claim.
Compare [measured witness](../sign-witness/REPORT.md) and
[geometry-first baseline](../general-geometry/REPORT.md).

Algorithm: sample each declared planar B-spline section at bounded
resolution; rasterize parity along both axes of the section using
half-open edges and sorted intersections; odd rows abstain. Disagreeing
directional classifications abstain. Interpolate bracketing slice
margins, vote across section families, and consult local oriented MLS
for ambiguous votes. Force exterior outside the recipe bounds, then
extract complete connected sign-crossing cells. No original surface
at solve time. Geometry/closure/volume/error gates are still essential,
especially at narrow folds and unmeasured gaps. Numeric tolerances
are normalized, no per-model tuning.

The initial V1 incorrectly rejected 11 valid references because
regularized spline control coordinates can drift slightly out of the
section plane. Croissant P95 deviation was 0.00086, max 0.01843
normalized. V2 verifies exact fitted end points and uses the mathematically
defined in-plane projection for raster parity, leaving original MLS
controls untouched. V1 results preserved in v1-rejected.jsonl; corrected
full corpus in results.jsonl. This is a validation fix, not a relaxed
geometry gate. Tests cover parity with nested loops and deterministic
closed box replay.

## Reproduce
`go build -o /tmp/signwitness ./cmd/signwitness`
`signwitness pack -in source.stl -out result -mode curve-signs`
`signwitness unpack -in result.witness.gz -out regenerated.stl`
Version DSHC-experimental-curve-sign-1. The filename suffix is shared
with the measured witness experimental tool; the version identifies
the representation. The normal DSH container and default solver are
unchanged. Verify the loaded JSON contains no SignWitness config key,
and compare output with independent geometry/checker against source.
All references are the same frozen diagnostic corpus, not new holdouts.
No raw person scans, meshes, or artifacts are included; numeric results
only. Cross-platform replay and new independent holdouts remain required.
