#!/bin/sh
# Run from any directory. Never overwrite the released artifacts.
set -eu
cd "$(dirname "$0")/../.."
out=$(mktemp -d "${TMPDIR:-/tmp}/proposal-replay.XXXXXXXX")
trap 'rm -r -- "$out"' EXIT
report=results/proposals
old="$report/round1"
go version
go build -o "$out/study" ./cmd/proposalstudy
"$out/study" -mode train -model "$out/new.mfc" -json "$out/new.json" > "$out/training.json"
cmp proposal/structural.mfc "$out/new.mfc"
cmp proposal/structural.json "$out/new.json"
cmp "$report/training.json" "$out/training.json"
for mode in dev holdout stress; do
    "$out/study" -mode "$mode" -model "$out/new.mfc" > "$out/$mode.json"
    cmp "$report/$mode.json" "$out/$mode.json"
done
echo "Verified current weights, manifests and scores"
# The first surface generator was compiled before the new laws were
# added. Restore its arithmetic in a temporary Go overlay for that fit.
patch -s -o "$out/first.go" internal/proposallab/shapes.go < "$old/generator.patch"
# Overlay paths are relative to the build working directory.
printf '{"Replace":{"internal/proposallab/shapes.go":"%s/first.go"}}\n' "$out" > "$out/overlay.json"
go run -overlay "$out/overlay.json" ./cmd/proposalstudy -mode train-v1 -model "$out/first.mfc" > "$out/first-train.json"
cmp "$old/training.json" "$out/first-train.json"
cmp "$old/structural.mfc" "$out/first.mfc"
for mode in dev holdout-v1 holdout; do
    case "$mode" in
        dev) file=dev ;;
        holdout-v1) file=holdout ;;
        holdout) file=on-challenge ;;
    esac
    "$out/study" -mode "$mode" -model "$out/first.mfc" > "$out/first-$file.json"
    cmp "$old/$file.json" "$out/first-$file.json"
done
echo "Verified archived experiment and matched comparison"
