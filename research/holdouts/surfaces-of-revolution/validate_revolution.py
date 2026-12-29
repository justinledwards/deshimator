#!/usr/bin/env python3
"""Independent validation driver for closed-surface-of-revolution fixtures.

Generates/loads the independent STL fixtures, runs:
  1. cmd/revolutionbench directly (candidate only, including negative controls),
  2. the normal CLI `pack -auto-structural` + `unpack` path on positive fixtures,
  3. normal CLI priority checks on negative controls (extrusion first, then
     revolution rejection + generic curve-field fallback warning).
Writes one validation JSON with fixture hashes, metrics, residuals and replay
SHA-256 results.

Usage (from repo root, with a writable TMPDIR/GOCACHE in restricted shells):
  python3 research/holdouts/surfaces-of-revolution/validate_revolution.py \
      --fixtures /tmp/Deshimator-revolution-fixtures \
      --output research/holdouts/surfaces-of-revolution/validation.json
"""
import argparse
import hashlib
import json
import math
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import time

HERE = pathlib.Path(__file__).resolve().parent
ROOT = HERE.parents[2]


def sha256_file(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def run(cmd, cwd=ROOT, timeout=180):
    start = time.time()
    p = subprocess.run(cmd, cwd=str(cwd), stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, timeout=timeout)
    return {
        "command": " ".join(str(x) for x in cmd),
        "returncode": p.returncode,
        "stdout": p.stdout.strip(),
        "stderr": p.stderr.strip(),
        "wallMS": round((time.time() - start) * 1000.0, 3),
    }


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--fixtures", default="/tmp/Deshimator-revolution-fixtures")
    ap.add_argument("--output", default=str(HERE / "validation.json"))
    ap.add_argument("--detail", type=int, default=8000)
    ap.add_argument("--build-dir", default="")
    args = ap.parse_args()
    fixtures_dir = pathlib.Path(args.fixtures).resolve()
    manifest_path = fixtures_dir / "manifest.json"
    if not manifest_path.exists():
        g = run([sys.executable, str(HERE / "gen_revolution_fixtures.py"), str(fixtures_dir)])
        if g["returncode"] != 0:
            raise SystemExit("fixture generation failed: " + g["stderr"])
    manifest = json.loads(manifest_path.read_text())
    build_dir = pathlib.Path(args.build_dir) if args.build_dir else pathlib.Path(tempfile.mkdtemp(prefix="deshimator-rev-bin-"))
    build_dir.mkdir(parents=True, exist_ok=True)
    desh_bin = build_dir / "deshimator"
    rev_bin = build_dir / "revolutionbench"
    builds = []
    for target, out in [("./cmd/deshimator", desh_bin), ("./cmd/revolutionbench", rev_bin)]:
        r = run(["go", "build", "-o", str(out), target], timeout=300)
        builds.append(r)
        if r["returncode"] != 0:
            raise SystemExit(f"build {target} failed: {r['stderr']}")

    results = []
    summary = {
        "fixtures": len(manifest["fixtures"]),
        "positiveFixtures": 0,
        "positiveDirectGeometryPassed": 0,
        "positiveDirectReplayByteIdentical": 0,
        "positiveCLIAnalyticRevolution": 0,
        "positiveCLIGeometryPassed": 0,
        "positiveCLIReplaySHA256Match": 0,
        "negativeFixtures": 0,
        "negativeDirectDeclined": 0,
        "negativeCLIExtrusionOrderPreserved": 0,
        "negativeCLIFallbackWarning": 0,
    }
    scratch = pathlib.Path(tempfile.mkdtemp(prefix="deshimator-rev-validation-"))
    try:
        for fx in manifest["fixtures"]:
            name = fx["name"]
            stl = fixtures_dir / (name + ".stl")
            entry = {
                "name": name,
                "category": fx["category"],
                "expected_model": fx.get("expected_model"),
                "expected_cli_mode": fx.get("expected_cli_mode"),
                "input_triangles": fx["input_triangles"],
                "transform": fx["transform"],
                "bounds": fx["bounds"],
                "stl_sha256": sha256_file(stl),
                "stl_bytes": os.path.getsize(stl),
            }
            target = max(4, int(math.ceil(0.75 * fx["input_triangles"])))
            direct_report = scratch / (name + "-direct-report.json")
            direct_stl = scratch / (name + "-direct.stl")
            direct = run([
                str(rev_bin), "-in", str(stl), "-relative", ".00277", "-target", str(target),
                "-detail", str(args.detail), "-report", str(direct_report), "-out", str(direct_stl),
            ])
            drep = json.loads(direct_report.read_text()) if direct_report.exists() else None
            entry["directRevolution"] = {"process": direct, "report": drep}
            if fx["category"] == "positive":
                summary["positiveFixtures"] += 1
                ok = (
                    direct["returncode"] == 0 and drep is not None and not drep.get("declined", True)
                    and drep.get("mode") == "analytic-revolution"
                    and drep.get("model") == fx["expected_model"]
                    and drep.get("geometryPassed") is True
                    and drep.get("sourceFree") is True
                    and drep.get("dimensions", {}).get("Passed") is True
                    and drep.get("volume", {}).get("Applicable") is True
                    and drep.get("volume", {}).get("Passed") is True
                    and drep.get("replay", {}).get("byteIdentical") is True
                )
                if ok:
                    summary["positiveDirectGeometryPassed"] += 1
                    if drep["replay"]["byteIdentical"]:
                        summary["positiveDirectReplayByteIdentical"] += 1
                # Normal CLI pack -> unpack replay.
                prefix = scratch / (name + "-cli")
                pack = run([
                    str(desh_bin), "pack", "-in", str(stl), "-auto-structural",
                    "-relative-goal", ".00277", "-target", str(target), "-detail", str(args.detail),
                    "-out", str(prefix),
                ], timeout=300)
                creport_path = pathlib.Path(str(prefix) + "-report.json")
                creport = json.loads(creport_path.read_text()) if creport_path.exists() else None
                dsh_path = pathlib.Path(str(prefix) + ".dsh.gz")
                pack_stl = pathlib.Path(str(prefix) + ".stl")
                replay_stl = scratch / (name + "-replay.stl")
                unpack = run([str(desh_bin), "unpack", "-in", str(dsh_path), "-out", str(replay_stl)], timeout=120) if dsh_path.exists() else None
                pack_sha = sha256_file(pack_stl) if pack_stl.exists() else None
                replay_sha = sha256_file(replay_stl) if replay_stl.exists() else None
                cli = {
                    "pack": pack,
                    "unpack": unpack,
                    "mode": creport.get("Mode") if creport else None,
                    "geometryPassed": creport.get("GeometryPassed") if creport else None,
                    "targetMet": creport.get("TargetMet") if creport else None,
                    "reduced": creport.get("Reduced") if creport else None,
                    "accepted": creport.get("Accepted") if creport else None,
                    "sourceFree": creport.get("SourceFree") if creport else None,
                    "warnings": creport.get("Warnings") if creport else None,
                    "dimensionsPassed": creport.get("Dimensions", {}).get("Passed") if creport else None,
                    "volumeApplicable": creport.get("Volume", {}).get("Applicable") if creport else None,
                    "volumePassed": creport.get("Volume", {}).get("Passed") if creport else None,
                    "inputTriangles": creport.get("Input", {}).get("Triangles") if creport else None,
                    "outputTriangles": creport.get("Output", {}).get("Triangles") if creport else None,
                    "target": target,
                    "recipeBytes": os.path.getsize(dsh_path) if dsh_path.exists() else None,
                    "stlBytes": os.path.getsize(pack_stl) if pack_stl.exists() else None,
                    "packSTLSHA256": pack_sha,
                    "replaySTLSHA256": replay_sha,
                    "replaySHA256Match": bool(pack_sha and replay_sha and pack_sha == replay_sha),
                    "elapsedMS": creport.get("ElapsedMS") if creport else None,
                    "areaP95": creport.get("Detail", {}).get("Area", {}).get("P95") if creport else None,
                    "reverseAreaP95": creport.get("Detail", {}).get("ReverseArea", {}).get("P95") if creport else None,
                }
                entry["cliAutoStructural"] = cli
                if pack["returncode"] == 0 and creport is not None:
                    if creport.get("Mode") == "analytic-revolution":
                        summary["positiveCLIAnalyticRevolution"] += 1
                    if creport.get("GeometryPassed") is True:
                        summary["positiveCLIGeometryPassed"] += 1
                    if cli["replaySHA256Match"]:
                        summary["positiveCLIReplaySHA256Match"] += 1
                if not ok:
                    raise SystemExit(f"positive fixture {name} failed direct validation: {direct['stdout']} {direct['stderr']}")
            else:
                summary["negativeFixtures"] += 1
                declined = (
                    direct["returncode"] == 2 and drep is not None and drep.get("declined") is True
                    and isinstance(drep.get("error"), str) and "revolution" in drep["error"]
                )
                if declined:
                    summary["negativeDirectDeclined"] += 1
                else:
                    raise SystemExit(f"negative fixture {name} was not declined by direct revolution candidate: {drep}")
                # Normal CLI priority check: extrusion-shaped negatives keep
                # analytic-extrusion; freeform negatives show the explicit
                # revolution rejection warning and curve-field fallback.
                prefix = scratch / (name + "-cli")
                pack_target = max(4, int(math.ceil(0.75 * fx["input_triangles"])))
                pack = run([
                    str(desh_bin), "pack", "-in", str(stl), "-auto-structural",
                    "-relative-goal", ".00277", "-target", str(pack_target), "-attempts", "1",
                    "-out", str(prefix),
                ], timeout=300)
                creport_path = pathlib.Path(str(prefix) + "-report.json")
                creport = json.loads(creport_path.read_text()) if creport_path.exists() else None
                warnings = creport.get("Warnings", []) if creport else []
                cli = {
                    "pack": pack,
                    "mode": creport.get("Mode") if creport else None,
                    "geometryPassed": creport.get("GeometryPassed") if creport else None,
                    "accepted": creport.get("Accepted") if creport else None,
                    "sourceFree": creport.get("SourceFree") if creport else None,
                    "warnings": warnings,
                    "outputTriangles": creport.get("Output", {}).get("Triangles") if creport else None,
                    "inputTriangles": creport.get("Input", {}).get("Triangles") if creport else None,
                    "recipeBytes": os.path.getsize(str(prefix) + ".dsh.gz") if os.path.exists(str(prefix) + ".dsh.gz") else None,
                    "elapsedMS": creport.get("ElapsedMS") if creport else None,
                }
                entry["cliAutoStructural"] = cli
                if fx["expected_cli_mode"] == "analytic-extrusion":
                    if pack["returncode"] == 0 and creport is not None and creport.get("Mode") == "analytic-extrusion" and creport.get("GeometryPassed") is True:
                        summary["negativeCLIExtrusionOrderPreserved"] += 1
                    else:
                        raise SystemExit(f"negative extrusion-shaped fixture {name} did not preserve extrusion priority: {cli}")
                else:
                    has_warn = any(
                        "Surface of revolution candidate rejected" in w and "trying general curve field" in w
                        for w in warnings
                    )
                    if pack["returncode"] == 0 and creport is not None and creport.get("Mode") == "curve-field" and has_warn:
                        summary["negativeCLIFallbackWarning"] += 1
                    elif pack["returncode"] != 0 and "Surface of revolution" in pack["stderr"]:
                        # Accept explicit CLI failure only if the warning was emitted to stderr; otherwise record it.
                        entry["cliFallbackNote"] = "pack exited non-zero; see stderr"
                    else:
                        # Keep recording; freeform fallback failures are expected and independent.
                        entry["cliFallbackNote"] = "generic curve-field fallback did not return a warned curve-field report"
            results.append(entry)
    finally:
        shutil.rmtree(scratch, ignore_errors=True)
        if not args.build_dir:
            shutil.rmtree(build_dir, ignore_errors=True)

    out = {
        "task": "closed surfaces of revolution opt-in structural candidate",
        "generator": "gen_revolution_fixtures.py",
        "validation_script": "validate_revolution.py",
        "commands": {
            "generate": "python3 research/holdouts/surfaces-of-revolution/gen_revolution_fixtures.py /tmp/Deshimator-revolution-fixtures",
            "validate": "python3 research/holdouts/surfaces-of-revolution/validate_revolution.py --fixtures /tmp/Deshimator-revolution-fixtures --output research/holdouts/surfaces-of-revolution/validation.json",
            "unit_tests": "go test ./solver ./cmd/...",
        },
        "builds": builds,
        "summary": summary,
        "fixtures": results,
    }
    pathlib.Path(args.output).write_text(json.dumps(out, indent=2, sort_keys=False))
    print(json.dumps(summary, indent=2))
    print("wrote", args.output)
    if summary["positiveFixtures"] != summary["positiveDirectGeometryPassed"] or \
       summary["positiveFixtures"] != summary["positiveDirectReplayByteIdentical"] or \
       summary["positiveFixtures"] != summary["positiveCLIAnalyticRevolution"] or \
       summary["positiveFixtures"] != summary["positiveCLIGeometryPassed"] or \
       summary["positiveFixtures"] != summary["positiveCLIReplaySHA256Match"] or \
       summary["negativeFixtures"] != summary["negativeDirectDeclined"]:
        raise SystemExit("validation summary has failures")


if __name__ == "__main__":
    main()
