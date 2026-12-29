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
ids=np.flatnonzero((rid==404)&(area>1e-10))
script=open('../surface-ledger/reconstruct.py').read()
exec(script[script.index('def unit('):script.index('def frame(')])
exec(script[script.index('def in_loops('):script.index('def lift(')])
exec(script[script.index('def outline_union('):script.index('def recipe_for(')])
exec(script[script.index('def bvh('):script.index('recipes=[]')])
try:
 poly=[simpl(q[:,[0,2]],float(os.environ.get('INNER_TRIM_TOL','.003'))).tolist() for q in loops(ids)]
 print('direct boundary',len(poly),flush=True)
except Exception as e:
 print('direct failed',e,flush=True)
 poly=[simpl(q,float(os.environ.get('INNER_TRIM_TOL','.003'))).tolist() for q in outline_union(T[ids][:,:,[0,2]])]
 print('projected boundary',len(poly),flush=True)
records=json.load(open(fits))['fits']
# Primary model: degree=2, held-out section P95 < .01mm.
fit=next(r for r in records if r['degree']==2 and r['stride']==4)
# Only recipe data below, NEVER source geometry in generation.
R={'type':'inner-wall-spline-chart','degree':fit['degree'],'x':fit['x'],'coefficients':fit['coefficients'],'loops':poly,'z_normalization':[17,10],'mirror':True,'tessellation_tol_mm':float(os.environ.get('INNER_MESH_TOL','.012'))}
os.makedirs(out,exist_ok=True);json.dump(R,open(out+'/recipe.json','w'),separators=(',',':'))
def interp(x,a,b):
 i=max(0,min(len(a)-2,np.searchsorted(a,x)-1));h=a[i+1]-a[i];t=(x-a[i])/h;c=max(0,i-1);d=min(len(a)-1,i+2)
 m=(b[i+1]-b[c])/(a[i+1]-a[c]);n=(b[d]-b[i])/(a[d]-a[i])
 # Limit endpoint extrapolation; terminal source trim is only ~.1-.3mm from first/last knot.
 return (2*t**3-3*t*t+1)*b[i]+(t**3-2*t*t+t)*h*m+(-2*t**3+3*t*t)*b[i+1]+(t**3-t*t)*h*n
def generate(R):
 X=np.array(R['x']);co=np.array(R['coefficients']);z0,zs=R['z_normalization'];tol=R['tessellation_tol_mm']
 def lift2(q):
  x,z=q;y=np.polynomial.chebyshev.chebval((z-z0)/zs,interp(x,X,co));return np.array([x,y,z])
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
 return np.concatenate((P,Q)),np.concatenate((F,F[:,[0,2,1]]+len(P)))
P,F=generate(R);print('generated',len(P),len(F),flush=True);json.dump({'position':P.tolist(),'faces':F.tolist()},open(out+'/mesh.json','w'),separators=(',',':'))
target=bvh(P,F)
ids=np.flatnonzero(np.isin(rid,[404,441])&(area>1e-10));v,inv=np.unique(T[ids].reshape(-1,3),axis=0,return_inverse=True);source=bvh(v,inv.reshape(-1,3))
full=bvh(V,F[:0]) if False else bvh(V,VI.reshape(-1,3))
result={'forward_regions':validate(T[ids],target),'reverse_regions':validate(P[F],source),'reverse_full':validate(P[F],full)}
print(result,flush=True);json.dump(result,open(out+'/validation.json','w'),indent=2)
