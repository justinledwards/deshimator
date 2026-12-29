#!/usr/bin/env python3
"""Evaluate 67ad027 runs: gates, replay, independent bounds/volume checks, occupancy."""
import glob, hashlib, json, os, subprocess, sys

BASE = os.environ.get("DESHIMATOR_QA_ROOT", os.getcwd())
COMMIT = sys.argv[1] if len(sys.argv) > 1 else "67ad027"
BIN = os.path.join(BASE, "bin", "deshimator-" + COMMIT)
RUNS = os.path.join(BASE, "runs", COMMIT)
EVAL = os.path.join(BASE, "evaluations", COMMIT)
os.makedirs(EVAL, exist_ok=True)


def sha(p):
    h = hashlib.sha256()
    with open(p, "rb") as f:
        for c in iter(lambda: f.read(1 << 20), b""):
            h.update(c)
    return h.hexdigest()


def load_mesh(p):
    """Fast binary STL stats (bbox + signed volume), no trimesh merge cost."""
    import numpy as np
    raw = np.fromfile(p, dtype=np.uint8)
    n = int.from_bytes(raw[80:84].tobytes(), "little") if len(raw) >= 84 else 0
    if not (len(raw) >= 84 and 84 + 50 * n == len(raw)):
        raise ValueError("not a binary STL: " + p)
    rec = np.frombuffer(raw[84:].tobytes(),
                        dtype=np.dtype([("n", "<3f4"), ("v", "<9f4"), ("a", "<u2")]), count=n)
    v = rec["v"].astype(np.float64).reshape(n, 3, 3)
    verts = v.reshape(-1, 3)
    vol = float(np.einsum("ij,ij->i", v[:, 0], np.cross(v[:, 1], v[:, 2])).sum() / 6.0)
    return dict(min=verts.min(0), max=verts.max(0), volume=vol, triangles=n)


