"""Measure symmetry and fit general/symmetric implicit families to region 576.
Research prototype; fits are validated on separately sampled source points.
No source coordinates are retained in the compact coefficient records."""
import numpy as np, gzip,json,sys,struct,time,math
from mathutils import Vector
from mathutils.bvhtree import BVHTree
src,classification,out=sys.argv[sys.argv.index('--')+1:]
start=time.perf_counter()
d=json.load(gzip.open(classification));regions=np.asarray(d['faceRegion'])
raw=open(src,'rb').read();dtype=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')])
T0=np.frombuffer(raw,dtype=dtype,offset=84)['v'].astype('f8')
assert len(T0)==len(regions)
T=T0[regions==576];N=np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]);A=np.linalg.norm(N,axis=1)/2
T=T[A>1e-10];N=N[A>1e-10];A=A[A>1e-10];N/=2*A[:,None]
# Reproducible independent area samples.
def samples(seed,n):
 rng=np.random.default_rng(seed);i=rng.choice(len(T),n,p=A/A.sum())
 u=np.sqrt(rng.random(n));v=rng.random(n)
 return T[i,0]*(1-u[:,None])+T[i,1]*(u*(1-v))[:,None]+T[i,2]*(u*v)[:,None],N[i]
train,tn=samples(841,16000);test,testn=samples(2481,24000)
center=(T.reshape(-1,3).min(0)+T.reshape(-1,3).max(0))/2
center[1]=0;scale=np.ptp(T.reshape(-1,3),axis=0).max()/2
# One-side prediction is evaluated against actual opposite-side facets.
V,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);F=I.reshape(-1,3)
bv=BVHTree.FromPolygons([Vector(v) for v in V],F.tolist(),all_triangles=True)
def summ(e):
 return {'p50':float(np.median(e)),'p95':float(np.percentile(e,95)),'max':float(np.max(e)),'within_0p1':float(np.mean(e<=.1))}
q=test[:10000].copy();q[:,1]*=-1
e=np.array([bv.find_nearest(Vector(p))[3] for p in q])
symmetry=summ(e)
print('mirror error',symmetry,flush=True)

# Polynomial design and physical-coordinate gradients. Constant and all
# monomials up to degree 2 form a general quadric; mirrored forms omit odd y.
def terms(degree,mirrored):
 return [(i,j,k) for a in range(degree+1) for i in range(a+1) for j in range(a-i+1) for k in [a-i-j] if not mirrored or j%2==0]
def basis(p,ts):
 return np.stack([np.prod(p**np.asarray(t),axis=1) for t in ts],axis=1)
def gradient(p,ts):
 out=[]
 for a in range(3):
  out.append(np.stack([np.prod(p**np.asarray(tuple(t[i]-(i==a) for i in range(3))),axis=1)*t[a] if t[a] else np.zeros(len(p)) for t in ts],axis=1))
 return np.stack(out,axis=2)
def fit(ts,src_points):
 p=(src_points-center)/scale;D=basis(p,ts);G=gradient(p,ts);w=np.ones(len(p))
 c=None
 for _ in range(7):
  H=(D*w[:,None]).T@D
  v,U=np.linalg.eigh(H);c=U[:,0]
  g=np.linalg.norm(G.transpose(0,2,1)@c,axis=1)
  w=1/np.maximum(g,.025)**2;w/=w.mean()
 return c
def evaluate(ts,c,points,n):
 p=(points-center)/scale
 g=gradient(p,ts).transpose(0,2,1)@c
 val=basis(p,ts)@c
 sampson=np.abs(val)/np.maximum(np.linalg.norm(g,axis=1),1e-10)*scale
 # Iteratively project along the implicit normal until on the surface;
 # distance to resulting point is an upper bound to nearest implicit surface.
 v=p.copy()
 for _ in range(12):
  ga=gradient(v,ts).transpose(0,2,1)@c;f=basis(v,ts)@c
  step=(f/np.maximum(np.sum(ga*ga,axis=1),1e-20))[:,None]*ga
  # Prevent an ill-conditioned polynomial near a critical point exploding.
  l=np.linalg.norm(step,axis=1);step*=np.minimum(1,.25/np.maximum(l,1e-20))[:,None]
  v-=step
 residual=np.abs(basis(v,ts)@c)
 dist=np.linalg.norm(v-p,axis=1)*scale
 dist[residual>1e-7]=np.inf
 ang=np.abs(np.sum(g*n,axis=1))/np.maximum(np.linalg.norm(g,axis=1),1e-20)
 f=dist[np.isfinite(dist)]
 return {'sampson':summ(sampson),'projected':summ(f),'project_failed':int(len(dist)-len(f)), 'normal_within_10deg':float(np.mean(ang>=math.cos(math.radians(10))))}

rows=[]
for name,degree,mirror,one_side in [('general_quadric',2,False,False),('symmetric_quadric',2,True,True),('symmetric_cubic',3,True,True),('symmetric_quartic',4,True,True)]:
 ts=terms(degree,mirror);p=train[train[:,1]>.01] if one_side else train
 t=time.perf_counter();c=fit(ts,p);hold=test[test[:,1]<-.01] if one_side else test;hn=testn[test[:,1]<-.01] if one_side else testn
 r={'name':name,'terms':ts,'coefficients':c.tolist(),'center':center.tolist(),'scale':float(scale),'parameter_count':len(ts)-1,'train_samples':len(p),'holdout_samples':len(hold),**evaluate(ts,c,hold,hn),'elapsed_ms':1000*(time.perf_counter()-t)}
 rows.append(r);print(name,r['projected'],r['normal_within_10deg'],flush=True)
# Independently fit local symmetric quadrics, at each longitudinal division.
# No proof they join: this is comparison only.
for count in [2,4,8]:
 edges=np.linspace(T[:,:,0].min(),T[:,:,0].max(),count+1);patches=[]
 all_err=[]
 for i in range(count):
  m=(train[:,0]>=edges[i])&(train[:,0]<=edges[i+1])&(train[:,1]>.01);h=(test[:,0]>=edges[i])&(test[:,0]<=edges[i+1])&(test[:,1]<-.01)
  ts=terms(2,True)
  if m.sum()<80 or h.sum()<30:continue
  c=fit(ts,train[m]);r=evaluate(ts,c,test[h],testn[h])
  patches.append({'interval':[float(edges[i]),float(edges[i+1])],'terms':ts,'coefficients':c.tolist(),'samples':int(h.sum()),**r})
 rows.append({'name':'piecewise_symmetric_quadrics','patch_count':count,'patches':patches})
 print('piecewise',count,[(round(q['projected']['p95'],4),q['samples']) for q in patches],flush=True)
o={'region':576,'source_faces':len(T),'source_area_mm2':float(A.sum()),'mirror_y_zero':symmetry,'center':center.tolist(),'scale':float(scale),'models':rows,'elapsed_ms':1000*(time.perf_counter()-start)}
open(out,'w').write(json.dumps(o,indent=2,allow_nan=False));print('time',o['elapsed_ms'],flush=True)
