"""Source-free rolling junction extrusion from one continuous offset
intersection. Closed addition volume; end caps are a trial trim, verified
after union against the complete reference."""
import numpy as np,json,math
from pathlib import Path
S=json.load(open('auto-projected-operations-socket.json'))['Sockets'][0];o=np.array(S['Origin']);d=np.array(S['Axis']);R=S['OuterRadius'];u=np.cross(d,[0.,1.,0.]);u/=np.linalg.norm(u);v=np.cross(d,u)
P=json.load(open('rear-deck-analytic-recipe.json'));C=np.array(P['centerXZ']);rr=P['radius'];nw=np.array(P['wallNormalXZ']);W=np.array(P['wallTangentXZ']);tangent=np.array([-nw[1],nw[0]])
def parent(p):
 q=p[..., [0,2]];g=q-C;length=np.linalg.norm(g,axis=-1);a=q[...,0]>=C[0];b=(np.sum((q-W)*tangent,axis=-1)>=0)&~a
 dst=np.where(a,q[...,1]-8.5,np.where(b,np.sum((q-W)*nw,axis=-1),rr-length))
 norm=np.where(a[...,None],np.array([0.,1.]),np.where(b[...,None],nw,-g/np.maximum(length[...,None],1e-12)))
 return dst,np.stack([norm[...,0],np.zeros_like(dst),norm[...,1]],axis=-1)
def pos(theta,t,f):return o+t[...,None]*d+(R+f)*(np.cos(theta)[...,None]*u+np.sin(theta)[...,None]*v)
E=json.load(open('socket-rounded-parent-intersection-evidence.json'));f=.2;overlap=.008;p=np.array(E[str(f)][0]['path']);p[:,0]=np.unwrap(p[:,0]);path=pos(p[:,0],p[:,1],f);distance=np.r_[0.,np.cumsum(np.linalg.norm(np.diff(path,axis=0),axis=1))];steps=np.linspace(0,distance[-1],241);theta=np.interp(steps,distance,p[:,0]);t=np.interp(steps,distance,p[:,1]);L=[]
# Keep the interpolated path on the exact rolling intersection by
# a small Newton projection in the two cylinder coordinates.
for _ in range(6):
 c=pos(theta,t,f);g=parent(c)[0]-f;eps=1e-5;ga=(parent(pos(theta+eps,t,f))[0]-parent(pos(theta-eps,t,f))[0])/(2*eps);gt=(parent(pos(theta,t+eps,f))[0]-parent(pos(theta,t-eps,f))[0])/(2*eps);den=ga*ga+gt*gt;theta-=g*ga/np.maximum(den,1e-14);t-=g*gt/np.maximum(den,1e-14)
for a,z in zip(theta,t):
 c=pos(a,z,f);r=np.cos(a)*u+np.sin(a)*v;n=parent(c)[1];a0=-r;b0=-n;dot=np.clip(a0@b0,-.99999,.99999);angle=math.acos(dot);w=(b0-a0*dot)/math.sin(angle);ts=np.linspace(0,angle,17);arc=c+f*(np.cos(ts)[:,None]*a0+np.sin(ts)[:,None]*w)
 # Small overlap into the two parents, on the hidden side of each tangent.
 s=c-f*(r+n)/(1+dot);L.append(np.r_[arc,[arc[-1]-overlap*n,s-overlap*(r+n),arc[0]-overlap*r]])
L=np.array(L);V=L.reshape(-1,3);ns,n=L.shape[:2];F=[]
for j in range(ns-1):
 for k in range(n):
  p=j*n+k;q=j*n+(k+1)%n;r=(j+1)*n+k;s=(j+1)*n+(k+1)%n;F.extend([[p,r,s],[p,s,q]])
for j,rev in [(0,False),(ns-1,True)]:
 k=n-2
 for a in range(n-2):
  p=(k+1+a)%n;q=(k+2+a)%n;tri=[j*n+k,j*n+p,j*n+q];F.append(tri[::-1]if rev else tri)
F=np.array(F);vol=np.sum(np.einsum('ij,ij->i',V[F[:,0]],np.cross(V[F[:,1]],V[F[:,2]])))/6
if vol<0:F=F[:,::-1];vol=-vol
Path('socket-rounded-fillet-solid.json').write_text(json.dumps({'vertices':V.tolist(),'faces':F.tolist(),'radius':f,'volume':float(vol)},separators=(',',':')));print('continuous fillet',len(F),'volume',vol,'center deviation',np.max(abs(parent(pos(theta,t,f))[0]-f)),flush=True)
