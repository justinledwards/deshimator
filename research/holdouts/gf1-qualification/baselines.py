#!/usr/bin/env python3
"""Baseline runners for the GF1 qualification (gltfpack/meshoptimizer, MeshLab QEM, optional AutoRemesher).

Run with the project's dedicated Python venv containing trimesh/numpy/pymeshlab.
Every run is from the same input STL and writes output STL plus summary.json.
"""
import argparse, json, math, os, pathlib, resource, shutil, subprocess, sys, time, traceback, warnings
warnings.filterwarnings("ignore")

def parse_time_file(path):
    out = {"wall_s": None, "max_rss_bytes": None, "user_s": None, "sys_s": None}
    try:
        txt = pathlib.Path(path).read_text(errors="replace")
    except OSError:
        return out
    for line in txt.splitlines():
        if "Maximum resident set size (kbytes):" in line:
            try:
                out["max_rss_bytes"] = int(line.split(":")[-1].strip()) * 1024
            except ValueError:
                pass
        elif "User time (seconds):" in line:
            try: out["user_s"] = float(line.split(":")[-1].strip())
            except ValueError: pass
        elif "System time (seconds):" in line:
            try: out["sys_s"] = float(line.split(":")[-1].strip())
            except ValueError: pass
        elif "Elapsed (wall clock) time" in line:
            v = line.split("):", 1)[-1].strip()
            try:
                parts = [float(x) for x in v.split(":")]
                if len(parts) == 2: out["wall_s"] = parts[0] * 60 + parts[1]
                elif len(parts) == 3: out["wall_s"] = parts[0] * 3600 + parts[1] * 60 + parts[2]
            except ValueError:
                pass
    return out

def run_timed(cmd, workdir, basename, timeout=300, env=None):
    timefile = str(pathlib.Path(workdir) / (basename + ".time"))
    outfile = str(pathlib.Path(workdir) / (basename + ".log"))
    t0 = time.monotonic()
    entry = {"exit": -1, "wall_s": None, "max_rss_bytes": None, "timeout": False, "error": None}
    try:
        with open(outfile, "wb") as log:
            p = subprocess.run(["/usr/bin/time", "-v", "-o", timefile] + [str(x) for x in cmd],
                               stdout=log, stderr=subprocess.STDOUT, timeout=timeout, env=env)
        entry["exit"] = p.returncode
    except subprocess.TimeoutExpired:
        entry["timeout"] = True
        entry["error"] = f"timeout after {timeout}s"
    except Exception as e:
        entry["error"] = repr(e)
    entry["wall_s"] = time.monotonic() - t0
    parsed = parse_time_file(timefile)
    entry["time_elapsed_s"] = parsed.get("wall_s")
    for k in ("max_rss_bytes", "user_s", "sys_s"):
        if parsed.get(k) is not None:
            entry[k] = parsed[k]
    entry["log_path"] = outfile
    entry["time_path"] = timefile
    try:
        entry["log_tail"] = pathlib.Path(outfile).read_text(errors="replace")[-4000:]
    except OSError:
        entry["log_tail"] = ""
    return entry

def load_mesh(path, process=False):
    import trimesh
    return trimesh.load(str(path), force="mesh", process=process)

def load_stl_welded(path):
    """Load STL with trimesh and weld exactly identical stored vertex positions.

    This mirrors the archived evaluator's STL loader (no epsilon welding, no
    repair): the same surface and topology for every baseline tool.
    """
    import numpy as np, trimesh
    m = trimesh.load(str(path), force="mesh", process=False)
    verts = np.asarray(m.vertices, dtype=np.float64)
    faces = np.asarray(m.faces, dtype=np.int64)
    lookup = {}
    remap = np.empty(len(verts), dtype=np.int64)
    out_v = []
    for i, v in enumerate(verts):
        key = (float(v[0]), float(v[1]), float(v[2]))
        j = lookup.get(key)
        if j is None:
            j = len(out_v)
            lookup[key] = j
            out_v.append(key)
        remap[i] = j
    out_f = remap[faces]
    return trimesh.Trimesh(vertices=np.asarray(out_v, dtype=np.float64), faces=out_f, process=False)

