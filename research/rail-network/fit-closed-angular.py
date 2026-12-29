import os
"""Single closed reflected radial guide + exact longitudinal offset surface.
Fit only from support-derived center/contact data. Fillet target triangles
remain held out until 3D mesh validation."""
import json,gzip,numpy as np,math
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
D=json.load(open('combined-analytic-prediction.json'));R=.2
center=[];theta=[];train=[]
for g in D:
 for j,r in enumerate(g['sections']):
  C=np.array(r['center']);A=np.array(r['arc']);center.append(C)
  th=math.acos(np.clip((A[0]-C)@(A[-1]-C)/R**2,-1,1));theta.append(th);train.append(j%2==0)
C=np.array(center);T0=np.array(theta);train=np.array(train);test=~train
print('probes',len(C),'centers extent',C.min(0),C.max(0),'theta deg',np.percentile(T0,[0,5,50,95,100])*180/math.pi,flush=True)
# Exact analytical offset from the recovered primitive section.
P=json.load(open('top-profile-tangent-recipe.json'));Q0=np.array(P['rearCenter']);Rb=P['rearRadius'];m1,b1=P['ramp'];m2,b2=P['bow'];rr=P['blendRadius'];C1,C2=np.array(P['blendCenters']);P0,P1,P2,P3=np.array(P['tangencies'])
def top(x):
 if x<P0[0]:return Q0[1]-math.sqrt(max(0,Rb*Rb-(x-Q0[0])**2))
 if x<P1[0]:return C1[1]-math.sqrt(max(0,rr*rr-(x-C1[0])**2))
 if x<P2[0]:return m1*x+b1
 if x<P3[0]:return C2[1]+math.sqrt(max(0,rr*rr-(x-C2[0])**2))
 return m2*x+b2
def slope(x):
 if x<P0[0]:return (x-Q0[0])/math.sqrt(max(1e-12,Rb*Rb-(x-Q0[0])**2))
 if x<P1[0]:return (x-C1[0])/math.sqrt(max(1e-12,rr*rr-(x-C1[0])**2))
 if x<P2[0]:return m1
 if x<P3[0]:return -(x-C2[0])/math.sqrt(max(1e-12,rr*rr-(x-C2[0])**2))
 return m2
X=np.linspace(-30,31.5,14001);Z=np.array([top(x) for x in X]);M=np.array([slope(x) for x in X]);N=np.sqrt(1+M*M)
OX=X+(1.7+R)*M/N;OZ=Z-(1.7+R)/N
SX=X+1.7*M/N;SZ=Z-1.7/N
assert np.all(np.diff(OX)>0)
def bmat(t,k,p=3):
 t=np.atleast_1d(t);K=np.array([0.]*(p+1)+list(k)+[1.]*(p+1));n=len(K)-1
 B=np.zeros((len(t),n))
 for j in range(n):B[:,j]=(t>=K[j])&(t<K[j+1])
 for d in range(1,p+1):
  Q=np.zeros((len(t),n-d))
  for j in range(n-d):
   if K[j+d]>K[j]:Q[:,j]+=(t-K[j])/(K[j+d]-K[j])*B[:,j]
   if K[j+d+1]>K[j+1]:Q[:,j]+=(K[j+d+1]-t)/(K[j+d+1]-K[j+1])*B[:,j+1]
  B=Q
 B[t>=1]=0;B[t>=1,-1]=1
 return B
def solve(t,values,k):
 B0=bmat(t,k);B=B0[:,1:-1].copy();B[:,0]+=B0[:,0];B[:,-1]+=B0[:,-1];w=np.ones(len(t));v=values
 # Robustly fit support-derived probes, preserving the real S shape and
 # tolerating occasional ambiguous local support normals. All error retained.
 for j in range(4):
  c=np.linalg.lstsq(B[train]*np.sqrt(w[train,None]),v[train]*np.sqrt(w[train]),rcond=None)[0]
  e=B@c-v
  if j<3:
   sig=max(.003,np.median(abs(e[train]))*2);w=1/np.maximum(1,abs(e)/sig)
 return np.r_[c[0],c,c[-1]],abs(B@c-v)
def select_knots(t,val,count):
 k=[]
 for z in range(count+1):
  c,e=solve(t,val,k)
  if z==count:break
  choice=[i for i in np.argsort(-e) if train[i] and .004<t[i]<.996 and min(abs(t[i]-a) for a in [0.,1.]+k)>.0025]
  if not choice:break
  k=sorted(k+[float(t[choice[0]])])
 return k,c,e
def stat(e):return {'p95':float(np.percentile(e,95)),'max':float(np.max(e)),'within_0p1':float(np.mean(e<=.1))}
# Optimize a shared geometric pole using only training data. Both ends are
# differentiable due cosine parameterization, not manual seam welding.
cands=[]
for pole in np.linspace(-12,12,13):
 ph=np.arctan2(C[:,1],C[:,0]-pole);t=np.abs(ph)/math.pi;radius=np.hypot(C[:,0]-pole,C[:,1])
 k,c,e=select_knots(t,radius,12)
 cands.append((np.percentile(e[train],95),pole))
 print('pole',pole,'train p95',cands[-1][0],flush=True)
