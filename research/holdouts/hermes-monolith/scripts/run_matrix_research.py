#!/usr/bin/env python3
"""69fc1bb opt-in 40-run matrix (20 models x 2 relative goals), same protocol as 4f85703 optin."""
import hashlib, json, os, subprocess, time
import numpy as np

BASE = os.environ.get("DESHIMATOR_QA_ROOT", os.path.abspath(os.path.join(os.path.dirname(__file__), "..")))
COMMIT = "69fc1bb"
BIN = os.path.join(BASE, "bin", "deshimator-" + COMMIT)
GOALS = {"g00277": 0.00277, "g0003615": 0.0003615}
RUNS = os.path.join(BASE, "runs", COMMIT)


def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for c in iter(lambda: f.read(1 << 20), b""):
            h.update(c)
    return h.hexdigest()


inp = json.load(open(os.path.join(BASE, "inputs", "generated_manifest.json")))
for e in json.load(open(os.path.join(BASE, "baseline_fac8ba2", "manifest.json")))["models"]:
    inp.append(dict(id=e["name"], family="cc0",
                    file=os.path.join("inputs", "cc0", e["name"] + ".stl"),
                    triangles=e["source_triangles"], sha256=e["source_sha256"]))

summary = []
for entry in inp:
    stl = os.path.join(BASE, entry["file"])
    tris = int(entry.get("triangles") or 0)
    target = min(30000, int(round(tris * 0.30)))
    srcsha = sha256(stl)
    for glabel, grel in GOALS.items():
        outdir = os.path.join(RUNS, glabel, "optin", entry["id"])
        os.makedirs(outdir, exist_ok=True)
        prefix = os.path.join(outdir, entry["id"])
        argv = [BIN, "pack", "-in", stl, "-out", prefix, "-target", str(target),
                "-auto-structural", "-boundary-trim", "-relative-goal", f"{grel:.10g}",
                "-attempts", "3", "-detail", "25000"]
        meta = dict(input=entry["id"], family=entry.get("family"), goal=glabel, goal_rel=grel,
                    variant="optin", target=target, input_triangles=tris, input_sha256=srcsha, argv=argv)
        t0 = time.time()
        try:
            r = subprocess.run(argv, capture_output=True, text=True, timeout=900, cwd=BASE)
            meta["exit"] = r.returncode
            out = r.stdout + r.stderr
        except subprocess.TimeoutExpired as e:
            meta["exit"] = -9
            meta["timeout"] = True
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
        for suf, key in ((".stl", "stl"), (".dsh.gz", "dsh")):
            p = prefix + suf
            if os.path.exists(p):
                meta[key + "_sha256"] = sha256(p)
                meta[key + "_bytes"] = os.path.getsize(p)
        summary.append(meta)
        print(f"{entry['id']:28s} {glabel:9s} exit={meta['exit']:3d} out={meta.get('output_triangles','-')!s:7s} "
              f"mode={meta.get('mode')!s:22s} geom={meta.get('geometrypassed','-')!s:5s} "
              f"acc={meta.get('accepted','-')!s:5s} {meta['wall_s']:.1f}s", flush=True)

json.dump(summary, open(os.path.join(RUNS, "run_index.json"), "w"), indent=2)
print("done", len(summary), "runs")
