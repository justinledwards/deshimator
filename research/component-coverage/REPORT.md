# General coverage: component-first and bounded repair

**Research only**, based on v0.3.8 `6864a72`. Candidate source commit
`1ac4c7a954604b7dea0a268a983300c58e6ceca9`; actual Linux/AMD64 test binary
SHA-256 `dea0effb312ce473f5f68a0f35aa7e6f8e25dd895e7c35c138c6ba425f1ffedb`.
Go 1.26.3. No changes to existing pack/source-detail defaults, no raw assets
or private scans included. This is not a release.

## Why this matters

The published v0.3.8 cohort has 34 inputs. Guarded source-detail and mixed
routing pass both the internal geometry and independent written-STL validity
gates on 17 and 18 respectively. Many refused references have multiple
intersecting shells, and some closed single shells have original crossings.
This experiment prioritizes a verified usable result over a fixed reduction
rate, but does not guess a Boolean union or claim overlapping independent
shells constitute a valid joined solid.

The implementation and usage are in [README](README.md). The split is
manifold-edge aware only if each resulting island is independently closed;
otherwise it retains the ambiguous welded group. Exact final contact
verification is separate from the proper crossing counter. This catches even
a tiny incident-face fold the ordinary counter missed. Verified correspondence
repair requires an unchanged triangle sequence, bijective vertex mapping,
outward-rounded whole-surface displacement bound and raw sampled/axis fit.
A gentle high-budget reduction can follow a verified repair; it must pass
both repaired-reference and original-reference gates.

## Targeted real-model comparison

These 12 assets were selected from known categories represented in the public
v0.3.8 ledger. They were freshly downloaded from primary asset sources and
converted to binary STL with Blender 4.3.2; triangle counts match the original
ledger but hashes and coordinate rounding can differ. This is a targeted
reproduction, **not** the frozen 34-model benchmark or an independent blind
holdout. Same newly converted input bytes are used for both arms; requested
target is floor(30% of input), relative goal .00277, 10,000 detail samples.
The baseline was unmodified v0.3.8 with heap + optimal source-detail.

| Asset | Source tris | Old geometry gate | Verified parts | New emitted faces | Joint STL | Component run (s) |
|---|---:|:---:|---:|---:|:---:|---:|
| BarramundiFish | 3,864 | No | 3/3 | 2,676 | No (overlap) | 0.90 |
| ClearcoatWicker | 3,072 | Yes | 1/1 | 2,984 | Yes | 0.33 |
| IridescenceAbalone | 6,036 | No | 1/1 | 5,886 | Yes | 2.31 |
| IridescentDishWithOlives | 24,448 | No | 51/51 | 22,968 | No (overlap) | 53.92 |
| brass_goblets | 9,600 | No | 2/3 | 5,580 | No (partial) | 59.11 |
| brass_pot_01 | 3,760 | No | 3/3 | 3,444 | No (overlap) | 0.87 |
| brass_pot_02 | 3,344 | No | 3/3 | 2,486 | No (overlap) | 1.16 |
| ceramic_vase_01 | 10,296 | Yes | 1/1 | 6,082 | Yes | 1.51 |
| jug_01 | 5,770 | Yes | 1/1 | 4,754 | Yes | 0.84 |
| plastic_bottle_gallon | 13,728 | Yes | 1/1 | 4,464 | Yes | 1.49 |
| tea_set_01 | 40,296 | No | 10/10 | 23,270 | No (overlap) | 5.24 |
| wooden_bowl_01 | 14,122 | No | 1/1 | 13,820 | Yes | 4.25 |

- **11/12 complete sets of individually verified closed components;
  78/79 individual parts.** The only incomplete set is brass goblets:
  one shell has 128 original crossings and all bounded candidates failed.
- **6/12 valid joined STLs**, five complete but deliberately separate
  overlapping assemblies, one partial refusal. Separate-component coverage
  is not interchangeable with whole-object coverage. No union is invented.
- All 11 complete sets are smaller: 128,736 → 92,834 faces (27.9% pooled;
  median 17.6%). All miss the original aggressive requested target; no
  target-pass or source-free reconstruction claim. Two repaired single shells
  improve usable output modestly rather than aggressively reducing.
