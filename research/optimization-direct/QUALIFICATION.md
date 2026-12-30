# Independent frozen-cohort qualification (2026-12-30)

Build: a118ab0; original main baseline: bc5846e. 34 frozen input hashes, 170 completed runs (five configurations), all CLI exits 0. Same automatic source-detail path, 30% target capped at 30,000 faces, relative goal 0.00277, 25,000 detail samples. Independent QA checks written STLs, not only internal metrics. Refusal/unchanged outputs are not successful reductions.

| Mode | QA-valid output | Valid + fit + target | Strict raw accepted | Above target (all) | Above target (QA-valid) | Median CLI seconds |
|---|---:|---:|---:|---:|---:|---:|
| Speed-only default | 20/34 | 3/34 | 1/34 | 25/34 | 17/34 | 0.340 |
| Optimal placement | 21/34 | 5/34 | 2/34 | 23/34 | 16/34 | 0.365 |
| Heap + optimal | 21/34 | 4/34 | 1/34 | 25/34 | 17/34 | 0.340 |
| Exact planar | 21/34 | 4/34 | 1/34 | 25/34 | 17/34 | 0.365 |
| Near-planar | 20/34 | 3/34 | 1/34 | 25/34 | 17/34 | 0.365 |

All 34 speed-only default STLs match the previous main baseline byte-for-byte. The valid+fit+target count includes verified source repairs; raw defective references cannot receive strict raw acceptance. Default: gear, repaired Benchy and LowPoly Trenchy. Optimal adds clean gallon bottle (4118 faces) and verified repair of transformed Benchy. Heap+optimal adds only transformed Benchy, exact planar adds only repaired 3DTrenchy. Union across all modes: six input cases, not a demonstrated automatic chooser. Some QA-valid outputs still miss geometric or target gates. Main challenge remains reduction budget and invalid input repair.

At matched count (within 2% or two triangles) and both QA-valid: optimal improves forward P95 in 2/5; heap+optimal 3/6 (one numerical zero-error tie should not be treated as practical improvement); exact planar 0/20; near-planar 1/20. Most planar pairs unchanged. These are not identical sets and do not establish overall superiority. Classic Benchy: default 0.009207 mm P95/14.69s; optimal 0.003035/15.64s; heap+optimal 0.001446/17.79s, all 30,000 triangles. LowPoly Trenchy 23,988 triangles: 0.025921 to 0.005084 mm (heap+optimal). Transformed Benchy is QA-invalid in default, QA-valid with optimal and heap+optimal. Exact planar rescues 3DTrenchy but gives no general speed/accuracy advantage. Near-planar remains experimental.

## Independent text-region audit (same fixed raster and source planes as the prior strict MeshLab benchmark)

At 30,000 triangles, heap+optimal improved all three regions vs default. Source-to-output region P95 mm: stern 0.0138 -> 0.0015; keel 0.0136 -> 0.0012; rear cabin 0.0059 -> 0.0027. Letter-scale high-pass correlations: stern 0.981 -> 0.985 (optimal alone 0.992), keel 0.978 -> 0.998, rear cabin 0.749 -> 0.855. Cabin relief contrast ratio 0.512 -> 0.561, RMS height error 0.00248 -> 0.0019 mm. This measures relief fidelity, not OCR. Prior strict MeshLab rear cabin correlation 0.678 and contrast ratio 0.470; that output had geometric intersections. Strict MeshLab is still faster and slightly better in whole-model high-curvature P95 on Benchy, so do not claim universal superiority.

Recommendation: speed-only changes are strongest safe candidate for integration (34/34 byte-identical; tests/vet passed and separate audited timings improve). Keep analytic and heap modes opt-in while addressing missed budgets and repair failures. Exact planar is promising for flat patches, not a universal accelerator. Do not disable independent verification or silently claim successful reductions for overshot outputs. No release or main push made by this qualification.
