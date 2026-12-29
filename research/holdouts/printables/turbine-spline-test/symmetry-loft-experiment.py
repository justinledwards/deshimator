"""Raw-STL rotational profile chart, adaptive knot loft, source-free replay.
Exploratory solver: only accepts a constant two-loop cross-sectional topology.
No model dimensions / shaft axis / rotation count supplied by the user.
"""
import argparse, json, math, struct, time
from pathlib import Path
import numpy as np
TAU=2*np.pi
def rot(a):
 c,s=np.cos(a),np.sin(a); return np.array([[c,-s],[s,c]])
def read_stl(path):
 dt=np.dtype([('n','<f4',3),('v','<f4',(3,3)),('attr','<u2')])
 a=np.fromfile(path,dtype=dt,offset=84);v,ix=np.unique(a['v'].reshape(-1,3),axis=0,return_inverse=True)
 return v.astype(float),ix.reshape(-1,3)
def frame(v,f):
 # Find a probable sweep axis then refine using strongly aligned planar faces.
 _,E=np.linalg.eigh(np.cov(v.T));n=E[:,-1]
 A=v[f];raw=np.cross(A[:,1]-A[:,0],A[:,2]-A[:,0]);area=np.linalg.norm(raw,axis=1)
 normals=raw/np.maximum(area[:,None],1e-20);dot=normals@n
 align=abs(dot)>.999999
 cand=(normals[align]*np.sign(dot[align,None])*area[align,None]).sum(0)
 if np.linalg.norm(cand)>0:n=cand/np.linalg.norm(cand)
 if n[np.argmax(abs(n))]<0:n=-n
 i=np.argmin(abs(n));u=np.eye(3)[i]-n*n[i];u/=np.linalg.norm(u);w=np.cross(n,u)
 return np.stack([n,u,w],axis=1)
def axis_basis(n):
 i=np.argmin(abs(n));u=np.eye(3)[i]-n*n[i];u/=np.linalg.norm(u);w=np.cross(n,u)
 return np.stack([n,u,w],axis=1)
def circle(p):
 ab=np.linalg.lstsq(np.c_[2*p,np.ones(len(p))],(p*p).sum(1),rcond=None)[0]
 c=ab[:2];return c,np.sqrt(max(0.,ab[2]+np.dot(c,c)))
def cut(V,F,A,x):
 fs=F[(A[:,:,0].min(1)<x)&(A[:,:,0].max(1)>x)]
 l={};pts=[];adj={}
 def point(i,j):
  k=tuple(sorted((int(i),int(j))))
  if k not in l:
   l[k]=len(pts);a,b=V[list(k)];t=(x-a[0])/(b[0]-a[0]);pts.append((a+(b-a)*t)[1:])
  return l[k]
 for f in fs:
  q=[point(i,j)for i,j in zip(f,np.roll(f,-1))if (V[i,0]<x)!=(V[j,0]<x)]
  if len(q)==2:
   adj.setdefault(q[0],[]).append(q[1]);adj.setdefault(q[1],[]).append(q[0])
 seen=set();paths=[]
 for i in adj:
  if i in seen:continue
  q=[i];seen.add(i)
  while True:
   a=[j for j in adj[q[-1]] if j not in seen]
   if not a:break
   q.append(a[0]);seen.add(a[0])
  if len(q)<3 or q[0] not in adj[q[-1]]: raise ValueError('open section')
  p=np.array([pts[j]for j in q])
  area=np.sum(p[:,0]*np.roll(p[:,1],-1)-p[:,1]*np.roll(p[:,0],-1))
  if area<0:p=p[::-1].copy()
  paths.append(p)
 return sorted(paths,key=lambda q:np.linalg.norm(q-np.roll(q,1,axis=0),axis=1).sum())