rows = []
for cmdfile in sorted(glob.glob(os.path.join(RUNS, "*", "*", "*", "command.json"))):
    d = os.path.dirname(cmdfile)
    meta = json.load(open(cmdfile))
    rid, goal, mode = meta["input"], meta["goal"], meta["mode"]
    rp = os.path.join(d, rid + "-report.json")
    out = dict(input=rid, family=meta.get("family"), goal=goal, goal_rel=meta["goal_rel"],
               mode=mode, target=meta["target"], exit=meta["exit"], wall_s=meta["wall_s"],
               input_triangles=meta["input_triangles"])
    if not os.path.exists(rp):
        out["error"] = "missing report"
        rows.append(out)
        continue
    r = json.load(open(rp))
    out.update(passed=bool(r.get("Passed")), geometry_passed=bool(r.get("GeometryPassed")),
               target_met=bool(r.get("TargetMet")), reduced=bool(r.get("Reduced")),
               accepted=bool(r.get("Accepted")), source_free=bool(r.get("SourceFree")),
               mode_report=r.get("Mode"), triangle_goal=r.get("TriangleGoal"),
               output_triangles=r["Output"]["Triangles"],
               input_topology={k: r["Input"].get(k) for k in ("Boundary", "NonManifold", "Degenerate", "DuplicateFaces", "Components", "Euler")},
               output_topology={k: r["Output"].get(k) for k in ("Boundary", "NonManifold", "Degenerate", "DuplicateFaces", "Components", "Euler")},
               warnings=r.get("Warnings"))
    out["strict_topology_pass"] = (
        r["Output"].get("Boundary", 1) == 0 and r["Output"].get("NonManifold", 1) == 0
        and r["Output"].get("Degenerate", 1) == 0 and r["Output"].get("DuplicateFaces", 1) == 0
        and r["Output"].get("Components") == r["Input"].get("Components")
        and r.get("OutputWindingErrors", 0) == 0 and r.get("OutputPinchedVertices", 0) == 0
        and r.get("Validation", {}).get("Crossings", 0) == 0)
    val = r.get("Validation", {})
    det = r.get("Detail", {})
    bins = det.get("WorstBins") or []
    worst = max((b["Stats"]["P95"] for b in bins), default=None)
    scale = r.get("Transform", {}).get("Scale", 1.0)
    out["normalized_tolerance"] = r.get("NormalizedTolerance")
    out["source_unit_goal"] = r.get("SourceUnitGoal")
    out["area_p95_units"] = r.get("SourceUnitsP95")
    out["area_p95_pass"] = (r.get("SourceUnitsP95") is not None and r.get("SourceUnitGoal") and
                            r["SourceUnitsP95"] <= r["SourceUnitGoal"] + 1e-12)
    out["reverse_area_p95_units"] = (det.get("ReverseArea") or {}).get("P95", None)
    out["high_curvature_p95_units"] = ((det.get("HighCurvature") or {}).get("P95", None))
    out["worst_local_p95_norm"] = worst
    out["worst_local_p95_units"] = None if worst is None else worst * scale
    out["worst_local_pass"] = None if worst is None else (worst <= r.get("NormalizedTolerance", 0) + 1e-12)
    out["worst_local_ratio"] = None if worst is None else (worst / r.get("NormalizedTolerance", 1))
    for k in ("Held", "Reverse"):
        st = val.get(k)
        if st:
            out[f"validation_{k.lower()}_p95_units"] = st["P95"] * scale
    dim = r.get("Dimensions") or {}
    out["dimensions"] = {k: dim.get(k) for k in ("Applicable", "Passed", "MaxError", "Goal")}
    out["dimensions"]["InputSpan"] = dim.get("InputSpan")
    out["dimensions"]["OutputSpan"] = dim.get("OutputSpan")
    out["dimensions"]["SpanDelta"] = dim.get("SpanDelta")
    vol = r.get("Volume") or {}
    out["volume"] = {k: vol.get(k) for k in ("Applicable", "Passed", "InputVolume", "OutputVolume",
                                              "Delta", "RelativeChangePercent", "AllowedVolumeError", "Goal")}
    occ = r.get("Occupancy") or {}
    out["occupancy"] = {k: occ.get(k) for k in ("Applicable", "Resolution", "EstimatedAdded", "EstimatedMissing",
                                                "EstimatedXOR", "AxisXORSpread", "ResolutionXORSpread",
                                                "EquivalentDisplacement", "Goal")}
    th = r.get("Thickness") or {}
    out["thickness"] = {k: th.get(k) for k in ("Samples", "OpposedHits", "P10")}
    # independent bbox/volume cross-check against the report fields
    # resolve source path from generated/baseline manifest
    try:
        srcp = None
        gm = json.load(open(os.path.join(BASE, "inputs", "generated_manifest.json")))
        for e in gm:
            if e["id"] == rid:
                srcp = os.path.join(BASE, e["file"]); break
        if srcp is None:
            srcp = os.path.join(BASE, "inputs", "cc0", rid + ".stl")
        outp = os.path.join(d, rid + ".stl")
        if os.path.exists(outp) and os.path.exists(srcp):
            ms, mo = load_mesh(srcp), load_mesh(outp)
            out["independent"] = {
                "src_bounds_min": [round(float(x), 6) for x in ms["min"]],
                "src_bounds_max": [round(float(x), 6) for x in ms["max"]],
                "out_bounds_min": [round(float(x), 6) for x in mo["min"]],
                "out_bounds_max": [round(float(x), 6) for x in mo["max"]],
                "bbox_max_abs_delta": round(float(max(abs(mo["max"] - ms["max"]).max(),
                                                       abs(mo["min"] - ms["min"]).max())), 6),
                "src_volume": round(ms["volume"], 3),
                "out_volume": round(mo["volume"], 3),
                "report_input_volume": vol.get("InputVolume"),
                "report_output_volume": vol.get("OutputVolume"),
            }
    except Exception as e:
        out["independent_error"] = str(e)
    # source-free replay: unpack DSH to STL and compare hashes
    dsh = os.path.join(d, rid + ".dsh.gz")
    stl = os.path.join(d, rid + ".stl")
    if mode == "sourcefree" and os.path.exists(dsh) and os.path.exists(stl):
        rep = os.path.join(d, "replay.stl")
        rr = subprocess.run([BIN, "unpack", "-in", dsh, "-out", rep], capture_output=True, text=True, timeout=300)
        ok = rr.returncode == 0 and os.path.exists(rep) and sha(rep) == sha(stl)
        out["replay"] = {"ok": bool(ok), "exit": rr.returncode,
                         "replay_sha256": sha(rep) if os.path.exists(rep) else None,
                         "stl_sha256": sha(stl)}
    else:
        out["replay"] = None

    ep = os.path.join(EVAL, goal, mode, rid + ".json")
    os.makedirs(os.path.dirname(ep), exist_ok=True)
    json.dump(out, open(ep, "w"), indent=2)
    rows.append(out)
    print(f"{rid:28s} {goal:9s} {mode:12s} geom={out.get('geometry_passed')} tgt={out.get('target_met')} "
          f"acc={out.get('accepted')} replay={None if out['replay'] is None else out['replay']['ok']} "
          f"worst={out.get('worst_local_p95_units') and round(out['worst_local_p95_units'], 4)}", flush=True)

json.dump(rows, open(os.path.join(EVAL, "summary.json"), "w"), indent=2)
print("evaluated", len(rows))
