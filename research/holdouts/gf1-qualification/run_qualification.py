#!/usr/bin/env python3
"""Frozen-cohort qualification runner for experimental GF1 (-geometry-first).

Runs GF1, public v0.3.4 default/source-detail, matched-count baselines and the
independent QA tool. All processes are separate; raw artifacts stay under the
documented raw root, never in the git tree.
"""
import argparse, datetime, hashlib, json, math, os, pathlib, platform, shutil, signal, subprocess, sys, time

def sha256_file(p):
    p = pathlib.Path(p)
    if not p.exists():
        return None
    h = hashlib.sha256()
    with p.open("rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()

def parse_time_file(path):
    out = {"wall_s": None, "max_rss_bytes": None, "user_s": None, "sys_s": None}
    try:
        txt = pathlib.Path(path).read_text(errors="replace")
    except OSError:
        return out
    for line in txt.splitlines():
        if "Maximum resident set size (kbytes):" in line:
            try: out["max_rss_bytes"] = int(line.split(":")[-1].strip()) * 1024
            except ValueError: pass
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
            except ValueError: pass
    return out

def run_timed(cmd, stdout_path, stderr_path, timefile=None, timeout=900, env=None, cwd=None):
    """Run command in a new session with optional /usr/bin/time -v wrapper."""
    stdout_path = pathlib.Path(stdout_path); stderr_path = pathlib.Path(stderr_path)
    stdout_path.parent.mkdir(parents=True, exist_ok=True)
    real_cmd = list(cmd)
    if timefile is not None:
        real_cmd = ["/usr/bin/time", "-v", "-o", str(timefile)] + real_cmd
    t0 = time.monotonic()
    timedout = False
    err = None
    rc = None
    with stdout_path.open("wb") as out, stderr_path.open("wb") as errf:
        try:
            p = subprocess.Popen([str(x) for x in real_cmd], stdout=out, stderr=errf,
                                 start_new_session=True, env=env, cwd=cwd)
            try:
                rc = p.wait(timeout=timeout)
            except subprocess.TimeoutExpired:
                timedout = True
                try: os.killpg(os.getpgid(p.pid), signal.SIGKILL)
                except ProcessLookupError: pass
                rc = p.wait()
        except Exception as e:
            err = repr(e)
            rc = -1
    wall = time.monotonic() - t0
    rec = {
        "command": [str(x) for x in cmd],
        "exit": rc, "wall_s": wall, "timeout": timedout, "error": err,
        "stdout_path": str(stdout_path), "stderr_path": str(stderr_path),
        "stdout_bytes": stdout_path.stat().st_size if stdout_path.exists() else 0,
        "stderr_tail": stderr_path.read_text(errors="replace")[-4000:] if stderr_path.exists() else "",
    }
    if timefile is not None:
        t = parse_time_file(timefile)
        rec["time_path"] = str(timefile)
        rec["time_elapsed_s"] = t.get("wall_s")
        rec["user_s"] = t.get("user_s")
        rec["sys_s"] = t.get("sys_s")
        rec["peak_rss_bytes"] = t.get("max_rss_bytes")
    return rec

def parse_report(path):
    try:
        return json.loads(pathlib.Path(path).read_text())
    except Exception:
        return None

def summarize_geometry(g, full=False):
    if not isinstance(g, dict):
        return None
    out = {k: g.get(k) for k in ("WeldedVertices", "ReorientedShell", "Status", "Reason", "TrimRejection",
                                  "Regions", "Seams", "EligibleParents", "AreaUnresolved", "BudgetDeferred", "Selected")}
    trials = g.get("Trials") or []
    out["trialCount"] = len(trials)
    out["latticCount"] = len(g.get("Lattices") or [])
    tl = []
    for i, t in enumerate(trials):
        if not isinstance(t, dict):
            continue
        o = t.get("Output") or {}
        tl.append({
            "index": i, "stage": t.get("Stage"), "failure": t.get("Failure"), "step": t.get("Step"),
            "requested": t.get("Requested"), "protectedCells": t.get("ProtectedCells"),
            "parentCount": t.get("ParentCount"), "moved": t.get("Moved"), "joint": t.get("Joint"),
            "triangles": o.get("Triangles"), "vertices": o.get("Vertices"),
            "boundary": o.get("Boundary"), "nonManifold": o.get("NonManifold"),
            "degenerate": o.get("Degenerate"), "duplicateFaces": o.get("DuplicateFaces"),
            "components": o.get("Components"), "euler": o.get("Euler"),
            "topologyOK": t.get("TopologyOK"), "geometryOK": t.get("GeometryOK"),
            "area": t.get("Area"), "reverse": t.get("Reverse"), "high": t.get("High"),
            "local": t.get("Local"), "bounds": t.get("Bounds"),
            "volumeEquivalent": t.get("VolumeEquivalent"), "maximum": t.get("Maximum"),
            "worstShellError": t.get("WorstShellError"),
            "pinched": t.get("Pinched"), "winding": t.get("Winding"), "crossings": t.get("Crossings"),
            "boundaryLoops": t.get("BoundaryLoops"), "badBoundary": t.get("BadBoundary"),
        })
    out["trials"] = tl
    src = g.get("Source")
    if isinstance(src, dict):
        out["sourceDiagnosis"] = {
            "topology": src.get("topology"),
            "connectivity": src.get("connectivity"),
            "findings": [{"code": f.get("code"), "count": f.get("count"), "supported": f.get("supported")} for f in (src.get("findings") or [])],
            "shellCount": len(src.get("shells") or []),
            "shellPairs": [{"a": p.get("a"), "b": p.get("b"), "relation": p.get("relation"), "crossings": p.get("crossings"), "minSeparation": p.get("minSeparation")} for p in (src.get("shellPairs") or []) if p.get("relation") != "disjoint"][:20],
            "fanErrors": src.get("fanErrors"), "windingErrors": src.get("windingErrors"),
            "selfCrossings": src.get("selfCrossings"), "shellPairCrossings": src.get("shellPairCrossings"),
            "totalCrossings": src.get("totalCrossings"), "vertexWeldMerged": src.get("vertexWeldMerged"),
        }
    if full:
        out["raw"] = g
    return out

def report_summary(r):
    if not isinstance(r, dict):
        return None
    out = {k: r.get(k) for k in ("Mode", "BoundaryTrimApplied", "SourceFree", "GeometryPassed", "TargetMet",
                                  "Reduced", "Accepted", "Passed", "Input", "Output", "RecipeBytes", "STLBytes",
                                  "TriangleGoal", "SourceUnitGoal", "SourceUnitsP95", "WorstLocalP95",
                                  "Attempts", "Curves", "Controls", "MeasurementMS", "SolveMS", "ElapsedMS",
                                  "NormalizedTolerance", "Warnings", "ReferenceDefective",
                                  "SourceBoundaryLoops", "OutputBoundaryLoops", "OutputBoundaryBadVertices",
                                  "SourceInputCrossings", "SourcePinchedVertices", "SourceWindingErrors",
                                  "OutputPinchedVertices", "OutputWindingErrors")}
    out["Dimensions"] = r.get("Dimensions")
    out["Volume"] = r.get("Volume")
    v = r.get("Validation")
    if isinstance(v, dict):
        out["Validation"] = {k: v.get(k) for k in ("Boundary", "NonManifold", "Degenerate", "Crossings",
                                                     "Components", "Euler", "DuplicateFaces", "Pinched",
                                                     "Winding", "Passed", "Forward", "Reverse", "Held")}
    if r.get("Geometry") is not None:
        out["Geometry"] = summarize_geometry(r.get("Geometry"))
    return out

def file_artifact(p):
    p = pathlib.Path(p)
    if not p.exists():
        return {"exists": False, "path": str(p)}
    return {"exists": True, "path": str(p), "bytes": p.stat().st_size, "sha256": sha256_file(p)}

def read_json(path):
    try:
        return json.loads(pathlib.Path(path).read_text())
    except Exception:
        return None

def run_qa(qa_bin, source_stl, out_stl, qa_json_path, err_path, timeout=900):
    rec = run_timed([qa_bin, "-in", source_stl, "-out", out_stl, "-relative-goal", ".00277", "-samples", "25000"],
                    qa_json_path, err_path, timeout=timeout)
    rec["qa_json_path"] = str(qa_json_path)
    q = read_json(qa_json_path)
    if q is not None and not rec.get("error"):
        rec["parsed"] = True
        rec["qa"] = q
        rec.pop("stdout_path", None); rec.pop("stdout_bytes", None)
    else:
        rec["parsed"] = False
        rec["error"] = rec.get("error") or f"qa exit {rec.get('exit')}"
    rec.pop("stderr_tail", None)
    return rec

def main():
    ap = argparse.ArgumentParser()
    repo = pathlib.Path(__file__).resolve().parents[3]
    ap.add_argument("--manifest", required=True)
    ap.add_argument("--raw-root", default=str(repo / ".bench-tmp/gf1-qualify/7e46923"))
    ap.add_argument("--gf1", default=str(repo / ".bench-tmp/bin/deshimator-gf1"))
    ap.add_argument("--qa", default=str(repo / ".bench-tmp/bin/qa"))
    ap.add_argument("--eval", default=str(repo / ".bench-tmp/bin/eval"))
    ap.add_argument("--v034", default=str(repo / ".bench-tmp/tools/v034/deshimator-v0.3.4-linux-amd64/deshimator"))
    ap.add_argument("--baseline-python", default=str(repo / ".bench-tmp/venv/bin/python"))
    ap.add_argument("--baselines-script", default=str(repo / "research/holdouts/gf1-qualification/baselines.py"))
    ap.add_argument("--gltfpack", default=str(repo / ".bench-tmp/tools/gltfpack/gltfpack"))
    ap.add_argument("--apprun", default=str(repo / ".bench-tmp/tools/autoremesher/squashfs-root/AppRun"))
    ap.add_argument("--timeout", type=int, default=900)
    ap.add_argument("--only", default="", help="comma-separated model ids for debugging")
    ap.add_argument("--resume", action="store_true", help="skip models whose model.json exists")
    ap.add_argument("--skip-autoremesher", action="store_true")
    ap.add_argument("--ar-iterations", type=int, default=6)
    args = ap.parse_args()
    raw = pathlib.Path(args.raw_root).resolve(); raw.mkdir(parents=True, exist_ok=True)
    (raw / "models").mkdir(exist_ok=True)
    tmpdir = raw / "tmp"; tmpdir.mkdir(exist_ok=True)
    env = os.environ.copy()
    env["TMPDIR"] = str(tmpdir)
    env["LD_LIBRARY_PATH"] = str(repo / ".bench-tmp/sysroot/usr/lib/x86_64-linux-gnu") + (":" + env["LD_LIBRARY_PATH"] if env.get("LD_LIBRARY_PATH") else "")
    manifest = read_json(args.manifest)
    if manifest is None:
        raise SystemExit("cannot read manifest")
    manifest_sha = sha256_file(args.manifest)
    models = manifest["models"]
    only = set(x for x in args.only.split(",") if x)
    if only:
        models = [m for m in models if m["id"] in only]
    # start Xvfb for optional AutoRemesher
    xvfb = None
    display = ":97"
    if not args.skip_autoremesher:
        try:
            xvfb = subprocess.Popen(["/usr/bin/Xvfb", display, "-screen", "0", "1280x720x24", "-nolisten", "tcp"],
                                    stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, start_new_session=True)
            for _ in range(50):
                if pathlib.Path("/tmp/.X11-unix/X97").exists():
                    break
                time.sleep(0.05)
            if xvfb.poll() is None:
                env["DISPLAY"] = display
            else:
                xvfb = None
        except Exception as e:
            xvfb = None
    config = {
        "cohort": manifest.get("cohort"), "cohort_manifest": args.manifest, "cohort_manifest_sha256": manifest_sha,
        "cohort_frozen": manifest.get("frozen"), "cohort_created_utc": manifest.get("created_utc"),
        "target_rule": "T = min(30000, max(4, floor(0.30*input_triangles)))",
        "goal": {"relative_goal": 0.00277, "detail_samples": 25000},
        "run_started_utc": datetime.datetime.now(datetime.timezone.utc).isoformat(),
        "host": {"hostname": platform.node(), "system": platform.system(), "release": platform.release(),
                 "machine": platform.machine(), "processor": platform.processor(),
                 "cpu_count": os.cpu_count(),
                 "mem_kb": int(open('/proc/meminfo').read().split('MemTotal:')[1].split()[0]) if pathlib.Path('/proc/meminfo').exists() else None},
        "go_version": subprocess.run(["go", "version"], capture_output=True, text=True).stdout.strip() if shutil.which("go") else None,
        "python": sys.version, "python_executable": sys.executable,
        "git_head": subprocess.run(["git", "rev-parse", "HEAD"], cwd=repo, capture_output=True, text=True).stdout.strip(),
        "git_status_short": subprocess.run(["git", "status", "--short"], cwd=repo, capture_output=True, text=True).stdout.strip(),
        "binaries": {
            "gf1": {"path": args.gf1, **file_artifact(args.gf1)},
            "qa": {"path": args.qa, **file_artifact(args.qa)},
            "archived_eval": {"path": args.eval, **file_artifact(args.eval)},
            "v034": {"path": args.v034, **file_artifact(args.v034),
                     "release_asset_sha256_expected": "ed27f946740fade2d2602b67f493485e6d20a2afbc4bae5f0fec4d6bc335a4cb",
                     "release_asset_sha256_verified": sha256_file(repo / ".bench-tmp/tools/v034/deshimator-v0.3.4-linux-amd64.tar.gz"),
                     "release_url": "https://github.com/justinledwards/deshimator/releases/download/v0.3.4/deshimator-v0.3.4-linux-amd64.tar.gz"},
            "gltfpack": {"path": args.gltfpack, **file_artifact(args.gltfpack),
                         "version": ((lambda p: ((p.stdout or "") + (p.stderr or "")).splitlines()[0] if ((p.stdout or "") + (p.stderr or "")).splitlines() else None)(subprocess.run([args.gltfpack, "-h"], capture_output=True, text=True)) if pathlib.Path(args.gltfpack).exists() else None),
                         "release_url": "https://github.com/zeux/meshoptimizer/releases/download/v1.3/gltfpack-ubuntu.zip",
                         "license": "MIT (meshoptimizer)"},
            "autoremesher_appimage": str(repo / ".bench-tmp/tools/autoremesher/autoremesher-1.2.0.AppImage"),
            "autoremesher_appimage_sha256": sha256_file(repo / ".bench-tmp/tools/autoremesher/autoremesher-1.2.0.AppImage"),
            "autoremesher_apprun": args.apprun,
            "autoremesher_release_url": "https://github.com/huxingyi/autoremesher/releases/download/1.2.0/autoremesher-1.2.0.AppImage",
            "autoremesher_license": "GPL-3.0 (huxingyi/autoremesher); Linux AppImage GUI/CLI run headless via Xvfb",
            "pymeshlab_env": args.baseline_python,
            "pymeshlab_versions": None,
        },
        "labeling": {
            "gf1": "source-free (GF1 recipe has no source triangle coordinates; bounded plan + field/analytic data)",
            "v034_default": "source-free (v0.3.4 default curve-field pack)",
            "v034_source_detail": "source-derived (v0.3.4 -source-detail retains source triangles; STL only, no DSH recipe)",
            "none_are_source_repair": True,
        },
        "qa_tool": "research/holdouts/gf1-qualification/qa/main.go (separate process; shared solver primitives for cross-check + independent BVH sampling)",
        "target_rule_note": "Target T derived from manifest input triangles; no per-model tuning.",
    }
    # record Python baseline versions once
    try:
        v = subprocess.run([args.baseline_python, "-c", "import trimesh,numpy,pymeshlab; print(trimesh.__version__, numpy.__version__, getattr(pymeshlab,'__version__','unknown'))"],
                           capture_output=True, text=True, env=env)
        config["binaries"]["pymeshlab_versions"] = v.stdout.strip() or v.stderr.strip()[-500:]
        config["binaries"]["pymeshlab_license"] = "GPL-3.0 (pymeshlab/MeshLab); libopengl0 1.7.0-3 extracted locally for headless Qt plugin loading"
    except Exception as e:
        config["binaries"]["pymeshlab_versions"] = repr(e)
    (raw / "config.json").write_text(json.dumps(config, indent=1))
    results_path = raw / "results.jsonl"
    all_rows = []
    for mi, m in enumerate(models):
        mid = m["id"]
        model_dir = raw / "models" / mid
        if args.resume and (model_dir / "model.json").exists():
            row = read_json(model_dir / "model.json")
            if row:
                all_rows.append(row)
                print(f"[{mi+1}/{len(models)}] {mid} resume", flush=True)
                continue
        if model_dir.exists():
            shutil.rmtree(model_dir)
        model_dir.mkdir(parents=True)
        stl = m["stl_path"]
        src_sha = sha256_file(stl)
        if src_sha != m.get("stl_sha256"):
            raise SystemExit(f"source hash mismatch for {mid}: {src_sha} != {m.get('stl_sha256')}")
        input_tris = int(m["topology"]["tris"])
        T = min(30000, max(4, (input_tris * 3) // 10))
        row = {
            "id": mid, "category": m.get("category"), "note": m.get("note"),
            "source": {"stl_path": stl, "sha256": src_sha, "bytes": m.get("stl_bytes"), "triangles": input_tris,
                       "topology": m.get("topology"), "license": m.get("license"), "source": m.get("source")},
            "target": T, "runs": {},
        }
        model_log = (model_dir / "runner.log").open("w")
        def logmsg(s):
            model_log.write(s + "\n"); model_log.flush()
            print(f"[{mi+1}/{len(models)}] {mid}: {s}", flush=True)
        try:
            # ---------------- GF1 ----------------
            gf1_dir = model_dir / "gf1"; gf1_dir.mkdir()
            prefix = gf1_dir / "run"
            cmd = [args.gf1, "pack", "-geometry-first", "-in", stl, "-out", str(prefix),
                   "-relative-goal", ".00277", "-target", str(T), "-detail", "25000"]
            pack = run_timed(cmd, gf1_dir / "stdout.log", gf1_dir / "stderr.log",
                             timefile=gf1_dir / "time.txt", timeout=args.timeout, env=env)
            artifacts = {k: file_artifact(p) for k, p in {
                "stl": str(prefix) + ".stl", "recipe": str(prefix) + ".dsh.gz",
                "report": str(prefix) + "-report.json", "refused": str(prefix) + "-refused.json"}.items()}
            gf1_report = parse_report(str(prefix) + "-report.json") or parse_report(str(prefix) + "-refused.json")
            # determinism rerun
            rerun_dir = gf1_dir / "rerun"; rerun_dir.mkdir()
            rprefix = rerun_dir / "run"
            rcmd = [args.gf1, "pack", "-geometry-first", "-in", stl, "-out", str(rprefix),
                    "-relative-goal", ".00277", "-target", str(T), "-detail", "25000"]
            rpack = run_timed(rcmd, rerun_dir / "stdout.log", rerun_dir / "stderr.log",
                              timefile=rerun_dir / "time.txt", timeout=args.timeout, env=env)
            rartifacts = {k: file_artifact(p) for k, p in {
                "stl": str(rprefix) + ".stl", "recipe": str(rprefix) + ".dsh.gz",
                "report": str(rprefix) + "-report.json", "refused": str(rprefix) + "-refused.json"}.items()}
            rrep = parse_report(str(rprefix) + "-report.json") or parse_report(str(rprefix) + "-refused.json")
            def sem(r):
                if not isinstance(r, dict): return None
                g = r.get("Geometry") or {}
                return {"GeometryPassed": r.get("GeometryPassed"), "TargetMet": r.get("TargetMet"),
                        "Reduced": r.get("Reduced"), "Accepted": r.get("Accepted"),
                        "Output": r.get("Output"), "status": g.get("Status"), "reason": g.get("Reason")}
            determinism = {
                "command": rcmd, "exit": rpack.get("exit"), "wall_s": rpack.get("wall_s"),
                "peak_rss_bytes": rpack.get("peak_rss_bytes"),
                "stl_sha256": rartifacts["stl"].get("sha256"), "recipe_sha256": rartifacts["recipe"].get("sha256"),
                "stl_exists": rartifacts["stl"]["exists"], "recipe_exists": rartifacts["recipe"]["exists"],
                "stl_equal": artifacts["stl"].get("sha256") == rartifacts["stl"].get("sha256"),
                "recipe_equal": artifacts["recipe"].get("sha256") == rartifacts["recipe"].get("sha256"),
                "exit_equal": pack.get("exit") == rpack.get("exit"),
                "semantic_equal": sem(gf1_report) == sem(rrep),
                "artifacts": rartifacts,
            }
            # unpack replay
            replay = {"applicable": False}
            if artifacts["recipe"]["exists"] and artifacts["stl"]["exists"]:
                replay_dir = gf1_dir
                replay_stl = replay_dir / "replay.stl"
                replay_rec = run_timed([args.gf1, "unpack", "-in", artifacts["recipe"]["path"], "-out", str(replay_stl)],
                                       replay_dir / "unpack-stdout.log", replay_dir / "unpack-stderr.log",
                                       timefile=replay_dir / "unpack-time.txt", timeout=args.timeout, env=env)
                rsha = sha256_file(replay_stl)
                exact = replay_rec.get("exit") == 0 and rsha is not None and rsha == artifacts["stl"]["sha256"]
                replay = {"applicable": True, "command": replay_rec["command"], "exit": replay_rec.get("exit"),
                          "wall_s": replay_rec.get("wall_s"), "peak_rss_bytes": replay_rec.get("peak_rss_bytes"),
                          "stl_path": str(replay_stl), "stl_bytes": replay_stl.stat().st_size if replay_stl.exists() else None,
                          "stl_sha256": rsha, "original_stl_sha256": artifacts["stl"]["sha256"],
                          "exact_sha_match": exact, "cmps": exact}
            elif artifacts["recipe"]["exists"] and not artifacts["stl"]["exists"]:
                replay = {"applicable": True, "error": "recipe emitted without STL"}
            else:
                replay = {"applicable": False, "reason": "no GF1 recipe emitted (refusal/error)"}
            # QA if STL written
            gf1_qa = None
            if artifacts["stl"]["exists"]:
                gf1_qa = run_qa(args.qa, stl, artifacts["stl"]["path"], gf1_dir / "qa.json", gf1_dir / "qa.err", timeout=args.timeout)
            gf1_entry = {
                "mode": "gf1", "label": "GF1 experimental -geometry-first (source-free)",
                "source_free": True, "source_derived": False, "source_repair": False,
                "command": cmd, "pack": pack, "artifacts": artifacts,
                "report_exists": artifacts["report"]["exists"] or artifacts["refused"]["exists"],
                "report": report_summary(gf1_report),
                "determinism": determinism, "unpack_replay": replay, "qa": gf1_qa,
            }
            # If exit 2 or STL written but report missing, still record.
            row["runs"]["gf1"] = gf1_entry
            logmsg(f"GF1 exit={pack.get('exit')} status={(gf1_entry['report'] or {}).get('Geometry',{}).get('Status') if isinstance((gf1_entry['report'] or {}).get('Geometry'),dict) else None} "
                   f"out={(gf1_entry['report'] or {}).get('Output',{}).get('Triangles') if isinstance((gf1_entry['report'] or {}).get('Output'),dict) else None} "
                   f"wall={pack.get('wall_s'):.3f}s rss={pack.get('peak_rss_bytes')} det={determinism['stl_equal']}/{determinism['recipe_equal']} replay={replay.get('exact_sha_match')}")
            # ---------------- v0.3.4 default ----------------
            vd_dir = model_dir / "v034-default"; vd_dir.mkdir()
            vprefix = vd_dir / "run"
            vcmd = [args.v034, "pack", "-in", stl, "-out", str(vprefix),
                    "-relative-goal", ".00277", "-target", str(T), "-detail", "25000"]
            vpack = run_timed(vcmd, vd_dir / "stdout.log", vd_dir / "stderr.log",
                              timefile=vd_dir / "time.txt", timeout=args.timeout, env=env)
            vart = {k: file_artifact(p) for k, p in {
                "stl": str(vprefix) + ".stl", "recipe": str(vprefix) + ".dsh.gz",
                "report": str(vprefix) + "-report.json", "refused": str(vprefix) + "-refused.json"}.items()}
            vrep = parse_report(str(vprefix) + "-report.json")
            vqa = run_qa(args.qa, stl, vart["stl"]["path"], vd_dir / "qa.json", vd_dir / "qa.err", timeout=args.timeout) if vart["stl"]["exists"] else None
            row["runs"]["v034_default"] = {
                "mode": "v034_default", "label": "v0.3.4 default pack (source-free)",
                "source_free": True, "source_derived": False, "source_repair": False,
                "command": vcmd, "pack": vpack, "artifacts": vart,
                "report": report_summary(vrep), "qa": vqa,
            }
            logmsg(f"v034-default exit={vpack.get('exit')} geom={((report_summary(vrep) or {}).get('GeometryPassed'))} out={(report_summary(vrep) or {}).get('Output',{}).get('Triangles') if isinstance((report_summary(vrep) or {}).get('Output'),dict) else None} wall={vpack.get('wall_s'):.3f}s")
            # ---------------- v0.3.4 source-detail ----------------
            vs_dir = model_dir / "v034-source-detail"; vs_dir.mkdir()
            sprefix = vs_dir / "run"
            scmd = [args.v034, "pack", "-source-detail", "-in", stl, "-out", str(sprefix),
                    "-relative-goal", ".00277", "-target", str(T), "-detail", "25000"]
            spack = run_timed(scmd, vs_dir / "stdout.log", vs_dir / "stderr.log",
                              timefile=vs_dir / "time.txt", timeout=args.timeout, env=env)
            sart = {k: file_artifact(p) for k, p in {
                "stl": str(sprefix) + ".stl", "recipe": str(sprefix) + ".dsh.gz",
                "report": str(sprefix) + "-report.json", "refused": str(sprefix) + "-refused.json"}.items()}
            srep = parse_report(str(sprefix) + "-report.json")
            sqa = run_qa(args.qa, stl, sart["stl"]["path"], vs_dir / "qa.json", vs_dir / "qa.err", timeout=args.timeout) if sart["stl"]["exists"] else None
            row["runs"]["v034_source_detail"] = {
                "mode": "v034_source_detail", "label": "v0.3.4 -source-detail (source-derived; STL only, no recipe)",
                "source_free": False, "source_derived": True, "source_repair": False,
                "command": scmd, "pack": spack, "artifacts": sart,
                "report": report_summary(srep), "qa": sqa,
            }
            logmsg(f"v034-source-detail exit={spack.get('exit')} geom={((report_summary(srep) or {}).get('GeometryPassed'))} out={(report_summary(srep) or {}).get('Output',{}).get('Triangles') if isinstance((report_summary(srep) or {}).get('Output'),dict) else None} wall={spack.get('wall_s'):.3f}s")
            # ---------------- baselines ----------------
            gf1_out_tris = None
            if gf1_qa and isinstance(gf1_qa.get("qa"), dict):
                gf1_out_tris = gf1_qa["qa"].get("outputTriangles")
            elif artifacts["stl"]["exists"]:
                sz = artifacts["stl"]["bytes"]
                if sz and sz >= 84 and (sz - 84) % 50 == 0:
                    gf1_out_tris = (sz - 84) // 50
            desired = gf1_out_tris if gf1_out_tris is not None else T
            match_basis = "gf1_emitted_output_triangles" if gf1_out_tris is not None else "requested_target_T_gf1_no_output"
            row["baseline_desired"] = {"desired_triangles": desired, "basis": match_basis,
                                       "gf1_emitted_triangles": gf1_out_tris, "requested_target": T}
            base_dir = model_dir / "baselines"; base_dir.mkdir()
            def run_baseline(name, extra_args, timeout):
                wd = base_dir / name; wd.mkdir()
                cmd = [args.baseline_python, args.baselines_script, name, "--stl", stl, "--workdir", str(wd), "--desired", str(desired)] + extra_args
                rec = run_timed(cmd, wd / "driver-stdout.log", wd / "driver-stderr.log", timeout=timeout, env=env)
                summ = read_json(wd / "summary.json")
                out_stl = wd / "out.stl"
                qa = run_qa(args.qa, stl, str(out_stl), wd / "qa.json", wd / "qa.err", timeout=args.timeout) if out_stl.exists() else None
                entry = {"mode": "baseline_" + name, "label": name,
                         "command": cmd, "driver": rec, "summary": summ,
                         "out_stl": file_artifact(out_stl), "qa": qa,
                         "desired_triangles": desired, "match_basis": match_basis}
                if isinstance(summ, dict):
                    cnt = summ.get("output_triangles")
                    if cnt is not None:
                        delta = abs(int(cnt) - desired)
                        entry["count_delta_abs"] = delta
                        entry["count_delta_percent"] = 100.0 * delta / max(1, desired)
                        entry["within_stated_2pct_delta"] = delta <= max(2, math.ceil(0.02 * desired))
                    else:
                        entry["count_delta_abs"] = None
                        entry["count_delta_percent"] = None
                        entry["within_stated_2pct_delta"] = False
                else:
                    entry["count_delta_abs"] = None; entry["count_delta_percent"] = None
                    entry["within_stated_2pct_delta"] = False
                return entry
            row["runs"]["baseline_gltfpack"] = run_baseline("gltfpack", ["--gltfpack", args.gltfpack], args.timeout)
            gs = row["runs"]["baseline_gltfpack"]["summary"] or {}
            logmsg(f"gltfpack success={gs.get('success')} out={gs.get('output_triangles')} desired={desired} delta={row['runs']['baseline_gltfpack'].get('count_delta_abs')} wall={(gs.get('selected_run') or {}).get('wall_s')}")
            row["runs"]["baseline_pymeshlab"] = run_baseline("pymeshlab", [], args.timeout)
            ps = row["runs"]["baseline_pymeshlab"]["summary"] or {}
            logmsg(f"pymeshlab success={ps.get('success')} out={ps.get('output_triangles')} desired={desired} delta={row['runs']['baseline_pymeshlab'].get('count_delta_abs')} wall={ps.get('process_wall_s')}")
            if not args.skip_autoremesher:
                if env.get("DISPLAY"):
                    row["runs"]["baseline_autoremesher"] = run_baseline("autoremesher", ["--apprun", args.apprun, "--ar-iterations", str(args.ar_iterations)], max(args.timeout, 300 * args.ar_iterations))
                else:
                    row["runs"]["baseline_autoremesher"] = {"mode": "baseline_autoremesher", "error": "Xvfb unavailable; AutoRemesher AppImage needs xcb X display", "success": False}
                asum = row["runs"]["baseline_autoremesher"].get("summary") or {}
                logmsg(f"autoremesher success={asum.get('success')} out={asum.get('output_triangles')} desired={desired} delta={row['runs']['baseline_autoremesher'].get('count_delta_abs')} wall={(asum.get('selected_run') or {}).get('wall_s')}")
        except Exception as e:
            import traceback
            row["runner_error"] = repr(e)
            row["runner_traceback"] = traceback.format_exc()[-3000:]
            logmsg(f"ERROR {e!r}")
        finally:
            model_log.close()
        (model_dir / "model.json").write_text(json.dumps(row, indent=1))
        with results_path.open("a") as f:
            f.write(json.dumps(row) + "\n")
        all_rows.append(row)
        print(f"[{mi+1}/{len(models)}] {mid} DONE", flush=True)
    if xvfb is not None:
        try: os.killpg(os.getpgid(xvfb.pid), signal.SIGTERM)
        except Exception: pass
    config["run_finished_utc"] = datetime.datetime.now(datetime.timezone.utc).isoformat()
    config["models_completed"] = len(all_rows)
    (raw / "config.json").write_text(json.dumps(config, indent=1))
    (raw / "results.json").write_text(json.dumps({"config": config, "models": all_rows}, indent=1))
    print(f"WROTE {raw/'results.json'} ({len(all_rows)} models)", flush=True)

if __name__ == "__main__":
    main()
