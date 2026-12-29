"""Extend the already reconstructed outer bore ring along its axis to the
regenerated inner surface. The projected ring is shared by the bore wall;
inner surface trimming is a separate topology operation."""
import json,numpy as np,os,gzip
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
H=json.load(open('hawse-predicted-ring.json'));I=json.load(open('inner-shell-predicted-cap-1.json'));P=np.array(I['vertices']);F=np.array(I['faces']);B=BVHTree.FromPolygons([Vector(p)for p in P],F.tolist(),all_triangles=True);base=np.array(H['bore']);axis=np.array(H['boreAxis']);axis/=np.linalg.norm(axis);o=np.array(H['boreOrigin']);print('outer bore ring t',np.min((base-o)@axis),np.max((base-o)@axis),flush=True)
V=[];faces=[];rings=[]
for sign in [1,-1]:
 a=base.copy();a[:,1]*=sign;d=axis.copy();d[1]*=sign;inner=[];dist=[];chart=[];miss=0
 for p in a:
  # Axis sign from actual exterior direction: the hull center is inward.
  dir=-d if d[0]>0 else d
  h,no,i,t=B.ray_cast(Vector(p-dir*.002),Vector(dir),7.)
  if h is None:miss+=1;inner.append(p+dir*2.);dist.append(None)
  else:
   point=np.array(h);inner.append(point);dist.append(float(t-.002));ids=F[i];A=P[ids];v0=A[1]-A[0];v1=A[2]-A[0];v2=point-A[0];g00=v0@v0;g01=v0@v1;g11=v1@v1;g20=v2@v0;g21=v2@v1;den=g00*g11-g01*g01;w1=(g11*g20-g01*g21)/den;w2=(g00*g21-g01*g20)/den;w=np.array([1-w1-w2,w1,w2]);uv=np.c_[ids//I['ringSize'],ids%I['ringSize']].astype(float);count=len(P)//I['ringSize'];
   if np.ptp(uv[:,0])>count/2:uv[uv[:,0]<count/2,0]+=count
   chart.append((w@uv).tolist())
 print('side',sign,'missed',miss,'depth range',min(x for x in dist if x is not None),max(x for x in dist if x is not None),flush=True)
 if miss:continue
 b=np.array(inner);start=len(V);n=len(a);V.extend(a.tolist());V.extend(b.tolist())
 for i in range(n):
  j=(i+1)%n;f=[start+i,start+j,start+n+j];g=[start+i,start+n+j,start+n+i];faces.extend([f[::-1],g[::-1]]if sign<0 else [f,g])
 rings.append({'outer':a.tolist(),'inner':b.tolist(),'depthAlongAxis':dist,'innerChart':chart,'axis':d.tolist()})
Path('projected-hawse-passages.json').write_text(json.dumps({'vertices':V,'faces':faces,'rings':rings,'scope':'Direct extrusion of existing outer trim ring to regenerated inner wall; inner-wall opening not yet trimmed.'},separators=(',',':')))
# Validate actual cylindrical source regions independently.
if not V:raise RuntimeError('no projected rings')
mesh=BVHTree.FromPolygons([Vector(v)for v in V],faces,all_triangles=True);D=json.load(gzip.open(os.environ['BENCHY_REPORT']));rid=np.array(D['faceRegion']);dt=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rng=np.random.default_rng(88)
for id in [51,52]:
 Q=T[rid==id];Ar=np.linalg.norm(np.cross(Q[:,1]-Q[:,0],Q[:,2]-Q[:,0]),axis=1);i=rng.choice(len(Q),16000,p=Ar/Ar.sum());u=np.sqrt(rng.random(len(i)));v=rng.random(len(i));q=Q[i,0]*(1-u[:,None])+Q[i,1]*(u*(1-v))[:,None]+Q[i,2]*(u*v)[:,None];e=np.array([mesh.find_nearest(Vector(x))[3]for x in q]);print(id,'P95',np.percentile(e,95),'max',max(e),'within .1',np.mean(e<=.1),flush=True)
