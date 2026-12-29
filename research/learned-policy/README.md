# Learned candidate ranking and bounded solver retry (experimental)

Frozen base: research 36ebe97 (before independent-component integration). Native Go, separate module. No runtime dependency or default behavior changes in research/main. This is a measured prototype, not a release recommendation.

## Results

Train: ten synthetic parent shape families, four cases each. Validation: four different families, 12 cases. Test: eight further families, 32 cases, 288 attempts, 288 exact source-free replays. The model does not use the external holdout for training. See [frozen protocol](results/protocol.md), [synthetic holdout](results/test.md), [external holdout](results/external.md), and [local matched-candidate audit](results/local-metrics.json).

- Equal two-build slots, synthetic holdout: initial probe 4/32 strict, deterministic retry 12/32, learned retry 12/32, hindsight oracle 13/32. The learned policy improves geometry-only passes to 18/32 vs deterministic 14/32; fixed fine retry also achieves 18/32 geometry and 11/32 strict. Learned policy mean error lower than the rule but elapsed time larger.
- External 20-model/40-row matrix, identical input hashes and goals: stock/rule/learned all **2/40 strict**, geometry 10/40, 10/40 and 11/40 respectively. All 164 measured attempts replay exactly. Fixed fine retry also reaches 11/40 geometry. These real holdouts do **not** justify shipping an adaptive model.
- Independent same-trajectory local candidate audit over 32 synthetic test shapes: 8.16M candidates encountered; sampled 12,446 and ranked the same 3,086 top-quarter proposals per method. Illegal candidates 112 QEM vs 72 learned, mean positive bidirectional residual increment .008083 vs .007016 (-13.2%); 25/32 shapes improve, 7 worsen. This is local proposal quality, not a topology or whole-reconstruction guarantee.
- Compact 22-feature retry model 10,294 bytes (two feature ablations retained), edge ranking model 56 bytes. M3 Go benchmarks: Rank ~459 ns/op, inner product ~5.28 ns/op, zero allocations. Feature extraction, actual reconstruction, validation, and replay dominate wall time.
- Untouched stock CLI built from 36ebe97 on the same M3 gives **40/40 matching STL hashes, mode, triangle count, geometry/acceptance flags** vs modified experiment's stock arm; 10/40 DSH hashes match, 30 differ (format/config encoding needs further investigation). Comparing to earlier independent Linux archived matrix: all 40 input hashes, targets, modes and strict/geometry flags match, but 32/40 triangle counts and 11/40 STL hashes match; no DSH hash matches. Exact replay is verified per generated recipe, not across machines/encoder versions. See [same-machine control](results/stock-control.json) and [cross-machine audit](results/reference-audit.json).

The adaptive entry only emits accepted, reduced, measured, source-free results and abstains on failures; standalone positive/negative and fresh-process replay checks passed. No learned score bypasses geometry, topology, bounds, volume, reduction or replay gates. Full Go tests pass.

## Reproduce

```sh
cd research/learned-policy
GOWORK=off go test ./...
GOWORK=off go test ./policy -bench . -benchmem -run '^$'
./tools/check_entry.sh
./tools/reproduce.sh verify
# Optional full synthetic and then external rerun in a fresh isolated copy:
./tools/reproduce.sh synthetic
./tools/reproduce.sh all
```

The synthetic generators and public CC0 fixture manifests are included. No human scan, ear recipe, or private dataset is included. The external reproducer may fetch pinned CC0 inputs and regenerate fixtures; it verifies file hashes before running. Some cross-machine floating/tessellation differences are known; compare quality metrics and own exact replay instead of assuming byte-identical recipes across platforms.

## Recommendation

Keep the compact learned **ranking** experiments available, not enabled by default. Prioritize region/feature proposals while keeping geometric tests the arbiter. The local ranking result is promising but the deterministic retry is still equally effective at strict acceptance, and the external bottleneck is structural coverage, mixed surfaces and invalid source topology. Compare future held-out improvements with this frozen benchmark, not with just training results.

## Independent Linux reproduction failure

[Hermes follow-up](INDEPENDENT-LINUX-AUDIT.md): all frozen artifacts hash-verified, but the same retraining command yields different weight bytes and 18/280 default ranking differences on Linux/amd64; localcheck compares against the original arm64 baseline and aborts after eight cases. Positive CLI STL matches, recipe bytes differ. Keep research-only; no cross-platform reproducibility claim.
