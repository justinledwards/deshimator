"""Generate rolling fillet addition solids from measured parent surfaces.
The source STL is not read. Trial assembly must still pass independent
bidirectional and topology validation; triple junctions remain hypotheses."""
import numpy as np,json,math
from pathlib import Path
s=json.load(open('auto-projected-operations-socket.json'))['Sockets'][0];D=json.load(open('socket-junction-radius-evidence.json'));o=np.array(s['Origin']);d=np.array(s['Axis']);R=s['OuterRadius'];u=np.cross(d,[0.,1.,0.]);u/=np.linalg.norm(u);v=np.cross(d,u);f=.2;overlap=.006
def rad(a):return np.cos(a)*u+np.sin(a)*v
def ring(c,r,n):
 a=-r;b=-n;dot=np.clip(a@b,-.99999,.99999);ang=math.acos(dot);w=b-a*dot;w/=np.linalg.norm(w);t=np.linspace(0,ang,17);arc=c+f*(np.cos(t)[:,None]*a+np.sin(t)[:,None]*w)
 S=c-f*(r+n)/(1+dot)
 return np.r_[arc, [arc[-1]-overlap*n,S-overlap*(r+n),arc[0]-overlap*r]]
def mesh(L,path,loop):
 L=np.array(L);V=L.reshape(-1,3);ns,n=L.shape[:2];F=[]
 for j in range(ns if loop else ns-1):
  i=(j+1)%ns
  for k in range(n):
   p=j*n+k;q=j*n+(k+1)%n;r=i*n+k;s=i*n+(k+1)%n;F.extend([[p,r,s],[p,s,q]])
 if not loop:
  for j,rev in [(0,False),(ns-1,True)]:
   # Wedge is curved concave; triangulate with sharp inner anchor fan.
   k=n-2
   for a in range(n-2):
    p=(k+1+a)%n;q=(k+2+a)%n
    tri=[j*n+k,j*n+p,j*n+q];F.append(tri[::-1] if rev else tri)
 F=np.array(F);vol=np.sum(np.einsum('ij,ij->i',V[F[:,0]],np.cross(V[F[:,1]],V[F[:,2]])))/6
 if vol<0:F=F[:,::-1];vol=-vol
 Path(path).write_text(json.dumps({'vertices':V.tolist(),'faces':F.tolist(),'volume':vol},separators=(',',':')));print(path,len(F),vol)
N=np.array(D['deckSupport']['normal']);offset=D['deckSupport']['offset'];L=[]
for a in np.linspace(0,2*np.pi,180,endpoint=False):
 r=rad(a);t=(offset+f-(o+(R+f)*r)@N)/(d@N);c=o+t*d+(R+f)*r;L.append(ring(c,r,N))
mesh(L,'socket-deck-wedge.json',True)
n=np.array(D['rearSupport']['normal']);p0=D['rearSupport']['offset'];g=np.array([u@n,v@n]);gn=np.linalg.norm(g);alpha=math.atan2(g[1],g[0])
for sign in [1,-1]:
 L=[]
 for t in np.linspace(.62,2.17,65):
  z=(p0+f-(o+t*d)@n)/((R+f)*gn)
  if abs(z)>=1:continue
  a=alpha+sign*math.acos(z);r=rad(a);c=o+t*d+(R+f)*r;L.append(ring(c,r,n))
 mesh(L,'socket-wall-wedge-'+str(sign)+'.json',False)
