# Independent follow-up — research/learned-policy @ 61315ad

Worktree `isolated classifier checkout` (detached 61315ad); module `research/learned-policy`, Go 1.26.8 linux/amd64, Ryzen 5 7600X, GOWORK=off GOMAXPROCS=5.

## Artifact facts

- `policy/policy-22.bin` = 10,294 B (main/default, embedded by `policy/default.go`), `policy-08.bin` 10,134 B, `policy-19.bin` 10,230 B (feature ablations), `policy/edge.bin` 56 B = 14 little-endian float32 weights.
- `results/frozen.sha256`: 16/16 files OK (includes weights, policy source, solver hooks `solver/edge_policy.go`, `solver/general.go`, `solver/binary_recipe.go`, `solver/simplify.go`).
- Evidence: test 32 rows / 288 trials / 288 exact; external 40 rows / 164 trials / 164 exact (from metrics JSONs).

## What I verified on this machine (and what fails)

1. `shasum -a 256 -c results/frozen.sha256` → 16/16 OK.
2. **`go test ./...` FAILS: `policy` → `TestTrainOnly: changed weights 8`** (all other packages ok, solver 26.4 s).
   - Retraining from the frozen `results/train.jsonl` with shipped `cmd/learnpolicy` produces different model bytes: policy-08 differs in **286 bytes**, policy-19 **481**, policy-22 (default) **543** of ~10.2 KB.
   - Non-cosmetic: comparing frozen vs retrained ranks over the 40 training parents × outcomes: n=8 0/280 differing; n=19 **18/280**; n=22 **18/280** (6.4%). So the default policy's ordering changes on this Linux build.
   - `results/reproduce-verify.log` shows the same verify passed on the authoring M3.
3. **`go run ./cmd/localcheck` cannot run here**: aborts at case `saddle-lens-00` with `instrumented QEM differs` after 8/32 cases — its instrumented QEM STL hash is compared with the archived `test.jsonl` baseline from M3. So `results/local.jsonl` / `local-metrics.json` (3,086 proposals, illegal 112→72, +13.2% residual) are machine-pinned, not re-verifiable on another box.
4. `./tools/check_entry.sh`: positive hull STL matches archived `results/example/hull.stl`; **hull.dsh.gz differs at byte 12**; negative case correctly abstained (exit 2, no files). So adaptive entry works and STL output is stable, recipe bytes are not.
5. Their own same-machine control: stock CLI vs experiment stock arm → 40/40 STL/flag match but **30/40 DSH hashes differ**, so recipe encoding is non-deterministic even on one machine before any cross-machine effect.

## Numbers cross-checked from the JSON metrics (authoring machine)

- Synthetic 32: probe strict 4 / geom 9; rule 12/14; learned (full 22-feature) **12/18**; oracle 13/18; fixed-fine 11/18; unsigned 12/16; stock3 5/12. Learned mean wall 42.9 s vs rule 37.8 s (+13%).
- External 40: probe 2/10; rule 2/10; learned **2/11**; oracle **2/11**; fixed-fine 2/11; live stock3 2/10. All strict 2/40 — the retrospective oracle has zero strict headroom on this external set; geometry +1 is matched by the plain fixed-fine arm.
- Local audit (M3): same 3,086 sampled top-quarter proposals, illegal 112→72, residual increase 0.008083→0.007016 (−13.2%), 25/32 better, 7 worse; consistent with README numbers.

## Assessment update

- The math/policy work is documented conservatively and the entry (adaptive) abstains; that's good. But "reproducible" currently means **file-hash frozen on the authoring M3**, not retrainable: a second machine fails the module's own test and cannot complete the local audit; the default model's ranks change on ~6% of training contexts after retrain. Cross-machine differences are not just packing bytes: training floats, QEM baseline STL hashes, and recipe hashes all differ.
- External evidence still shows no headroom (oracle 2 strict); learned == fixed-fine on geometry; so the policy's external value is unproven and dominated by structural coverage. Keep as research module; do not promote.
- Concrete fixes I would ask before trusting: deterministic/quantized trainer (or ship tolerance-based tests instead of byte equality), localcheck regenerating its QEM baseline instead of asserting an M3 hash, fix DSH encoding non-determinism (map order/config serialization), and add an external case where oracle > stock before claiming any policy benefit.

Integration note: the 30/40 same-machine recipe hash differences are between two distinct program versions/configuration encoders, not repeated identical pack invocations. They establish an unresolved encoding difference, not by themselves nondeterminism when rerunning an identical binary. Same-environment replay of each recipe was confirmed; cross-machine replay of a fixed recipe, independently regenerated packing, and retraining are separate assertions. No promotion.
