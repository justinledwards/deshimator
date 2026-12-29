#!/usr/bin/env python3
"""Evaluate the 4f85703 release-candidate matrix (opt-in / default / source-detail)."""
import glob, hashlib, json, os, subprocess, sys
from concurrent.futures import ThreadPoolExecutor
import numpy as np

BASE = os.environ.get("DESHIMATOR_QA_ROOT", os.path.abspath(os.path.join(os.path.dirname(__file__), "..")))
COMMIT = "4f85703"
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


def fast_stl(p):
    raw = np.fromfile(p, dtype=np.uint8)
    n = int.from_bytes(raw[80:84].tobytes(), "little")
    if len(raw) < 84 or 84 + 50 * n != len(raw):
        raise ValueError("not binary STL " + p)
    rec = np.frombuffer(raw[84:].tobytes(),
                        dtype=np.dtype([("n", "<3f4"), ("v", "<9f4"), ("a", "<u2")]), count=n)
    v = rec["v"].astype(np.float64).reshape(n, 3, 3)
    verts = v.reshape(-1, 3)
    vol = float(np.einsum("ij,ij->i", v[:, 0], np.cross(v[:, 1], v[:, 2])).sum() / 6.0)
    return dict(min=verts.min(0), max=verts.max(0), volume=vol, triangles=n)


def resolve_src(rid):
    gm = json.load(open(os.path.join(BASE, "inputs", "generated_manifest.json")))
    for e in gm:
        if e["id"] == rid:
            return os.path.join(BASE, e["file"])
    return os.path.join(BASE, "inputs", "cc0", rid + ".stl")


def replay(args):
    dsh, stl, rep = args
    try:
        rr = subprocess.run([BIN, "unpack", "-in", dsh, "-out", rep],
                            capture_output=True, text=True, timeout=600)
        ok = rr.returncode == 0 and os.path.exists(rep) and sha(rep) == sha(stl)
        return ok, rr.returncode, rr.stdout[-300:] + rr.stderr[-300:]
    except Exception as e:
        return False, -1, str(e)


