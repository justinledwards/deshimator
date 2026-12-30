#!/usr/bin/env python3
"""Pinned, regression-only Go analysis; existing debt remains visible and reviewable."""
from __future__ import annotations

import argparse
from collections import Counter
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[2]
BASELINE = ROOT / "tools/quality/baseline.json"
TOOLCHAIN = "go1.26.3"
ENV = dict(os.environ, GOTOOLCHAIN=TOOLCHAIN)


def run(args, *, cwd=ROOT, allowed=(0,), capture=True, env=ENV):
    result = subprocess.run(args, cwd=cwd, env=env, text=True,
                            capture_output=capture, check=False)
    if result.returncode not in allowed:
        if capture:
            print(result.stdout, end="")
            print(result.stderr, end="")
        raise SystemExit(f"Tool failed ({result.returncode}): {args[0]}")
    return result


def relative(path, base):
    return Path(path).resolve().relative_to(base.resolve()).as_posix()


def file_name(path, base):
    p = Path(path)
    if not p.is_absolute():
        p = base / p
    return relative(p, base)


def tracked_go():
    raw = run(["git", "ls-files", "-z", "--", "*.go"]).stdout
    return [p for p in raw.split("\0") if p]


def find_tool(name):
    path = shutil.which(name)
    if path:
        return path
    raise SystemExit(f"Missing {name}; install the pinned tools in tools/quality/README.md")


def static_findings():
    r = run([find_tool("staticcheck"), "-f", "json", "./..."], allowed=(0, 1))
    if r.stderr.strip():
        raise SystemExit("Staticcheck emitted diagnostics outside JSON: " + r.stderr)
    matches = []
    for line in r.stdout.splitlines():
        issue = json.loads(line)
        # Analyzer/compile failure must never be accepted as baseline debt.
        code = issue.get("code", "")
        if not code or code == "compile":
            raise SystemExit(f"Staticcheck did not analyze successfully: {issue}")
        matches.append(f'{code} | {file_name(issue["location"]["file"], ROOT)} | {issue["message"]}')
    if bool(matches) != bool(r.returncode):
        raise SystemExit("Staticcheck exit code and parsed diagnostics disagree")
    return sorted(matches)


def dead_findings():
    r = run([find_tool("deadcode"), "-test", "-json", "./..."])
    if r.stderr.strip():
        raise SystemExit("Deadcode emitted unexpected stderr: " + r.stderr)
    packages = json.loads(r.stdout or "[]")
    return sorted(f'{p["Path"]} | {file_name(f["Position"]["File"], ROOT)} | {f["Name"]}'
                  for p in packages for f in p.get("Funcs", []))


def treepeat_findings(files, tmp, similarity, min_lines):
    # Analyze precisely shipped Go source, not fixture copies, research data or tests.
    source = tmp / "production"
    if not source.exists():
        for f in files:
            if f.endswith("_test.go"):
                continue
            dest = source / f
            dest.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(ROOT / f, dest)
    executable = shutil.which("treepeat")
    command = [executable] if executable else [find_tool("uvx"), "--quiet", "--from", "treepeat==0.9.0", "treepeat"]
    output = tmp / f"treepeat-{similarity}.sarif"
    run(command + ["detect", "--similarity", str(similarity), "--min-lines",
                   str(min_lines), "--format", "sarif", "--output", str(output), str(source)])
    findings = []
    for report in json.loads(output.read_text())["runs"]:
        for result in report.get("results", []):
            regions = result["properties"]["regions"]
            if len(regions) < 2:
                raise SystemExit("Unexpected Treepeat report: missing region pair")
            # Symbol fingerprints avoid line-number churn; unnamed regions use exact
            # normalized content, so edits to an existing cluster require review.
            cluster = []
            for region in regions:
                fp = file_name(region["path"], source)
                name = region.get("name")
                if not name or name.lower() == "anonymous":
                    import hashlib
                    lines = (source / fp).read_text().splitlines()
                    chunk = " ".join(" ".join(lines[region["startLine"]-1:region["endLine"]]).split())
                    name = "sha256:" + hashlib.sha256(chunk.encode()).hexdigest()
                cluster.append(f'{fp}:{region["type"]}:{name}')
            # For a cluster, track all distinct pairs. Splits/merges cannot hide a new pair.
            cluster.sort()
            findings.extend(f"{x} ~ {y}" for i, x in enumerate(cluster) for y in cluster[i+1:])
    return sorted(findings)


def compare(previous, current):
    return list(sorted((Counter(current) - Counter(previous)).elements())), list(sorted((Counter(previous) - Counter(current)).elements()))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--write-baseline", action="store_true",
                        help="Explicitly replace baseline after review (never in CI)")
    parser.add_argument("--analyze-only", action="store_true", help="Skip tests/vet for local analyzer debugging only")
    args = parser.parse_args()
    files = tracked_go()
    if not files:
        raise SystemExit("No tracked Go source; run in the repository")
    if not args.analyze_only:
        goroot = run(["go", "env", "GOROOT"]).stdout.strip()
        formatted = run([str(Path(goroot)/"bin/gofmt"), "-l", *files]).stdout.strip()
        if formatted:
            raise SystemExit("gofmt required:\n" + formatted)
        run(["go", "vet", "./..."], capture=False)
    with tempfile.TemporaryDirectory(prefix="deshimator-quality-") as directory:
        tmp = Path(directory)
        if not args.analyze_only:
            run(["go", "test", "-count=1", f"-coverprofile={tmp / 'coverage.out'}", "./..."], capture=False)
            summary = run(["go", "tool", "cover", "-func", str(tmp / "coverage.out")]).stdout
            print(summary.splitlines()[-1], flush=True)
        current = {"staticcheck": static_findings(), "deadcode": dead_findings(),
                   "treepeat95": treepeat_findings(files, tmp, 95, 8)}
        exploratory = treepeat_findings(files, tmp, 85, 6)
        print(f"Treepeat 85%/6-line exploratory pairs: {len(exploratory)} (review only)")
        for row in exploratory:
            print("  " + row)
    if args.write_baseline:
        if os.environ.get("CI"):
            raise SystemExit("Baseline updates are not permitted in CI")
        BASELINE.write_text(json.dumps(current, indent=2) + "\n")
        for name, rows in current.items():
            print(f"{name}: saved {len(rows)} explicitly reviewed findings")
        return
    baseline = json.loads(BASELINE.read_text())
    if set(baseline) != set(current):
        raise SystemExit("Baseline tool keys do not match; review and update explicitly")
    failed = False
    for name, findings in current.items():
        new, resolved = compare(baseline[name], findings)
        print(f"{name}: {len(findings)} current; {len(new)} new; {len(resolved)} gone")
        for value in new:
            print("  NEW: " + value)
        for value in resolved:
            print("  RESOLVED/CHANGED: " + value)
        if new:
            failed = True
    if failed:
        raise SystemExit("New quality findings: investigate; do not regenerate baseline blindly")


if __name__ == "__main__":
    main()
