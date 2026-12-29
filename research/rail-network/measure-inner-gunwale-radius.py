"""Independent radius votes on source inner rim. Use actual top support,
local rim position and face normals; exclude horizontal top and wall
parents, outer rim and deck junction."""
import json,gzip,numpy as np,math,os
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
R=json.load(open('closed-rail-angular-recipe.json'));ns={'recipe':R,'np':np,'math':math,'json':json,'R':R['radius'],'pole':R['pole']};src=Path('replay-closed-rail.py').read_text();exec(src[src.index("P=recipe['profile']"):src.index('P,F,nodes=mesh')],ns)
X,Z,M,N=map(ns.get,['X','Z','M','N'])
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]),offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
C=json.load(open('closed-cap-global-guide.json'));B=np.array(C['vertices']).reshape(-1,C['ringSize'],3);anchor=B[:,-1];pole=R['pole'];theta=np.arctan2(anchor[:,1],anchor[:,0]-pole)
q=T.mean(1);nn=np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]);ar=np.linalg.norm(nn,axis=1)/2;nn/=np.maximum(ar*2,1e-12)[:,None];m=np.interp(q[:,0],X,M);E=np.c_[-m,np.zeros(len(q)),np.ones(len(q))];E/=np.linalg.norm(E,axis=1)[:,None];g=(np.interp(q[:,0],X,Z)-q[:,2])/np.sqrt(1+m*m);nd=np.sum(nn*E,axis=1);ray=np.arctan2(q[:,1],q[:,0]-pole);r=np.hypot(q[:,0]-pole,q[:,1]);a=np.argsort(theta);rad=np.hypot(anchor[:,0]-pole,anchor[:,1]);ref=np.interp(ray,np.r_[theta[a]-2*math.pi,theta[a],theta[a]+2*math.pi],np.tile(rad[a],3));inward=-(nn[:,0]*(q[:,0]-pole)+nn[:,1]*q[:,1])/np.maximum(r,1e-12)
mask=(g>.007)&(g<.28)&(nd>.12)&(nd<.94)&(inward>.08)&(abs(r-ref)<.72)&(ar>1e-10)
i=np.where(mask)[0];v=g[i]/(1-nd[i]);w=ar[i];rows=[]
for name,mask in [('rear',q[i,0]<-24),('side', (q[i,0]>=-24)&(q[i,0]<4)),('ascent',(q[i,0]>=4)&(q[i,0]<12)),('bow',q[i,0]>=12)]:
 a0=v[mask];w0=w[mask];j=np.argsort(a0);cw=np.cumsum(w0[j]);pct=[float(a0[j[np.searchsorted(cw,p*cw[-1])]])for p in [.1,.25,.5,.75,.9]] if len(j)else [];mode=[float(w0[(a0>=l)&(a0<l+.01)].sum())for l in np.arange(.02,.4,.01)];k=int(np.argmax(mode))if mode else 0;core=abs(a0-.2)<.025;row={'sector':name,'triangles':len(a0),'area':float(w0.sum()),'radiusQuantiles':pct,'modeBinLow':float(.02+.01*k),'within025of0p2AreaFraction':float(w0[core].sum()/w0.sum())if len(j)else 0};rows.append(row);print(row,flush=True)
# Current generating inner arc sampled from exact ring output, not a
# comparison with original fitted circles alone.
P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);S=BVHTree.FromPolygons([Vector(p)for p in P],I.reshape(-1,3).tolist(),all_triangles=True)
for name,mask in [('rear',anchor[:,0]<-24),('side',(anchor[:,0]>=-24)&(anchor[:,0]<4)),('ascent',(anchor[:,0]>=4)&(anchor[:,0]<12)),('bow',anchor[:,0]>=12)]:
 points=B[mask,17:,:].reshape(-1,3);e=np.array([S.find_nearest(Vector(p))[3]for p in points]);print(name,'current inner fillet sample P95',float(np.percentile(e,95)),'max',float(e.max()),flush=True)
 for row in rows:
  if row['sector']==name:row['currentArcP95']=float(np.percentile(e,95));row['currentArcMax']=float(e.max())
Path('inner-gunwale-radius-evidence.json').write_text(json.dumps(rows,indent=2))
