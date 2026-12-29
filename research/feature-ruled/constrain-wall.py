# Try a constant normal-plane wall width, preserve original top/roundovers.
# A candidate is NOT adopted if it introduces offset reversals or drifts.
import numpy as np,json,math,sys
from mathutils import Vector
from mathutils.bvhtree import BVHTree
import bpy
src,fit,out=sys.argv[sys.argv.index('--')+1:]
d=json.load(open(fit));K=np.array(d['cap']['knots']);C=np.array(d['cap']['coeff']).reshape(-1,7,4,2)
# Reuse exact cubic basis evaluator.
s=open('mesh-cap.py').read();exec(s[s.index('def basis('):s.index('def profile(')])
x=np.linspace(K[0],K[-1],4000);B=basis(x,K);p=np.einsum('ij,jklm->iklm',B,C)
A=np.c_[x,p[:,3,0,:]];B0=np.c_[x,p[:,3,3,:]]
T=np.gradient(A,x,axis=0);T/=np.linalg.norm(T,axis=1)[:,None]
g=B0-A;normal=g-(g*T).sum(1)[:,None]*T;normal/=np.linalg.norm(normal,axis=1)[:,None]
width=1.376
candidate=A+width*normal
dx=np.diff(candidate[:,0])
print('offset non-monotonic intervals',int((dx<=0).sum()),'minimum dx',float(dx.min()),'range',[(round(float(x[i]),3),round(float(candidate[i,0]),3)) for i in np.flatnonzero(dx<=0)[::max(1,int((dx<=0).sum()/10))]],flush=True)
bpy.ops.wm.read_factory_settings(use_empty=True);bpy.ops.wm.stl_import(filepath=src);o=bpy.context.object
tree=BVHTree.FromPolygons([v.co for v in o.data.vertices],[tuple(f.vertices) for f in o.data.polygons],all_triangles=True)
errors=np.array([tree.find_nearest(Vector(p))[3] for p in candidate])
# nearest to original fitted lower tangent curve (not just any source surface)
def near(p,line):
 a=line[:-1];v=line[1:]-a;t=np.clip(np.sum((p-a)*v,axis=1)/np.maximum(np.sum(v*v,axis=1),1e-20),0,1);q=a+t[:,None]*v;return float(np.min(np.linalg.norm(q-p,axis=1)))
lowerErr=np.array([near(q,B0) for q in candidate])
for label,mask in [('rear',(x>-25)&(x<3)),('ramp',(x>5.5)&(x<9)),('bow',(x>11)&(x<25)),('main',(x>-25)&(x<25)),('bend',(x>8.3)&(x<10.8))]:
 print(label,'source surface P95/MAX',np.round(np.percentile(errors[mask],[95,100]),4),'lower edge P95/MAX',np.round(np.percentile(lowerErr[mask],[95,100]),4),flush=True)
json.dump({'upper':A.tolist(),'originalLower':B0.tolist(),'offsetLower':candidate.tolist(),'surfaceError':errors.tolist(),'lowerBoundaryError':lowerErr.tolist(),'offsetNonMonotonic':int((dx<=0).sum())},open(out,'w'))
