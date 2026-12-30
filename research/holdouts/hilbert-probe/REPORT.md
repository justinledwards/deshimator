# Multiscale Hilbert intersection probe and mesh graph diagnostic
Justin's hypothesis: space-filling curves may detect useful 3D crossing,
thin-feature and adjacency information. 25 frozen refs at 16³, 32³, 64³
normalized cube lattices; all 75 runs complete. Continuous Hilbert and
three axis-dominant serpentine paths each visit all nodes exactly once,
with equal numbers of one-step segments. Full orthogonal grid uses
about 3x segment length, but not 3x the Hilbert ray queries. Metrics
are sampled reference proximity, not successful feature reconstruction.
The diagnostic includes dirty/open refs but does not treat all rays
as valid solid parity in those cases.

| Grid | Hilbert area ≤1 step | Mean axis path | Hilbert high-curvature ≤1 step | Mean axis high-curvature | Full grid area |
|---|---:|---:|---:|---:|---:|
| 16³ | 79.17% | 74.65% | 82.91% | 79.57% | 99.89% |
| 32³ | 71.53% | 68.61% | 74.28% | 75.66% | 100.00% |
| 64³ | 74.59% | 65.58% | 75.81% | 72.14% | 100.00% |

Paired Hilbert wins vs mean axis 18/25, 16/25, 19/25. Wins vs the
post-hoc best single axis only 5/25, 5/25, 7/25. **Not a universal
winner**. The thinner plate at 32³: Hilbert 0.9%, two wrong axis
paths 0%, correctly oriented axis 100% (504 multiple-hit segments);
some features vanish when sampling orientation is wrong. Benchy
32³: Hilbert 75.0% vs axis 66.0/70.2/72.5% (high-curvature 66.0%,
below all three axis paths). Annular bore 65.5% vs 62.8/63.1/34.1%;
high-curvature 61.3% vs 8.3/8.3/100%. Disconnected solids 77.5%
vs 53.2/64.6/57.2%; all three components touched. Bananas nine
shell adjacency components correctly remain distinct in probe graph;
unresolved inter-shell crossing geometry is not magically repaired.

Shared BVH ray index uses 768 / 3072 / 12288 all-axis lines. Hilbert
paths use 761 / 3065 / 12281 unique lines on each model; each individual
axis serpentine 290 / 1090 / 4226. At n=64 the full map needs only
seven extra line queries over Hilbert. Median native M3 all-ray map
8.86ms, full suite (five paths, area and graph metrics) 135.10ms;
Hilbert walk and coverage 37.16ms vs full grid 22.73ms median.
These are shared-ray diagnostic timings, not a ray-cost matched
speedup. It is much more sensible to retain the entire intersection
map once available. A locality-preserving index could still schedule
adaptive subdomain work. Use directional surface evidence to select
orientations or flag subcell even crossings, and connect physically
adjacent feature evidence using the mesh graph instead of assuming
Hilbert sequence adjacency describes a surface feature.

The graph statistics count shared-edge source face components and
connected sampled-face subsets. These are exact connectivity of the
indexed graph; sparse hits may form many disconnected clusters even
on one surface. No design intent or repair is inferred from these
counts. See results.jsonl and PROTOCOL.md. Routing literature and
next-step hypotheses are in ROUTING-RESEARCH.md. No private scans or
raw protected assets. Tests verify Hilbert path uniqueness and unit
adjacency, exact segment budgets, and a simple box probe.
