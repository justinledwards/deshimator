"""Conservative reuse of existing coverage map with exact four-point sampling.
Admit only an actually replayed loft whose reverse attribution passes.
Multiple overlapping partial recipes use max(old,new) per face, avoiding double count."""
import numpy as np,math,struct,gzip,json,sys,time
from mathutils import Vector
from mathutils.bvhtree import BVHTree
src,report,ledger,oldcoverage,mesh,recipe,out=sys.argv[sys.argv.index('--')+1:]
dt=np.dtype([('normal','<f4',(3,)),('vert','<f4',(3,3)),('attr','<u2')])
T=np.frombuffer(open(src,'rb').read(),dtype=dt,offset=84)['vert'].astype(float)
rid=np.asarray(json.load(gzip.open(report))['faceRegion'],int);L=json.load(open(ledger))
old={int(k):v for k,v in json.load(open(oldcoverage)).items()};coverage=old.copy()
M=json.load(open(mesh));P=np.asarray(M['position']);F=np.asarray(M['faces'])
N=np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]);area=np.linalg.norm(N,axis=1)*.5;N/=np.maximum(2*area[:,None],1e-20)
script=open('reconstruct.py').read();exec(script[script.index('def bvh('):script.index('recipes=[]')]);exec(script[script.index('def unit('):script.index('def frame(')])
valid=np.flatnonzero((rid>=0)&(area>1e-10));v,inv=np.unique(T[valid].reshape(-1,3),axis=0,return_inverse=True);global_source=bvh(v,inv.reshape(-1,3))
target=bvh(P,F);faces=P[F]
nn=np.cross(faces[:,1]-faces[:,0],faces[:,2]-faces[:,0]);weights=np.linalg.norm(nn,axis=1)*.5;nn=unit(nn)
attribution={}
for tri,n,w in zip(faces,nn,weights):
 for q in BARY@tri:
  hit,normal,idx,dist=global_source.find_nearest(Vector(q))
  if hit is not None and dist<=.1 and abs(normal.dot(Vector(n)))>=math.cos(math.radians(10)):
   label=int(rid[valid[idx]]);attribution[label]=attribution.get(label,0)+float(w)/4
allowed=[k for k,v in sorted(attribution.items()) if v>.005]
ids=np.flatnonzero(np.isin(rid,allowed)&(area>1e-10));v,inv=np.unique(T[ids].reshape(-1,3),axis=0,return_inverse=True);source=bvh(v,inv.reshape(-1,3))
rev=validate(faces,source);print('REVERSE GATE',rev,'attributed regions',len(allowed),flush=True)
if rev['coverage_100']<.99 or rev['p95']>.05 or rev['normal_10']<.95:
 print('FAILED GATE no credit',flush=True);raise SystemExit(1)
rmap={r['feature_id']:r for r in L['rows']};added=0;regions=0
for region in allowed:
 row=rmap[region]
 if row['validated']:continue
 i=ids[rid[ids]==region];q=np.einsum('kj,ijl->ikl',BARY,T[i]).reshape(-1,3);ns=np.repeat(N[i],4,axis=0)
 inside=(q[:,0]>=P[:,0].min()-.001)&(q[:,0]<=P[:,0].max()+.001)
 success=np.zeros(len(q),bool);errors=[]
 for j in np.flatnonzero(inside):
  hit,n,_,dist=target.find_nearest(Vector(q[j]))
  if hit is not None and dist<=.1 and abs(n.dot(Vector(ns[j])))>=math.cos(math.radians(10)):
   success[j]=True;errors.append(dist)
 credit=0.
 for face,fraction in zip(i,success.reshape(-1,4).mean(1)):
  previous=old.get(int(face),0.)
  if fraction>previous:coverage[int(face)]=float(fraction);credit+=float(area[face]*(fraction-previous))
 if credit>0:
  old_credit=row['solved_area_mm2'];new=old_credit+credit
  old_id=row.get('partial_recipe_id')
  combined=[old_id,'inner-wall-quadratic-loft-shared'] if old_id else ['inner-wall-quadratic-loft-shared']
  row.update(solved_area_mm2=new,solved_area_pct=100*new/L['source_area_mm2'],recipe_generated=True,status='partial_validated_ruled_sweep',partial_recipe_id='inner-wall-quadratic-loft-shared',partial_recipe_ids=combined,partial_coverage_pct=100*new/row['source_area_mm2'],partial_forward_p95_mm=float(np.percentile(errors,95)),partial_reverse_p95_mm=rev['p95'],partial_reverse_coverage_100_pct=100*rev['coverage_100'],partial_reverse_normal_10_pct=100*rev['normal_10'])
  print('region',region,'added',round(credit,3),'cumulative',round(new,3),flush=True);added+=credit;regions+=1
# Both halves encoded by shared recipe, with exact deterministic adaptive tessellation tolerance.
blob=gzip.compress(open(recipe,'rb').read(),compresslevel=9,mtime=0)
L['additional_shared_recipes'].append({'id':'inner-wall-quadratic-loft-shared','triangles':len(F),'recipe_bytes':len(blob),'area':rev['area'],'reverse':rev})
json.dump(L,open(out,'w'),sort_keys=True,separators=(',',':'))
json.dump(coverage,open(out.replace('-ledger.json','-face-coverage.json'),'w'),separators=(',',':'))
print('ADDED area mm2',added,'total solved percent',sum(r['solved_area_pct'] for r in L['rows']),'regions',regions,'recipe bytes',len(blob),flush=True)
