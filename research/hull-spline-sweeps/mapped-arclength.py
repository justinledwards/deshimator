"""Independent mapped spline proof of concept; intentional open hull band.
Section loops are traced from actual triangles. No radial/star assumption."""
import numpy as np, math, struct, pathlib, gzip, json, sys, collections
from scipy.interpolate import CubicSpline
src=pathlib.Path(sys.argv[1])
raw=src.read_bytes()
tri=np.frombuffer(raw[84:],dtype=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]))['v'].astype(np.float64)
lo=float(tri[:,:,2].min());hi=float(tri[:,:,2].max());N=1024;M=65
tt=np.linspace(0,1,N,endpoint=False);zz=np.linspace(lo,hi,M)
def loop_at(z):
 f=tri[(tri[:,:,2].min(axis=1)<z)&(tri[:,:,2].max(axis=1)>z)]
 pts=[]
 for i,j in ((0,1),(1,2),(2,0)):
  a,b=f[:,i],f[:,j];m=(a[:,2]-z)*(b[:,2]-z)<0
  q=np.full((len(f),2),np.nan);q[m]=a[m,:2]+((z-a[m,2])/(b[m,2]-a[m,2]))[:,None]*(b[m,:2]-a[m,:2]);pts.append(q)
 p=np.stack(pts,axis=1);p=p[np.isfinite(p[:,:,0])].reshape(-1,2,2)
 adj=collections.defaultdict(list)
 for a,b in p:
  a=tuple(np.round(a,7));b=tuple(np.round(b,7))
  if a==b:continue
  adj[a].append(b);adj[b].append(a)
 if set(map(len,adj.values()))!={2}:raise ValueError(f'noncycle at {z}')
 visited=set();loops=[]
 for start in adj:
  if start in visited:continue
  prev=None;node=start;loop=[]
  while node not in visited:
   loop.append(node);visited.add(node);nxt=adj[node][0] if adj[node][0]!=prev else adj[node][1];prev,node=node,nxt
  if node!=start:raise ValueError('cycle')
  loops.append(np.array(loop))
 if len(loops)!=1:raise ValueError(f'{len(loops)} loops at {z}')
 q=loops[0];area=np.sum(q[:,0]*np.roll(q[:,1],-1)-q[:,1]*np.roll(q[:,0],-1))
 if area<0:q=q[::-1]
 # Align two longitudinal extrema (bow and stern) between sections; no mirroring.
 a=int(np.argmax(q[:,0]));q=np.roll(q,-a,axis=0);b=int(np.argmin(q[:,0]));assert 1<b<len(q)-1
 def sample(path):
  l=np.r_[0,np.cumsum(np.linalg.norm(np.diff(path,axis=0),axis=1))];s=np.linspace(0,l[-1],N//2,endpoint=False)
  return np.stack([np.interp(s,l,path[:,k]) for k in range(2)],axis=1)
 return np.concatenate([sample(q[:b+1]),sample(np.concatenate([q[b:],q[:1]]))])
data=np.array([loop_at(z+1e-6 if j==0 else z-1e-6 if j==M-1 else z+1e-9) for j,z in enumerate(zz)])
def adaptive(index,axis,n):
 d=data if axis==1 else data.transpose(1,0,2)
 if axis==1:d=np.concatenate([d,d[:,:1]],axis=1)
 idx=list(index)
 while len(idx)<n+(axis==1):
  best=(-1,None,None)
  for k,(a,b) in enumerate(zip(idx,idx[1:])):
   if b<=a+1:continue
   A=d[:,a,:];B=d[:,b,:];D=B-A;Q=d[:,a+1:b,:]-A[:,None,:]
   if axis==1:
    f=np.clip((Q*D[:,None,:]).sum(axis=2)/((D*D).sum(axis=1)[:,None]+1e-20),0,1)
   else:f=np.broadcast_to(((zz[a+1:b]-zz[a])/(zz[b]-zz[a]))[None,:],Q.shape[:2])
   e=np.linalg.norm(Q-f[:,:,None]*D[:,None,:],axis=2).max(axis=0);j=int(np.argmax(e))
   if e[j]>best[0]:best=(float(e[j]),k,a+j+1)
  idx.insert(best[1]+1,best[2])
 return np.array(idx[:-1] if axis==1 else idx)
kt=adaptive([0,N//2,N],1,180);kz=adaptive([0,M-1],0,41)
recipe=dict(t=tt[kt].tolist(),z=zz[kz].tolist(),xy=data[np.ix_(kz,kt)].astype(np.float32).tolist(),source=str(src.name))
def render(r,path):
 t=np.array(r['t']);z=np.array(r['z']);y=np.array(r['xy']);T=np.array(r['outputT']);Z=np.array(r['outputZ'])
 xy=CubicSpline(np.r_[t,1],np.concatenate((y,y[:,:1]),axis=1),axis=1,bc_type='periodic')(T)
 xy=CubicSpline(z,xy,axis=0)(Z)
 P=np.concatenate([xy,np.broadcast_to(Z[:,None,None],xy.shape[:2]+(1,))],axis=2).astype(np.float32)
 F=[];n=len(T)
 for j in range(len(Z)-1):
  for i in range(n):
   k=(i+1)%n;a,b,c,d=P[j,i],P[j,k],P[j+1,i],P[j+1,k];F.extend(((a,b,c),(b,d,c)))
 out=bytearray(b'Mapped periodic cubic arc-length spline'.ljust(80,b'\0')+struct.pack('<I',len(F)))
 for a,b,c in F:
  n=np.cross(b-a,c-a);n=n/np.linalg.norm(n);out.extend(struct.pack('<12fH',*n,*a,*b,*c,0))
 pathlib.Path(path).write_bytes(out);return len(F)
for n in [50,64,80,100,125,160]:
 m=min(M,4000//(2*n)+1)
 a=adaptive([0,N//2,N],1,n);b=adaptive([0,M-1],0,m);name=f'arc-{n}x{m}'
 r=dict(recipe,outputT=tt[a].tolist(),outputZ=zz[b].tolist())
 with gzip.open(name+'.json.gz','wt') as f:json.dump(r,f,separators=(',',':'))
 print(name,render(r,name+'.stl'),pathlib.Path(name+'.json.gz').stat().st_size)