- Abalone: nine original proper crossings. Correspondent repair base
  displacement bound 0.000201014 vs goal 0.000777644 source units; gentle
  reduction 6,036 → 5,886, original worst-local P95 0.0000438440.
  Wooden bowl: two crossings; bound 0.0000221432 vs goal 0.000913343,
  14,122 → 13,820, original worst-local P95 0.0000297993.
  The pointwise correspondence bound applies to the unreduced repair base,
  not the later reduced output. Raw self-intersecting volume is not an
  applicable material-volume reference; the repaired reference passes the
  volume gate.
- All 78 exported part STLs and six joint STLs passed independently parsed
  binary format, edge incidence, winding, vertex-fan, degenerate/duplicate,
  component-count and positive signed-volume checks. All valid part report
  forward/reverse/high-curvature/local P95 and axis errors satisfy each
  declared source goal. Go separately runs the exact illegal-contact audit
  on actual float32 output; the independent Python parser does **not**
  independently certify contacts/crossings. The full independent QA on
  Monolith is still required.
- Component run median 1.50 seconds on this cloud test; olives and goblets
  are substantially slower (53.9 and 59.1 seconds). Avoiding redundant
  retries, caching repeated component shapes, and profiling need work.
  Timing measured with two simultaneous jobs, not a controlled isolated
  speed benchmark.

See [actual run ledger](cohort.json) and [independent written-STL topology
audit plus per-part witnesses](written-stl-audit.json). No raw mesh data are
included.

## Synthetic and executable checks

- Disjoint and overlapping solids; four tessellated shells (768 → 128 faces,
  all parts individually valid, overlapping joint refused); point- and
  edge-only exact-welded contacts; nested cavity refusal; incomplete open
  input refusal; scale factors 0.00001, 1, 1000; exact bijective repair
  bound, excessive-motion and nonbijective negatives; verified tiny
  original contact/fold with tight-goal deep-fold refusal.
- Near gap witness: 0.05 source units retained; rejecting a 0.02-unit shrink
  even though both solids remain separate and watertight.
- Linux `go test -count=1 ./...`, `go vet ./...`, gofmt check passed.
  Actual CLI old/new guarded packing of Wicker and BarramundiFish produced
  byte-identical output STL. Existing-output-directory refusal verified the
  original source hash unchanged.
- User-facing web integration and full 34 frozen model QA are pending.
  Keep this experiment separate from main until those checks.

## Primary asset sources

- [Khronos glTF Sample Assets](https://github.com/KhronosGroup/glTF-Sample-Assets):
  [BarramundiFish](https://github.com/KhronosGroup/glTF-Sample-Assets/tree/main/Models/BarramundiFish)
  and [ClearcoatWicker](https://github.com/KhronosGroup/glTF-Sample-Assets/tree/main/Models/ClearcoatWicker)
  are CC0; [IridescenceAbalone](https://github.com/KhronosGroup/glTF-Sample-Assets/tree/main/Models/IridescenceAbalone)
  credits Abby Crawford and Eric Chadwick, CC BY 4.0;
  [IridescentDishWithOlives](https://github.com/KhronosGroup/glTF-Sample-Assets/tree/main/Models/IridescentDishWithOlives)
  credits Wayfair, LLC, CC BY 4.0. Geometry-only testing; no model redistribution.
- [Poly Haven](https://polyhaven.com/license) CC0 public-domain assets:
  brass_goblets, brass_pot_01, brass_pot_02, ceramic_vase_01, jug_01,
  plastic_bottle_gallon, tea_set_01, wooden_bowl_01. Original 1k glTF and
  binary buffers from the official files API; verified supplied MD5 and
  removed presentation only for geometry conversion. No textures or
  source geometry distributed in this repository.

Next: run exact frozen 34 inputs and independent contact QA when Monolith
is reachable, including the print-in-place Trenchy (all four genuine parts
and near-clearance checks), deliberate negative/open controls and novel
holdouts. Then integrate a user-visible distinction between a complete
component export, a valid assembly, a higher-budget repaired output, and
a refused/partial result.
