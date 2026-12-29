"""Join the generated cap to the analytic hull using shared seam indices."""
import json
from pathlib import Path

hull = json.loads(Path("hull-with-adaptive-bottom.json").read_text())
cap = json.loads(Path("closed-cap-constrained.json").read_text())
vertices, faces = hull["vertices"], hull["faces"]
def key(p):
    return tuple(round(x, 7) for x in p)
indices = {key(p): i for i, p in enumerate(vertices)}
remap = []
for p in cap["vertices"]:
    k = key(p)
    i = indices.get(k)
    if i is None:
        i = len(vertices)
        indices[k] = i
        vertices.append(p)
    remap.append(i)
faces.extend([[remap[i] for i in face] for face in cap["faces"]])
Path("hull-adaptive-bottom-with-cap.json").write_text(json.dumps(hull, separators=(",", ":")))
print(len(vertices), len(faces))
