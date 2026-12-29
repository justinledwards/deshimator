#!/bin/zsh
cd "$(dirname "$0")" || exit 1
go run ./cmd/deshimator serve &
pid=$!
trap 'kill "$pid" 2>/dev/null' EXIT INT TERM
for i in {1..60}; do
  if curl -fsS http://127.0.0.1:48921/ >/dev/null 2>&1; then open http://127.0.0.1:48921/; break; fi
  sleep 1
done
wait "$pid"
