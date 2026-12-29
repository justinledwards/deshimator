import json,os,gzip,numpy as np,math
from mathutils import Vector
from mathutils.bvhtree import BVHTree
from pathlib import Path
D=json.load(open('predicted-sweep.json'));S=D['sections'];Y=np.array([s['y'] for s in S]);R=.2
C=np.array([s['center'] for s in S]);A=np.array([s['predicted'] for s in S]);u=(A[:,0]-C)/R
q=(A[:,-1]-C)/R;theta=np.arccos(np.clip((q*u).sum(1),-1,1));v=q-u*np.cos(theta)[:,None];v/=np.linalg.norm(v,axis=1)[:,None]
K=np.c_[C,u,v,theta]
def interp(ys,vs,z):
 i=np.clip(np.searchsorted(ys,z)-1,0,len(ys)-2);h=ys[i+1]-ys[i];t=(z-ys[i])/h
 a=max(0,i-1);b=min(len(ys)-1,i+2)
 m0=(vs[i+1]-vs[a])/(ys[i+1]-ys[a]);m1=(vs[b]-vs[i])/(ys[b]-ys[i])
 # Reflection makes the X/Z derivatives zero at the stem for all vectors.
 if i==0:
  m0=m0.copy();m0[[0,2,3,5,6,8,9]]=0
 return (2*t**3-3*t*t+1)*vs[i]+(t**3-2*t*t+t)*h*m0+(-2*t**3+3*t*t)*vs[i+1]+(t**3-t*t)*h*m1
def arc(ys,vs,z,n=17):
 k=interp(ys,vs,z);c,e,f,t=k[:3],k[3:6],k[6:9],k[9]
 e/=np.linalg.norm(e);f-=e*np.dot(e,f);f/=np.linalg.norm(f)
 t=np.linspace(0,t,n)
 return c+R*(np.cos(t[:,None])*e+np.sin(t[:,None])*f)
def mesh(ids,ns=151,na=17):
 ys=Y[ids];vs=K[ids]
 Z=np.linspace(Y[0],Y[-1],ns);P=np.array([arc(ys,vs,z,na) for z in Z]);N=P.shape[1]
 F=[]
 for i in range(len(Z)-1):
  for j in range(N-1):
   a=i*N+j;b=a+N;F.extend([(a,b,b+1),(a,b+1,a+1)])
 return P.reshape(-1,3),np.array(F)
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
rid=np.array(json.load(gzip.open(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz')))['faceRegion'])
T=T[rid==324]
def bvh(T):
 P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(a) for a in P],I.reshape(-1,3).tolist(),all_triangles=True)
target=bvh(T)
# Four barycentric samples of each predicted triangle; target reverse
# sample independent original points in conservative interior of swept patch.
weights=np.array([[1/3,1/3,1/3],[.6,.2,.2],[.2,.6,.2],[.2,.2,.6]])
Q=(T.transpose(0,2,1)@weights.T).transpose(0,2,1).reshape(-1,3)
Q=Q[(Q[:,1]>.07)&(Q[:,1]<4.55)&(Q[:,0]>26.7)&(Q[:,2]>24.43)]
def stats(e):return dict(p95=float(np.percentile(e,95)),p99=float(np.percentile(e,99)),max=float(np.max(e)),within_0p1=float(np.mean(e<=.1)))
result=[]
for ids,ns,na in [(ids,ns,na) for ids in [[0,4,6,8,9],list(range(len(Y)))] for ns,na in [(12,5),(18,7),(26,9),(41,11),(151,17)]]:
 P,F=mesh(ids,ns,na);V=P[F];surf=bvh(V)
 a=(V.transpose(0,2,1)@weights.T).transpose(0,2,1).reshape(-1,3)
 forward=stats(np.array([target.find_nearest(Vector(p))[3] for p in a]))
 reverse=stats(np.array([surf.find_nearest(Vector(p))[3] for p in Q]))
 row=dict(support_stations=ids,ns=ns,na=na,triangles=len(F),forward=forward,reverse=reverse,n_reverse=len(Q));print(row,flush=True);result.append(row)
 if max(forward['p95'],reverse['p95'])<=.01 and max(forward['max'],reverse['max'])<=.1:
  if not any(max(r['forward']['p95'],r['reverse']['p95'])<=.01 and max(r['forward']['max'],r['reverse']['max'])<=.1 and r['triangles']<=row['triangles'] for r in result[:-1]):
   Path('predicted-sweep-mesh-compact.json').write_text(json.dumps({'vertices':P.tolist(),'faces':F.tolist()},separators=(',',':')));Path('predicted-sweep-recipe-compact.json').write_text(json.dumps({'radius':R,'ys':Y[ids].tolist(),'controls':K[ids].tolist(),'longitudinalSamples':ns,'angularSamples':na},separators=(',',':')))
Path('predicted-sweep-validation.json').write_text(json.dumps(result,indent=2))
