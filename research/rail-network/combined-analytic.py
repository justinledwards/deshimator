import os
"""Rolling-ball fillet on one continuous hull contact and normal-offset
primitive top profile. Source target faces are not used to fit supports."""
import json,gzip,numpy as np,math
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')])
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
R0=json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))));rid=np.array(R0['faceRegion'])
hmask=np.isin(rid,[576,31,38,39]);H=T[hmask];hrid=rid[hmask];B=T[rid==324]
p,i=np.unique(H.reshape(-1,3),axis=0,return_inverse=True);tree=BVHTree.FromPolygons([Vector(a) for a in p],i.reshape(-1,3).tolist(),all_triangles=True)
# Analytic top profile constructed from the actual tangent primitives.
D=json.load(open('top-profile-tangent-recipe.json'));Q0=np.array(D['rearCenter']);Rb=D['rearRadius'];m1,b1=D['ramp'];m2,b2=D['bow'];r=D['blendRadius'];C1,C2=np.array(D['blendCenters']);P0,P1,P2,P3=np.array(D['tangencies'])
X=np.linspace(-30,31.5,12001)
def top(x):
 if x<P0[0]:return Q0[1]-math.sqrt(max(0,Rb*Rb-(x-Q0[0])**2))
 if x<P1[0]:return C1[1]-math.sqrt(max(0,r*r-(x-C1[0])**2))
 if x<P2[0]:return m1*x+b1
 if x<P3[0]:return C2[1]+math.sqrt(max(0,r*r-(x-C2[0])**2))
 return m2*x+b2
def slope(x):
 if x<P0[0]:return (x-Q0[0])/math.sqrt(max(1e-12,Rb*Rb-(x-Q0[0])**2))
 if x<P1[0]:return (x-C1[0])/math.sqrt(max(1e-12,r*r-(x-C1[0])**2))
 if x<P2[0]:return m1
 if x<P3[0]:return -(x-C2[0])/math.sqrt(max(1e-12,r*r-(x-C2[0])**2))
 return m2
Z=np.array([top(x) for x in X]);M=np.array([slope(x) for x in X]);N=np.sqrt(1+M*M)
cache={}
def offset(d):
 if d not in cache:
  xx=X+d*M/N;zz=Z-d/N
  if np.min(np.diff(xx))<=0:return None
  cache[d]=(xx,zz,M)
 return cache[d]
def cut(T,o,t):
 D=(T-o)@t;mask=(D.min(1)<0)&(D.max(1)>0);Q=T[mask];D=D[mask]
 M=np.full((len(Q),2,3),np.nan);cnt=np.zeros(len(Q),int)
 for j in range(3):
  a,b=Q[:,j],Q[:,(j+1)%3];da,db=D[:,j],D[:,(j+1)%3];ii=np.flatnonzero((da<0)!=(db<0));u=-da[ii]/(db[ii]-da[ii]);M[ii,cnt[ii]]=a[ii]+u[:,None]*(b[ii]-a[ii]);cnt[ii]+=1
 M=M[cnt==2];return M[np.linalg.norm(M.mean(1)-o,axis=1)<1.4]
paths=json.load(open('hull-combined-contact-paths.json'))
def local(Q,s,t0,chain):
 def at(t):return np.array([np.interp(t,s,Q[:,j]) for j in range(3)])
 o=at(t0);p0=at(max(0,t0-.22));p1=at(min(s[-1],t0+.22));tan=p1-p0;tan/=np.linalg.norm(tan)
 xx,zz,mm=offset(1.7);om=np.interp(o[0],xx,mm);n=np.array([om,0,-1.])/math.hypot(1,om)
 nearest=tree.find_nearest(Vector(o));label=int(hrid[nearest[2]]);normal=np.array(nearest[1]);model=R0["regions"][label].get("model")
 if model is not None and R0["regions"][label]["surface"]=="plane":normal=np.array(model["axis"])
 ex=normal-tan*np.dot(normal,tan);ex/=np.linalg.norm(ex)
 if np.dot(ex,np.array([o[0],o[1],0]))<0:ex=-ex
 ez=np.cross(ex,tan)
 if np.dot(ez,n)>0:ez=-ez
 def project(p):return np.stack([(p-o)@ex,(p-o)@ez],2)
 if model is not None and R0["regions"][label]["surface"]=="plane":
  n1=np.array(model["axis"]);d1=n1@np.array(model["origin"]);coef=np.array([0.,-(n1@ez)/(n1@ex),(d1-n1@o)/(n1@ex)])
 else:
  Hs=project(cut(H,o,tan));P=Hs.reshape(-1,2);P=P[np.linalg.norm(P,axis=1)<1.35]
  if len(P)<6:return
  zp=min(P[:,1].max(),.08);zs=np.linspace(zp-.7,zp,25);xs=[]
  for z in zs:
   vals=[]
   for a,b in Hs:
    if min(a[1],b[1])<=z<=max(a[1],b[1]) and abs(a[1]-b[1])>1e-10:
     x=a[0]+(b[0]-a[0])*(z-a[1])/(b[1]-a[1])
     if abs(x)<.8:vals.append(x)
   xs.append(min(vals,key=abs) if vals else np.nan)
  xs=np.array(xs);v=np.isfinite(xs)
  if sum(v)<10:return
  coef=np.polyfit(zs[v],xs[v],2)
 target=cut(B,o,tan);target=target[np.linalg.norm(target.mean(1)-o,axis=1)<.65]
 if len(target)<4:return
 return dict(t=t0,chain=chain,o=o,ex=ex,ez=ez,tan=tan,coef=coef,ref=target)