pole=min(cands)[1];ph=np.arctan2(C[:,1],C[:,0]-pole);t=np.abs(ph)/math.pi;radius=np.hypot(C[:,0]-pole,C[:,1])
# The angle law is independent of horizontal guide. Keep enough knots at the
# S transitions rather than assigning unnecessary detail to the stern.
ak,ac,ae=select_knots(t,T0,18)
print('angle holdout deg',stat(ae[test]*180/math.pi),'pole',pole,flush=True)
def geometry(phi,row,na):
 t=np.abs(phi)/math.pi;rad=bmat(t,row['radial_knots'])@np.array(row['radial_controls'])
 x=pole+rad*np.cos(phi);y=rad*np.sin(phi);z=np.interp(x,OX,OZ);C=np.c_[x,y,z]
 eps=1e-5;lo=(phi-eps+math.pi)%(2*math.pi)-math.pi;hi=(phi+eps+math.pi)%(2*math.pi)-math.pi
 def xy(phi):
  r=bmat(np.abs(phi)/math.pi,row['radial_knots'])@np.array(row['radial_controls'])
  x=pole+r*np.cos(phi);return x,r*np.sin(phi),np.interp(x,OX,OZ)
 T=np.stack(xy(lo),1)-np.stack(xy(hi),1);T/=np.maximum(np.linalg.norm(T,axis=1),1e-12)[:,None]
 m=np.interp(x,OX,M);E=np.c_[-m,np.zeros(len(x)),np.ones(len(x))];E/=np.linalg.norm(E,axis=1)[:,None]
 F=np.cross(T,E);F/=np.maximum(np.linalg.norm(F,axis=1),1e-12)[:,None]
 a=(bmat(t,row['angle_knots'])@np.array(row['angle_controls']))[:,None]*np.linspace(1,0,na)[None,:]
 return C[:,None]+R*(np.cos(a)[:,:,None]*E[:,None]+np.sin(a)[:,:,None]*F[:,None])
# Fit guide modes and evaluate closed strip geometry. Radius=0.2 common.
fits=[]
for count in [12,16,20,24,28,32,40]:
 k,c,e=select_knots(t,radius,count)
 row={'pole':float(pole),'radial_knots':k,'radial_controls':c.tolist(),'angle_knots':ak,'angle_controls':ac.tolist(),'training_center_radial':stat(e[train]),'heldout_center_radial':stat(e[test])}
 fits.append(row);print('fit',len(c),row['training_center_radial'],row['heldout_center_radial'],flush=True)
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);TT=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
rid=np.array(json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))))['faceRegion']);B0=TT[rid==324]
def bvh(T):
 P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(x) for x in P],I.reshape(-1,3).tolist(),all_triangles=True)
target=bvh(B0);weights=np.array([[1/3,1/3,1/3],[.6,.2,.2],[.2,.6,.2],[.2,.2,.6]])
q=(B0.transpose(0,2,1)@weights.T).transpose(0,2,1).reshape(-1,3)
# Region 324 includes some unrelated tiny features. Restrict to underneath
# discovered rail support (physical criterion, independent of prediction).
q=q[(abs(q[:,2]-np.interp(q[:,0],SX,SZ))<.43)]
print('reverse independent target samples',len(q),flush=True)
def mesh(row,ns,na):
 phi=np.linspace(math.pi,-math.pi,ns,endpoint=False)
 # Adaptive sampling of actual generated arcs, with exact shared wrap.
 # Add angular knots and recursively enforce maximum midpoint deviation.
 def pt(a):return geometry(np.atleast_1d(a),row,na)[0]
 def subdiv(a,b,A,B,depth=0):
  m=(a+b)/2;M=pt(m);err=np.linalg.norm(M-(A+B)/2,axis=1).max()
  if depth<10 and err>.012:return subdiv(a,m,A,M,depth+1)[:-1]+subdiv(m,b,M,B,depth+1)
  return [a,b]
 nodes=[]
 for a,b in zip(np.r_[phi,-math.pi][:-1],np.r_[phi,-math.pi][1:]):nodes+=subdiv(a,b,pt(a),pt(b))[:-1]
 P=geometry(np.array(nodes),row,na).reshape(-1,3);F=[];ns=len(nodes)
 for i in range(ns):
  j=(i+1)%ns
  for k in range(na-1):
   a=i*na+k;b=j*na+k;F.extend([(a,b,b+1),(a,b+1,a+1)])
 return P,np.array(F),nodes
results=[]
for row in fits:
 if row['heldout_center_radial']['p95']>.25:continue
 P,F0,nodes=mesh(row,80,5);T=P[F0];surf=bvh(T);a=(T.transpose(0,2,1)@weights.T).transpose(0,2,1).reshape(-1,3)
 f=stat(np.array([target.find_nearest(Vector(p))[3] for p in a]));r=stat(np.array([surf.find_nearest(Vector(p))[3] for p in q]))
 rec={'controls':len(row['radial_controls']),'angle_controls':len(row['angle_controls']),'triangles':len(F0),'nodes':len(nodes),'forward':f,'reverse':r};print('mesh',rec,flush=True);results.append(rec)
 if max(f['p95'],r['p95'])<=.05 and min(f['within_0p1'],r['within_0p1'])>=.99:
  if not Path('closed-rail-angular-recipe.json').exists():
   Path('closed-rail-angular-recipe.json').write_text(json.dumps(dict(row,radius=R,profile=json.load(open("top-profile-tangent-recipe.json")),ni=80,na=5,adaptiveSag=.012),separators=(',',':')))
   Path('closed-rail-angular-mesh.json').write_text(json.dumps({'vertices':P.tolist(),'faces':F0.tolist()},separators=(',',':')))
Path('closed-rail-angular-validation.json').write_text(json.dumps({'fits':fits,'meshes':results},separators=(',',':')))
