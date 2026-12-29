"""Solve the near-planar outer stern rim and its two rolling transitions.
The region is selected from the whole-source error ledger; fit its actual
support, then reconstruct the line-plane/tangent-circle intersections.
This is an experimental cap replacement, validated independently below."""
import os,json,gzip,numpy as np,math
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
# Exact longitudinal top support already inferred from the source.
ns={};src=Path('replay-closed-rail.py').read_text();recipe=json.load(open('closed-rail-angular-recipe.json'));ns.update({'recipe':recipe,'np':np,'json':json,'math':math,'R':recipe['radius'],'pole':recipe['pole']});exec(src[src.index("P=recipe['profile']"):src.index('P,F,nodes=mesh')],ns);X=ns['X'];Z=ns['Z'];M=ns['M'];N=ns['N'];R=recipe['radius'];
D=json.load(gzip.open(os.environ['BENCHY_REPORT']));rid=np.array(D['faceRegion']);dt=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
# Fit the currently largest missed source region; independent heldout
# vertices and planar normal evidence. Preserve axis from global symmetry.
P=np.unique(T[rid==583].reshape(-1,3),axis=0);train=np.arange(len(P))%3!=0;x=float(np.median(P[train,0]));err=abs(P[~train,0]-x);print('stern support x',x,'heldout P95',np.percentile(err,95),flush=True)
C=json.load(open('closed-cap-constrained.json'));B=np.array(C['vertices']).reshape(-1,C['ringSize'],3);old=B.copy();L=np.array(C['outerLedge']);cx=x+R
# Centers of the two rolling-edge arcs are offset from the same vertical
# side support and the top/underside longitudinal surface, respectively.
def center(off):
 xx=X+off*M/N;zz=Z-off/N;xt=np.interp(cx,xx,X);s=np.interp(xt,X,M);c=np.array([cx,0,np.interp(cx,xx,zz)]);n=np.array([-s,0.,1.]);n/=np.linalg.norm(n);return c,n
Ct,nt=center(R);Cb,nb=center(1.7-R);sideo=np.array([-1.,0,0]);bottomT=Cb-R*nb;topT=Ct+R*nt;print('tangent supports',bottomT,topT,flush=True)
for i,l in enumerate(L):
 # Only the measured near-planar support domain. A short transition at
 # the lateral corners retains existing curved-support geometry rather
 # than extending the stern plane beyond its observed width.
 y=l[1];theta=math.atan2(y,l[0]-recipe['pole']);yPlane=(x-recipe['pole'])*math.tan(theta)
 if abs(theta)<math.pi-.32:continue
 full=8.8;end=9.45;w=1-np.clip((abs(yPlane)-full)/(end-full),0,1);w=w*w*(3-2*w)
 if w==0:continue
 # Use the measured cap support's transverse direction, not world slices
 # for the overall hull. Straight stern support has constant x.
 c1=Cb.copy();c2=Ct.copy();c1[1]=c2[1]=yPlane;lo=bottomT.copy();hi=topT.copy();lo[1]=hi[1]=yPlane
 r=[l.copy()]
 for v in [1/3,2/3,1]:r.append(l*(1-v)+lo*v)
 # Arc from underside-facing tangent to an outward vertical side tangent.
 def arc(a,b,center,count):
  dot=np.clip(a@b,-1,1);angle=math.acos(dot);v=b-a*dot;v/=np.linalg.norm(v);return [center+R*(math.cos(t*angle)*a+math.sin(t*angle)*v) for t in np.linspace(0,1,count+1)[1:]]
 r.extend(arc(-nb,sideo,c1,4));q=c1+R*sideo;t=c2+R*sideo;r.extend([q+(t-q)*.5,t]);r.extend(arc(sideo,nt,c2,4));assert len(r)==14
 # Keep existing independent inner cap support; redraw the top only as
 # the ruled top profile between its contacts.
 inner=B[i,17].copy()
 for t in [.25,.5,.75,1]:
  u=hi*(1-t)+inner*t;u[2]=np.interp(u[0],X,Z);r.append(u)
 for k,p in enumerate(r):B[i,k]=old[i,k]*(1-w)+p*w
D0={'vertices':B.reshape(-1,3).tolist(),'faces':C['faces'],'ringSize':C['ringSize'],'innerAttachment':B[:,-1].tolist(),'outerLedge':L.tolist(),'supportPlaneX':x,'status':'localized support hypothesis; independent source validation pending'}
Path('stern-rail-planar-cap-candidate.json').write_text(json.dumps(D0,separators=(',',':')))
def tree(P,F):return BVHTree.FromPolygons([Vector(x)for x in P],F,all_triangles=True)
A=tree(B.reshape(-1,3),C['faces']);O=tree(old.reshape(-1,3),C['faces']);rng=np.random.default_rng(21)
for ids in [[583],[322,583,592]]:
 Q=T[np.isin(rid,ids)];Q=Q[np.all(Q[:,:,0]<-24,axis=1)];ar=np.linalg.norm(np.cross(Q[:,1]-Q[:,0],Q[:,2]-Q[:,0]),axis=1);j=rng.choice(len(Q),30000,p=ar/ar.sum());u=np.sqrt(rng.random(len(j)));v=rng.random(len(j));q=Q[j,0]*(1-u[:,None])+Q[j,1]*(u*(1-v))[:,None]+Q[j,2]*(u*v)[:,None];print(ids,'before/after P95',*[float(np.percentile([t.find_nearest(Vector(p))[3]for p in q],95)) for t in [O,A]],flush=True)
