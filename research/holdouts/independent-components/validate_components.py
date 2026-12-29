#!/usr/bin/env python3
"""Independent validation driver for multi-component reconstruction fixtures.

Runs the normal CLI (`deshimator pack -auto-structural` and `unpack`) against
independent binary STL fixtures, checks per-component and combined gates,
strict 30% triangle targets, low-budget negatives, byte-identical replay, DSHC1
container contents, and explicit rejection + fallback warnings for negative
controls. Writes one validation JSON with hashes, sizes, timings and status.

Usage (from repo root):
  python3 research/holdouts/independent-components/validate_components.py \
      --fixtures research/holdouts/independent-components/fixtures \
      --output research/holdouts/independent-components/validation.json
"""
import argparse
import gzip
import hashlib
import json
import math
import os
import pathlib
import shutil
import struct
import subprocess
import sys
import tempfile
import time

HERE = pathlib.Path(__file__).resolve().parent
ROOT = HERE.parents[2]
ALLOWED_SUBMAGICS = {"DSHX1", "DSHX2", "DSHR1", "DSHS1", "DSHS2", "DSHM2", "DSHM3"}


def sha256_file(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def run(cmd, cwd=ROOT, timeout=240):
    start = time.time()
    p = subprocess.run([str(x) for x in cmd], cwd=str(cwd), stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, timeout=timeout)
    return {
        "command": " ".join(str(x) for x in cmd),
        "returncode": p.returncode,
        "stdout": p.stdout.strip(),
        "stderr": p.stderr.strip(),
        "wallMS": round((time.time() - start) * 1000.0, 3),
    }


def parse_dshc(raw):
    """Parse the uncompressed DSHC1 container enough to audit component count
    and sub-recipe magics without using Go solver code."""
    if len(raw) < 12 or raw[:8] != b"DSHC1\x00\x00\x00":
        raise ValueError("not DSHC1")
    count = struct.unpack("<I", raw[8:12])[0]
    off = 12
    entries = []
    for i in range(count):
        if off + 12 * 8 + 4 > len(raw):
            raise ValueError(f"truncated DSHC1 entry {i}")
        hdr = struct.unpack("<12d", raw[off:off + 96])
        off += 96
        r = hdr[:9]
        det = r[0] * (r[4] * r[8] - r[5] * r[7]) - r[1] * (r[3] * r[8] - r[5] * r[6]) + r[2] * (r[3] * r[7] - r[4] * r[6])
        if abs(det - 1.0) > 1e-8:
            raise ValueError(f"entry {i} is not a rigid rotation")
        sublen = struct.unpack("<I", raw[off:off + 4])[0]
        off += 4
        if sublen == 0 or off + sublen > len(raw):
            raise ValueError(f"truncated DSHC1 sub-recipe {i}")
        sub = raw[off:off + sublen]
        off += sublen
        magic = sub[:8].split(b"\x00")[0].decode("ascii", "replace")
        entries.append({"magic": magic, "bytes": sublen, "translation": list(hdr[9:12])})
    if off != len(raw):
        raise ValueError("trailing bytes in DSHC1")
    return entries


def summarize_component(c):
    return {
        "index": c.get("Index"),
        "mode": c.get("Mode"),
        "subRecipeMagic": c.get("SubRecipeMagic"),
        "subRecipeBytes": c.get("SubRecipeBytes"),
        "inputTriangles": c.get("InputTriangles"),
        "outputTriangles": c.get("OutputTriangles"),
        "target": c.get("Target"),
        "inputShare": c.get("InputShare"),
        "geometryPassed": c.get("GeometryPassed"),
        "targetMet": c.get("TargetMet"),
        "reduced": c.get("Reduced"),
        "accepted": c.get("Accepted"),
        "inputComponents": c.get("Input", {}).get("Components"),
        "outputComponents": c.get("Output", {}).get("Components"),
        "inputEuler": c.get("Input", {}).get("Euler"),
        "outputEuler": c.get("Output", {}).get("Euler"),
        "outputBoundary": c.get("Output", {}).get("Boundary"),
        "outputNonManifold": c.get("Output", {}).get("NonManifold"),
        "outputDegenerate": c.get("Output", {}).get("Degenerate"),
        "outputDuplicateFaces": c.get("Output", {}).get("DuplicateFaces"),
        "dimensionsPassed": c.get("Dimensions", {}).get("Passed"),
        "dimensionMaxError": c.get("Dimensions", {}).get("MaxError"),
        "volumeApplicable": c.get("Volume", {}).get("Applicable"),
        "volumePassed": c.get("Volume", {}).get("Passed"),
        "volumeRelativeChangePercent": c.get("Volume", {}).get("RelativeChangePercent"),
        "crossings": c.get("Validation", {}).get("Crossings"),
        "pinched": c.get("OutputPinchedVertices"),
        "winding": c.get("OutputWindingErrors"),
        "areaP95": c.get("SourceUnitsP95"),
        "worstLocalP95": c.get("WorstLocalP95"),
        "sourceUnitGoal": c.get("SourceUnitGoal"),
        "componentMS": c.get("ComponentMS"),
        "warnings": c.get("Warnings"),
        "transformTranslation": c.get("Transform", {}).get("Translation"),
    }


def component_gates_ok(c):
    return (
        c.get("GeometryPassed") is True
        and c.get("Input", {}).get("Components") == 1
        and c.get("Output", {}).get("Components") == 1
        and c.get("Output", {}).get("Euler") == c.get("Input", {}).get("Euler")
        and c.get("Output", {}).get("Boundary") == 0
        and c.get("Output", {}).get("NonManifold") == 0
        and c.get("Output", {}).get("Degenerate") == 0
        and c.get("Output", {}).get("DuplicateFaces") == 0
        and c.get("Dimensions", {}).get("Passed") is True
        and c.get("Volume", {}).get("Applicable") is True
        and c.get("Volume", {}).get("Passed") is True
        and c.get("Validation", {}).get("Crossings") == 0
        and c.get("SourcePinchedVertices") == 0
        and c.get("SourceWindingErrors") == 0
        and c.get("OutputPinchedVertices") == 0
        and c.get("OutputWindingErrors") == 0
        and c.get("SourceUnitsP95", 1e9) <= c.get("SourceUnitGoal", -1)
        and c.get("WorstLocalP95", 1e9) <= c.get("SourceUnitGoal", -1)
        and c.get("SubRecipeMagic") in ALLOWED_SUBMAGICS
        and c.get("SubRecipeBytes", 0) > 0
    )


def combined_gates_ok(rep, expected_components, goal):
    s = rep.get("ComponentSummary") or {}
    out = rep.get("Output") or {}
    inp = rep.get("Input") or {}
    d = rep.get("Detail") or {}
    worst = 0.0
    for b in d.get("WorstBins") or []:
        worst = max(worst, (b.get("Stats") or {}).get("P95", 0.0))
    return (
        rep.get("Mode") == "analytic-components"
        and rep.get("SourceFree") is True
        and rep.get("GeometryPassed") is True
        and rep.get("Dimensions", {}).get("Passed") is True
        and rep.get("Volume", {}).get("Applicable") is True
        and rep.get("Volume", {}).get("Passed") is True
        and rep.get("Validation", {}).get("Crossings") == 0
        and rep.get("OutputPinchedVertices") == 0
        and rep.get("OutputWindingErrors") == 0
        and inp.get("Components") == expected_components
        and out.get("Components") == expected_components
        and out.get("Euler") == inp.get("Euler")
        and out.get("Boundary") == 0
        and out.get("NonManifold") == 0
        and out.get("Degenerate") == 0
        and out.get("DuplicateFaces") == 0
        and s.get("ComponentCountMatched") is True
        and s.get("AllComponentsGeometryPassed") is True
        and s.get("CombinedGeometryPassed") is True
        and s.get("CrossComponentCrossings") == 0
        and s.get("CombinedCrossings") == 0
        and s.get("AllocatedTargetSum") == rep.get("TriangleGoal")
        and rep.get("SourceUnitsP95", 1e9) <= goal
        and rep.get("WorstLocalP95", 1e9) <= goal
        and worst * (rep.get("Transform", {}).get("Scale") or 1.0) <= goal + 1e-12
        and len(rep.get("Components") or []) == expected_components
    )


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--fixtures", default=str(HERE / "fixtures"))
    ap.add_argument("--output", default=str(HERE / "validation.json"))
    ap.add_argument("--detail", type=int, default=3000)
    ap.add_argument("--fraction", type=float, default=0.30)
    ap.add_argument("--build-dir", default="")
    args = ap.parse_args()
    fixtures_dir = pathlib.Path(args.fixtures).resolve()
    manifest_path = fixtures_dir / "manifest.json"
    need_generate = not manifest_path.exists()
    if not need_generate:
        probe = json.loads(manifest_path.read_text())
        need_generate = any(not (fixtures_dir / (fx["name"] + ".stl")).exists() for fx in probe.get("fixtures", []))
    if need_generate:
        g = run([sys.executable, str(HERE / "gen_components.py"), str(fixtures_dir)])
        if g["returncode"] != 0:
            raise SystemExit("fixture generation failed: " + g["stderr"])
    manifest = json.loads(manifest_path.read_text())
    build_dir = pathlib.Path(args.build_dir).resolve() if args.build_dir else pathlib.Path(tempfile.mkdtemp(prefix="deshimator-components-bin-"))
    build_dir.mkdir(parents=True, exist_ok=True)
    desh_bin = build_dir / "deshimator"
    build = run(["go", "build", "-o", str(desh_bin), "./cmd/deshimator"], timeout=300)
    if build["returncode"] != 0:
        raise SystemExit("go build ./cmd/deshimator failed: " + build["stderr"])

    scratch = pathlib.Path(tempfile.mkdtemp(prefix="deshimator-components-validation-"))
    summary = {
        "fixtureCount": len(manifest["fixtures"]),
        "positiveFixtures": 0,
        "positiveGeometryPassed": 0,
        "positiveComponentCountExact": 0,
        "positiveAllComponentGates": 0,
        "positiveCombinedGates": 0,
        "positiveStrictTargetAccepted": 0,
        "positiveGeometryOnlyTargetMissed": 0,
        "positiveReplaySHA256Match": 0,
        "positiveDSHC1AuditPassed": 0,
        "lowBudgetChecks": 0,
        "lowBudgetGeometryPassedTargetNotMet": 0,
        "negativeFixtures": 0,
        "negativeExplicitRejectionWarning": 0,
        "negativeNoComponentAcceptance": 0,
        "negativeFallbackNotAccepted": 0,
    }
    results = []
    try:
        for fx in manifest["fixtures"]:
            name = fx["name"]
            stl = fixtures_dir / (name + ".stl")
            raw = stl.read_bytes()
            entry = {
                "name": name,
                "category": fx["category"],
                "family": fx.get("family"),
                "variant": fx.get("variant"),
                "expected_components": fx["expected_components"],
                "input_triangles": fx["input_triangles"],
                "stl_bytes": len(raw),
                "stl_sha256": sha256_file(stl),
                "manifest_hash_match": hashlib.sha256(raw).hexdigest() == fx["stl_sha256"],
            }
            if fx["category"] == "positive":
                summary["positiveFixtures"] += 1
                target = max(4 * fx["expected_components"], int(math.ceil(args.fraction * fx["input_triangles"])))
                prefix = scratch / name
                pack = run([
                    desh_bin, "pack", "-in", stl, "-auto-structural",
                    "-relative-goal", ".00277", "-target", target,
                    "-detail", args.detail, "-out", prefix,
                ], timeout=300)
                report_path = pathlib.Path(str(prefix) + "-report.json")
                rep = json.loads(report_path.read_text()) if report_path.exists() else None
                dsh_path = pathlib.Path(str(prefix) + ".dsh.gz")
                pack_stl = pathlib.Path(str(prefix) + ".stl")
                replay_stl = scratch / (name + "-replay.stl")
                unpack = run([desh_bin, "unpack", "-in", dsh_path, "-out", replay_stl], timeout=120) if dsh_path.exists() else None
                pack_sha = sha256_file(pack_stl) if pack_stl.exists() else None
                replay_sha = sha256_file(replay_stl) if replay_stl.exists() else None
                replay_match = bool(pack_sha and replay_sha and pack_sha == replay_sha)
                audit_ok = False
                entries = None
                if dsh_path.exists():
                    try:
                        dsh_raw = gzip.open(dsh_path, "rb").read()
                        entries = parse_dshc(dsh_raw)
                        audit_ok = (
                            len(entries) == fx["expected_components"]
                            and all(e["magic"] in ALLOWED_SUBMAGICS for e in entries)
                            and rep is not None
                            and [e["magic"] for e in entries] == [c.get("SubRecipeMagic") for c in rep.get("Components") or []]
                        )
                    except Exception as e:
                        audit_ok = False
                        entries = {"error": str(e)}
                cli = {
                    "pack": pack,
                    "unpack": unpack,
                    "mode": rep.get("Mode") if rep else None,
                    "geometryPassed": rep.get("GeometryPassed") if rep else None,
                    "targetMet": rep.get("TargetMet") if rep else None,
                    "reduced": rep.get("Reduced") if rep else None,
                    "accepted": rep.get("Accepted") if rep else None,
                    "sourceFree": rep.get("SourceFree") if rep else None,
                    "warnings": rep.get("Warnings") if rep else None,
                    "inputTriangles": rep.get("Input", {}).get("Triangles") if rep else None,
                    "outputTriangles": rep.get("Output", {}).get("Triangles") if rep else None,
                    "target": target,
                    "triangleGoal": rep.get("TriangleGoal") if rep else None,
                    "allocatedTargetSum": (rep.get("ComponentSummary") or {}).get("AllocatedTargetSum") if rep else None,
                    "recipeBytes": os.path.getsize(dsh_path) if dsh_path.exists() else None,
                    "stlBytes": os.path.getsize(pack_stl) if pack_stl.exists() else None,
                    "packSTLSHA256": pack_sha,
                    "replaySTLSHA256": replay_sha,
                    "replaySHA256Match": replay_match,
                    "dshc1Entries": entries,
                    "dshc1AuditPassed": audit_ok,
                    "elapsedMS": rep.get("ElapsedMS") if rep else None,
                    "sourceUnitGoal": rep.get("SourceUnitGoal") if rep else None,
                    "sourceUnitsP95": rep.get("SourceUnitsP95") if rep else None,
                    "worstLocalP95": rep.get("WorstLocalP95") if rep else None,
                    "dimensionsPassed": rep.get("Dimensions", {}).get("Passed") if rep else None,
                    "volumeApplicable": rep.get("Volume", {}).get("Applicable") if rep else None,
                    "volumePassed": rep.get("Volume", {}).get("Passed") if rep else None,
                    "componentSummary": rep.get("ComponentSummary") if rep else None,
                    "components": [summarize_component(c) for c in (rep.get("Components") or [])] if rep else None,
                }
                entry["cli30Percent"] = cli
                if rep is not None and pack["returncode"] == 0:
                    if cli["geometryPassed"] is True:
                        summary["positiveGeometryPassed"] += 1
                    if len(rep.get("Components") or []) == fx["expected_components"] and rep.get("Output", {}).get("Components") == fx["expected_components"]:
                        summary["positiveComponentCountExact"] += 1
                    if all(component_gates_ok(c) for c in rep.get("Components") or []):
                        summary["positiveAllComponentGates"] += 1
                    if combined_gates_ok(rep, fx["expected_components"], rep.get("SourceUnitGoal", 0.0)):
                        summary["positiveCombinedGates"] += 1
                    if rep.get("Accepted") is True:
                        summary["positiveStrictTargetAccepted"] += 1
                    if rep.get("GeometryPassed") is True and rep.get("TargetMet") is False and rep.get("Accepted") is False:
                        summary["positiveGeometryOnlyTargetMissed"] += 1
                if replay_match:
                    summary["positiveReplaySHA256Match"] += 1
                if audit_ok:
                    summary["positiveDSHC1AuditPassed"] += 1

                # Low-budget negative: 4 triangles per component (minimum floor)
                # must preserve geometry while honestly failing target/accepted.
                if fx.get("variant") == "base" or name == "syn_disconnected_solids":
                    low_target = 4 * fx["expected_components"]
                    low_prefix = scratch / (name + "-low")
                    low = run([
                        desh_bin, "pack", "-in", stl, "-auto-structural",
                        "-relative-goal", ".00277", "-target", low_target,
                        "-detail", min(args.detail, 2000), "-out", low_prefix,
                    ], timeout=300)
                    low_rep_path = pathlib.Path(str(low_prefix) + "-report.json")
                    low_rep = json.loads(low_rep_path.read_text()) if low_rep_path.exists() else None
                    low_ok = bool(
                        low["returncode"] == 0 and low_rep is not None
                        and low_rep.get("Mode") == "analytic-components"
                        and low_rep.get("GeometryPassed") is True
                        and low_rep.get("TargetMet") is False
                        and low_rep.get("Accepted") is False
                        and len(low_rep.get("Components") or []) == fx["expected_components"]
                        and all(c.get("GeometryPassed") is True and c.get("TargetMet") is False and c.get("Target") == 4 for c in low_rep.get("Components") or [])
                        and (low_rep.get("ComponentSummary") or {}).get("AllocatedTargetSum") == low_target
                    )
                    summary["lowBudgetChecks"] += 1
                    if low_ok:
                        summary["lowBudgetGeometryPassedTargetNotMet"] += 1
                    entry["lowBudgetNegative"] = {
                        "target": low_target,
                        "ok": low_ok,
                        "process": low,
                        "mode": low_rep.get("Mode") if low_rep else None,
                        "geometryPassed": low_rep.get("GeometryPassed") if low_rep else None,
                        "targetMet": low_rep.get("TargetMet") if low_rep else None,
                        "accepted": low_rep.get("Accepted") if low_rep else None,
                        "warnings": low_rep.get("Warnings") if low_rep else None,
                        "components": [summarize_component(c) for c in (low_rep.get("Components") or [])] if low_rep else None,
                        "recipeBytes": os.path.getsize(str(low_prefix) + ".dsh.gz") if os.path.exists(str(low_prefix) + ".dsh.gz") else None,
                    }
            else:
                summary["negativeFixtures"] += 1
                expected_rel = fx.get("expected_relation", "")
                keyword = {"intersecting": "intersect", "touching": "touch", "nested": "nested"}.get(expected_rel, expected_rel)
                prefix = scratch / name
                pack = run([
                    desh_bin, "pack", "-in", stl, "-auto-structural",
                    "-relative-goal", ".00277", "-target", "100",
                    "-detail", min(args.detail, 1500), "-out", prefix,
                ], timeout=60)
                report_path = pathlib.Path(str(prefix) + "-report.json")
                rep = json.loads(report_path.read_text()) if report_path.exists() else None
                warnings = rep.get("Warnings") if rep else None
                combined_text = (json.dumps(warnings) if warnings else "") + " " + pack.get("stdout", "") + " " + pack.get("stderr", "")
                explicit = "Independent component reconstruction rejected" in combined_text and keyword in combined_text.lower()
                no_component = True if rep is None else rep.get("Mode") != "analytic-components"
                not_accepted = True if rep is None else rep.get("Accepted") is not True
                entry["negativeCLI"] = {
                    "expectedRelation": expected_rel,
                    "process": pack,
                    "mode": rep.get("Mode") if rep else None,
                    "geometryPassed": rep.get("GeometryPassed") if rep else None,
                    "targetMet": rep.get("TargetMet") if rep else None,
                    "accepted": rep.get("Accepted") if rep else None,
                    "warnings": warnings,
                    "explicitRejectionWarning": explicit,
                    "componentPathNotSelected": no_component,
                    "fallbackNotAccepted": not_accepted,
                }
                if explicit:
                    summary["negativeExplicitRejectionWarning"] += 1
                if no_component:
                    summary["negativeNoComponentAcceptance"] += 1
                if not_accepted:
                    summary["negativeFallbackNotAccepted"] += 1
            results.append(entry)
    finally:
        shutil.rmtree(scratch, ignore_errors=True)

    output = {
        "task": "independent component reconstruction",
        "fixtureDirectory": str(fixtures_dir),
        "detailSamples": args.detail,
        "targetFraction": args.fraction,
        "relativeGoal": 0.00277,
        "build": {"command": build["command"], "returncode": build["returncode"], "wallMS": build["wallMS"]},
        "summary": summary,
        "fixtures": results,
    }
    out_path = pathlib.Path(args.output)
    out_path.write_text(json.dumps(output, indent=2, sort_keys=True) + "\n")
    print(json.dumps(summary, indent=2, sort_keys=True))
    print("wrote", out_path)


if __name__ == "__main__":
    main()