def record_extra(path, env, summary):
    try:
        import trimesh
        summary["trimesh_version"] = trimesh.__version__
    except Exception:
        pass
    try:
        import numpy
        summary["numpy_version"] = numpy.__version__
    except Exception:
        pass

# ---------------- gltfpack / meshoptimizer ----------------
def do_gltfpack(args):
    stl = pathlib.Path(args.stl).resolve()
    work = pathlib.Path(args.workdir).resolve(); work.mkdir(parents=True, exist_ok=True)
    gltfpack = pathlib.Path(args.gltfpack).resolve()
    desired = int(args.desired)
    summary = {
        "baseline": "meshoptimizer-gltfpack",
        "license_note": "meshoptimizer/gltfpack is MIT-licensed; official release binary gltfpack-ubuntu.zip v1.3",
        "input_stl": str(stl), "desired_triangles": desired,
        "gltfpack_binary": str(gltfpack),
        "conversion": "trimesh STL->GLB input, gltfpack -si ratio (all other flags default: -se 0.01, 14-bit position quantization), trimesh GLB->STL output",
        "input_glb": str(work / "input.glb"), "output_stl": str(work / "out.stl"),
    }
    try:
        m = load_stl_welded(stl)
        summary["input_stl_triangles"] = int(len(m.faces))
        summary["input_stl_vertices_welded"] = int(len(m.vertices))
        summary["input_bounds"] = [[float(x) for x in r] for r in m.bounds.tolist()]
        in_glb = work / "input.glb"
        m.export(str(in_glb))
        summary["input_glb_bytes"] = in_glb.stat().st_size
        n_in = int(len(m.faces))
        if n_in <= 0:
            raise RuntimeError("empty input STL")
        if desired >= n_in:
            # gltfpack -si ratio is bounded to (0,1]; ratio 1 leaves the input count.
            search = [(1.0, None)]
        else:
            search = None
        iterations = []
        best = None
        lo, hi = 0.0, 1.0
        max_iter = 1 if search is not None else 15
        for it in range(max_iter):
            if search is not None:
                ratio = 1.0
            elif it == 0:
                ratio = min(1.0, max(1e-4, desired / n_in))
            else:
                ratio = (lo + hi) / 2.0
            out_glb = work / f"iter_{it}.glb"
            entry = run_timed([gltfpack, "-i", in_glb, "-o", out_glb, "-si", f"{ratio:.8f}"],
                              work, f"iter_{it}", timeout=args.timeout)
            cnt = None; load_err = None
            if entry["exit"] == 0 and out_glb.exists():
                try:
                    om = load_mesh(out_glb, process=False)
                    cnt = int(len(om.faces))
                except Exception as e:
                    load_err = repr(e)
            else:
                load_err = entry.get("error") or f"gltfpack exit {entry['exit']}"
            rec = {"iteration": it, "ratio": ratio, "triangles": cnt, "error": load_err,
                   "exit": entry["exit"], "wall_s": entry["wall_s"], "max_rss_bytes": entry["max_rss_bytes"]}
            iterations.append(rec)
            if cnt is not None:
                delta = abs(cnt - desired)
                if best is None or delta < best["delta"] or (delta == best["delta"] and ratio < best["ratio"]):
                    best = {"delta": delta, "ratio": ratio, "triangles": cnt, "iteration": it,
                            "glb": out_glb, "entry": entry}
                if cnt == desired:
                    break
                if search is None:
                    if cnt < desired:
                        lo = ratio
                    else:
                        hi = ratio
                    if hi - lo < 1e-5:
                        break
            else:
                if search is None:
                    # keep trying a narrower range toward smaller ratio only if error was not fatal
                    hi = ratio if cnt is None else hi
                    if it == 0:
                        break
            if search is not None:
                break
        summary["iterations"] = iterations
        if best is None:
            summary["success"] = False
            summary["error"] = "no gltfpack iteration produced a readable output"
            (work / "summary.json").write_text(json.dumps(summary, indent=1))
            print(json.dumps(summary)); return 1
        best_glb = work / "best.glb"
        shutil.copyfile(best["glb"], best_glb)
        # retain selected log/time under stable names
        for suf in (".log", ".time"):
            src = work / (f"iter_{best['iteration']}" + suf)
            if src.exists():
                shutil.copyfile(src, work / ("gltfpack" + suf))
        om = load_mesh(best_glb, process=False)
        out_stl = work / "out.stl"
        om.export(str(out_stl))
        summary.update({
            "success": True,
            "selected_ratio": best["ratio"],
            "selected_iteration": best["iteration"],
            "output_triangles": best["triangles"],
            "output_stl_triangles": int(len(om.faces)),
            "output_vertices": int(len(om.vertices)),
            "count_delta_abs": abs(best["triangles"] - desired),
            "count_delta_percent": 100.0 * abs(best["triangles"] - desired) / max(1, desired),
            "output_stl_bytes": out_stl.stat().st_size,
            "selected_run": {k: best["entry"].get(k) for k in ("exit", "wall_s", "max_rss_bytes", "user_s", "sys_s", "log_path", "log_tail")},
            "search_total_wall_s": sum((x.get("wall_s") or 0.0) for x in iterations),
            "search_iterations": len(iterations),
        })
    except Exception as e:
        summary["success"] = False
        summary["error"] = repr(e)
        summary["traceback"] = traceback.format_exc()[-2000:]
    record_extra(stl, {}, summary)
    (work / "summary.json").write_text(json.dumps(summary, indent=1))
    print(json.dumps(summary))
    return 0 if summary.get("success") and (work / "out.stl").exists() else 1

