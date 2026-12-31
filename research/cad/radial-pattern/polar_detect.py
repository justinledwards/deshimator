"""Independent radial-pattern diagnostics. Axis from full-circle analytic regions,
not hardcoded model coordinates. Axial ray depth signatures sampled at measured radius."""
import math,sys,gzip,json
from pathlib import Path
import numpy as np
from mathutils import Vector
from mathutils.bvhtree import BVHTree
src=Path(sys.argv[-3]); regions=Path(sys.argv[-2]); out=Path(sys.argv[-1]);out.mkdir(exist_ok=True)
doc=json.load(gzip.open(regions)); rows=[r for r in doc['regions'] if r['surface'] in ('cone','cylinder') and r.get('model',{}).get('sweepDegrees',0)>350]
# Choose largest coherent axis cluster and fit shared line by weighted projection.
if len(rows)<2:raise ValueError('insufficient full-sweep surfaces')
# Require coaxial, not merely parallel, evidence. Area-weighted cluster avoids
# assigning different bore centers to the same narrow wheel.
def cluster(seed):
 a=np.array(seed['model']['axis']);o=np.array(seed['model']['origin'])
 tolerance=max(seed['model'].get('radius',0)*.006,1e-8)
 return [r for r in rows if abs(np.dot(r['model']['axis'],a))>.9999
         and np.linalg.norm(np.cross(np.array(r['model']['origin'])-o,a))<=tolerance]
clusters=[cluster(r) for r in rows]
rows=max(clusters,key=lambda x:sum(r['area'] for r in x))
if len(rows)<2 or sum(r['area'] for r in rows)<doc['area']*.10:
 raise ValueError('no dominant coaxial area cluster')
rows.sort(key=lambda r:-r['area']);seed=np.array(rows[0]['model']['axis']);seed*=1 if seed[np.argmax(np.abs(seed))]>0 else -1
a=np.array([r['model']['axis'] for r in rows]); a*=np.sign(a@seed)[:,None];w=np.array([r['area'] for r in rows]);axis=(a*w[:,None]).sum(axis=0);axis/=np.linalg.norm(axis)
orig=np.array([r['model']['origin'] for r in rows]);centers=orig-(orig@axis)[:,None]*axis
center=np.average(centers,axis=0,weights=w)
basis=np.eye(3)[np.argmin(abs(axis))];u=np.cross(axis,basis);u/=np.linalg.norm(u);v=np.cross(axis,u)
dt=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')])
T=np.fromfile(src,dtype=dt,offset=84)['v'].astype(float)
X,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);F=I.reshape(-1,3)
z=(X-center)@axis;rho=np.hypot((X-center)@u,(X-center)@v);lo,hi=z.min(),z.max();R=rho.max()
b=BVHTree.FromPolygons([Vector(x) for x in X],F.tolist(),all_triangles=True)
N=720; nrad=96; pad=R*.131
angs=2*np.pi*np.arange(N)/N;rr=(np.arange(nrad)+.5)/nrad*R
dirs=np.cos(angs)[:,None]*u+np.sin(angs)[:,None]*v
D=np.zeros((2,nrad,N),float);D[:]=hi-lo
for end in range(2):
 sign=1 if end==0 else -1;z0=lo-pad if end==0 else hi+pad
 for i,r in enumerate(rr):
  for j,d in enumerate(dirs):
   p=Vector(center+axis*z0+r*d)
   hit,_,_,dist=b.ray_cast(p,Vector(sign*axis),hi-lo+2*pad)
   if hit is not None:D[end,i,j]=max(0,dist-pad)
# Avoid constant radial rows: rotation evidence only from actual azimuth variation.
S=D-np.median(D,axis=-1,keepdims=True)
valid=np.std(S,axis=-1)>R*.003275
if not np.any(valid):raise ValueError('no angular variation')
base=np.sqrt(np.mean(S[valid]**2))
tests=[]
for n in range(2,17):
 shift=N/n;L=np.arange(N)+shift;i=np.floor(L).astype(int)%N;f=L-np.floor(L);shifted=S[...,i]*(1-f)+S[...,(i+1)%N]*f
 diff=(S-shifted)[valid]
 tests.append({'repeat':n,'degrees':360/n,'rms':float(np.sqrt(np.mean(diff**2))), 'relativeToSignal':float(np.sqrt(np.mean(diff**2))/base)})
tests.sort(key=lambda t:t['rms'])
# Cross-section radial envelope per axial station, median over angular directions.
# Separate angularly invariant outside ring from varying spoke openings.
ts=np.linspace(lo,hi,221);Q=np.zeros((len(ts),72));Q[:]=np.nan
for i,t in enumerate(ts):
 for j,d in enumerate(dirs[::10]):
  hit,_,_,dist=b.ray_cast(Vector(center+axis*t+d*(R+pad)),Vector(-d),R+pad)
  if hit is not None:Q[i,j]=R+pad-dist
q=np.nanmedian(Q,axis=1)
result={'axis':axis.tolist(),'axisOrigin':center.tolist(),'basisU':u.tolist(),'basisV':v.tolist(),'axisRegionCount':len(rows),'largestRadius':float(R),'axialLimits':[float(lo),float(hi)],'signalRMS':float(base),'varyingRadialRows':valid.sum(axis=1).tolist(),'repeatHypotheses':tests,'radialEnvelope':[[float(t),float(r) if np.isfinite(r) else None] for t,r in zip(ts,q)]}
(out/'polar.json').write_text(json.dumps(result,indent=2));np.savez_compressed(out/'polar-depth.npz',depth=D,radius=rr,angles=angs,envelope=Q,axial=ts)
print(json.dumps({k:result[k] for k in ['axis','axisOrigin','largestRadius','axialLimits','signalRMS','varyingRadialRows','repeatHypotheses']},indent=2))
