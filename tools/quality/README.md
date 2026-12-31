# Quality gates and debt baseline

This is a regression check, not proof of geometric correctness. It does not change the solver, drop independent mesh QA, automatically remove code, or treat coverage as reachability. The pinned Go version is required because the current Staticcheck release candidate cannot read Go 1.27 export data.

## Run locally

```sh
GOTOOLCHAIN=go1.26.3 go install honnef.co/go/tools/cmd/staticcheck@v0.8.0-rc.1
GOTOOLCHAIN=go1.26.3 go install golang.org/x/tools/cmd/deadcode@v0.49.0
export PATH="$(go env GOPATH)/bin:$PATH"
# Use uvx, or install treepeat==0.9.0 in an isolated environment on PATH.
python3 tools/quality/check.py
```

The check runs gofmt, vet, tests with statement coverage, Staticcheck, Go deadcode including test roots, and Treepeat. It fails on **new** diagnostics, counting repeated findings even when line numbers move. The tracked JSON is the reviewed debt baseline, not a blanket exclusion or severity override. Analyzer crashes/compile errors are hard failures. A strict 95% Treepeat scan of production Go symbols gates new pairs; 85% is exploratory and printed for review. Similarity is not proof of semantic equivalence. CLI process tests can miss coverage unless instrumented, so coverage is reported, not a release threshold.

If a baseline finding is resolved, remove that fingerprint from `baseline.json` after review. Explicitly regenerating with `--write-baseline` requires code review of the diff and is prohibited in CI. Do not regenerate blindly to clear failures. New code still needs mesh accuracy, contact, topology, and actual written-output qualification.

## Baseline disposition

Initial baseline c76db57: 31 Staticcheck findings (23 unused declarations, 8 style/simplification), 27 deadcode functions including tests, 1 strict similarity pair. These are not 59 independent bugs; tools overlap.

- **Potentially reusable:** component split/weld/separation, source repair and contact diagnostics, station-count and angle helpers, stream/measurement API: see GitHub issues #11–14.
- **Review before removing:** unused heap fields and methods, planar and clipping helpers, public compatibility entry points, and unused predicates. Robust predicates deserve mixed-trim and collision review; do not remove or re-enable blindly.
- **Style cleanups:** HTTP status constants, error-string capitalization, trivial nil check and declaration simplifications can be handled separately; avoid changing error contracts unintentionally.
- **CLI/coverage:** no attempt to infer unused CLI branches from coverage; add real invocation/HTTP subprocess coverage as part of #14.

The separate experimental primitive checkpoint 51a92da introduced no additional Staticcheck/deadcode findings; at 85% Treepeat detected a new angle-helper similarity (issue #13). This quality branch leaves worker-owned solver sources untouched.
