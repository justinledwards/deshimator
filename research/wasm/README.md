# Browser-only Go WASM preview

Build from this branch using Go 1.24+ (tested Go 1.26.3):

    ./scripts/build-wasm.sh dist-wasm

Serve the resulting directory from static HTTPS hosting or localhost. The
existing web UI sends mesh data directly to a dedicated Web Worker; there
is no mesh upload, API server, Python, native Go runtime, or native helper.
The Go entry point reuses the existing web option parser, solver, source
repair/fallback and component export paths. Native Build/Cli entry points
remain unchanged; the source loader now also accepts an in-memory seekable
reader, verified against file input.

The browser preview caps input at 32 MiB and 250,000 input triangles. Native
Boolean merge is unavailable (button hidden); keep-separate 3MF is usable.
No claim of full frozen-cohort browser qualification or mobile performance.
The original native release remains 0.3.9.

Actual qualification: all three fish component STLs from the first Go WASM
test were byte-identical to native output at target 3000, detail 3000. Whole
fish assembly 3864 -> 3124 triangles, all three parts valid. Existing UI
exercised in Chromium using only static asset GETs: overlap preflight,
three-part separate 3MF export, and source-detail reduction of a verified
single shell 3900 -> 3000, geometry and reduction pass, zero crossings and
nonmanifold edges. No API or mesh POST requests. Go tests and vet passed on
Linux; WebAssembly compiled with the same Go compiler runtime.
