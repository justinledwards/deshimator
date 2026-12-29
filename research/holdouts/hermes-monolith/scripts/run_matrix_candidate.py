#!/usr/bin/env python3
"""4f85703 release-candidate 120-run matrix: opt-in source-free, default source-free, source-detail."""
import hashlib, json, os, subprocess, sys, time
import numpy as np

BASE = os.environ.get("DESHIMATOR_QA_ROOT", os.path.abspath(os.path.join(os.path.dirname(__file__), "..")))
BIN = os.path.join(BASE, "bin", "deshimator-4f85703")
COMMIT = "4f85703"
GOALS = {"g00277": 0.00277, "g0003615": 0.0003615}
RUNS = os.path.join(BASE, "runs", COMMIT)


def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for c in iter(lambda: f.read(1 << 20), b""):
            h.update(c)
    return h.hexdigest()


def stl_tris(path):
    raw = np.fromfile(path, dtype=np.uint8)
    n = int.from_bytes(raw[80:84].tobytes(), "little")
    return n


inp = json.load(open(os.path.join(BASE, "inputs", "generated_manifest.json")))
for e in json.load(open(os.path.join(BASE, "baseline_fac8ba2", "manifest.json")))["models"]:
    inp.append(dict(id=e["name"], family="cc0",
                    file=os.path.join("inputs", "cc0", e["name"] + ".stl"),
                    triangles=e["source_triangles"], sha256=e["source_sha256"]))
# keep deterministic order: baseline cc0 first then generated? use list as is.

# variant -> extra args
VARIANTS = {
    "optin": ["-auto-structural", "-boundary-trim"],
    "default": [],
    "sourcedetail": ["-source-detail"],
}

summary = []
for entry in inp:
    stl = os.path.join(BASE, entry["file"])
    tris = int(entry.get("triangles") or stl_tris(stl))
    target = min(30000, int(round(tris * 0.30)))
    srcsha = sha256(stl)
    for glabel, grel in GOALS.items():
        for variant, extra in VARIANTS.items():
            outdir = os.path.join(RUNS, glabel, variant, entry["id"])
            os.makedirs(outdir, exist_ok=True)
            prefix = os.path.join(outdir, entry["id"])
            argv = [BIN, "pack", "-in", stl, "-out", prefix, "-target", str(target)]
            argv += extra
            argv += ["-relative-goal", f"{grel:.10g}", "-attempts", "3", "-detail", "25000"]
            meta = dict(input=entry["id"], family=entry.get("family"), goal=glabel, goal_rel=grel,
                        variant=variant, target=target, input_triangles=tris, input_sha256=srcsha,
                        argv=argv)
            t0 = time.time()
            try:
                r = subprocess.run(argv, capture_output=True, text=True, timeout=900, cwd=BASE)
                meta["exit"] = r.returncode
                out = r.stdout + r.stderr
            except subprocess.TimeoutExpired as e:
                meta["exit"] = -9; meta["timeout"] = True
                out = (e.stdout or "") + (e.stderr or "")
            meta["wall_s"] = round(time.time() - t0, 2)
            open(os.path.join(outdir, "stdout.txt"), "w").write(out)
            open(os.path.join(outdir, "command.json"), "w").write(json.dumps(meta, indent=2))
            rp = prefix + "-report.json"
            meta["report_exists"] = os.path.exists(rp)
            if meta["report_exists"]:
                meta["report_sha256"] = sha256(rp)
                rep = json.load(open(rp))
                for k in ("Passed", "GeometryPassed", "TargetMet", "Reduced", "Accepted", "SourceFree",
                          "BoundaryTrimApplied"):
                    meta[k.lower()] = rep.get(k)
                meta["mode"] = rep.get("Mode")
                meta["output_triangles"] = (rep.get("Output") or {}).get("Triangles")
            if os.path.exists(prefix + ".stl"):
                meta["stl_sha256"] = sha256(prefix + ".stl")
                meta["stl_bytes"] = os.path.getsize(prefix + ".stl")
            if os.path.exists(prefix + ".dsh.gz"):
                meta["dsh_sha256"] = sha256(prefix + ".dsh.gz")
                meta["dsh_bytes"] = os.path.getsize(prefix + ".dsh.gz")
            summary.append(meta)
            print(f"{entry['id']:28s} {glabel:9s} {variant:12s} exit={meta['exit']:3d} "
                  f"out={meta.get('output_triangles','-')!s:7s} geom={meta.get('geometrypassed','-')!s:5s} "
                  f"acc={meta.get('accepted','-')!s:5s} {meta['wall_s']:.1f}s", flush=True)

json.dump(summary, open(os.path.join(RUNS, "run_index.json"), "w"), indent=2)
print("done", len(summary), "runs")
