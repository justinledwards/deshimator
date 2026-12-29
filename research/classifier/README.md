# Geometry hypothesis ranking (independent Go module)

Codex's standalone model is archived in [meshfeatures](meshfeatures) including training, inference, compact weights, evaluation, reproducible tests and the earlier classifier. It is intentionally a separate Go module (no runtime dependency in the release or research solver yet).

- 17,000 synthetic training patches; 1,600 reserved geometric variants in the primary holdout.
- Ten-family first-choice accuracy 89.19%, top-three 99.75%, including 100% first-choice on 80 held-out synthetic hull loft patches. This is synthetic evidence, not an external whole-mesh reconstruction result.
- Compact model 60,035 bytes; 618 ns full ranking from prepared evidence, zero allocations, on the Apple M3. Measurements dominate: 606 ms across 987 real Benchy patches including ranking; fits-only 531 ms.
- Tree votes are uncalibrated scheduling hints. Subdividing an unchanged piecewise planar mesh changed 329/1600 top choices. Model inference must never replace independent fit validation or discard competing hypotheses.
- Original Benchy region rankings (1355 patches) included; no anatomical scans or source meshes redistributed.

Reproduce from the nested module:

```sh
cd meshfeatures
GOWORK=off GOPROXY=off go test ./...
GOWORK=off GOPROXY=off ./results/proposals/reproduce.sh
```

[Full report / integration API](meshfeatures/results/proposals/README.md). Next: compare solver ordering with and without the ranker on the same independent candidate regions, measure wall-time and strict acceptance, and use only if improvement is verified.

## Independent adversarial review

[Hermes audit](independent-hermes/REPORT-classifier-0817e22.md) includes 20 real/synthetic holdout models, 6,259 segments, and a separately generated labelled 43-patch suite. Learned 40/43 vs tuned RMS 35/43, all net gain from tori, and 0/3 on mixed rims. Scripts and derived CC0/synthetic reports included; not a reconstruction acceptance gain. See also the separate [learned solver-policy experiment](../learned-policy/README.md).
