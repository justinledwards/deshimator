#!/usr/bin/env python3
"""Flatten research candidate ledgers for analysis. No source assets required."""
import json, pathlib, subprocess, os
root=pathlib.Path(__file__).resolve().parent
rows=[]
for f in sorted(root.glob("benchy-*/ledger.json")):
    d=json.loads(f.read_text())
    for c in d["Candidates"]:
        m=c["Metrics"];top=m["Topology"]
        rows.append(dict(run=f.parent.name, id=c["ID"], parent=c["Parent"],
            specialist=c["Specialist"], round=c["Round"], winner=c["ID"]==d["Winner"],
            pareto=c["ID"] in d["Frontier"], duplicate_of=c.get("DuplicateOf",""),
            error=c.get("Error",""), forward_p95_mm=m["ForwardP95"],
            reverse_p95_mm=m["ReverseP95"], local_p95_mm=m["WorstCellP95"], high_curvature_p95_mm=m.get("HighCurvatureP95"), crossings=m.get("Crossings"),
            sampled_area_coverage=m["Coverage"], recipe_bytes=m["Bytes"],
            curves=m["Curves"], controls=m["Controls"], triangles=m["Triangles"],
            boundary=top["Boundary"], nonmanifold=top["NonManifold"],
            components=top["Components"], degenerate=top["Degenerate"],
            sample_goal_train=m["WithinGoal"], solve_ms=c["SolveMS"],
            residual_cells=c["ResidualCells"], score=m["Score"],
            overall_holdout_p95_mm=d["Test"]["Area"]["P95"] if c["ID"]==d["Winner"] else None,
            reverse_holdout_p95_mm=d["Test"]["ReverseArea"]["P95"] if c["ID"]==d["Winner"] else None,
            target_mm=d["TestGoalMM"]))
out=root/"candidates.jsonl";out.write_text("".join(json.dumps(x)+"\n" for x in rows))
os.chdir(root)
subprocess.run(["duckdb",":memory:","-c","COPY (SELECT * FROM read_json_auto('candidates.jsonl',format='newline_delimited')) TO 'Benchy-symbolic-candidates.parquet' (FORMAT PARQUET,COMPRESSION ZSTD,COMPRESSION_LEVEL 19)"],check=True)
print(len(rows),"candidate records")
