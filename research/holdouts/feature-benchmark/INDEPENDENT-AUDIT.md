# Independent verification of feature benchmark 5eefdef

The external benchmark's only annotated real CAD example is ABC public sample 00000050 (77 sharp ground-truth curves). A fresh isolated rerun on the Linux machine, with all other fixtures disabled, reproduced 0.5%-diagonal length precision/recall of 0/0 for our extractor, 0.983036/1.0 (F1 0.991445) for the 20-degree dihedral baseline. Our exact-position weld joins distinct raw-index closed shells and creates two non-manifold edges; extraction correctly refuses the resulting ambiguous graph but this is a preprocessing limitation. The simple dihedral baseline matches all 77 curves by length, yet matches just 4/54 ground-truth junctions at exact degree. High length recall alone is not reliable evidence of a usable construction graph.

Hermes independently reran all 22 cases: 22/22 identical guide curves with routing enabled/disabled, 768 candidate joins / 179 alternatives / zero accepted. Unfiltered CGAL ridge baseline CAD length F1 .301 at 0.5%; local Lu-inspired filtering raises precision while sharply reducing recall. The synthetic fixtures yield perfect self-consistency, not independently validated generality. No closed surface reconstruction or recovered operation history has been demonstrated.

SHREC public sample has no labels; annotated dataset requires registration. The ABC sample is external, so raw curve coordinates, meshes, CAD data and full metric output are not published. Benchmark source, aggregate results and provenance are retained. Next investigation: preserve original indexed shell groups and explicitly distinguish coincident shells from intentional seams; evaluate each valid chart independently, without making a claim that touching solids are a manifold union. Establish a fast native Go crease detector as a baseline and test junction/cycle fidelity and independent length coverage before any feature-network refinement. Do not silently ignore unsupported charts or optimize precision by dropping true curves.

## Exact indexed topology correction (21:29 ET)

The earlier 4/54 is **endpoint-cluster exact-degree agreement**, not true branch recall: the distance-based grader includes degree-2 CAD splits, clusters by proximity without shell identity, and excludes interior T-junctions. On the original OBJ index graph, 77 labeled curves comprise 2,097 unique edges, 46 degree-2 split vertices, 12 degree-3 branches, 26 connected components, zero free ends and cycle rank 32.

Fresh independent indexed computation (`indexed_graph_metrics.py`, standard library) reproduced the following:

| Baseline | Exact indexed length P/R | Detected branches | Correct branches | Cycle rank | Free ends |
|---|---:|---:|---:|---:|---:|
| Ground truth | — | 12 | 12 | 32 | 0 |
| 20° dihedral | 93.6865% / 99.9621% | 111 | 4/12 | 97 | 20 |
| 30° dihedral | 96.8275% / 99.9621% | 37 | 4/12 | 48 | 14 |

Both recovered 2,093 of 2,097 labeled edges. These scores supplement, not replace, the distance-tolerant scores; graph cycle rank E−V+C is not the number of original labeled closed curves. The demo label indices are one-based (unlike the generalized ABC format table); the grader auto-validates both index bases against all actual mesh edges and refuses ambiguity. Exact indexed scoring is appropriate only for edge-provenance predictions. For an arbitrary fitted curve graph, use component-aware correspondence and split at actual branch incidences before grading. Never provide labels to the detector.

Reproduce: `python3 indexed_graph_metrics.py SAMPLE.obj SAMPLE_features.yml`. The raw coordinates remain private to the test machine. The original conclusion that graph recovery is still weak is reinforced, while the 4/54 interpretation is corrected.
