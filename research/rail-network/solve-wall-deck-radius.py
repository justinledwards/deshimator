"""Infer the wall/deck rolling blend radius from the discovered parent
plane chain and common blend, using opposing surface geometry. Radius
votes from source samples only; no fixed millimeter assumption."""
import os,json,gzip,numpy as np
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
D=json.load(open('automatic-deck-recipe.json'));G=json.load(open('discovered-shell-operations.json'));g=G['shellCandidates'][0];deck=G['deckCandidates'][0];t=g['thickness'];up=np.array(D['up']);long=np.array(D['longitudinal'])
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
def BV(Q):
 P,I=np.unique(Q.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(v) for v in P],I.reshape(-1,3).tolist(),all_triangles=True)
wall=BV(T[np.isin(rid,g['inner'])]);H=T[rid==deck['blend']];N=np.cross(H[:,1]-H[:,0],H[:,2]-H[:,0]);a=np.linalg.norm(N,axis=1);good=a>1e-12;N=N[good]/a[good,None];H=H[good];a=a[good]
rng=np.random.default_rng(18);i=rng.choice(len(H),20000,p=a/a.sum());u=np.sqrt(rng.random(len(i)));v=rng.random(len(i));P=H[i,0]*(1-u[:,None])+H[i,1]*(u*(1-v))[:,None]+H[i,2]*(u*v)[:,None];N=N[i]
near=np.array([wall.find_nearest(Vector(p))[3] for p in P]);x=P@long;z=P@up
rows=[]
for k,p in enumerate(D['planes']):
 n=np.array(p['n']);s=n[0]*x+n[1]*z-p['d'];nd=n[0]*(N@long)+n[1]*(N@up);f=x-s*n[0]
 # Find the locally valid undisturbed planar parent, far from the
 # transitions where the deck itself is already rounded.
 lo=D['arcs'][k-1]['tangentEnd'][0] if k else D['supportBounds']['lower'][0]
 hi=D['arcs'][k]['tangentStart'][0] if k<len(D['arcs']) else D['supportBounds']['upper'][0]
 r=s/np.maximum(1-nd,1e-12)
 mask=(f>lo+.1*t)&(f<hi-.1*t)&(nd>.15)&(nd<.9)&(s>0)&(r>.05*t)&(r<3*t)&(near<1.7*t)
 votes=r[mask];print('plane',k,'votes',len(votes),np.percentile(votes,[10,25,50,75,90]) if len(votes) else [],flush=True)
 rows.extend(votes.tolist())
d=np.sort(rows);best=None
for i,x in enumerate(d):
 hi=np.searchsorted(d,x+max(.005*t,.015*x),side='right')
 if best is None or hi-i>best[0]:best=(hi-i,i,hi)
n,l,h=best;r=float(np.median(d[l:h]));core=d[abs(d-r)<max(.008*t,.02*r)]
out={'radius':float(np.median(core)),'votes':len(d),'modeSupport':len(core)/len(d),'coreP95Deviation':float(np.percentile(abs(core-np.median(core)),95)),'thickness':t,'blendRegion':deck['blend']}
print(out,flush=True);Path('wall-deck-radius-recipe.json').write_text(json.dumps(out,indent=2))
