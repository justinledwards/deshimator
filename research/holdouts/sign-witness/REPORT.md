# Sampled topology witness: geometry before reduction
Base research 13defcd. Native Go, M3 macOS. Test the identical frozen
25 model corpus in [general-geometry](../general-geometry/REPORT.md),
with no per-model settings or triangle reduction. Fixed normalized
lattice spacing 0.65; curve measurement 0.9 and quantized controls; two
arms. See PROTOCOL.md and results.jsonl for complete metrics.
This is a source-independent **replay** containing separately measured
occupancy evidence, NOT a pure editable curve-only representation.
The distance arm adds a quantized near-boundary sampled SDF.

| Metric (eligible clean closed inputs) | Fine curve-only baseline | Sign bits + MLS | Sign bits + measured distances |
|---|---:|---:|---:|
| Full geometry/accuracy acceptance | 8/17 | 15/17 | 11/17 |
| Output locally valid, closed, matching components & Euler | See prior report | 17/17 | 17/17 |
| Exact standalone STL replay | 17/17 | 17/17 | 17/17 |
| Median triangle count | See prior report | 121,240 | 121,240 |
| Median compressed recipe | See prior report | 474,566 B | 506,040 B |

All 8 ineligible sources (7 defective and one intentionally open bunny)
were refused by the witness in both arms. No output is silently
declared valid after failed input diagnostics. Sign-only accuracy fails
for the croissant and apple; their dimensions exceed the goal. The
distance arm is not an improvement on the whole corpus despite
better local fit on some analytic shapes, so retain it as a comparison.
Output counts are deliberately high and may exceed input counts. This
does not establish a useful simplifier, compression win, resolution
independence, or support for open surfaces. A thin wall or sharp
cavity below grid resolution may disappear; explicit geometry gates
remain necessary. The baseline is the 17 eligible subset of the 25
model fine-grid comparison; the deliberately open bunny was the
ninth passing baseline case overall.

The box test intentionally bypassed analytic dispatch to isolate
the field failure: 768 boundary edges to zero, Euler -26 to 2.
A carved elephant and disconnected-solids fixture now preserve true
component count and Euler. Fandisk, cavity, protrusion, and gear also
pass sign-only geometry. The stock analytic family solver remains a
better choice for simple exact geometry.

## Reproduce
Build `go build -o /tmp/signwitness ./cmd/signwitness`, then
`signwitness pack -in source.stl -out result -mode signs` and
`signwitness unpack -in result.witness.gz -out replay.stl`. Verify
STL hashes and use the independent general-geometry comparison
command on original and output. The generated gzip JSON is a separate
experimental DSHW format; no change to normal DSH format, main CLI
defaults, or release. Use `-mode distances` for the separate hybrid arm.

The initial benchmark used the same solver implementation before
decoder hardening. Added parameter/coordinate/sample/grid/bitset bounds,
checksum/inflated-length validation, rejection of invalid exterior
signs and inconsistent distance counts, and a deterministic box unit
test. The hardened binary also reproduced the box STL byte-for-byte.
All Go package tests passed. No original meshes or private scan
content stored here. Independent new holdouts and cross-platform
reproduction remain required before release.
