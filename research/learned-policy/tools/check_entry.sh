#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
export GOWORK=off GOMAXPROCS=5
d=$(mktemp -d "${TMPDIR:-/tmp}/policy-cli.XXXXXX")
trap 'rm -r -- "$d"' EXIT
go build -o "$d/adaptive" ./cmd/adaptive
go run ./cmd/fixture asymmetric-hull-00 >"$d/case.json"
"$d/adaptive" -in "$d/case.json" -target 592 -relative-goal .00277 -out "$d/hull" >"$d/decision.json"
"$d/adaptive" -replay "$d/hull.dsh.gz" -out "$d/replayed"
cmp "$d/hull.stl" "$d/replayed.stl"
go run ./cmd/fixture collar-02 >"$d/fail.json"
if "$d/adaptive" -in "$d/fail.json" -target 1142 -relative-goal .00277 -out "$d/rejected" > "$d/failure.json";then
  echo "unexpected success" >&2
  exit 1
else
  test "$?" -eq 2
fi
test ! -f "$d/rejected.stl" && test ! -f "$d/rejected.dsh.gz"
if [ "${1:-check}" = save ];then
  mkdir -p results/example
  cp "$d"/hull* "$d"/decision.json "$d"/failure.json results/example/
else
  cmp "$d/hull.stl" results/example/hull.stl
  cmp "$d/hull.dsh.gz" results/example/hull.dsh.gz
fi
echo "Verified strict output, fresh-process replay and abstention"
