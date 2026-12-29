# meshfeatures for Go

Start with [the API, results and reproduction guide](results/proposals/README.md). The embedded structural proposer ranks candidates for independent geometric fitting. The original contextual feature classifier is included too.

Run `go test ./...` from this directory with Go 1.24 or newer. Use `go run ./cmd/propose -in part.stl` to get ranked JSON. The module is self-contained and uses the standard library. The external STL and the wider research workspace are omitted.
