"""Validate the joined holder against actual source geometry, excluding
below-deck source pocket walls and floor until the hull volume is joined."""
import os,json,gzip,numpy as np
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
D=json.load(open('native-construction-holder-test.json'))['features'];p=D['raised-84']['parameters'];q=D['pocket-84']['parameters']
V0=json.load(open('construction-replay-holder-test/engrave-10.json'));V=np.array(V0['vertices']);F=np.array(V0['faces']);tree=BVHTree.FromPolygons([Vector(x)for x in V],F.tolist(),all_triangles=True)
dt=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);labels=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
outer=set(p['TopWalls']+p['LowerWalls']+[p['TopPlane']]+[r['Region']for r in p['TopRounds']+p['LowerRounds']]);outer.discard(p['AttachmentWall']);inner=set(q['Walls'])
rng=np.random.default_rng(44);out={}
for name,ids in [('holderExterior',outer),('pocketWallsAboveDeck',inner)]:
 A=T[np.isin(labels,list(ids))];a=np.linalg.norm(np.cross(A[:,1]-A[:,0],A[:,2]-A[:,0]),axis=1);I=rng.choice(len(A),20000,p=a/a.sum());u=np.sqrt(rng.random(len(I)));v=rng.random(len(I));P=A[I,0]*(1-u[:,None])+A[I,1]*(u*(1-v))[:,None]+A[I,2]*(u*v)[:,None];P=P[P[:,2]>8.504];e=np.array([tree.find_nearest(Vector(x))[3] for x in P]);out[name]={'samples':len(P),'p95':float(np.percentile(e,95)),'max':float(max(e)),'within0p01':float(np.mean(e<=.01))}
print(out,flush=True);Path('native-holder-join-validation.json').write_text(json.dumps(out,indent=2))
