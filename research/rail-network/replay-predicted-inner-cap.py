"""Generate an inner wall as the discovered normal offset of the recovered
outer parent, then intersect further offset supports to roll the
automatically detected floor blend. Native deck profile participates
analytically; no original source triangles are used for generation.
Temporary shared cap attachment is measured separately and flagged."""
import os,json,math,numpy as np,gzip
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
exec(Path('untrimmed-hull-parent.py').read_text())
DG=json.load(open('discovered-shell-operations.json'));Dk=json.load(open('automatic-deck-recipe.json'));thick=DG['shellCandidates'][0]['thickness']
long=np.array(Dk['longitudinal']);up=np.array(Dk['up']);cross=np.array(Dk['cross']);planes=Dk['planes'];arcs=Dk['arcs']
def deck_nearest(P):
 Q=np.stack([P@long,P@up],1);best=np.full(len(Q),np.inf);foot=np.zeros_like(Q);N=np.zeros_like(Q)
 def test(F,n):
  e=np.linalg.norm(Q-F,axis=1);m=e<best;best[m]=e[m];foot[m]=F[m];N[m]=np.broadcast_to(n,F.shape)[m]
 for i,p in enumerate(planes):
  a=np.array(arcs[i-1]['tangentEnd'] if i else [Dk['supportBounds']['lower'][0],0.])
  b=np.array(arcs[i]['tangentStart'] if i<len(arcs) else [Dk['supportBounds']['upper'][0],0.])
  a[1]=p['slope']*a[0]+p['intercept'];b[1]=p['slope']*b[0]+p['intercept']
  d=b-a;u=np.clip((Q-a)@d/(d@d),0,1);F=a+u[:,None]*d
  test(F,np.array(p['n']))
 for arc in arcs:
  C=np.array(arc['center']);a=np.array(arc['tangentStart']);b=np.array(arc['tangentEnd']);r=arc['radius'];U=a-C;V=b-C;d=Q-C
  w=d/np.maximum(np.linalg.norm(d,axis=1),1e-15)[:,None]
  # Shortest signed angle from start to end.
  th=math.atan2(U[0]*V[1]-U[1]*V[0],U@V);phi=np.arctan2(U[0]*w[:,1]-U[1]*w[:,0],w@U)
  k=np.clip(phi/th,0,1);a0=math.atan2(U[1],U[0]);f=C+r*np.stack([np.cos(a0+k*th),np.sin(a0+k*th)],1)
  n=arc['sign']*(C-f)/r;test(f,n)
 SD=np.sum((Q-foot)*N,axis=1);W=foot[:,0,None]*long+foot[:,1,None]*up+(P@cross)[:,None]*cross
 NW=N[:,0,None]*long+N[:,1,None]*up
 return SD,W,NW
# Predict the true inner-cap trim before rounding, from the physical
# intersection of the normal-offset wall and the top cap support.
# Existing cap ring used only as an independent comparison.
Cap=json.load(open('closed-cap-constrained.json'));oldI=np.array(Cap['innerAttachment']);L=np.array(Cap['outerLedge'])
aa=np.arctan2(L[:,1],L[:,0]-pole)
capRad=recipe['radius'] # inferred from previous rail fillet detection
# Center below the top support by cap radius, normal offset along x.
capOX=X+capRad*M/N;capOZ=Z-capRad/N
def capF(v):
 Q=offset_parent(aa,v,thick-capRad);return Q[:,2]-np.interp(Q[:,0],capOX,capOZ)
lo=np.full(len(aa),.7);hi=np.full(len(aa),1.8);fl=capF(lo);fh=capF(hi);ok=fl*fh<=0
print('cap root brackets',sum(ok),'of',len(ok),flush=True)
for _ in range(32):
 mid=(lo+hi)/2;fm=capF(mid);test=fl*fm<=0;hi=np.where(test,mid,hi);lo=np.where(test,lo,mid);fl=np.where(test,fl,fm)
vv=(lo+hi)/2;Ccap=offset_parent(aa,vv,thick-capRad);NO=outward(aa,vv)
xt=np.interp(Ccap[:,0],capOX,X);slope=np.interp(xt,X,M);NT=np.c_[-slope,np.zeros(len(xt)),np.ones(len(xt))];NT/=np.linalg.norm(NT,axis=1)[:,None]
topContact=Ccap+capRad*NT;upper=Ccap-capRad*NO
toperr=np.linalg.norm(upper-oldI,axis=1);print('difference from former cap ring',np.percentile(toperr,[0,50,95,100]),flush=True)
# Rolling inner round, joins new wall offset exactly.
E=NT;F=-NO-E*((-NO*E).sum(1))[:,None];F/=np.maximum(np.linalg.norm(F,axis=1),1e-12)[:,None];theta=np.arccos(np.clip((-NO*E).sum(1),-1,1))
old=np.array(Cap['vertices']).reshape(len(aa),Cap['ringSize'],3);rings=list(old[:,:14,:].transpose(1,0,2));To=rings[-1]
for u in np.linspace(0,1,5)[1:]:
 Q=To*(1-u)+topContact*u;Q[:,2]=np.interp(Q[:,0],X,Z);rings.append(Q)
