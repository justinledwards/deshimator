# Independent follow-up: Dec 30, 2026

Base research `7e46923`, benchmark worker `7e28d79`. No solver change, no main promotion. Raw third-party meshes and detailed run products stay on the benchmark host. The published aggregate tables include failures and baseline count matching; only the three procedural synthetic DSH recipes are included.

## Independent reproduction

A newly compiled Go binary on Linux, using the same frozen private source hashes, reproduced the two strictly accepted cases and two refusals.

| Input | Result | Input/output tris | Forward / reverse / worst-region P95 (source units) | Output crossings |
|---|---|---:|---|---:|
| antique ceramic vase | accepted | 9408 / 2822 | .00055250 / .00054835 / .00090256 | 0 |
| ceramic vase | accepted | 10296 / 3088 | .00040672 / .00041014 / .00077910 | 0 |
| gallon bottle | refused | 13728 / none | no complete topology-preserving candidate | — |
| brass pot | refused | 3760 / none | defective/intersecting reference | — |

Both outputs matched the benchmark STL SHA-256 exactly and independently replayed byte-for-byte. The separate archived general-geometry evaluator found both closed, consistently wound, without detected crossings, axes/volume gates passed, component and Euler preserved. This is sample-based, not an exact Hausdorff guarantee. No private third-party geometry was transferred off the benchmark host for these checks.

## Actual cross-platform replay

On macOS arm64 (Go 1.27.4) a fresh binary at `7e46923` unpacked the exact same three synthetic recipe files produced by Linux amd64 (Go 1.26.8). All three file hashes matched:

| Recipe | STL SHA-256 |
|---|---|
| eccentric-draft | `3b0b063ce64f1cb43e40968e6bcb1d5abba9a58072630828d910ffe25ee17610` |
| skew-foil | `d7869636d9535ceae4391b29cd8ad4b784b6077cb3e12d6bfde07f332f29daef` |
| offset-cavity | `4d1b34af9997dc1f28de28acfe06a5b70c5fc8ce09dd1c1dfdfa42dc2f2b98b5` |

These analytic trim fixtures verify portable replay, not portable `pack`, nor cross-platform replay of the larger field recipes. Generator hashes differed across platforms; do not compare their resulting packs as input-identical.

## Release judgment

GF1 passes geometry on 6/7 QA-valid closed holdouts (six of 20 total; thirteen inputs are defective/open). Two meet the requested budget. No invalid output emitted, all six recipe replays exact on Linux. QEM has lower forward/reverse P95 at all six matched counts and better local error on five; GF1 beats gltfpack on five forward/reverse pairs and AutoRemesher on five geometry comparisons. Not a universal superiority claim. No release promotion: prioritize genuinely closed mechanical cases and repair of real source defects, then better accuracy/compactness at matched budgets. Re-evaluate with fixed independent test inputs and same-input Linux/macOS field recipes.
