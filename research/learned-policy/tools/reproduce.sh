#!/bin/sh
# Recompute into a fresh copy to preserve all frozen measurements.
set -eu
cd "$(dirname "$0")/.."
export GOWORK=off
export GOMAXPROCS=5
case "${1:-verify}" in verify|synthetic|all) ;; *) echo "use verify, synthetic or all";exit 1;; esac
shasum -a 256 -c results/frozen.sha256
go test ./...
tmp=$(mktemp -d "${TMPDIR:-/tmp}/dsh-policy.XXXXXXXX")
trap 'rm -r -- "$tmp"' EXIT
go run ./cmd/learnpolicy results/train.jsonl "$tmp"
for n in 08 19 22; do cmp "$tmp/policy-$n.bin" "policy/policy-$n.bin"; done
go run ./cmd/collectedges "$tmp/edges.bin" "$tmp/edge.bin" > "$tmp/edge-teachers.jsonl"
cmp policy/edge.bin "$tmp/edge.bin"
cmp results/edge-teachers.jsonl "$tmp/edge-teachers.jsonl"
go run ./cmd/localcheck > "$tmp/local.jsonl"
cmp results/local.jsonl "$tmp/local.jsonl"
echo "Verified weights and isolated candidate measurements."
if [ "${1:-verify}" = verify ]; then exit 0; fi
out=$(mktemp -d "$PWD/replayed.XXXXXXXX")
echo "Saving new reports under $out"
cp -R go.mod cmd solver policy internal tools fixtures "$out/"
cd "$out"
mkdir results scratch
go run ./cmd/sweep -split 0 -n 4 > results/train.jsonl
go run ./cmd/learnpolicy results/train.jsonl scratch
for n in 08 19 22; do cmp "scratch/policy-$n.bin" "policy/policy-$n.bin"; done
go run ./cmd/sweep -split 1 -n 3 > results/validation.jsonl
go run ./cmd/sweep -split 2 -n 4 -stock > results/test.jsonl
for part in train validation test;do
  go run ./cmd/compare "results/$part.jsonl" > "results/$part-ranking.jsonl"
done
go run ./cmd/compare -ms 2500 results/test.jsonl > results/test-capped.jsonl
python3 tools/summarize.py train validation test
go run ./cmd/localcheck > results/local.jsonl
python3 tools/local_summary.py
if [ "$1" = all ];then
  ./tools/prepare.sh
  cmp fixtures/matrix.json scratch/qa/matrix.json
  go run ./cmd/external scratch/qa >results/external.jsonl
  go run ./cmd/compare results/external.jsonl >results/external-ranking.jsonl
  go run ./cmd/compare -ms 8000 results/external.jsonl >results/external-capped.jsonl
  python3 tools/summarize.py external
  python3 tools/audit_reference.py
fi
rm -r -- "$out/scratch"