# Keep the exact rolling contact as boundary rather than the z interpolation.
rings[-1]=topContact
for u in np.linspace(0,1,9)[1:]:rings.append(Ccap+capRad*(np.cos(theta*u)[:,None]*E+np.sin(theta*u)[:,None]*F))
rings[-1]=upper
Pcap=np.array(rings).transpose(1,0,2).reshape(-1,3);ncap=len(rings);Fcap=[]
for i in range(len(aa)):
 j=(i+1)%len(aa)
 for k in range(ncap-1):
  p=i*ncap+k;q=j*ncap+k;Fcap.extend([(p,q,q+1),(p,q+1,p+1)])
Path('closed-cap-predicted-inner.json').write_text(json.dumps({'vertices':Pcap.tolist(),'faces':Fcap,'ringSize':ncap,'innerAttachment':upper.tolist(),'outerLedge':L.tolist(),'capRootCount':int(sum(ok))},separators=(',',':')))
# Independently optimize candidate radius near its inferred mode. Sample
# source triangles only for validation after generating each candidate.
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);TT=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
def bvh(T):
 P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(x) for x in P],I.reshape(-1,3).tolist(),all_triangles=True)
target=bvh(TT);inner_source=TT[np.isin(rid,DG['shellCandidates'][0]['inner'])];blend_source=TT[rid==DG['deckCandidates'][0]['blend']]
def sample(H,n,seed):
 ar=np.linalg.norm(np.cross(H[:,1]-H[:,0],H[:,2]-H[:,0]),axis=1);rng=np.random.default_rng(seed);i=rng.choice(len(H),n,p=ar/ar.sum());u=np.sqrt(rng.random(n));v=rng.random(n);return H[i,0]*(1-u[:,None])+H[i,1]*(u*(1-v))[:,None]+H[i,2]*(u*v)[:,None]
def stats(e):return {'p95':float(np.percentile(e,95)),'median':float(np.median(e)),'max':float(max(e)),'within0p1':float(np.mean(e<=.1))}
test_inner=sample(inner_source,12000,17);test_blend=sample(blend_source,12000,18)
inferred=json.load(open('wall-deck-radius-recipe.json'))['radius'];rows=[]
for radi in [inferred,inferred*1.015]:
 def floorF(v):
  C=offset_parent(aa,v,thick+radi);d,_,_=deck_nearest(C);return d-radi
 lo=np.full(len(aa),.03);hi=vv.copy();fl=floorF(lo);fh=floorF(hi);ok=fl*fh<=0
 for _ in range(30):
  m=(lo+hi)/2;fm=floorF(m);w=fl*fm<=0;hi=np.where(w,m,hi);lo=np.where(w,lo,m);fl=np.where(w,fl,fm)
 vb=(lo+hi)/2;C=offset_parent(aa,vb,thick+radi);No=outward(aa,vb);d,Ft,Ndeck=deck_nearest(C)
 E=No;F=-Ndeck-E*((-Ndeck*E).sum(1))[:,None];F/=np.maximum(np.linalg.norm(F,axis=1),1e-12)[:,None]
 angle=np.arccos(np.clip((-Ndeck*E).sum(1),-1,1));floor=C-radi*Ndeck
 rings=[upper]
 for u in np.linspace(0,1,25)[1:]:
  v=vv+(vb-vv)*u;P=offset_parent(aa,v,thick);rings.append(P)
 for u in np.linspace(0,1,13)[1:]:rings.append(C+radi*(np.cos(angle*u)[:,None]*E+np.sin(angle*u)[:,None]*F))
 P=np.array(rings).transpose(1,0,2).reshape(-1,3);n=len(rings);faces=[]
 for i in range(len(aa)):
  j=(i+1)%len(aa)
  for k in range(n-1):
   p=i*n+k;q=j*n+k;faces.extend([(p,q,q+1),(p,q+1,p+1)])
 faces=np.array(faces);recon=bvh(P[faces])
 fi=stats(np.array([recon.find_nearest(Vector(p))[3] for p in test_inner]));fb=stats(np.array([recon.find_nearest(Vector(p))[3] for p in test_blend]));f=stats(np.array([target.find_nearest(Vector(p))[3] for p in np.r_[P,P[faces].mean(1)]]))
 rec={'radius':radi,'brackets':int(sum(ok)),'topMismatch':stats(toperr),'forward':f,'reverseInner':fi,'reverseBlend':fb,'triangles':len(faces)}
 print(rec,flush=True);rows.append(rec)
 Path('inner-shell-predicted-cap-'+str(len(rows))+'.json').write_text(json.dumps({'vertices':P.tolist(),'faces':faces.tolist(),'ringSize':n,'floorAttachment':floor.tolist(),'upperAttachment':upper.tolist(),'radius':radi,'validation':rec},separators=(',',':')))
Path('inner-shell-predicted-cap-sweep.json').write_text(json.dumps(rows,indent=2))
