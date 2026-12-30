#!/usr/bin/env python3
"""Generate tiny deterministic fixture recipes and replay manifest for Mac replay.

Runs the chart-feedback deterministic fixture generator, packs three tiny
procedural fixtures with GF1, unpacks each recipe, and writes the recipe bytes
plus SHA-256s into research/holdouts/gf1-qualification/replay/.
"""
import hashlib, json, os, pathlib, platform, shutil, subprocess, sys, time

def sha256_file(p):
    h = hashlib.sha256()
    with pathlib.Path(p).open("rb") as f:
        for c in iter(lambda: f.read(1 << 20), b""):
            h.update(c)
    return h.hexdigest()

def run(cmd, cwd=None):
    t0 = time.monotonic()
    p = subprocess.run([str(x) for x in cmd], cwd=cwd, capture_output=True, text=True)
    return {"command": [str(x) for x in cmd], "exit": p.returncode, "wall_s": time.monotonic() - t0,
            "stdout": p.stdout[-4000:], "stderr": p.stderr[-4000:]}

def main():
    repo = pathlib.Path(__file__).resolve().parents[3]
    outdir = repo / "research/holdouts/gf1-qualification/replay"
    outdir.mkdir(parents=True, exist_ok=True)
    raw = repo / ".bench-tmp/gf1-qualify/replay"
    if raw.exists(): shutil.rmtree(raw)
    raw.mkdir(parents=True)
    fixtures_dir = raw / "fixtures"
    gen = run(["go", "run", "./research/holdouts/chart-feedback/fixtures", str(fixtures_dir)], cwd=repo)
    if gen["exit"] != 0:
        raise SystemExit("fixture generator failed: " + gen["stderr"])
    gen_rows = json.loads(gen["stdout"] or "[]")
    gen_hashes = {r["ID"]: r["SHA256"] for r in gen_rows}
    gf1 = repo / ".bench-tmp/bin/deshimator-gf1"
    commit = subprocess.run(["git", "rev-parse", "HEAD"], cwd=repo, capture_output=True, text=True).stdout.strip()
    gover = subprocess.run(["go", "version"], cwd=repo, capture_output=True, text=True).stdout.strip()
    cases = [
        ("eccentric-draft", 460, "Eccentric drafted collar, 192-ring outer wall + eccentric bore; rotates scale 72"),
        ("skew-foil", 4, "Thin skew foil cuboid sheared by x += .3y + .4z; scale .003"),
        ("offset-cavity", 7, "Offset nested box cavity (outer + reversed inner box); scale 2.7"),
    ]
    # archived hash sources in repo
    archived = {}
    for f in ("research/holdouts/chart-feedback/independent.jsonl", "research/holdouts/chart-feedback/frozen.jsonl"):
        p = repo / f
        if p.exists():
            for line in p.read_text().splitlines():
                try: r = json.loads(line)
                except Exception: continue
                if r.get("ID"):
                    archived[r["ID"]] = {"file": f, "InputSHA": r.get("InputSHA"), "RecipeSHA": r.get("RecipeSHA"),
                                         "STLSHA": r.get("STLSHA"), "RecipeBytes": r.get("RecipeBytes"),
                                         "Input": r.get("Input"), "Target": r.get("Target"), "Output": r.get("Output"),
                                         "Status": r.get("Status"), "Mode": r.get("Mode")}
    items = []
    for name, target, desc in cases:
        fix = fixtures_dir / (name + ".json")
        wd = raw / name; wd.mkdir()
        prefix = wd / "pack"
        cmd = [gf1, "pack", "-geometry-first", "-in", fix, "-out", prefix,
               "-relative-goal", ".00277", "-target", str(target), "-detail", "25000"]
        pack = run(cmd, cwd=raw)
        recipe = pathlib.Path(str(prefix) + ".dsh.gz")
        stl = pathlib.Path(str(prefix) + ".stl")
        report = pathlib.Path(str(prefix) + "-report.json")
        rep = json.loads(report.read_text()) if report.exists() else None
        if not recipe.exists() or not stl.exists():
            raise SystemExit(f"{name}: pack failed exit={pack['exit']} {pack['stderr']}")
        shutil.copyfile(recipe, outdir / (name + ".dsh.gz"))
        replay_stl = wd / "replay.stl"
        ucmd = [gf1, "unpack", "-in", recipe, "-out", replay_stl]
        unpack = run(ucmd, cwd=raw)
        recipe_bytes = recipe.read_bytes()
        recipe_sha = hashlib.sha256(recipe_bytes).hexdigest()
        stl_sha = sha256_file(stl)
        replay_sha = sha256_file(replay_stl) if replay_stl.exists() else None
        # decompress gzip prefix to inspect magic
        try:
            import gzip
            dec = gzip.decompress(recipe_bytes)
            pfx = dec[:16].hex()
        except Exception:
            pfx = None
        arch = archived.get(name)
        arch_cmp = None
        if arch and arch.get("RecipeSHA"):
            arch_cmp = {
                "repository_file": arch["file"],
                "archived_input_sha256": arch.get("InputSHA"),
                "linux_fixture_sha256": gen_hashes.get(name),
                "input_sha_match": arch.get("InputSHA") == gen_hashes.get(name),
                "archived_recipe_sha256": arch["RecipeSHA"],
                "archived_recipe_bytes": arch.get("RecipeBytes"),
                "archived_stl_sha256": arch["STLSHA"],
                "archived_input_triangles": arch["Input"],
                "archived_target": arch["Target"],
                "archived_output_triangles": arch["Output"],
                "linux_recipe_bytes": len(recipe_bytes),
                "recipe_bytes_match": arch.get("RecipeBytes") == len(recipe_bytes),
                "recipe_match": arch["RecipeSHA"] == recipe_sha,
                "replay_stl_match": arch["STLSHA"] == replay_sha,
            }
        items.append({
            "name": name,
            "description": desc,
            "fixture_path_generated": str(fix),
            "fixture_sha256": gen_hashes.get(name),
            "source_triangles": len((json.loads(fix.read_text()).get("Index") or [])) // 3 if fix.exists() else None,
            "params": {"relative_goal": ".00277", "target": target, "detail": "25000"},
            "command": [str(x) for x in cmd],
            "pack_exit": pack["exit"],
            "pack_report_summary": {k: (rep or {}).get(k) for k in ("Mode", "GeometryPassed", "TargetMet", "Reduced", "Accepted", "SourceFree", "Output", "RecipeBytes", "STLBytes", "SourceUnitsP95", "Warnings")},
            "geometry": {k: ((rep or {}).get("Geometry") or {}).get(k) for k in ("Status", "Reason", "TrimRejection", "BudgetDeferred", "Selected", "trialCount")},
            "recipe_file": str((outdir / (name + ".dsh.gz")).relative_to(repo)),
            "recipe_bytes": len(recipe_bytes),
            "recipe_sha256": recipe_sha,
            "recipe_gzip_decompressed_prefix_hex": pfx,
            "unpack_command": [str(x) for x in ucmd],
            "unpack_exit": unpack["exit"],
            "replay_stl_sha256": replay_sha,
            "replay_stl_bytes": replay_stl.stat().st_size if replay_stl.exists() else None,
            "pack_stl_sha256": stl_sha,
            "replay_matches_pack_stl": replay_sha == stl_sha,
            "archived_arm64_repo_hash_comparison": arch_cmp,
        })
    # existing Mac GF1 hash search documentation
    manifest = {
        "schema": "gf1-qualification-replay-v1",
        "created_utc": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "purpose": "Tiny deterministic GF1 recipes for root/Justin to replay on Mac: unpack each recipe with the same GF1 binary version (Linux replay STL SHA-256 included) and compare hashes. Cross-architecture equality is not assumed; this is the check.",
        "generator": {
            "source": "research/holdouts/chart-feedback/fixtures/main.go",
            "repo_commit": commit,
            "command": "go run ./research/holdouts/chart-feedback/fixtures <dir>",
            "fixtures_sha256": gen_hashes,
        },
        "host": {"hostname": platform.node(), "system": platform.system(), "machine": platform.machine(),
                 "go_version": gover, "linux_kernel": platform.release()},
        "gf1_command_template": "deshimator-gf1 pack -geometry-first -in <fixture.json> -out <prefix> -relative-goal .00277 -target <T> -detail 25000",
        "unpack_command_template": "deshimator-gf1 unpack -in <recipe.dsh.gz> -out replay.stl",
        "replay_stl_commit_note": "Only recipe files + hashes are committed; the tiny fixture inputs are regenerated by the deterministic Go generator at the recorded commit.",
        "existing_mac_gf1_hash_check": {
            "searched": "grep for macOS/darwin/arm64/Mac across research/holdouts; inspected research/holdouts/chart-feedback/frozen.jsonl and independent.jsonl",
            "finding": "The repository contains archived GF1 InputSHA/RecipeSHA/STLSHA values in research/holdouts/chart-feedback/independent.jsonl and frozen.jsonl. REPORT.md documents the principal run/timing on macOS arm64 M3 Go 1.27.4, but the JSONL rows themselves do not record OS/architecture and ROOT-AUDIT.md states cross-architecture GF1 replay remains unverified. No separate Mac-specific GF1 hash file was found. For the three fixtures here, the Linux Go 1.26.8 generated fixture JSON SHA-256 differs from archived InputSHA (the fixture generator applies transcendental orientation transforms, and Go/libm/version differences can change least-significant bits). Consequently archived recipe hashes are not an input-identical Mac comparison; per-item results show whether unpacked STL hashes still coincide (2/3 here) while recipe bytes/hashes differ (3/3). The committed Linux recipes are self-contained for replay on Mac and carry their own SHA-256s and replay STL SHA-256s.",
            "archived_fixture_rows_found": [k for k in ("eccentric-draft", "skew-foil", "offset-cavity") if archived.get(k, {}).get("RecipeSHA")],
        },
        "items": items,
    }
    (outdir / "manifest.json").write_text(json.dumps(manifest, indent=1) + "\n")
    print(json.dumps({"replay_dir": str(outdir), "items": [{k: it[k] for k in ("name", "recipe_bytes", "recipe_sha256", "replay_stl_sha256", "archived_arm64_repo_hash_comparison")} for it in items]}, indent=1))

if __name__ == "__main__":
    main()
