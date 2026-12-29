#!/bin/sh
# Use both local modules without editing either project's go.mod or go.work.
set -eu
if [ "$#" -lt 1 ]; then
    echo "Usage: $0 /path/to/deshimator -in /path/to/mesh.stl [-tol mm] [-json]" >&2
    exit 2
fi
here=$(cd "$(dirname "$0")/.." && pwd -P)
deshimator=$(cd "$1" && pwd -P)
shift
tmp=$(mktemp -d "${TMPDIR:-/tmp}/meshfeatures-work.XXXXXXXX")
trap 'rm -r "$tmp"' EXIT
(cd "$tmp" && GOWORK=off go work init "$here" "$deshimator")
GOWORK="$tmp/go.work" go run "$here/examples/deshimator.go" "$@"
