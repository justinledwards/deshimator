#!/bin/sh
# Only reads the original local repository using git archive.
set -eu
cd "$(dirname "$0")/.."
export GOWORK=off GOMAXPROCS=5
mkdir -p scratch
d=$(mktemp -d "$PWD/scratch/stock.XXXXXX")
trap 'rm -r -- "$d"' EXIT
git -C "${SRC:-$HOME/git/random/deshimator-public}" archive 36ebe97711cd68038a6f05b75990e66828478ddc go.mod solver assets.go web cmd/deshimator | tar -xf - -C "$d"
(cd "$d" && go build -o "$d/original" ./cmd/deshimator)
python3 tools/stock_control.py "$d/original"