# ---------------- pymeshlab / MeshLab QEM ----------------
def do_pymeshlab(args):
    import pymeshlab
    stl = pathlib.Path(args.stl).resolve()
    work = pathlib.Path(args.workdir).resolve(); work.mkdir(parents=True, exist_ok=True)
    desired = max(1, int(args.desired))
    summary = {
        "baseline": "meshlab-pymeshlab-qem",
        "license_note": "pymeshlab/MeshLab are GPL-3.0 (used only as an external baseline process); pymeshlab " + str(getattr(pymeshlab, "__version__", "unknown")),
        "input_stl": str(stl), "desired_triangles": desired,
        "filter": "meshing_decimation_quadric_edge_collapse(targetfacenum=desired) with pymeshlab defaults otherwise: targetperc=0, qualitythr=0.3, preserveboundary=False, boundaryweight=1, preservenormal=False, preservetopology=False, optimalplacement=True, planarquadric=False, planarweight=0.001, qualityweight=False, autoclean=True",
        "output_stl": str(work / "out.stl"),
    }
    t0 = time.monotonic()
    try:
        ms = pymeshlab.MeshSet()
        ms.load_new_mesh(str(stl))
        m0 = ms.current_mesh()
        summary["input_stl_vertices_pymeshlab"] = int(m0.vertex_number())
        summary["input_stl_triangles_pymeshlab"] = int(m0.face_number())
        tf0 = time.monotonic()
        ms.meshing_decimation_quadric_edge_collapse(targetfacenum=desired)
        tf1 = time.monotonic()
        m1 = ms.current_mesh()
        out_stl = work / "out.stl"
        ms.save_current_mesh(str(out_stl))
        summary.update({
            "success": True,
            "output_triangles": int(m1.face_number()),
            "output_vertices": int(m1.vertex_number()),
            "count_delta_abs": abs(int(m1.face_number()) - desired),
            "count_delta_percent": 100.0 * abs(int(m1.face_number()) - desired) / max(1, desired),
            "filter_wall_s": tf1 - tf0,
            "output_stl_bytes": out_stl.stat().st_size,
        })
        summary["pymeshlab_version"] = getattr(pymeshlab, "__version__", "unknown")
    except Exception as e:
        summary["success"] = False
        summary["error"] = repr(e)
        summary["traceback"] = traceback.format_exc()[-2000:]
    summary["process_wall_s"] = time.monotonic() - t0
    summary["peak_rss_bytes"] = resource.getrusage(resource.RUSAGE_SELF).ru_maxrss * 1024
    record_extra(stl, {}, summary)
    (work / "summary.json").write_text(json.dumps(summary, indent=1))
    print(json.dumps(summary))
    return 0 if summary.get("success") and (work / "out.stl").exists() else 1

