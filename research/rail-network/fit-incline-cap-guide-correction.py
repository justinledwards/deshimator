"""Separate lower and upper cap support corrections from measured wall
intersections. Fit held-out section offsets using a cubic B-spline, then
sweep outer fillets with shared ledge and inner-face boundaries unchanged."""
import numpy as np,json,math,os
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
r=json.load(open('closed-rail-angular-recipe.json'));ns={'recipe':r,'np':np,'math':math,'json':json,'R':r['radius'],'pole':r['pole']};src=Path('replay-closed-rail.py').read_text();exec(src[src.index("P=recipe['profile']"):src.index('P,F,nodes=mesh')],ns)
X,Z,SX,SZ=map(ns.get,['X','Z','SX','SZ']);bmat=ns['bmat']
D=json.load(open('incline-cap-support-measurements.json'));x=np.array(sorted(set(q['x']for q in D)));Y=np.array([[np.mean([q[k]for q in D if q['x']==p and q['fitResidual']<.01])for k in ['bottomShift','topShift']]for p in x]);mask=np.isfinite(Y).all(1);x=x[mask];Y=Y[mask];lo=x.min();hi=x.max();t=(x-lo)/(hi-lo);train=np.arange(len(x))%4!=1
best=None
for n in [6,9,12,16,22,32]:
 k=np.linspace(0,1,n+2)[1:-1].tolist();B=bmat(t,k);L=np.diff(np.eye(B.shape[1]),n=2,axis=0);c=np.linalg.lstsq(np.r_[B[train],.045*L],np.r_[Y[train],np.zeros((len(L),2))],rcond=None)[0];p=B@c;e=abs(p[~train]-Y[~train]);p95=np.percentile(e,95);cost=p95+.00008*n;print(n,'heldout p95',p95,'max',e.max(),flush=True)
 if best is None or cost<best[0]:best=(cost,k,c,float(p95))
_,k,c,p95=best
def correction(x,i):
 u=np.clip((x-lo)/(hi-lo),0,1);q=bmat(u,k)@c[:,i]
 # Fade only at the measured span's outer limits to avoid an artificial
 # discontinuity into still-unmeasured corner/ascent regions.
 f=np.clip(np.minimum((x-lo)/.5,(hi-x)/.5),0,1);f=f*f*(3-2*f)
 return q*f
C=json.load(open('closed-cap-global-guide-before-incline-correction.json'));B=np.array(C['vertices']).reshape(-1,C['ringSize'],3);old=B.copy();sign=np.sign(B[:,7,1]);lower=sign*correction(B[:,7,0],0);upper=sign*correction(B[:,9,0],1)
# The old shared ledge is an independent constraint. Do not invert it when
# adjusting the bottom support; flag clipped stations for joint re-solving.
v=B[:,3,:2]-B[:,0,:2];width=np.linalg.norm(v,axis=1);direction=v/np.maximum(width[:,None],1e-12);projection=direction[:,1]*lower;floor=np.minimum(.009,width*.85);bad=(width+projection<floor)&(abs(direction[:,1])>1e-8);lower[bad]=(floor[bad]-width[bad])/direction[bad,1];print('bounded lower shared-ledge stations',int(bad.sum()),flush=True)
# Independent motions of lower and upper tangent guide; exact radius arc
# points translate as a section rather than being independently stretched.
# Middle wall loft joins those two new guides. Shared outer ledge (0),
# inner contact (17) and inner fillet (18+) do not move.
for j in range(1,18):
 if j<=3:shift=lower*j/3
 elif j<=7:shift=lower
 elif j==8:shift=(lower+upper)/2
 elif j<=13:shift=upper
 else:shift=upper*(17-j)/4
 B[:,j,1]+=shift
# Preserve the existing true top/underside z supports (depend on x only).
F=np.array(C['faces']);P=B.reshape(-1,3);Q=old.reshape(-1,3)
def tree(P,F):return BVHTree.FromPolygons([Vector(p)for p in P],F.tolist(),all_triangles=True)
A=tree(Q,F);N=tree(P,F)
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]),offset=84)['v'].astype(float);v=T.mean(1);h0=np.interp(v[:,0],SX,SZ);h1=np.interp(v[:,0],X,Z)
# Local side outer surface support and rolling radius bands, excluding
# other adjacent hull/deck geometry by the actual projected reference region.
m=(v[:,0]>lo)&(v[:,0]<hi)&(abs(v[:,1])>8)&(v[:,2]>h0-.025)&(v[:,2]<h1+.025)
m &= np.array([min(A.find_nearest(Vector(p))[3],N.find_nearest(Vector(p))[3])<.22 for p in v])
src=T[m];P0,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);S=tree(P0,I.reshape(-1,3))
def probes(T):
 area=np.linalg.norm(np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]),axis=1)/2
 p=np.einsum('ijk,aj->iak',T,np.array([[2/3,1/6,1/6],[1/6,2/3,1/6],[1/6,1/6,2/3]])).reshape(-1,3);return p,np.repeat(area/3,3)
def stat(b,p,w):
 e=np.array([b.find_nearest(Vector(v))[3]for v in p]);j=np.argsort(e);c=np.cumsum(w[j]);s=c[-1];return {'P95':float(e[j[np.searchsorted(c,.95*s)]]),'P99':float(e[j[np.searchsorted(c,.99*s)]]),'within0p01':float(w[e<=.01].sum()/s),'within0p1':float(w[e<=.1].sum()/s)}
p,w=probes(src);res={'heldoutOffsetP95':p95,'oldForward':stat(A,p,w),'newForward':stat(N,p,w)}
for label,V in [('old',Q),('new',P)]:
 TT=V[F];q=TT.mean(1);m=(q[:,0]>lo)&(q[:,0]<hi)&(abs(q[:,1])>8);p,w=probes(TT[m]);res[label+'Reverse']=stat(S,p,w)
print(json.dumps(res),flush=True)
Path('incline-cap-guide-correction-recipe.json').write_text(json.dumps({'xLimits':[lo,hi],'knots':k,'controls':c.tolist(),'heldoutOffsetP95':p95,'fadeMm':.5,'clippedStationCount':int(bad.sum()),'minimumLedgeWidthMm':.009,'note':'Independent upper and lower guide corrections from measured wall-support crossings'},indent=2))
Path('incline-cap-guide-correction-validation.json').write_text(json.dumps(res,indent=2))
C['vertices']=P.tolist();C['sideGuideCorrection']=res;Path('closed-cap-incline-guide-trial.json').write_text(json.dumps(C,separators=(',',':')))
