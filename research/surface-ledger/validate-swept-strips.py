"""Evaluate independent source-free swept-spline candidates from the Go detector."""
import numpy as np,json,gzip,sys,math,time
from mathutils import Vector
from mathutils.bvhtree import BVHTree
src,report,sweeps,out=sys.argv[sys.argv.index('--')+1:]
dt=np.dtype([('normal','<f4',(3,)),('vert','<f4',(3,3)),('attr','<u2')])
T=np.frombuffer(open(src,'rb').read(),dtype=dt,offset=84)['vert'].astype(float);rid=np.asarray(json.load(gzip.open(report))['faceRegion'])
N=np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]);area=np.linalg.norm(N,axis=1)*.5;N/=np.maximum(2*area[:,None],1e-20)
script=open('reconstruct.py').read();exec(script[script.index('def bvh('):script.index('recipes=[]')]);exec(script[script.index('def unit('):script.index('def frame(')])
data=json.load(open(sweeps));rows=[];accepted=[]
for i,o in enumerate(data):
 r=o['Recipe'];reg=r['Region'];P=np.asarray(o['Mesh']['position']);F=np.asarray(o['Mesh']['faces'])
 ids=np.flatnonzero((rid==reg)&(area>1e-10));v,ind=np.unique(T[ids].reshape(-1,3),axis=0,return_inverse=True);source=bvh(v,ind.reshape(-1,3))
 rev=validate(P[F],source)
 # The fit's tolerance is relative to actual radius, not units; .05mm cap is
 # solely Benchy's chosen ledger target. Preserve unresolved cases.
 p95_gate=min(.05,.08*r['Radius'])
 good=rev['coverage_100']>=.99 and rev['p95']<=p95_gate and rev['normal_10']>=.95
 row={'id':i,'region':reg,'support':r['Support'],'chain':r['Chain'],'run':r['Run'],'radius':r['Radius'],'triangles':len(F),'knots':len(r['Knots']),'holdout_section_relative_p95':r['SectionDeviationP95Relative'],'reverse':rev,'gate':p95_gate,'accepted':bool(good)}
 if good:
  # Check actual contributed source region sample mask.
  if rev['oriented_normal']<0:F=F[:,[0,2,1]]
  target=bvh(P,F);q=np.einsum('kj,ijl->ikl',BARY,T[ids]).reshape(-1,3);ns=np.repeat(N[ids],4,axis=0)
  lo=P.min(0)-.1;hi=P.max(0)+.1
  inside=np.all((q>=lo)&(q<=hi),axis=1);goodmask=np.zeros(len(q),bool)
  for j in np.flatnonzero(inside):
   hit,n,_,dist=target.find_nearest(Vector(q[j]))
   if hit is not None and dist<=.1 and abs(n.dot(Vector(ns[j])))>=math.cos(math.radians(10)):
    goodmask[j]=True
  fractions=goodmask.reshape(-1,4).mean(1);credit=float(area[ids]@fractions);row['source_coverage_mm2']=credit
  accepted.append({'id':i,'recipe':r,'position':P.tolist(),'faces':F.tolist(),'coverage':{str(int(a)):float(b) for a,b in zip(ids,fractions) if b>0}})
 print(reg,i,'radius',round(r['Radius'],4),'reverse',round(rev['p95'],5),'normal',round(rev['normal_10'],3),'accepted',bool(good),flush=True)
 rows.append(row)
json.dump(rows,open(out,'w'),indent=2);json.dump(accepted,open(out.replace('.json','-accepted.json'),'w'),separators=(',',':'))
print('accepted',len(accepted),'of',len(rows),'triangles',sum(len(a['faces']) for a in accepted),'gross area (not unique)',sum(r.get('source_coverage_mm2',0) for r in rows))
