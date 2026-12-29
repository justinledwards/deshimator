#!/usr/bin/env python3
"""Run the CLI pack/unpack gate validation for the stepped-prismatic fixtures.

Usage:
  DESHIMATOR_BIN=/path/to/deshimator python3 validate_stepped.py
"""
import hashlib
import json
import os
import shutil
import subprocess
import sys
import tempfile


def sha256(path):
    return hashlib.sha256(open(path, "rb").read()).hexdigest()


def main():
    here = os.path.dirname(os.path.abspath(__file__))
    fixtures = os.path.join(here, "fixtures")
    binp = os.environ.get("DESHIMATOR_BIN", "")
    if not binp and len(sys.argv) > 1:
        binp = sys.argv[1]
    if not binp:
        binp = "deshimator"
    binp = os.path.abspath(binp)
    if not os.path.exists(binp):
        raise SystemExit("DESHIMATOR_BIN not found: %r" % binp)
    eb_bin = os.environ.get("EXTRUDEBENCH_BIN", "")
    if not eb_bin:
        d, b = os.path.split(binp)
        eb_bin = os.path.join(d, "extrudebench" if b == "deshimator" else "extrudebench")
    if not os.path.exists(eb_bin):
        raise SystemExit("extrudebench not found: %r" % eb_bin)
    work = tempfile.mkdtemp(prefix="stepped-validate-")
    manifest = json.load(open(os.path.join(fixtures, "manifest.json")))
    positives = [m for m in manifest if not m.get("negative_control")]
    negatives = [m for m in manifest if m.get("negative_control")]
    pos_out, neg_out = [], []
    try:
        for m in positives:
            mid = m["id"]
            src = os.path.join(fixtures, m["file"])
            prefix = os.path.join(work, mid)
            p = subprocess.run(
                [binp, "pack", "-in", src, "-auto-structural",
                 "-relative-goal", ".00277", "-target", "600",
                 "-detail", "5000", "-out", prefix],
                capture_output=True, text=True)
            if p.returncode != 0:
                raise SystemExit("pack failed for %s: %s" % (mid, p.stderr))
            rep = json.load(open(prefix + "-report.json"))
            replay = prefix + "-replay.stl"
            q = subprocess.run(
                [binp, "unpack", "-in", prefix + ".dsh.gz", "-out", replay],
                capture_output=True, text=True)
            if q.returncode != 0:
                raise SystemExit("unpack failed for %s: %s" % (mid, q.stderr))
            pack_sha = sha256(prefix + ".stl")
            replay_sha = sha256(replay)
            scale = rep["Transform"]["Scale"]
            goal = rep["SourceUnitGoal"]
            detail = rep["Detail"]
            worst = detail["WorstBins"][0]["Stats"]["P95"] if detail["WorstBins"] else 0.0
            area = detail["Area"]["P95"] * scale
            reverse = detail["ReverseArea"]["P95"] * scale
            curvature = detail["HighCurvature"]["P95"] * scale
            worst_src = worst * scale
            topo = rep["Output"]
            topology_ok = (
                topo["Boundary"] == 0 and topo["NonManifold"] == 0
                and topo["Degenerate"] == 0 and topo["DuplicateFaces"] == 0
                and topo["Components"] == rep["Input"]["Components"]
                and topo["Euler"] == rep["Input"]["Euler"])
            gates = {
                "areaP95": area <= goal,
                "reverseP95": reverse <= goal,
                "curvatureP95": curvature <= goal,
                "worstBinP95": worst_src <= goal,
                "dimensions": rep["Dimensions"]["Applicable"] and rep["Dimensions"]["Passed"],
                "volume": rep["Volume"]["Applicable"] and rep["Volume"]["Passed"],
                "topology": topology_ok,
                "independentValidation": rep["Validation"]["Passed"]
                    and rep["Validation"]["Crossings"] == 0
                    and rep["Validation"]["Pinched"] == 0
                    and rep["Validation"]["Winding"] == 0,
                "sourceFree": rep["SourceFree"],
                "geometryPassed": rep["GeometryPassed"],
                "steppedMode": rep["Mode"] == "analytic-stepped",
                "exactByteReplay": pack_sha == replay_sha,
            }
            pos_out.append({
                "model": mid,
                "fixtureSha256": m["sha256"],
                "method": rep["Mode"],
                "geometryPassed": rep["GeometryPassed"],
                "sourceFree": rep["SourceFree"],
                "reduced": rep["Reduced"],
                "targetMet": rep["TargetMet"],
                "accepted": rep["Accepted"],
                "trianglesIn": rep["Input"]["Triangles"],
                "trianglesOut": rep["Output"]["Triangles"],
                "tiers": rep["Curves"],
                "controls": rep["Controls"],
                "recipeBytes": rep["RecipeBytes"],
                "stlBytes": rep["STLBytes"],
                "goalSourceUnits": goal,
                "normalizedTolerance": rep["NormalizedTolerance"],
                "p95SourceUnits": {
                    "area": area, "reverse": reverse,
                    "curvature": curvature, "worstBin": worst_src,
                },
                "dimensions": rep["Dimensions"],
                "volume": rep["Volume"],
                "topology": {"input": rep["Input"], "output": rep["Output"]},
                "validation": {
                    "passed": rep["Validation"]["Passed"],
                    "crossings": rep["Validation"]["Crossings"],
                    "pinched": rep["Validation"]["Pinched"],
                    "winding": rep["Validation"]["Winding"],
                },
                "occupancyEquivalentDisplacement": rep["Occupancy"]["EquivalentDisplacement"],
                "transform": rep["Transform"],
                "warnings": rep["Warnings"],
                "gates": gates,
                "allGatesPassed": all(gates.values()),
                "packStlSha256": pack_sha,
                "replayStlSha256": replay_sha,
                "replayExact": pack_sha == replay_sha,
            })
        for m in negatives:
            mid = m["id"]
            src = os.path.join(fixtures, m["file"])
            prefix = os.path.join(work, "neg-" + mid)
            p = subprocess.run(
                [binp, "pack", "-in", src, "-auto-structural",
                 "-relative-goal", ".00277", "-target", "600",
                 "-attempts", "1", "-detail", "3000", "-out", prefix],
                capture_output=True, text=True)
            if p.returncode != 0:
                raise SystemExit("pack failed for negative %s: %s" % (mid, p.stderr))
            rep = json.load(open(prefix + "-report.json"))
            # Ask the stepped detector directly for its explicit decline message.
            eb = subprocess.run(
                [eb_bin, "-in", src,
                 "-mode", "stepped", "-recipe", os.path.join(work, mid + ".json"),
                 "-out", os.path.join(work, mid + ".stl"),
                 "-report", os.path.join(work, mid + "-eb.json")],
                capture_output=True, text=True)
            msg = (eb.stderr or eb.stdout).strip().splitlines()
            warnings = rep.get("Warnings", [])
            declined = any(
                "stepped prismatic candidate rejected" in w for w in warnings)
            neg_out.append({
                "model": mid,
                "fixtureSha256": m["sha256"],
                "expectedDeclined": True,
                "autoStructuralMode": rep["Mode"],
                "geometryPassed": rep["GeometryPassed"],
                "accepted": rep["Accepted"],
                "sourceFree": rep["SourceFree"],
                "trianglesIn": rep["Input"]["Triangles"],
                "trianglesOut": rep["Output"]["Triangles"],
                "steppedDeclinedInWarning": declined,
                "warnings": warnings,
                "steppedDetectorExit": eb.returncode,
                "steppedDetectorError": msg[-1] if msg else "",
            })
    finally:
        shutil.rmtree(work, ignore_errors=True)
    result = {
        "relativeGoal": 0.00277,
        "positiveCount": len(pos_out),
        "negativeCount": len(neg_out),
        "allPositiveGatesPassed": all(x["allGatesPassed"] for x in pos_out),
        "allPositiveReplaysExact": all(x["replayExact"] for x in pos_out),
        "allNegativesDeclined": all(
            x["steppedDeclinedInWarning"] and x["steppedDetectorExit"] != 0
            and x["autoStructuralMode"] == "curve-field" for x in neg_out),
        "fixtures": pos_out,
        "negativeControls": neg_out,
    }
    dest = os.path.join(here, "stepped-validation.json")
    json.dump(result, open(dest, "w"), indent=2)
    print(json.dumps({
        "positiveCount": result["positiveCount"],
        "negativeCount": result["negativeCount"],
        "allPositiveGatesPassed": result["allPositiveGatesPassed"],
        "allPositiveReplaysExact": result["allPositiveReplaysExact"],
        "allNegativesDeclined": result["allNegativesDeclined"],
    }, indent=2))
    print("wrote", dest)


if __name__ == "__main__":
    main()
