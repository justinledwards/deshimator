#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
out="${1:-dist-wasm}"
test ! -e "$out" || { echo "Choose a new output directory" >&2; exit 1; }
mkdir -p "$out"
cp -R web/. "$out/"
GOOS=js GOARCH=wasm CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "$out/deshimator.wasm" ./cmd/deshimator
root=$(go env GOROOT)
if [ -f "$root/lib/wasm/wasm_exec.js" ]; then
 cp "$root/lib/wasm/wasm_exec.js" "$out/"
else
 cp "$root/misc/wasm/wasm_exec.js" "$out/"
fi
license="$root/LICENSE"
# Homebrew puts the toolchain under libexec with LICENSE one level up.
if [ ! -f "$license" ] && [ -f "$root/../LICENSE" ]; then
 license="$root/../LICENSE"
fi
cp "$license" "$out/GO-LICENSE.txt"
sed 's/<body>/<body data-wasm="true">/' "$out/index.html" > "$out/index.html.tmp"
mv "$out/index.html.tmp" "$out/index.html"
sh scripts/version-wasm-assets.sh "$out"
touch "$out/.nojekyll"
echo "Serve this directory over HTTPS or localhost; the mesh runs in a worker."
