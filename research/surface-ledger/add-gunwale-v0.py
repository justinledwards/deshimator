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
allowed=[322,324,321,404,441,576,495,497,506,526,534,535,43,35,41]
ids=np.where(np.isin(rid,allowed)&(area>1e-10))[0]
v,inv=np.unique(T[ids].reshape(-1,3),axis=0,return_inverse=True);source=bvh(v,inv.reshape(-1,3));rev=validate(P[F],source);target=bvh(P,F)
print('gunwale target area',rev,flush=True)
if rev['coverage_100']<.99 or rev['p95']>.05 or rev['normal_10']<.95:
 print('FAILED reverse gate; no extra solved coverage',flush=True);raise SystemExit(1)
BARY=np.array([[1/3,1/3,1/3],[.6,.2,.2],[.2,.6,.2],[.2,.2,.6]])
rmap={r['feature_id']:r for r in L['rows']};add=0;partial=[]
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
 if credit>0:
  row.update(solved_area_mm2=credit,solved_area_pct=100*credit/L['source_area_mm2'],recipe_generated=True,status='partial_validated_ruled_sweep',partial_recipe_id='gunwale-side-strip-shared',partial_coverage_pct=100*credit/row['source_area_mm2'],partial_forward_p95_mm=float(np.percentile(errors,95)),partial_reverse_p95_mm=rev['p95'],partial_reverse_coverage_100_pct=rev['coverage_100']*100,partial_reverse_normal_10_pct=rev['normal_10']*100)
  partial.append((region,credit,row['partial_coverage_pct']));print(region,round(credit,3),round(row['partial_coverage_pct'],2),flush=True)
L['additional_shared_recipes']=[{'id':'gunwale-side-strip-shared','triangles':len(F),'recipe_bytes':3788,'area':rev['area'],'reverse':rev}]
json.dump(L,open(out,'w'),sort_keys=True,separators=(',',':'))
print('added area',add,'total solved',sum(r['solved_area_pct'] for r in L['rows']),'extra regions',len(partial))
