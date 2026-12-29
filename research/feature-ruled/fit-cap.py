import numpy as np,json,math,sys,os
from mathutils import Vector
from mathutils.bvhtree import BVHTree
import bpy
src,measure,out=sys.argv[sys.argv.index('--')+1:]
data=json.load(open(measure))
# Central/side gunwale, where the x chart has distinct inner and outer edges.
data=[r for r in data if -26.9<r['x']<28.31 and len(r['profile'])>5]
def distances(p,a,b):
 v=b-a;t=np.clip(np.sum((p-a)*v,axis=-1)/max(np.dot(v,v),1e-20),0,1);return np.linalg.norm(p-a-t[...,None]*v,axis=-1)
def rdp(p,tol):
 def run(a,b):
  if b<=a+1:return [a,b]
  es=distances(p[a+1:b],p[a],p[b]);i=int(np.argmax(es))
  if es[i]<=tol:return [a,b]
  k=a+1+i;return run(a,k)[:-1]+run(k,b)
 return run(0,len(p)-1)
def profile(r):
 p=np.array(r['profile']);a=np.array([r['inner'],r['z']]);b=np.array([r['outer'],r['z']])
 ia=np.argmin(np.linalg.norm(p-a,axis=1));ib=np.argmin(np.linalg.norm(p-b,axis=1))
 if ia>ib:p=p[::-1];ia=len(p)-1-ia;ib=len(p)-1-ib
 if ib<=ia:return None
 tail=p[ib:]
 if len(tail)<4:return None
 q=rdp(tail,.012)
 choices=[(j,k) for j,k in zip(q,q[1:]) if tail[j,1]-tail[k,1]>.45 and abs(tail[j,0]-tail[k,0])<.5*(tail[j,1]-tail[k,1])]
 if not choices:return None
 j,k=max(choices,key=lambda jk:tail[jk[0],1]-tail[jk[1],1]);j+=ib;k+=ib
 if j<=ib or k>=len(p)-1:return None
 # trim inner first/last to exact plateau landmarks; cubic segments fitted in
 # their own arc parameter; sidewall and top are actual straight generators.
 def bezier(q,first=None,last=None,parts=1):
  q=q.copy()
  if first is not None:q[0]=first
  if last is not None:q[-1]=last
  dist=np.r_[0,np.cumsum(np.linalg.norm(np.diff(q,axis=0),axis=1))]
  if dist[-1]<1e-7:return None
  t=dist/dist[-1];result=[]
  for k in range(parts):
   f0=k/parts;f1=(k+1)/parts;xx=np.linspace(f0,f1,30)
   pts=np.array([np.interp(xx,t,q[:,i]) for i in (0,1)]).T
   v=np.linspace(0,1,len(pts));w=1-v
   rhs=pts-w[:,None]**3*pts[0]-v[:,None]**3*pts[-1]
   mat=np.stack([3*w*w*v,3*w*v*v],axis=1)
   c=np.linalg.lstsq(mat,rhs,rcond=None)[0];result.append(np.array([pts[0],*c,pts[-1]]))
  return result
 def line(a,b):return np.array([a,a+(b-a)/3,a+2*(b-a)/3,b])
 A=bezier(p[:ia+1],last=a); B=bezier(p[ib:j+1],first=b); C=bezier(p[k:],parts=3)
 if not all(q is not None for q in [A,B,C]):return None
 controls=np.array([*A,line(a,b),*B,line(p[j],p[k]),*C])
 return controls,p[j],p[k]
rows=[];wall=[];valid=[]
for r in data:
 x=profile(r)
 if x is None:continue
 rows.append(x[0].reshape(-1));wall.append(np.r_[r['inner'],r['outer'],r['z'],x[1],x[2]]);valid.append(r)
D=np.array(rows);W=np.array(wall);X=np.array([r['x'] for r in valid]);print('valid profile stations',len(X),'of',len(data),flush=True)
# Fit independent 1D B-spline channels with shared knots; only train alternating
# stations. Greedy knot insertion at largest training residual.
def basis(x,knot):
 x=np.asarray(x);N=np.stack([(x>=a)&(x<b) for a,b in zip(knot,knot[1:])],axis=1).astype(float)
 for deg in range(1,4):
  n=len(knot)-deg-1;new=np.zeros((len(x),n))
  for j in range(n):
   if knot[j+deg]>knot[j]:new[:,j]+=(x-knot[j])/(knot[j+deg]-knot[j])*N[:,j]
   if knot[j+deg+1]>knot[j+1]:new[:,j]+=(knot[j+deg+1]-x)/(knot[j+deg+1]-knot[j+1])*N[:,j+1]
  N=new
 N[x==knot[-1],-1]=1
 return N