# ---------------- optional AutoRemesher ----------------
def do_autoremesher(args):
    stl = pathlib.Path(args.stl).resolve()
    work = pathlib.Path(args.workdir).resolve(); work.mkdir(parents=True, exist_ok=True)
    apprun = pathlib.Path(args.apprun).resolve()
    desired = max(1, int(args.desired))
    summary = {
        "baseline": "autoremesher-1.2.0-quad",
        "license_note": "AutoRemesher 1.2.0 Linux AppImage (huxingyi/autoremesher release, GPL-3.0); run headless via extracted AppRun under Xvfb; output OBJ triangles = triangulated quads+non-quads",
        "input_stl": str(stl), "desired_triangles": desired,
        "output_stl": str(work / "out.stl"),
        "apprun": str(apprun),
    }
    try:
        m = load_stl_welded(stl)
        n_in = int(len(m.faces))
        in_obj = work / "input.obj"
        m.export(str(in_obj))
        summary["input_stl_triangles"] = n_in
        summary["input_obj_bytes"] = in_obj.stat().st_size
        # AutoRemesher's target is quads; one quad triangulates to 2 triangles.
        q = max(1, int(round(desired / 2.0)))
        iterations = []
        best = None
        seen_q = set()
        for it in range(args.ar_iterations):
            if q in seen_q:
                break
            seen_q.add(q)
            out_obj = work / f"iter_{it}.obj"
            report = work / f"iter_{it}-report.txt"
            cmd = [apprun, "-i", in_obj, "-o", out_obj, "--report", report,
                   "--target-quads", str(q), "--edge-scaling", "1", "--sharp-edge", "90",
                   "--smooth-normal", "0", "--adaptivity", "1", "--anisotropy", "1"]
            entry = run_timed(cmd, work, f"iter_{it}", timeout=args.timeout)
            rec = {"iteration": it, "target_quads": q, "exit": entry["exit"], "wall_s": entry["wall_s"],
                   "max_rss_bytes": entry["max_rss_bytes"], "error": entry.get("error")}
            tris = None; quads = None; nonquads = None; verts = None
            if entry["exit"] == 0 and out_obj.exists():
                try:
                    om = load_mesh(out_obj, process=False)
                    tris = int(len(om.faces)); verts = int(len(om.vertices))
                except Exception as e:
                    rec["error"] = repr(e)
                if report.exists():
                    txt = report.read_text(errors="replace")
                    rec["report"] = txt
                    for line in txt.splitlines():
                        s = line.strip()
                        if s.startswith("Quads:"):
                            quads = int(s.split(":")[1].strip())
                        elif s.startswith("Non-quads:"):
                            nonquads = int(s.split(":")[1].strip())
            else:
                rec["error"] = rec.get("error") or f"AutoRemesher exit {entry['exit']}"
            rec["triangles"] = tris
            rec["quads"] = quads; rec["non_quads"] = nonquads
            rec["vertices"] = verts
            iterations.append(rec)
            if tris is not None:
                delta = abs(tris - desired)
                if best is None or delta < best["delta"]:
                    best = {"delta": delta, "tris": tris, "q": q, "iteration": it,
                            "obj": out_obj, "entry": entry, "report": rec.get("report", "")}
                if delta == 0 or delta <= max(2, int(math.ceil(0.01 * desired))):
                    break
                # AutoRemesher's achieved quad count is roughly proportional to
                # its target-quads parameter, with a tool-dependent factor.
                # Scale the target by the observed desired/actual ratio; if the
                # next q would repeat, nudge toward the desired direction.
                if tris > 0:
                    q_next = int(round(q * desired / tris))
                else:
                    q_next = q * 2
                q_next = max(1, min(50000, q_next))
                if q_next == q:
                    q_next = max(1, min(50000, q + (1 if tris < desired else -1)))
                while q_next in seen_q and abs(q_next - q) < 100:
                    q_next += 1 if tris < desired else -1
                    q_next = max(1, min(50000, q_next))
                    if q_next == q:
                        break
                if q_next < 1 or q_next == q:
                    break
                q = q_next
            else:
                # no output for this q; stop searching
                break
        summary["iterations"] = iterations
        if best is None:
            summary["success"] = False
            summary["error"] = "no AutoRemesher iteration produced a readable output"
            (work / "summary.json").write_text(json.dumps(summary, indent=1))
            print(json.dumps(summary)); return 1
        best_obj = work / "best.obj"
        shutil.copyfile(best["obj"], best_obj)
        for suf in (".log", ".time"):
            src = work / (f"iter_{best['iteration']}" + suf)
            if src.exists():
                shutil.copyfile(src, work / ("autoremesher" + suf))
        om = load_mesh(best_obj, process=False)
        out_stl = work / "out.stl"
        om.export(str(out_stl))
        summary.update({
            "success": True,
            "selected_target_quads": best["q"],
            "selected_iteration": best["iteration"],
            "output_triangles": best["tris"],
            "output_stl_triangles": int(len(om.faces)),
            "output_vertices": int(len(om.vertices)),
            "count_delta_abs": abs(best["tris"] - desired),
            "count_delta_percent": 100.0 * abs(best["tris"] - desired) / max(1, desired),
            "output_stl_bytes": out_stl.stat().st_size,
            "report": best.get("report", ""),
            "selected_run": {k: best["entry"].get(k) for k in ("exit", "wall_s", "max_rss_bytes", "user_s", "sys_s", "log_path", "log_tail")},
            "search_iterations": len(iterations),
        })
    except Exception as e:
        summary["success"] = False
        summary["error"] = repr(e)
        summary["traceback"] = traceback.format_exc()[-2000:]
    record_extra(stl, {}, summary)
    (work / "summary.json").write_text(json.dumps(summary, indent=1))
    print(json.dumps(summary))
    return 0 if summary.get("success") and (work / "out.stl").exists() else 1

def main():
    p = argparse.ArgumentParser()
    sub = p.add_subparsers(dest="mode", required=True)
    for name in ("gltfpack", "pymeshlab", "autoremesher"):
        q = sub.add_parser(name)
        q.add_argument("--stl", required=True)
        q.add_argument("--workdir", required=True)
        q.add_argument("--desired", type=int, required=True)
        q.add_argument("--timeout", type=int, default=300)
        if name == "gltfpack":
            q.add_argument("--gltfpack", default=str(pathlib.Path(__file__).resolve().parents[3] / ".bench-tmp/tools/gltfpack/gltfpack"))
        if name == "autoremesher":
            q.add_argument("--apprun", default=str(pathlib.Path(__file__).resolve().parents[3] / ".bench-tmp/tools/autoremesher/squashfs-root/AppRun"))
            q.add_argument("--ar-iterations", type=int, default=6)
    args = p.parse_args()
    if args.mode == "gltfpack":
        sys.exit(do_gltfpack(args))
    elif args.mode == "pymeshlab":
        sys.exit(do_pymeshlab(args))
    else:
        sys.exit(do_autoremesher(args))

if __name__ == "__main__":
    main()
