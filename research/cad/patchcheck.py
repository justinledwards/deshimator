"""QA on a STEP reader's own tessellation versus the actual claimed triangles."""
import json,gzip,sys
from pathlib import Path
import numpy as np
sys.path.insert(0,str(Path(__file__).parent))
import measure
from shellstudy import read_stl
own=np.array(json.load(gzip.open('membership.json.gz')))
tri=read_stl(sys.argv[-1])
measure.goal=json.load(open('recipe.json'))['sourceDiagonal']*.0012
measure.fine=measure.goal/10
rows=[]
for s in json.load(open('faces/faces.json')):
    if not s['verifiedFace']:continue
    i=s['index']
    a=tri[own==i+1]
    d=json.load(open('faces/patch-%d.json'%i))
    b=np.array(d['vertices']).reshape(-1,3)[np.array(d['faces']).reshape(-1,3)]
    f=measure.directed(a,b)[0];r=measure.directed(b,a)[0]
    rows.append(dict(index=i,sourceTriangles=len(a),readerTriangles=len(b),forward=f,reverse=r,
                     fineFit=all(u['p95']<=measure.fine and u['coverage']>=.999 for u in (f,r))))
Path('patch-check.json').write_text(json.dumps(rows,indent=2))
