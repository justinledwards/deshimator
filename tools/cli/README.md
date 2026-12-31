# Real executable integration checks (issue #14)

Run:

```sh
python3 tools/cli/integration.py --combined
go test ./solver -run TestBinaryStreamDecodedSamples -count=1 -v
go test ./solver -run '^$' -bench BenchmarkBinaryStreamDecode -benchtime=500ms -count=3
```

The Python test has no external dependencies. It builds the actual Go CLI with
coverage instrumentation, generates a tiny oriented cube in OBJ, ASCII PLY,
JSON, ASCII/binary STL, runs real pack/batch/source/demo/unpack processes
(including expected nonzero exits), and independently audits binary STL topology,
winding, coordinates and signed volume. It checks that source-derived outputs
do not emit curve recipes, already-minimal inputs are not labeled reduced,
and existing recipe/source files survive rejected output collisions.

It verifies compressed and uncompressed self-contained DSH replay byte-for-byte,
including analytic and curve-field recipes, and rejects a config-free DSHM1 raw
control stream. The legacy library accepts DSHM1 with explicit solver settings.

The actual embedded HTTP server is started on an ephemeral loopback listener in a
temporary directory, tested via HTTP, and terminated. It checks real imports,
format/parameter failures, method, Host and Origin restrictions, no-store
response and identical recipe replay. HTTP server shutdown does **not** guarantee
coverage flush, so those results are independent of process coverage.
`--combined` unions matching statement blocks from normal-exit processes and
unit tests; coverage percentages are not added.

## Legacy stream decision

The unused legacy JSON curve-stream decoder and solver have been retired
(`SolveStream`, `readSamples`, `skip`). No shipped executable or production
solver called them. The binary DSH recipe API and all self-contained binary
formats remain supported; standard indexed mesh JSON input is unchanged.
A historical comparison is preserved in checkpoint d7d8052 and summarized
below. The old JSON parser also required quantization metadata before curves,
which the default Go Recipe JSON field order did not provide. Removing this
unsupported pathway avoids making that accidental compatibility contract.
The active binary path retains the same sample counts and geometry regression.

On normalized/refined public synthetic torus (no private input), same quantized
recipe decoded to 55,898 identical points from 1,658 curves; common collapse
settings gave bit-identical 3,000-triangle meshes, Euler 0, zero boundary,
nonmanifold or degenerate faces, crossing/winding/fan checks clean, P95 0.133809
normalized units. This was a historical compatibility check, not a claim that the old
algorithm matches newer options.

Apple M3, Go 1.27.4, three 500ms decoder-only benchmark runs:

| metric | JSON | binary |
| --- | ---: | ---: |
| raw stream bytes | 361,065 | 92,685 |
| median decode ms | 6.222 | 2.134 |
| allocated bytes/op | 13,433,096 | 13,075,714 |
| allocations/op | 12,470 | 7,436 |

Binary is about 2.9x faster and 74.3% smaller for this fixture; allocation counts
fall 40.4% but most allocated bytes remain sampled-field inputs. This measures
decoder allocations, not peak process RSS or full-grid solver performance.
Broader large-model peak memory/accuracy benchmarking remains separate from
this compatibility decision. The only production change is retirement of the unused legacy JSON streaming code.

## Verified regression results

Go 1.26.3 on macOS ARM64, full integration run: 24 real CLI process checks,
13 actual HTTP checks, all unit tests and vet passed. The instrumented
processes alone covered 42.0% of CLI statements. Combined coverage increased
to 54.4% of CLI statements (272/500) and 81.5% of solver statements
(8,677/10,653). This is a union, not a sum; terminated HTTP-server counters
are not claimed. The pre-retirement checkpoint had no additional Staticcheck diagnostics and
23 test-root reachability findings. See the updated regression result below.

After retirement: 24 CLI + 13 HTTP checks, all Go tests and vet passed;
combined coverage CLI 54.4%, solver 81.6% (8,614/10,557). Staticcheck
31 unchanged findings; deadcode including tests 23. The v0.3.7 and
retired-code builds independently produced byte-identical compressed
DSH recipes and binary STLs for synthetic torus and cube; the new
build replayed both old saved recipes into identical STL bytes. The
already-minimal cube in this cross-version demo did not meet the
automatic reduction target, as before; no false acceptance.
