"""Regenerate the global non-folding radial inner wall from compact guide
and regression recipe. No source scan required. Each angle has a single,
monotonically rising longitudinal coordinate: the old offset map cannot fold."""
import json,numpy as np,math
from pathlib import Path
R=json.load(open('global-inner-hull-recipe.json'));top=np.array(R['top']);bottom=np.array(R['bottom']);pole=R['pole'];angles=np.arctan2(top[:,1],top[:,0]-pole)
# Reuse pure geometry functions from the fitting script, not its source IO.
src=Path('fit-inner-hull-global.py').read_text();exec(src[src.index('def radial('):src.index('D=json.load(gzip')]);exec(src[src.index('def basis('):src.index('train=np.arange')]);rt,zt,rb,zb=guides(angles);assert np.all(zt>zb);rows=[]
for s0 in np.linspace(1,0,73):
 s=np.full(len(angles),s0);r=rb+(rt-rb)*s+basis(angles,s,R['angularControls'],R['degree'])@np.array(R['coefficients']);z=zb+(zt-zb)*s*s;rows.append(np.c_[pole+r*np.cos(angles),r*np.sin(angles),z]);assert np.all(r>0)
rows[0]=top.copy();W=np.array(rows).transpose(1,0,2);V=W.reshape(-1,3);n=W.shape[1];F=[]
for i in range(len(W)):
 j=(i+1)%len(W)
 for k in range(n-1):a=i*n+k;b=j*n+k;F.extend([[a,b,b+1],[a,b+1,a+1]])
Path('global-inner-hull-mesh.json').write_text(json.dumps({'vertices':V.tolist(),'faces':F,'ringSize':n,'upperAttachment':W[:,0].tolist(),'floorAttachment':W[:,-1].tolist(),'scope':'Global guide-based inner shell, direct radial surface, shared top and floor boundary'},separators=(',',':')));print('inner triangles',len(F),'min height',min(zt-zb),'boundary nodes',len(top),flush=True)