def distance(P,Q):
 A=Q;D=np.roll(Q,-1,axis=0)-Q;den=np.sum(D*D,axis=1);o=[]
 for U in np.array_split(P,max(1,len(P)//96)):
  V=U[:,None]-A;T=np.clip(np.sum(V*D,axis=2)/np.maximum(den,1e-20),0,1)
  o.extend(np.sqrt(((V-T[:,:,None]*D)**2).sum(2).min(1)))
 return np.asarray(o)
def sample_path(p,t):
 L=np.r_[0,np.cumsum(np.linalg.norm(np.diff(p,axis=0),axis=1))]
 if L[-1]<1e-10:return np.tile(p[0],(len(t),1))
 return np.stack([np.interp(t*L[-1],L,p[:,j])for j in range(2)],axis=1)
def sector(p,center,k,phase,N,hub):
 p=p-center;r=np.linalg.norm(p,axis=1)
 peak=np.argmax(r);angle=np.arctan2(p[peak,1],p[peak,0])
 period=TAU/k
 if phase is not None:angle+=round((phase-angle)/period)*period
 rad=r[peak]
 circular=np.ptp(r)<.05 or rad<hub+.1
 if circular:
  angle=0 if phase is None else phase
  a=np.arctan2(p[:,1],p[:,0]);peak=np.argmin(abs(np.angle(np.exp(1j*(a-angle)))))
  # Use actual angle, not a changing polygon vertex as phase.
  rad=np.median(r)
 tips=[]
 for j in range(k):
  a=angle+j*period;tar=rad*np.array([np.cos(a),np.sin(a)])
  tips.append(int(np.argmin(np.linalg.norm(p-tar,axis=1))))
 if len(set(tips))<k: raise ValueError('duplicate repeated tip')
 a,b=tips[:2];ids=np.arange(a,b+1) if b>=a else np.r_[np.arange(a,len(p)),np.arange(b+1)]
 q=p[ids];Q=np.linalg.norm(q,axis=1)
 s=N*2//5;h=N-2*s
 ts=(1-np.cos(np.linspace(0,np.pi,s+1)))/2
 th=(1-np.cos(np.linspace(0,np.pi,h+1)))/2
 below=np.where(Q<=hub)[0]
 if not circular and len(below)>=2 and below[0]>0 and below[-1]<len(q)-1:
  # Unique radial anchors on each side. Interpolate their exact intersections
  # rather than accepting a different vertex when tessellation changes.
  i,j=below[0],below[-1]
  def point(a,b):
   ra,rb=np.linalg.norm(a),np.linalg.norm(b)
   return a+(b-a)*(hub-ra)/(rb-ra)
  pa=point(q[i-1],q[i]);pb=point(q[j],q[j+1])
  parts=[np.vstack([q[:i],pa]),np.vstack([pa,q[i:j+1],pb]),np.vstack([pb,q[j+1:]])]
  avg=np.r_[sample_path(parts[0],ts)[:-1],sample_path(parts[1],th)[:-1],sample_path(parts[2],ts)]
 else:
  # Circular shaft sectors use arc sampling through the same chart domain.
  t=np.r_[ts[:-1]*.4,.4+th[:-1]*.2,.6+ts*.4]
  avg=sample_path(q,t)
 # Seam shared by rotation. No averaging ambiguous correspondence between
 # different blades; the measured object has already passed symmetry test.
 aa=(avg[0]+avg[-1]@rot(-period).T)/2;avg[0]=aa;avg[-1]=aa@rot(period).T
 return avg,angle
def knot_indices(P,tol):
 # Shared axial knots. Split where cross-profile linear interpolation exceeds
 # tolerance over any measured point; no source point kept without need.
 keep={0,len(P)-1};stack=[(0,len(P)-1)]
 while stack:
  a,b=stack.pop()
  if b<=a+1:continue
  u=np.arange(a+1,b)[:,None,None]
  u=(u-a)/(b-a);err=np.linalg.norm(P[a+1:b]-(1-u)*P[a]-u*P[b],axis=2).max(1)
  j=np.argmax(err)+a+1
  if err[j-a-1]>tol:keep.add(j);stack.extend([(a,j),(j,b)])
 return sorted(keep)
def axial_knots(X,P,tol):
 keep={0,len(P)-1};stack=[(0,len(P)-1)]
 while stack:
  a,b=stack.pop()
  if b<=a+1:continue
  u=((X[a+1:b]-X[a])/(X[b]-X[a]))[:,None,None]
  err=np.linalg.norm(P[a+1:b]-(1-u)*P[a]-u*P[b],axis=2).max(1)
  j=np.argmax(err)+a+1
  if err[j-a-1]>tol:keep.add(int(j));stack.extend([(a,j),(j,b)])
 return sorted(keep)
def u_knots(P,tol):
 # Common profile knots estimated against every axial station. Preserve the
 # tip / hub anchors as separate domains.
 P=P.transpose(1,0,2);return knot_indices(P,tol)
def write_stl(path,V,F):
 A=V[F];normal=np.cross(A[:,1]-A[:,0],A[:,2]-A[:,0]);normal/=np.maximum(np.linalg.norm(normal,axis=1)[:,None],1e-20)
 signed=np.sum(np.einsum('ij,ij->i',A[:,0],np.cross(A[:,1],A[:,2])))/6
 if signed<0:F=F[:,[0,2,1]];A=V[F];normal=-normal
 dt=np.dtype([('n','<f4',3),('v','<f4',(3,3)),('attr','<u2')]);out=np.zeros(len(F),dtype=dt);out['n']=normal;out['v']=A
 with open(path,'wb')as f:f.write(b'symmetry-guided loft'.ljust(80,b' '));f.write(struct.pack('<I',len(F)));out.tofile(f)
def replay(d,out):
 X=np.array(d['x']); C=np.array(d['controls']);R=np.array(d['innerRadius']);U=np.array(d['u']);k=d['symmetry'];center=np.array(d['center']);frame=np.array(d['frame'])
 # Piecewise ruled loft: vertices constructed by shared control curves, no
 # source mesh. Both circular ends and the bore share boundary indices.
 N=len(U)-1;M=N*k;V=[]
 def angular(q):
  p=np.concatenate([q[:-1]@rot(j*TAU/k).T for j in range(k)])
  return np.unwrap(np.arctan2(p[:,1],p[:,0]))
 phi0,phi1=angular(C[0]),angular(C[-1])
 phi1+=round((phi0[0]-phi1[0])/TAU)*TAU
 for x,q,rad in zip(X,C,R):
  outer=np.concatenate([q[:-1]@rot(j*TAU/k).T for j in range(k)])
  # inner bore uses matching angular spacing/order at ends only; circular
  # sections use fixed consistent phase, avoiding twisting from spiral tips.
  a=(x-X[0])/(X[-1]-X[0]);phi=(1-a)*phi0+a*phi1
  inner=rad*np.stack([np.cos(phi),np.sin(phi)],axis=1)
  V.extend(np.c_[np.repeat(x,M),outer+center])
  V.extend(np.c_[np.repeat(x,M),inner+center])
 F=[]
 for i in range(len(X)-1):
  for j in range(M):
   h=(j+1)%M;a=i*2*M+j;b=i*2*M+h;c=a+2*M;e=b+2*M
   F.extend([(a,b,c),(b,e,c),(a+M,c+M,b+M),(b+M,c+M,e+M)])
 # Close end annuli with independent inner ring angular alignment.
 for i,reverse in [(0,False),(len(X)-1,True)]:
  a=i*2*M
  outer=np.array(V[a:a+M])[:,1:]-center;inner=np.array(V[a+M:a+2*M])[:,1:]-center
  shift=0
  for j in range(M):
   h=(j+1)%M;p=a+j;q=a+h;r=a+M+(j+shift)%M;s=a+M+(h+shift)%M
   z=[(p,r,q),(q,r,s)]
   F.extend([t[::-1] if reverse else t for t in z])
 V=np.array(V)@frame.T;F=np.array(F)
 write_stl(out,V,F)
 return len(F)
def discover(path,out,tol,step,N):
 v,F=read_stl(path);basis=frame(v,F)
 for _ in range(3):
  V=v@basis;A=V[F];lo,hi=V[:,0].min(),V[:,0].max();span=hi-lo
  xx=np.linspace(lo+.15*span,hi-.15*span,5);centers=[]
  for x in xx:centers.append(circle(cut(V,F,A,x)[0])[0])
  a=np.linalg.lstsq(np.c_[xx,np.ones(len(xx))],np.array(centers),rcond=None)[0][0]
  n=basis@np.r_[1,a];n/=np.linalg.norm(n);basis=axis_basis(n)
 V=v@basis;A=V[F];lo,hi=V[:,0].min(),V[:,0].max();span=hi-lo
 # Non-uniform measurement stations cluster around the extremal end fillets.
 X=np.unique(np.r_[lo,hi,np.linspace(lo,hi,int(np.ceil(span/step))+1),lo+span*np.array([.00001,.00003,.0001,.0003,.0008,.0015,.0025,.004,.006,.008,.01,.015,.02]),hi-span*np.array([.00001,.00003,.0001,.0003,.0008,.0015,.0025,.004,.006,.008,.01,.015,.02])])
 gap=span*1e-5
 mid=cut(V,F,A,(lo+hi)/2)
 if len(mid)!=2:raise ValueError('No constant two-loop chart')
 center,inner=circle(mid[0])
 checks=[]
 for frac in [.15,.33,.5,.7,.85]:
  p=cut(V,F,A,lo+span*frac)[-1]-center
  checks.append([float(np.quantile(distance(p@rot(TAU/k).T,p),.95))for k in range(2,9)])
 scores=np.median(checks,axis=0);k=int(np.argmin(scores))+2
 if scores[k-2]>tol:raise ValueError('rotational symmetry insufficient: '+str(scores))
 print('axis',basis[:,0], 'center',center,'symmetry',k,'errors',scores,flush=True)
 P=[];R=[];phase=None;phase0=None;count=0;sample_error=[]
 outer_base=cut(V,F,A,lo+span*.02)[-1];hub=float(np.median(np.linalg.norm(outer_base-center,axis=1))+.4)
 for x in X:
  paths=cut(V,F,A,np.clip(x,lo+gap,hi-gap))
  if len(paths)!=2:raise ValueError(f'section topology changes at {x}: {len(paths)}')
  _,rad=circle(paths[0]);q,phase=sector(paths[1],center,k,phase,N,hub)
  P.append(q);R.append(rad);count+=1
  if phase0 is None:phase0=math.atan2(q[0,1],q[0,0])
  if count%25==0:
   pts=np.concatenate([q[:-1]@rot(j*TAU/k).T for j in range(k)])
   sample_error.append(float(np.quantile(distance(pts,paths[1]-center),.95)))
 P=np.array(P);R=np.array(R);X=np.array(X)
 # Profile simplification and axial reduction independently checked in their
 # respective parameter domains. Inner radius kept as an extra control.
 J=u_knots(P,tol*.45)
 J=sorted(map(int,set(J+[N//2])))
 # Use same axial stations to encode varying bore radius.
 K=axial_knots(X,np.concatenate([P,np.stack([R,R],axis=1)[:,None,:]],axis=1),tol*.45)
 d={'kind':'symmetry-aware-profile-control-loft-v1','frame':basis.tolist(),'center':center.tolist(),'symmetry':k,'symmetryMedianP95':scores.tolist(),'measuredSections':len(X),'profileSampleP95':sample_error,'x':X[K].tolist(),'u':J,'controls':P[np.ix_(K,J)].tolist(),'innerRadius':R[K].tolist(),'innerPhase':phase0,'fitTolerance':tol}
 Path(out).write_text(json.dumps(d,separators=(',',':')))
 print('axial knots',len(K),'profile knots',len(J),'measurement',len(X),'profile heldout sample P95',sample_error,flush=True)
 return d
if __name__=='__main__':
 p=argparse.ArgumentParser();p.add_argument('--in',dest='src');p.add_argument('--recipe',required=True);p.add_argument('--stl',required=True);p.add_argument('--tol',type=float,default=.1);p.add_argument('--step',type=float,default=.6);p.add_argument('--n',type=int,default=200);a=p.parse_args();t=time.time()
 d=discover(a.src,a.recipe,a.tol,a.step,a.n) if a.src else json.loads(Path(a.recipe).read_text())
 print('triangles',replay(d,a.stl),'seconds',time.time()-t)