def predict(row,R):
 off=offset(1.7+R)
 if off is None:return
 xx,zz,mm=off;a,b,c=row['coef'];o=row['o'];ex=row['ex'];ez=row['ez']
 def x(z):return a*z*z+b*z+c
 def C(z):
  m=2*a*z+b;return o+(x(z)+R/math.hypot(1,m))*ex+(z-R*m/math.hypot(1,m))*ez
 def f(z):
  p=C(z);return p[2]-np.interp(p[0],xx,zz)
 lo=-.6;hi=.6
 if f(lo)*f(hi)>0:return
 for _ in range(32):
  mid=(lo+hi)/2
  if f(lo)*f(mid)<=0:hi=mid
  else:lo=mid
 z=(lo+hi)/2;center=C(z);P=o+x(z)*ex+z*ez
 m=np.interp(center[0],xx,mm);N=np.array([m,0.,-1.])/math.hypot(1,m)
 v1=(P-center)/R;v2=-N;theta=math.acos(np.clip(v1@v2,-1,1))
 if theta<.2:return
 # Exact 3D spherical interpolation between the two tangent normals.
 U=v1;V=v2-U*(v2@U);V/=np.linalg.norm(V)
 a=np.linspace(0,theta,33);A=center+R*(np.cos(a)[:,None]*U+np.sin(a)[:,None]*V)
 return center,A
def dist(q,a,b):
 v=b-a;u=((q[:,None]-a)*v).sum(2)/np.maximum((v*v).sum(1),1e-16)
 return np.linalg.norm(q[:,None]-(a+np.clip(u,0,1)[:,:,None]*v),axis=2).min(1)
def score(row,R):
 res=predict(row,R)
 if res is None:return np.array([1.])
 _,A=res;T=row['ref'];o=row['o'];ex=row['ex'];ez=row['ez']
 # Local cross section is only a diagnostic; projected comparison avoids a
 # falsely large error from a slight change of guide tangent.
 A=np.stack([(A-o)@ex,(A-o)@ez],1);T=np.stack([(T-o)@ex,(T-o)@ez],2)
 return np.r_[dist(np.r_[T.reshape(-1,2),T.mean(1)],A[:-1],A[1:]),dist(A,T[:,0],T[:,1])]
def stat(e):return {'p95':float(np.percentile(e,95)),'max':float(max(e)),'rms':float(np.sqrt(np.mean(e*e))),'within_0p1':float(np.mean(e<=.1))}
results=[]
for chain,path in enumerate(paths):
 Q=np.array(path['points']);s=np.r_[0,np.cumsum(np.linalg.norm(np.diff(Q,axis=0),axis=1))]
 rows=[r for tt in np.linspace(.12,s[-1]-.12,max(8,int(s[-1]/.6))) if (r:=local(Q,s,tt,chain)) is not None]
 print('chain',chain,'length',s[-1],'probes',len(rows),flush=True)
 if not rows:continue
 for window,subset in [('all',rows),('aft',[r for r in rows if r['o'][0]<4]),('S',[r for r in rows if 4<=r['o'][0]<=11.5]),('forward',[r for r in rows if r['o'][0]>11.5])]:
  if subset:print(window,len(subset),stat(np.concatenate([score(r,.2) for r in subset])),flush=True)
 out=[]
 for row in rows:
  p=predict(row,.2)
  if p is None:continue
  C,A=p;e=score(row,.2)
  out.append({'t':float(row['t']),'origin':row['o'].tolist(),'center':C.tolist(),'arc':A.tolist(),'error':stat(e),'source':row['ref'].tolist()})
 print('worst',[(np.round(r['origin'],2).tolist(),round(r['error']['p95'],4)) for r in sorted(out,key=lambda r:-r['error']['p95'])[:8]],flush=True)
 results.append({'chain':chain,'length':float(s[-1]),'num_probes':len(rows),'fixed_0p2':stat(np.concatenate([score(r,.2) for r in rows])),'sections':out})
Path('combined-analytic-prediction.json').write_text(json.dumps(results,separators=(',',':')))
