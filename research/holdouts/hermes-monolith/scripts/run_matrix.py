#!/usr/bin/env python3
"""Run the Deshimator QA matrix (inputs x relative goals x modes) and save raw artifacts."""
import hashlib, json, os, shutil, subprocess, sys, time
import trimesh

BASE = os.environ.get("DESHIMATOR_QA_ROOT", os.getcwd())
BIN = sys.argv[1] if len(sys.argv) > 1 else os.path.join(BASE, "bin", "deshimator-58f0975")
COMMIT = sys.argv[2] if len(sys.argv) > 2 else "58f0975"
GOALS = {"g00277": 0.00277, "g0003615": 0.0003615}
MODES = ["sourcefree", "sourcedetail"]
GOALMODE = sys.argv[3] if len(sys.argv) > 3 else "relative"
RUNS = os.path.join(BASE, "runs", COMMIT)

inp = json.load(open(os.path.join(BASE, "inputs", "generated_manifest.json")))
for e in json.load(open(os.path.join(BASE, "baseline_fac8ba2", "manifest.json")))["models"]:
    inp.append(dict(id=e["name"], family="cc0",
                    file=os.path.join("inputs", "cc0", e["name"] + ".stl"),
                    triangles=e["source_triangles"], extent=e["extent"],
                    sha256=e["source_sha256"]))


def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for c in iter(lambda: f.read(1 << 20), b""):
            h.update(c)
    return h.hexdigest()


def find_input_file(entry):
    p = os.path.join(BASE, entry["file"])
    if os.path.exists(p):
        return p
    raise FileNotFoundError(p)


summary = []
for entry in inp:
    stl = find_input_file(entry)
    m = trimesh.load(stl, force="stl")
    tris = len(m.faces)
    extent = float(max(m.bounds[1] - m.bounds[0]))
    target = min(30000, int(round(tris * 0.30)))
    for glabel, grel in GOALS.items():
        goal_units = grel * extent
        for mode in MODES:
            outdir = os.path.join(RUNS, glabel, mode, entry["id"])
            os.makedirs(outdir, exist_ok=True)
            prefix = os.path.join(outdir, entry["id"])
            argv = [BIN, "pack", "-in", stl, "-out", prefix, "-target", str(target),
                    "-thin-aware"]
            if GOALMODE == "relative":
                argv += ["-relative-goal", f"{grel:.10g}"]
            else:
                argv += ["-goal-units", f"{goal_units:.9g}"]
            argv += ["-attempts", "3", "-detail", "25000"]
            if mode == "sourcedetail":
                argv.append("-source-detail")
            run_meta = dict(input=entry["id"], family=entry.get("family"), goal=glabel,
                            goal_rel=grel, goal_units=goal_units, mode=mode, target=target,
                            input_triangles=tris, input_extent=extent,
                            input_sha256=entry.get("sha256"), argv=argv)
            t0 = time.time()
            try:
                r = subprocess.run(argv, capture_output=True, text=True, timeout=900, cwd=BASE)
                run_meta["exit"] = r.returncode
                out = r.stdout + r.stderr
            except subprocess.TimeoutExpired as e:
                run_meta["exit"] = -9
                run_meta["timeout"] = True
                out = (e.stdout or "") + (e.stderr or "")
            run_meta["wall_s"] = round(time.time() - t0, 2)
            open(os.path.join(outdir, "stdout.txt"), "w").write(out)
            open(os.path.join(outdir, "command.json"), "w").write(json.dumps(run_meta, indent=2))
            rp = prefix + "-report.json"
            run_meta["report_exists"] = os.path.exists(rp)
            if run_meta["report_exists"]:
                run_meta["report_sha256"] = sha256(rp)
                rep = json.load(open(rp))
                run_meta["passed"] = rep.get("Passed")
                run_meta["geometry_passed"] = rep.get("GeometryPassed")
                run_meta["target_met"] = rep.get("TargetMet")
                run_meta["reduced"] = rep.get("Reduced")
                run_meta["accepted"] = rep.get("Accepted")
                run_meta["source_free"] = rep.get("SourceFree")
                run_meta["output_triangles"] = rep.get("Output", {}).get("Triangles")
            if os.path.exists(prefix + ".stl"):
                run_meta["stl_bytes"] = os.path.getsize(prefix + ".stl")
                run_meta["stl_sha256"] = sha256(prefix + ".stl")
            if os.path.exists(prefix + ".dsh.gz"):
                run_meta["dsh_bytes"] = os.path.getsize(prefix + ".dsh.gz")
                run_meta["dsh_sha256"] = sha256(prefix + ".dsh.gz")
            summary.append(run_meta)
            print(f"{entry['id']:28s} {glabel:9s} {mode:12s} exit={run_meta['exit']:3d} "
                  f"out={run_meta.get('output_triangles','-')!s:7s} acc={run_meta.get('accepted','-')!s:5s} "
                  f"{run_meta['wall_s']:.1f}s", flush=True)

json.dump(summary, open(os.path.join(RUNS, "run_index.json"), "w"), indent=2)
print("done", len(summary), "runs")
