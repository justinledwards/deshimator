import numpy as np,gzip,json,sys,struct,os,time,math
from mathutils import Vector
from mathutils.bvhtree import BVHTree
sys.path.insert(0,os.path.dirname(__file__))
import importlib
gen=importlib.import_module('adaptive-loft')
src,classifier,recipefile,outdir=sys.argv[sys.argv.index('--')+1:]
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')])
raw=np.frombuffer(open(src,'rb').read(),dtype=dt,offset=84)['v'].astype(float)
d=json.load(gzip.open(classifier));rid=np.asarray(d['faceRegion'])
R=json.load(open(recipefile))['guide_recipe'];x0,x1=R['x'][0],R['x'][-1]
def parts(T):
 N=np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]);A=np.linalg.norm(N,axis=1)/2;w=A>1e-10
 return T[w],A[w],N[w]/(2*A[w,None])
def bvh(T):
 V,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(p) for p in V],I.reshape(-1,3).tolist(),all_triangles=True)
def samples(T,A,N,seed,n):
 rng=np.random.default_rng(seed);i=rng.choice(len(T),n,p=A/A.sum());u=np.sqrt(rng.random(n));v=rng.random(n)
 return T[i,0]*(1-u[:,None])+T[i,1]*(u*(1-v))[:,None]+T[i,2]*(u*v)[:,None],N[i]
def score(p,n,bv):
 out=[bv.find_nearest(Vector(q)) for q in p]
 e=np.asarray([v[3] for v in out]);rn=np.array([v[1] for v in out]);c=np.abs(np.sum(n*rn,axis=1))
 return {'n':len(e),'p95':float(np.percentile(e,95)),'mean':float(e.mean()),'max':float(e.max()),'within_0p1':float(np.mean(e<=.1)),'normal10':float(np.mean(c>=math.cos(math.radians(10))))}
T,A,N=parts(raw[rid==576]);hull=bvh(T)
# Adjacent surface source comparison records only diagnostic context; strict
# own-region reverse prevents a nearby unrelated feature hiding a bad fit.
full=bvh(parts(raw)[0])
sp,sn=samples(T,A,N,119,36000);m=(sp[:,0]>=x0)&(sp[:,0]<=x1);sp,sn=sp[m],sn[m]
rows=[]
os.makedirs(outdir,exist_ok=True)
for name,tol in [('adaptive-04',.04),('adaptive-02',.02),('adaptive-01',.01)]:
 t=time.perf_counter();o=gen.generate(R,tol);V=np.asarray(o['position']);F=np.asarray(o['faces']);T2,A2,N2=parts(V[F]);B=bvh(T2)
 p2,n2=samples(T2,A2,N2,221,24000)
 row={'name':name,'triangles':len(F),'verts':len(V),'area_mm2':float(A2.sum()),'source_area_est_mm2':float(A.sum()*m.mean()),'forward':score(sp,sn,B),'reverse_region':score(p2,n2,hull),'reverse_fullsource':score(p2,n2,full),'elapsed_ms':(time.perf_counter()-t)*1000}
 print(row,flush=True);rows.append(row)
 open(os.path.join(outdir,name+'-mesh.json'),'w').write(json.dumps(o,separators=(',',':')))
open(os.path.join(outdir,'recipe.json'),'w').write(json.dumps(R,separators=(',',':')))
open(os.path.join(outdir,'validation.json'),'w').write(json.dumps(rows,indent=2))