rows = []
jobs = []
for cmdfile in sorted(glob.glob(os.path.join(RUNS, "*", "*", "*", "command.json"))):
    d = os.path.dirname(cmdfile)
    meta = json.load(open(cmdfile))
    rid, goal, var = meta["input"], meta["goal"], meta["variant"]
    rp = os.path.join(d, rid + "-report.json")
    out = dict(input=rid, family=meta.get("family"), goal=goal, goal_rel=meta["goal_rel"], variant=var,
               target=meta["target"], exit=meta["exit"], wall_s=meta["wall_s"], input_triangles=meta["input_triangles"],
               report_exists=os.path.exists(rp), stl_exists=os.path.exists(os.path.join(d, rid + ".stl")),
               dsh_exists=os.path.exists(os.path.join(d, rid + ".dsh.gz")))
    if not out["report_exists"]:
        out["status"] = "CRASH_NO_REPORT"
        rows.append(out)
        continue
    r = json.load(open(rp))
    out.update(passed=r.get("Passed"), geometry_passed=r.get("GeometryPassed"), target_met=r.get("TargetMet"),
               reduced=r.get("Reduced"), accepted=r.get("Accepted"), source_free=r.get("SourceFree"),
               boundary_trim_applied=r.get("BoundaryTrimApplied"), mode=r.get("Mode"),
               triangle_goal=r.get("TriangleGoal"), output_triangles=(r.get("Output") or {}).get("Triangles"),
               warnings=r.get("Warnings"))
    topo = r.get("Output") or {}
    inn = r.get("Input") or {}
    out["output_topology"] = {k: topo.get(k) for k in ("Boundary", "NonManifold", "Degenerate", "DuplicateFaces", "Components", "Euler")}
    out["input_topology"] = {k: inn.get(k) for k in ("Boundary", "NonManifold", "Degenerate", "DuplicateFaces", "Components", "Euler")}
    out["strict_topology_pass"] = (topo.get("Boundary", 1) == 0 and topo.get("NonManifold", 1) == 0
                                   and topo.get("Degenerate", 1) == 0 and topo.get("DuplicateFaces", 1) == 0
                                   and topo.get("Components") == inn.get("Components")
                                   and r.get("OutputWindingErrors", 0) == 0 and r.get("OutputPinchedVertices", 0) == 0
                                   and (r.get("Validation") or {}).get("Crossings", 0) == 0)
    val = r.get("Validation") or {}
    det = r.get("Detail") or {}
    bins = det.get("WorstBins") or []
    worst = max((b["Stats"]["P95"] for b in bins), default=None)
    scale = (r.get("Transform") or {}).get("Scale", 1.0)
    ntol = r.get("NormalizedTolerance")
    out.update(normalized_tolerance=ntol, source_unit_goal=r.get("SourceUnitGoal"),
               area_p95_units=r.get("SourceUnitsP95"),
               area_p95_pass=(r.get("SourceUnitsP95") is not None and r.get("SourceUnitGoal") and
                              r["SourceUnitsP95"] <= r["SourceUnitGoal"] + 1e-12),
               worst_local_p95_units=(None if worst is None else worst * scale),
               worst_local_ratio=(None if worst is None else worst / ntol),
               worst_local_pass=(None if worst is None else worst <= ntol + 1e-6),
               reverse_area_p95_units=(det.get("ReverseArea") or {}).get("P95"),
               high_curvature_p95_units=(det.get("HighCurvature") or {}).get("P95"))
    dim = r.get("Dimensions") or {}
    out["dimensions"] = {k: dim.get(k) for k in ("Applicable", "Passed", "MaxError", "Goal", "InputSpan", "OutputSpan", "SpanDelta")}
    vol = r.get("Volume") or {}
    out["volume"] = {k: vol.get(k) for k in ("Applicable", "Passed", "InputVolume", "OutputVolume", "Delta",
                                              "RelativeChangePercent", "AllowedVolumeError", "Goal", "Reason")}
    occ = r.get("Occupancy") or {}
    out["occupancy"] = {k: occ.get(k) for k in ("Applicable", "EstimatedAdded", "EstimatedMissing", "EstimatedXOR",
                                                "EquivalentDisplacement", "Goal")}
    out["boundary_loops"] = dict(src=r.get("SourceBoundaryLoops"), out=r.get("OutputBoundaryLoops"),
                                 bad=r.get("OutputBoundaryBadVertices"))
    # independent bbox/volume
    try:
        srcp = resolve_src(rid); outp = os.path.join(d, rid + ".stl")
        if os.path.exists(srcp) and os.path.exists(outp):
            ms, mo = fast_stl(srcp), fast_stl(outp)
            out["independent"] = dict(src_bounds_min=[round(float(x), 6) for x in ms["min"]],
                                      src_bounds_max=[round(float(x), 6) for x in ms["max"]],
                                      out_bounds_min=[round(float(x), 6) for x in mo["min"]],
                                      out_bounds_max=[round(float(x), 6) for x in mo["max"]],
                                      bbox_max_abs_delta=round(float(max(abs(mo["max"] - ms["max"]).max(),
                                                                          abs(mo["min"] - ms["min"]).max())), 6),
                                      src_volume=round(ms["volume"], 3), out_volume=round(mo["volume"], 3))
    except Exception as e:
        out["independent_error"] = str(e)
    # queue replay if dsh exists
    if out["dsh_exists"] and out["stl_exists"]:
        jobs.append((rid, goal, var, os.path.join(d, rid + ".dsh.gz"), os.path.join(d, rid + ".stl"),
                     os.path.join(d, "replay.stl")))
    ep = os.path.join(EVAL, goal, var, rid + ".json")
    os.makedirs(os.path.dirname(ep), exist_ok=True)
    rows.append(out)

replay_result = {}
with ThreadPoolExecutor(max_workers=6) as ex:
    futs = {ex.submit(replay, (dsh, stl, rep)): (rid, goal, var) for (rid, goal, var, dsh, stl, rep) in jobs}
    for f, key in futs.items():
        ok, rc, tail = f.result()
        replay_result[key] = (ok, rc, tail)

for r in rows:
    key = (r["input"], r["goal"], r["variant"])
    if key in replay_result:
        ok, rc, tail = replay_result[key]
        r["replay_ok"] = bool(ok)
        r["replay_exit"] = rc
    # write per-run eval with replay info
    ep = os.path.join(EVAL, r["goal"], r["variant"], r["input"] + ".json")
    if os.path.exists(os.path.dirname(ep)):
        json.dump(r, open(ep, "w"), indent=2)

json.dump(rows, open(os.path.join(EVAL, "summary.json"), "w"), indent=2)
print("evaluated", len(rows), "rows; replays", len(replay_result))
for r in rows:
    if r.get("status") == "CRASH_NO_REPORT":
        print("CRASH:", r["input"], r["goal"], r["variant"], "exit", r["exit"])
print("replay ok:", sum(1 for r in rows if r.get("replay_ok")), "/", sum(1 for r in rows if "replay_ok" in r))
