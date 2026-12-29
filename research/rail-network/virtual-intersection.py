"""Predict parent-surface sharp intersection from rolling-ball tangent
contacts. Uses exact underside offset and local hull tangent continuation;
does not claim the global unrounded hull is solved."""
import json,numpy as np,math
from pathlib import Path
recipe=json.load(open('closed-rail-angular-recipe.json'));R=recipe['radius'];pole=recipe['pole'];src=Path('replay-closed-rail.py').read_text();exec(src[src.index("P=recipe['profile']"):src.index('P,F,nodes=mesh')])
meshP,meshF,nodes=mesh(recipe,recipe['ni'],recipe['na']);phi=np.array(nodes)
A=geometry(phi,recipe,5);H=A[:,0,:];L=A[:,-1,:]
# Reconstruct exact rolling center from horizontal radial curve and 1.9 mm offset.
rad=bmat(np.abs(phi)/math.pi,recipe['radial_knots'])@np.array(recipe['radial_controls']);xx=pole+rad*np.cos(phi);yy=rad*np.sin(phi);zz=np.interp(xx,OX,OZ);C=np.c_[xx,yy,zz]
SX=X+1.7*M/N;SZ=Z-1.7/N
Nh=(C-H)/R;N2=(C-L)/R
delta=L-H;d=delta-Nh*(delta*Nh).sum(1)[:,None];d/=np.linalg.norm(d,axis=1)[:,None]
V=[];lengths=[];residual=[]
for h,t in zip(H,d):
 def f(s):
  p=h+s*t;return p[2]-np.interp(p[0],SX,SZ)
 # Search bracket from tangency; keep first intersection in the positive
 # parent-support continuation. Search distance normalized by radius.
 grid=np.linspace(0,5*R,41);fs=[f(s) for s in grid];hits=np.flatnonzero(np.array(fs[:-1])*np.array(fs[1:])<=0)
 if len(hits)==0:
  V.append(None);lengths.append(None);continue
 a,b=grid[hits[0]],grid[hits[0]+1];fa=f(a)
 for _ in range(40):
  c=(a+b)/2
  if fa*f(c)<=0:b=c
  else:a=c;fa=f(a)
 s=(a+b)/2;p=h+s*t;V.append(p.tolist());lengths.append(float(s));residual.append(abs(f(s)))
valid=[i for i,x in enumerate(V) if x is not None];print('found',len(valid),'/',len(V),'continuation length min p50 p95 max',np.percentile([lengths[i] for i in valid],[0,50,95,100]),'residual',max(residual))
j=min(valid,key=lambda i:abs(H[i,1])+max(0,0-H[i,0]));print('bow sharp point',V[j],'actual fillet tangent',H[j].tolist(),'distance',lengths[j],flush=True)
Path('virtual-rail-intersection.json').write_text(json.dumps({'phi':phi.tolist(),'curve':V,'extension':lengths,'hullAttachment':H.tolist(),'ledgeAttachment':L.tolist(),'found':len(valid),'total':len(V),'max_residual':float(max(residual))},separators=(',',':')))
