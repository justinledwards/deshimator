#!/bin/sh
# Keep the complete module/worker/runtime/solver chain on the same build.
set -eu
d=$1
if command -v sha256sum >/dev/null 2>&1; then key=$(cat "$d/deshimator.wasm" "$d/index.html" "$d/app.mjs" "$d/wasm-client.mjs" "$d/wasm-worker.js" | sha256sum | cut -c1-16)
else key=$(cat "$d/deshimator.wasm" "$d/index.html" "$d/app.mjs" "$d/wasm-client.mjs" "$d/wasm-worker.js" | shasum -a 256 | cut -c1-16)
fi
replace() {
  sed "$2" "$1" > "$1.versioned"
  mv "$1.versioned" "$1"
}
replace "$d/index.html" "s|src=\"./app.mjs?v=[^\"]*\"|src=\"./app.mjs?v=$key\"|"
replace "$d/app.mjs" "s|from './wasm-client.mjs'|from './wasm-client.mjs?v=$key'|"
replace "$d/wasm-client.mjs" "s|./wasm-worker.js'|./wasm-worker.js?v=$key'|"
replace "$d/wasm-worker.js" "s|./wasm_exec.js'|./wasm_exec.js?v=$key'|;s|./deshimator.wasm'|./deshimator.wasm?v=$key'|"
