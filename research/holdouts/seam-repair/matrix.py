"""Run the opt-in CLI directly on a pinned local manifest. No downloads."""
import hashlib
import json
from pathlib import Path
import subprocess
import sys

exe, manifest, target = sys.argv[1:]
root = Path(target)
root.mkdir(exist_ok=True, parents=True)
for idx, item in enumerate(json.loads(Path(manifest).read_text())):
    src = Path(item["path"])
    digest = hashlib.sha256(src.read_bytes()).hexdigest()
    if digest != item["sha256"]:
        raise ValueError(f"Unexpected digest for {src}")
    prefix = str(root / f"{idx:02d}")
    proc = subprocess.run([exe, "source", "-unfold", "-in", str(src),
                           "-out", prefix, "-detail", "20000"],
                          capture_output=True, text=True, timeout=360)
    if proc.returncode not in (0, 2):
        raise RuntimeError(proc.stderr)
    j = json.loads(Path(prefix + "-report.json").read_text())
    a = j["folds"]
    assert (proc.returncode == 0) == a["Verified"]
    print(json.dumps(dict(id=item["id"], sha256=digest, status=j["status"],
        prepass=a["Prepass"], input=j["before"]["topology"],
        checked=a["PairsChecked"], verified=a["Verified"],
        conflicts=len(a["Initial"] or []) if a["PairsChecked"] else None,
        truncated=a["Truncated"], reason=a["Rejection"], ms=j["elapsedMs"],
        moved=len(a["Edits"] or []), maxMove=a["MaxMove"],
        triangles=j["outputTriangles"], stl=hashlib.sha256(Path(prefix+".stl").read_bytes()).hexdigest()),
        separators=(",", ":")), flush=True)
