"""Find compact smooth side/bow parent independently of rail-angle sampling.
Compare physical x,z graph and curvilinear guide graph with held-out source
triangles; fit prior to any trimming or filleting."""
import json,numpy as np
from pathlib import Path
src=open('tangent-loft-network.py').read();exec(src[:src.index('# Single joint solve')])
def filter(P,N):
 m=(P[:,0]>=4)&(P[:,0]<=17)&(P[:,1]>2)&(abs(N[:,1])>.4)
 return P[m],N[m]
Q,N=filter(ptrain,Ntrain);Qt,Nt=filter(ptest,Ntest)
def getcoords(P,kind):
 if kind=='world':
  return (P[:,0]-10.5)/6.5,(P[:,2]-10)/10.
 a=np.arctan2(P[:,1],P[:,0]-pole);T,*_=radii(a)
 return (T[:,0]-10.5)/6.5, P[:,2]/T[:,2]*2-1
def matrix(x,z,dx,dz):
 return np.polynomial.chebyshev.chebvander2d(x,z,[dx,dz]).reshape(len(x),-1)
rows=[]
for kind in ['world','guide']:
 x,z=getcoords(Q,kind);xt,zt=getcoords(Qt,kind)
 for dx in [2,3,4,5,6,8]:
  for dz in [2,3,4,5,6,8]:
   A=matrix(x,z,dx,dz);B=matrix(xt,zt,dx,dz)
   if kind=='world':
    y=Q[:,1];yt=Qt[:,1];w=abs(N[:,1]);wt=abs(Nt[:,1])
   else:
    y=np.hypot(Q[:,0]-pole,Q[:,1]);yt=np.hypot(Qt[:,0]-pole,Qt[:,1]);w=abs((Q[:,0]-pole)/y*N[:,0]+Q[:,1]/y*N[:,1]);wt=abs((Qt[:,0]-pole)/yt*Nt[:,0]+Qt[:,1]/yt*Nt[:,1])
   c=np.linalg.lstsq(A*w[:,None],w*y,rcond=None)[0];e=(B@c-yt)*wt
   row={'kind':kind,'dx':dx,'dz':dz,'coeff':c.tolist(),'heldout':stat(e),'controls':len(c)}
   rows.append(row)
   print(kind,dx,dz,row['heldout'],flush=True)
Path('bow-join-parent-fits.json').write_text(json.dumps(rows,indent=2))
for kind in ['world','guide']:
 print('top',kind,[(r['controls'],r['dx'],r['dz'],r['heldout']) for r in sorted([r for r in rows if r['kind']==kind],key=lambda r:r['heldout']['p95'])[:5]],flush=True)
