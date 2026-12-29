"""Automatic highest compound deck hotspot: infer local inner wall parent
from detected shell ownership, intersect its normal-offset surface with the
known piecewise planar/cylindrical deck offset, sweep radius and compare
actual source. No reference triangles become output geometry."""
import os,json,gzip,numpy as np,math
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
K=json.load(open('automatic-deck-recipe.json'));G=json.load(open('discovered-shell-operations.json'));wallids=G['shellCandidates'][0]['inner'];hot=json.load(open('automatic-residual-hotspots.json'))['clusters'];target=next(q for q in hot if any(i==G['deckCandidates'][0]['blend']for i,a in q['regionArea']) and q['centroid'][0]>0);center=np.array(target['centroid']);bounds=np.array(target['bounds']);xc=center[0];z0=center[2];xscale=max(2.,(bounds[1,0]-bounds[0,0])*2);zscale=max(2.,(bounds[1,2]-bounds[0,2])*2)
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]),offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion']);P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);S=BVHTree.FromPolygons([Vector(p)for p in P],I.reshape(-1,3).tolist(),all_triangles=True)
Q=T[np.isin(rid,wallids)].reshape(-1,3);Q[:,1]=abs(Q[:,1]);Q=np.unique(Q,axis=0);Q=Q[(abs(Q[:,0]-xc)<xscale)&(abs(Q[:,2]-z0)<zscale)&(Q[:,1]>3)];print('compound target',target['centroid'],'wall support points',len(Q),flush=True)
def terms(x,z,degree):
 return np.stack([x**i*z**j for i in range(degree+1)for j in range(degree+1-i)],axis=-1)
x=(Q[:,0]-xc)/xscale;z=(Q[:,2]-z0)/zscale;train=np.arange(len(Q))%4!=1;fits=[]
for degree in [2,3,4,5]:
 A=terms(x,z,degree);c=np.linalg.lstsq(A[train],Q[train,1],rcond=None)[0];e=abs(A[~train]@c-Q[~train,1]);fits.append((float(np.percentile(e,95)),degree,c));print('wall parent',degree,float(np.percentile(e,95)),flush=True)
_,deg,coef=min(fits,key=lambda q:q[0]+.0003*len(q[2]))
def ywall(x,z):return terms((x-xc)/xscale,(z-z0)/zscale,deg)@coef
def wallnormal(x,z):
 e=1e-4;dx=(ywall(x+e,z)-ywall(x-e,z))/(2*e);dz=(ywall(x,z+e)-ywall(x,z-e))/(2*e);n=np.stack([dx,-np.ones_like(dx),dz],axis=-1);return n/np.linalg.norm(n,axis=-1)[...,None]
def deck(x):
 for i,p in enumerate(K['planes']):
  lo=K['arcs'][i-1]['tangentEnd'][0]if i else -1e6;hi=K['arcs'][i]['tangentStart'][0]if i<len(K['arcs'])else 1e6
  if lo<=x<=hi:z=p['slope']*x+p['intercept'];return z,p['slope']
 for a in K['arcs']:
  if a['tangentStart'][0]<=x<=a['tangentEnd'][0]:
   cx,cz=a['center'];root=math.sqrt(max(1e-12,a['radius']**2-(x-cx)**2));return cz-a['sign']*root,a['sign']*(x-cx)/root
 raise RuntimeError('deck')
def section(x,r):
 z,m=deck(x);nd=np.array([-m,0,1.]);nd/=np.linalg.norm(nd);C0=np.array([x,z])+r*nd[[0,2]];q=C0.copy()
 for _ in range(10):
  def fn(q):return q+r*wallnormal(q[0],q[1])[[0,2]]-C0
  E=fn(q);eps=1e-5;J=np.stack([(fn(q+np.eye(2)[i]*eps)-fn(q-np.eye(2)[i]*eps))/(2*eps)for i in range(2)],1);q-=np.linalg.lstsq(J,E,rcond=None)[0]
 nw=wallnormal(q[0],q[1]);C=np.array([C0[0],ywall(*q)+r*nw[1],C0[1]]);a=-nd;b=-nw;dot=np.clip(a@b,-1,1);ang=math.acos(dot);v=(b-a*dot)/max(math.sin(ang),1e-9);t=np.linspace(.02,.98,21)*ang;arc=C+r*(np.cos(t)[:,None]*a+np.sin(t)[:,None]*v);return C,nd,nw,arc
# Search radius relative to existing deck transition geometry.
sr=float(np.median([a['radius']for a in K['arcs']]));xx=np.linspace(max(bounds[0,0]-1.1,xc-1.5),min(bounds[1,0]+1.1,xc+1.5),55);rows=[]
for r in sr*np.linspace(.45,1.55,23):
 es=[];forw=[]
 for x in xx:
  C,nd,nw,arc=section(float(x),float(r));e=np.array([S.find_nearest(Vector(p))[3]for p in arc]);es.append(float(np.percentile(e,95)));forw.append(arc.tolist())
 rows.append({'radius':float(r),'median':float(np.median(es)),'P95':float(np.percentile(es,95)),'supported':float(np.mean(np.array(es)<.025)),'arcs':forw})
best=min(rows,key=lambda q:q['median']+.25*q['P95']);print('best radius',best['radius'],'median',best['median'],'P95',best['P95'],'supported',best['supported'],flush=True)
Path('compound-deck-junction-evidence.json').write_text(json.dumps({'target':target,'wallParentDegree':deg,'wallParentCoefficients':coef.tolist(),'origin':[xc,z0],'scales':[xscale,zscale],'stations':xx.tolist(),'candidates':[{k:v for k,v in q.items()if k!='arcs'}for q in rows],'best':best},separators=(',',':')))
