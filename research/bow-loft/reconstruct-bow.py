"""Source-independent quadratic section loft trimmed by measured 2D outlines.
Fit and replay phases intentionally separate. Mirror the validated positive side."""
import numpy as np,json,gzip,sys,time,math,collections,os
from mathutils import Vector
from mathutils.geometry import delaunay_2d_cdt
from mathutils.bvhtree import BVHTree
src,report,fits,out=sys.argv[sys.argv.index('--')+1:]
dt=np.dtype([('normal','<f4',(3,)),('vert','<f4',(3,3)),('attr','<u2')])
T=np.frombuffer(open(src,'rb').read(),dtype=dt,offset=84)['vert'].astype(float);rid=np.asarray(json.load(gzip.open(report))['faceRegion'])
V,VI=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);F=VI.reshape(-1,3)
N=np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]);area=np.linalg.norm(N,axis=1)*.5;N/=np.maximum(2*area[:,None],1e-20)
ids=np.flatnonzero((rid==576)&(area>1e-10)&(T[:,:,0].max(1)>23.75)&(T[:,:,1].max(1)>=0))
script=open('../surface-ledger/reconstruct.py').read()
exec(script[script.index('def unit('):script.index('def frame(')])
exec(script[script.index('def in_loops('):script.index('def lift(')])
exec(script[script.index('def outline_union('):script.index('def recipe_for(')])
exec(script[script.index('def bvh('):script.index('recipes=[]')])
# Crop the source only to measure the shared trim outline, not to retain triangles.
def clip(p,ax,k):
 out=[]
 for a,b in zip(p,np.roll(p,-1,axis=0)):
  ca=a[ax]>=k-1e-9;cb=b[ax]>=k-1e-9
  if ca:out.append(a)
  if ca!=cb:out.append(a+(b-a)*(k-a[ax])/(b[ax]-a[ax]))
 return np.asarray(out)
poly=[]
for i in ids:
 p=clip(T[i],0,23.75)
 if len(p)<3:continue
 p=clip(p,1,0)
 if len(p)>=3:poly.append(p[:,[1,2]])
poly=[simpl(q,.012).tolist() for q in outline_union(poly)]
print('trim loops',len(poly),flush=True)
fit=next(r for r in json.load(open(fits)) if r['stride']==3 and r['tol']==.01 and r['cubic'])
R={'type':'bow-waterline-spline-chart','profiles':fit['profiles'],'loops':poly,'mirror':True,'tessellation_tol_mm':.018}
os.makedirs(out,exist_ok=True);json.dump(R,open(out+'/recipe.json','w'),separators=(',',':'))
def E(r,y):
 yy=np.asarray(r['y']);xx=np.asarray(r['x'])
 if y>yy[-1]:return xx[-1]+(y-yy[-1])*(xx[-1]-xx[-2])/max(yy[-1]-yy[-2],1e-6)
 return float(np.interp(y,yy,xx))
def inter(rows,z,y):
 zz=np.array([r['z'] for r in rows]);i=max(0,min(len(rows)-2,np.searchsorted(zz,z)-1));h=zz[i+1]-zz[i];t=(z-zz[i])/h
 a,b=E(rows[i],y),E(rows[i+1],y);lo=max(i-1,0);hi=min(i+2,len(rows)-1)
 m=(b-E(rows[lo],y))/(zz[i+1]-zz[lo]);n=(E(rows[hi],y)-a)/(zz[hi]-zz[i])
 return (2*t**3-3*t*t+1)*a+(t**3-2*t*t+t)*h*m+(-2*t**3+3*t*t)*b+(t**3-t*t)*h*n
def generate(R):
 profiles=R['profiles'];tol=R['tessellation_tol_mm']
 def lift2(q):
  y,z=q;x=inter(profiles,z,y);return np.array([x,y,z])
 uv,f=triangulate(R['loops']);uv=uv.tolist();p=[lift2(q) for q in uv];f=f.tolist()
 for k in range(14):
  marks={};err={}
  def mark(a,b):
   key=tuple(sorted((a,b)))
   if key not in marks:
    q=(np.array(uv[a])+uv[b])*.5;marks[key]=len(p);uv.append(q.tolist());p.append(lift2(q))
  for tri in f:
   pairs=[]
   for i,a in enumerate(tri):
    b=tri[(i+1)%3];key=tuple(sorted((a,b)));pairs.append(key)
    if key not in err:
     q=(np.array(uv[a])+uv[b])*.5;err[key]=np.linalg.norm(lift2(q)-(p[a]+p[b])*.5)
    if err[key]>tol:mark(a,b)
   if not any(key in marks for key in pairs):
    q=np.mean([uv[i] for i in tri],axis=0)
    if np.linalg.norm(lift2(q)-np.mean([p[i] for i in tri],axis=0))>tol:mark(*max(pairs,key=lambda k:err[k]))
  if not marks:break
  out=[]
  for a,b,c in f:
   x=marks.get(tuple(sorted((a,b))));y=marks.get(tuple(sorted((b,c))));z=marks.get(tuple(sorted((c,a))))
   k=sum(q is not None for q in (x,y,z))
   if k==0:out.append([a,b,c])
   elif k==3:out.extend([[a,x,z],[x,b,y],[z,y,c],[x,y,z]])
   elif k==1:
    if x is not None:out.extend([[a,x,c],[x,b,c]])
    elif y is not None:out.extend([[b,y,a],[y,c,a]])
    else:out.extend([[c,z,b],[z,a,b]])
   else:
    if x is None:out.extend([[c,z,y],[z,a,b],[z,b,y]])
    elif y is None:out.extend([[a,x,z],[x,b,c],[x,c,z]])
    else:out.extend([[b,y,x],[y,c,a],[y,a,x]])
  f=out
  if len(f)>150000:raise ValueError("budget")
 P=np.array(p);F=np.array(f);Q=P.copy();Q[:,1]*=-1
 v=np.concatenate((P,Q));f=np.concatenate((F,F[:,[0,2,1]]+len(P)));v,ii=np.unique(np.round(v,10),axis=0,return_inverse=True);f=ii[f];f=f[(f[:,0]!=f[:,1])&(f[:,1]!=f[:,2])&(f[:,0]!=f[:,2])];return v,f
P,F=generate(R);print('generated',len(P),len(F),flush=True);json.dump({'position':P.tolist(),'faces':F.tolist()},open(out+'/mesh.json','w'),separators=(',',':'))
target=bvh(P,F)
ids=np.flatnonzero((rid==576)&(area>1e-10)&(T[:,:,0].min(1)>23.75));v,inv=np.unique(T[ids].reshape(-1,3),axis=0,return_inverse=True);source=bvh(v,inv.reshape(-1,3))
full=bvh(V,F[:0]) if False else bvh(V,VI.reshape(-1,3))
result={'forward_regions':validate(T[ids],target),'reverse_regions':validate(P[F],source),'reverse_full':validate(P[F],full)}
print(result,flush=True);json.dump(result,open(out+'/validation.json','w'),indent=2)
