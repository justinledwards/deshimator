"""Recheck every repaired case, then try ordinary GF1 without overrides.

Run after matrix.py. Binaries deshimator, audit and eval live under OUT.
Keep the unmodified inputs outside of OUT. Read REPORT.md for details.
"""
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import time

manifest, target = sys.argv[1:]
root = Path(target).resolve()
cli, audit, evaluate = (root / x for x in ("deshimator", "audit", "eval"))
matrix = [json.loads(s) for s in (root / "matrix.jsonl").read_text().splitlines()]
inputs = json.loads(Path(manifest).read_text())
assert len(matrix) == len(inputs)


def sha(p):
    return hashlib.sha256(Path(p).read_bytes()).hexdigest()


def run(*args, codes=(0,)):
    r = subprocess.run([str(x) for x in args], capture_output=True, text=True, timeout=480)
    if r.returncode not in codes:
        raise RuntimeError((args, r.returncode, r.stdout[-400:], r.stderr[-400:]))
    return r.stdout


def measured(*args, codes=(0,)):
    start = time.monotonic()
    output = run(*args, codes=codes)
    return round(time.monotonic() - start, 3), output


def compare(ref, *paths):
    values = [json.loads(s) for s in run(evaluate, "compare", ref, *paths).splitlines()]
    assert len(values) == len(paths)
    for v in values:
        v["Name"] = Path(v["Name"]).name
    return values


for i, (item, entry) in enumerate(zip(inputs, matrix)):
    if entry["status"] != "repaired":
        continue
    src = Path(item["path"])
    name = f"{i:02d}"
    fixed = root / "matrix" / (name + ".stl")
    assert entry["id"] == item["id"] and entry["verified"]
    assert sha(src) == entry["sha256"] and sha(fixed) == entry["stl"]
    folder = root / "verified" / name
    folder.mkdir(exist_ok=True, parents=True)
    repair = folder / "repaired"
    pre = folder / "prepass"
    gf = folder / "gf1"
    reduced = gf.with_suffix(".stl")
    archive = folder / "gf1.dsh.gz"
    replay = folder / "replay.stl"
    budget = min(30000, int(entry["input"]["Triangles"] * .3))
    row = dict(id=item["id"], input=sha(src), target=budget, fixed=sha(fixed))
    run(cli, "source", "-in", src, "-out", pre, "-detail", 20000, codes=(0, 2))
    row["repairSecs"], _ = measured(cli, "source", "-unfold", "-in", src,
                                    "-detail", 20000, "-out", repair)
    assert sha(repair.with_suffix(".stl")) == sha(fixed)
    idem = folder / "clean"
    run(cli, "source", "-unfold", "-in", fixed, "-out", idem)
    assert sha(idem.with_suffix(".stl")) == sha(fixed)
    assert json.loads((folder / "clean-report.json").read_text())["status"] == "clean"
    idem.with_suffix(".stl").unlink()
    row["repeatRepair"] = row["idempotent"] = True
    row["packSecs"], _ = measured(cli, "pack", "-geometry-first", "-in", fixed,
                                  "-out", gf, "-relative-goal", ".00277", "-target", budget, codes=(0, 1, 2))
    report = folder / "gf1-report.json"
    refusal = folder / "gf1-refused.json"
    if report.exists() and refusal.exists():
        raise ValueError("Use a fresh output directory")
    g = json.loads((report if report.exists() else refusal).read_text())
    row["solver"] = {k: g[k] for k in (
        "Input", "Output", "GeometryPassed", "TargetMet", "Accepted", "Reduced", "SourceFree",
        "SourceUnitGoal", "RecipeBytes", "ElapsedMS")}
    row["solver"].update({k: g["Geometry"][k] for k in ("Status", "Reason", "Selected")})
    outputs = [fixed]
    if g["Geometry"]["Status"] != "refused":
        row["unpackSecs"], _ = measured(cli, "unpack", "-in", archive, "-out", replay)
        row["stl"], row["recipe"] = sha(reduced), sha(archive)
        row["replay"] = sha(replay) == sha(reduced)
        assert row["replay"]
        outputs.append(reduced)
        row["vsRepaired"] = compare(fixed, reduced)[0]
        row["distances"] = [json.loads(run(audit, "compare", a, b))
                            for a, b in ((src, fixed), (src, reduced), (fixed, reduced))]
        sites = json.loads(run(audit, "sites", pre.with_suffix(".stl"), fixed, reduced))
        (folder / "sites.json").write_text(json.dumps(sites, separators=(",", ":")) + "\n")
        row["sites"] = dict(regions=len(sites), facets=sum(r["Faces"] for r in sites))
        for k in ("BeforeToAfter", "AfterToBefore", "AfterToReduced"):
            row["sites"][k] = {q: max((r[k][q] for r in sites), default=0) for q in ("Max", "P95")}
    row["vsRaw"] = compare(src, *outputs)
    row["sat"] = [json.loads(s) for s in run(audit, pre.with_suffix(".stl"), *outputs).splitlines()]
    row["intersections"] = []
    for idx, path in enumerate(outputs):
        out = folder / f"ix{idx}"
        run(cli, "intersections", "-in", path, "-out", out, codes=(0, 2))
        row["intersections"].append(json.loads(Path(str(out)+"-intersections.json").read_text())["counts"])
    print(json.dumps(row, separators=(",", ":")), flush=True)
