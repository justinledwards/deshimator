"""Extract outlines from the latest evaluated generating hull, not older
fixed-angle sketches or noisy independent stem probes."""
import os,json,numpy as np
from pathlib import Path
exec(Path('bow-join-parent-surface.py').read_text())
v=np.linspace(0,1,401);P=surface(np.zeros(len(v)),v)
# Check exact endpoints, curvature smoothness and source distance separately.
D=json.load(open('ultra-bottom-outline.json'));print('stem endpoints',P[0],P[-1], 'bottom nearest',min(np.linalg.norm(np.asarray(D)-P[0],axis=1)),flush=True)
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);TT=np.frombuffer(open(os.environ.get('BENCHY_STL','/tmp/benchy-test/3DBenchy.stl'),'rb').read(),dtype=dt,offset=84)['v'].astype(float)
A,I=np.unique(TT.reshape(-1,3),axis=0,return_inverse=True);tree=BVHTree.FromPolygons([Vector(x) for x in A],I.reshape(-1,3).tolist(),all_triangles=True)
e=np.array([tree.find_nearest(Vector(x))[3]for x in P]);print('bow source distance P95',np.percentile(e,95),'max',max(e),flush=True)
q=np.gradient(P,axis=0);g=np.gradient(q,axis=0);k=(q[:,0]*g[:,2]-q[:,2]*g[:,0])/np.maximum(np.linalg.norm(q,axis=1)**3,1e-12);print('curvature sign switches',np.sum(k[2:-2]*k[3:-1]<0),flush=True)
Path('validated-hull-outline-curves.json').write_text(json.dumps({'bottom':D,'bow':P.tolist(),'bowSourceP95':float(np.percentile(e,95)),'bowSourceMax':float(max(e)),'source':'ultra bottom boundary and continuous whole-hull evaluator'},separators=(',',':')))