def fit(y,tol,cap):
 tr=np.arange(0,len(X),2);tr=np.unique(np.r_[tr,len(X)-1]);te=np.setdiff1d(np.arange(len(X)),tr);interior=[]
 for _ in range(cap):
  knot=np.array([X[0]]*4+sorted(interior)+[X[-1]]*4)
  b=basis(X[tr],knot);coef=np.linalg.lstsq(b,y[tr],rcond=None)[0]
  err=np.max(abs(b@coef-y[tr]),axis=1)
  if np.percentile(err,95)<tol and np.max(err)<max(.10,4*tol):break
  order=np.argsort(err)[::-1]
  option=next((X[tr[i]] for i in order if min(abs(X[tr[i]]-q) for q in [X[0],X[-1]]+interior)>.35),None)
  if option is None or len(interior)>=cap-1:break
  interior.append(option)
 return knot,coef,tr,te
top=np.array([[r['inner'],r['outer'],r['z']] for r in valid]);K,C,tr,te=fit(top,.015,36);pred=basis(X,K)@C
e=np.max(abs(pred-top),axis=1)
def stats(x):return {'rms':float(np.sqrt(np.mean(x*x))),'p95':float(np.percentile(abs(x),95)),'max':float(np.max(abs(x)))}
print('top controls',len(C),'test error',stats(e[te]),'S region',stats(e[te][(X[te]>4)&(X[te]<11)]),flush=True)
K2,C2,tr2,te2=fit(W,.04,48);pred2=basis(X,K2)@C2
print('side controls',len(C2),'wall test',stats(np.max(abs(pred2-W),axis=1)[te2]),flush=True)
K3,C3,tr3,te3=fit(D,.04,int(os.environ.get("CAP_KNOT_LIMIT","56")));pred3=basis(X,K3)@C3
print('cap control channels',len(C3),D.shape[1],'test point deviation',stats(np.max(abs(pred3-D),axis=1)[te3]),flush=True)
bpy.ops.wm.read_factory_settings(use_empty=True);bpy.ops.wm.stl_import(filepath=src);o=bpy.context.object
tree=BVHTree.FromPolygons([v.co for v in o.data.vertices],[tuple(f.vertices) for f in o.data.polygons],all_triangles=True)
def evalcurve(c,n=21):
 t=np.linspace(0,1,n);u=1-t
 return u[:,None]**3*c[0]+3*u[:,None]**2*t[:,None]*c[1]+3*u[:,None]*t[:,None]**2*c[2]+t[:,None]**3*c[3]
alltop=[];allside=[];allcap=[];scap=[];sides=[]
for i in te:
 x=X[i];a,b,z=pred[i]
 p=np.stack([np.full(21,x),np.linspace(a,b,21),np.full(21,z)],axis=1)
 alltop.extend([tree.find_nearest(Vector(v))[3] for v in p])
 q=pred2[i];wallpts=np.linspace(q[3:5],q[5:7],21);allside.extend([tree.find_nearest(Vector((x,*v)))[3] for v in wallpts])
 controls=pred3[i].reshape(-1,4,2);pts=np.concatenate([evalcurve(c) for c in controls]);er=[tree.find_nearest(Vector((x,*v)))[3] for v in pts];allcap+=er
 if 4<x<11:scap+=er
 sides.append([float(x),pts.tolist()])
print('top forward',stats(np.array(alltop)),'wall forward',stats(np.array(allside)),'cap forward',stats(np.array(allcap)),'S cap forward',stats(np.array(scap)),flush=True)
# Reverse independent station reference profiles vs parametric section (2D), to
# reveal omitted rounding or inaccurate tangent boundaries.
def dist2poly(points,q):
 u=q[:-1];v=q[1:]-u;t=np.clip(np.sum((points[:,None,:]-u)*v,axis=2)/np.maximum(np.sum(v*v,axis=1),1e-20),0,1)
 return np.sqrt(np.min(np.sum((points[:,None,:]-u-t[:,:,None]*v)**2,axis=2),axis=1))
reverse=[];sreverse=[]
for i,(x,pts) in zip(te,sides):
 p=np.array(valid[i]['profile']);dist=np.r_[0,np.cumsum(np.linalg.norm(np.diff(p,axis=0),axis=1))]
 u=np.linspace(0,dist[-1],max(10,int(dist[-1]/.04)+1));q=np.array([np.interp(u,dist,p[:,j]) for j in range(2)]).T
 v=dist2poly(q,np.array(pts));reverse.extend(v.tolist())
 if 4<x<11:sreverse.extend(v.tolist())
print('reverse cap section',stats(np.array(reverse)),'S reverse',stats(np.array(sreverse)),flush=True)
out0=dict(x=X.tolist(),top=dict(knots=K.tolist(),coeff=C.tolist(),heldout=stats(e[te]),source=stats(np.array(alltop))),wall=dict(knots=K2.tolist(),coeff=C2.tolist(),source=stats(np.array(allside))),cap=dict(knots=K3.tolist(),coeff=C3.tolist(),source=stats(np.array(allcap)),reverse=stats(np.array(reverse)),sForward=stats(np.array(scap)),sReverse=stats(np.array(sreverse))),sections=sides,stations=valid)
json.dump(out0,open(out,'w'))
