import bpy,numpy as np,math,struct,gzip,json,sys,time
from mathutils import Vector
from mathutils.bvhtree import BVHTree
src,report,ledger,mesh,out=sys.argv[sys.argv.index('--')+1:]
raw=open(src,'rb').read();dt=np.dtype([('normal','<f4',(3,)),('vert','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(raw,dtype=dt,offset=84,count=struct.unpack_from('<I',raw,80)[0])['vert'].astype(float)
d=json.load(gzip.open(report));rid=np.array(d['faceRegion'],int);L=json.load(open(ledger));M=json.load(open(mesh))
N=np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]);area=np.linalg.norm(N,axis=1)*.5;N/=np.maximum(2*area[:,None],1e-20)
script=open('reconstruct.py').read();exec(script[script.index('def bvh('):script.index('recipes=[]')]);exec(script[script.index('def unit('):script.index('def frame(')])
p=np.array(M['position']);f=np.array(M['faces']);pp=p.copy();pp[:,1]*=-1
P=np.concatenate((p,pp));F=np.concatenate((f,f[:,[0,2,1]]+len(p)))
# Known gunwale-related region families only. Shared source IDs already solved
# by accepted primitives are excluded from additional coverage credit.
valid=np.flatnonzero((rid>=0)&(area>1e-10))
v,inv=np.unique(T[valid].reshape(-1,3),axis=0,return_inverse=True);global_source=bvh(v,inv.reshape(-1,3))
# Attribute the reconstructed sheet to actual source face IDs, rather than
# discarding unlabeled/classifier-split transitions. Require position + normals.
faces=P[F];nn=np.cross(faces[:,1]-faces[:,0],faces[:,2]-faces[:,0]);weights=np.linalg.norm(nn,axis=1)*.5;nn=unit(nn)
attribution={}
for tri,n,w in zip(faces,nn,weights):
 for q in BARY@tri:
  hit,normal,idx,dist=global_source.find_nearest(Vector(q))
  if hit is not None and dist<=.1 and abs(normal.dot(Vector(n)))>=math.cos(math.radians(10)):
   label=int(rid[valid[idx]]);attribution[label]=attribution.get(label,0)+float(w)/4
allowed=[k for k,v in sorted(attribution.items()) if v>.005]
ids=np.where(np.isin(rid,allowed)&(area>1e-10))[0]
v,inv=np.unique(T[ids].reshape(-1,3),axis=0,return_inverse=True);source=bvh(v,inv.reshape(-1,3));rev=validate(P[F],source)
if rev['oriented_normal']<0:F=F[:,[0,2,1]]
target=bvh(P,F)
print('attributed source regions',len(allowed),flush=True)
print('gunwale target area',rev,flush=True)
if rev['coverage_100']<.99 or rev['p95']>.05 or rev['normal_10']<.95:
 print('FAILED reverse gate; no extra solved coverage',flush=True);raise SystemExit(1)
BARY=np.array([[1/3,1/3,1/3],[.6,.2,.2],[.2,.6,.2],[.2,.2,.6]])
rmap={r['feature_id']:r for r in L['rows']};add=0;partial=[];facecoverage={}
for region in allowed:
 row=rmap[region]
 if row['validated']:continue
 i=ids[rid[ids]==region];q=np.einsum('kj,ijl->ikl',BARY,T[i]).reshape(-1,3);ns=np.repeat(N[i],4,axis=0);w=np.repeat(area[i]/4,4)
 # avoid unrelated far surface regions; actually compare local triangles
 good=(q[:,0]>=p[:,0].min()-.001)&(q[:,0]<=p[:,0].max()+.001)
 success=np.zeros(len(w),bool);errors=[]
 for j in np.flatnonzero(good):
  hit,n,_,dist=target.find_nearest(Vector(q[j]))
  if hit is not None and dist<=.1 and abs(n.dot(Vector(ns[j])))>=math.cos(math.radians(10)):
   success[j]=True;errors.append(dist)
 credit=float(w[success].sum());add+=credit
 for face,fraction in zip(i,success.reshape(-1,4).mean(1)):
  if fraction>0:facecoverage[int(face)]=float(fraction)
 if credit>0:
  row.update(solved_area_mm2=credit,solved_area_pct=100*credit/L['source_area_mm2'],recipe_generated=True,status='partial_validated_ruled_sweep',partial_recipe_id='gunwale-side-strip-shared',partial_coverage_pct=100*credit/row['source_area_mm2'],partial_forward_p95_mm=float(np.percentile(errors,95)),partial_reverse_p95_mm=rev['p95'],partial_reverse_coverage_100_pct=rev['coverage_100']*100,partial_reverse_normal_10_pct=rev['normal_10']*100)
  partial.append((region,credit,row['partial_coverage_pct']));print(region,round(credit,3),round(row['partial_coverage_pct'],2),flush=True)
L['additional_shared_recipes']=[{'id':'gunwale-side-strip-shared','triangles':len(F),'recipe_bytes':3776,'area':rev['area'],'reverse':rev}]
json.dump(L,open(out,'w'),sort_keys=True,separators=(',',':'))
json.dump(facecoverage,open(out.replace('-ledger.json','-face-coverage.json'),'w'),separators=(',',':'))
print('added area',add,'total solved',sum(r['solved_area_pct'] for r in L['rows']),'extra regions',len(partial))
