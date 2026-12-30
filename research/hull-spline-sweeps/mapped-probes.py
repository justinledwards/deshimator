"""Compare matched-budget aligned, staggered and Hilbert-ordered refinement
on a fitted periodic two-dimensional spline chart. No source mesh at replay."""
import numpy as np, math, struct, pathlib, gzip, json, sys, time
from scipy.interpolate import CubicSpline
from scipy.spatial import Delaunay
r=json.load(gzip.open('arc-80x26.json.gz','rt'));t=np.array(r['t']);z=np.array(r['z']);xy=np.array(r['xy']);T=np.array(r['outputT']);Z=np.array(r['outputZ']);period=CubicSpline(np.r_[t,1],np.concatenate((xy,xy[:,:1]),axis=1),axis=1,bc_type='periodic')
lo,hi=z[0],z[-1]
def field(points):
 # Efficient pointwise evaluation in groups of equal t. Most candidate points
 # lie in a grid; do not build an N×N dense array.
 out=np.empty((len(points),3))
 unique,idx=np.unique(points[:,0],return_inverse=True)
 x=period(unique)
 for i in range(len(unique)):
  mask=idx==i;h=points[mask,1]*(hi-lo)+lo
  out[mask,:2]=CubicSpline(z,x[:,i,:],axis=0)(h);out[mask,2]=h
 return out
def stl(path,P,F):
 P=np.asarray(P,dtype=np.float32);F=np.asarray(F,dtype=np.int64)
 out=bytearray(b'Mapped cubic spline chart'.ljust(80,b'\0')+struct.pack('<I',len(F)))
 for a,b,c in P[F]:
  n=np.cross(b-a,c-a);l=np.linalg.norm(n)
  if l==0:raise ValueError('degenerate')
  out.extend(struct.pack('<12fH',*(n/l),*a,*b,*c,0))
 pathlib.Path(path).write_bytes(out)
def stagger():
 pts=[]
 zs=(Z-lo)/(hi-lo);n=len(T)
 mid=(T+np.r_[T[1:],1])/2
 for j,h in enumerate(zs):
  a=mid if j%2 and j!=len(zs)-1 else T
  pts.extend(np.c_[a,np.full(n,h)])
 F=[]
 for j in range(len(Z)-1):
  for i in range(n):
   k=(i+1)%n;a,b,c,d=j*n+i,j*n+k,(j+1)*n+i,(j+1)*n+k
   # diagonal aligned with alternating row offsets, preserving cyclic winding
   F.extend(((a,b,c),(b,d,c)) if j%2==0 else ((a,b,d),(a,d,c)))
 stl('probe-staggered.stl',field(np.array(pts)),F)
 print('staggered',len(F),flush=True)
def hilbert(x,y,n):
 d=0;s=n//2
 while s:
  rx=1 if x&s else 0;ry=1 if y&s else 0
  d+=s*s*((3*rx)^ry)
  if ry==0:
   if rx==1:x=n-1-x;y=n-1-y
   x,y=y,x
  s//=2
 return d
# Fixed boundary controls, including seam stations. Delaunay chart is in
# approximate physical coordinates to avoid absurd triangles in narrow z.
zs=(Z-lo)/(hi-lo)
boundary=np.array([(a,b) for b in (0,1) for a in np.r_[T,1]]+[(a,b) for a in (0,1) for b in zs[1:-1]])
initial=np.array([(a,b) for a in np.arange(1,16)/16 for b in np.arange(1,8)/8])
base=np.unique(np.vstack([boundary,initial]),axis=0)
# For an annulus with two N-point boundary loops, F=2V-2N.
# Exactly one copy of each seam point disappears after weld.
limit=(4000+2*len(T))//2+len(zs)
scale=np.array([115.,hi-lo])
def run(res,mode):
 start=time.monotonic()
 cand=np.array([((i+.5)/res,(j+.5)/res) for j in range(res) for i in range(res)])
 # Hilbert ordering gives nested local probe cells; same field/budget as greedy.
 ranks=np.array([hilbert(i,j,res) for j in range(res) for i in range(res)])
 if mode=='hilbert':
  order=np.argsort(ranks);cand=cand[order];ranks=ranks[order]
 actual=field(cand);points=base.copy();selected=np.zeros(len(cand),bool)
 while len(points)<limit:
  d=Delaunay(points*scale);ids=d.find_simplex(cand*scale);assert (ids>=0).all()
  A=d.transform[ids,:2];b=cand*scale-d.transform[ids,2];w=np.einsum('nij,nj->ni',A,b);w=np.c_[w,1-w.sum(axis=1)]
  p=field(points);pred=np.einsum('ni,nij->nj',w,p[d.simplices[ids]])
  err=np.linalg.norm(actual-pred,axis=1);err[selected]=-1
  count=min(96,limit-len(points))
  if mode=='greedy':
   choose=np.argsort(err,kind='stable')[-count:]
  else:
   # One largest residual per small contiguous Hilbert region, then choose
   # the largest regional witnesses. Bounds are fixed by curve locality.
   blocks=384;best=[]
   for seg in np.array_split(np.arange(len(cand)),blocks):
    if len(seg):j=seg[np.argmax(err[seg])];best.append(j)
   best=np.array(best);choose=best[np.argsort(err[best],kind='stable')[-count:]]
  selected[choose]=True;points=np.vstack([points,cand[choose]])
 d=Delaunay(points*scale)
 F=d.simplices.copy()
 # Orientation of planar t/z triangles is positive -> outward chart winding.
 for i,f in enumerate(F):
  a,b,c=points[f];cross=(b[0]-a[0])*(c[1]-a[1])-(b[1]-a[1])*(c[0]-a[0])
  if cross<0:F[i,[1,2]]=F[i,[2,1]]
 P=field(points)
 # Seam pairs must be identical 3D positions. Periodic interpolation at 1
 # normally already matches, but explicitly use the corresponding 0 row.
 seam={h:P[i].copy() for i,(a,h) in enumerate(points) if a==0}
 for i,(a,h) in enumerate(points):
  if a==1:P[i]=seam[h]
 name=f'probe-{mode}-{res}'
 stl(name+'.stl',P,F)
 # Source-free chart plus tessellation stations; triangulation is deterministic
 # replay on same scipy version. Not production DSH format.
 result=dict(r,chartPoints=points.tolist(),method=mode,probeResolution=res)
 with gzip.open(name+'.json.gz','wt') as f:json.dump(result,f,separators=(',',':'))
 print(name,len(F),len(points),'secs',round(time.monotonic()-start,2),flush=True)
stagger()
for res in [64,128]:
 for mode in ['greedy','hilbert']:run(res,mode)
