# Blender Python NumPy: exact distance to emitted polyline segments,
# not distance to samples. Input reference data independent of emitted paths.
import sys,json,numpy as np,math
d,refs,key,out=sys.argv[sys.argv.index('--')+1:]
d=json.load(open(d));r=json.load(open(refs))[key]
def segments(paths):
 return np.array([(a,b) for p in paths for a,b in zip(p['Points'],p['Points'][1:])],dtype=float)
def dist(pts,edges):
 if len(edges)==0:return np.full(len(pts),np.inf)
 out=[]
 for b in np.array_split(pts,max(1,math.ceil(len(pts)/96))):
  a,c=edges[:,0],edges[:,1];v=c-a
  t=np.clip(np.sum((b[:,None,:]-a)*v,axis=2)/np.maximum(np.sum(v*v,axis=1),1e-20),0,1)
  out.extend(np.sqrt(np.min(np.sum((b[:,None,:]-a-v*t[:,:,None])**2,axis=2),axis=1)))
 return np.array(out)
def sample_err(pts,seeds):
 if not seeds:return np.full(len(pts),np.inf)
 s=np.array([x['P'] for x in seeds]);return np.concatenate([np.sqrt(np.min(np.sum((b[:,None,:]-s)**2,axis=-1),axis=1)) for b in np.array_split(pts,max(1,math.ceil(len(pts)/96)))])
def compressed(paths,tol):
 out=[]
 for p in paths:
  pts=np.array(p['Points']);a,b=pts[0],pts[-1];v=b-a
  t=np.clip(((pts-a)@v)/max(np.dot(v,v),1e-20),0,1)
  error=np.linalg.norm(pts-(a+t[:,None]*v),axis=1).max()
  if error<=tol:out.append({'Points':[a.tolist(),b.tolist()],'Length':float(np.linalg.norm(v))})
  else:out.append(p)
 return out
s0=d['StraightPaths'];p0=d['PlanePaths'];straight=compressed(s0,.025);plane=compressed(p0,.025)
segs=segments(straight);pipes=segments(plane);res={}
print('straight: ',len(s0),'paths',sum(len(p['Points'])-1 for p in s0),'segments →',len(segs));print('planes:',len(p0),'paths',sum(len(p['Points'])-1 for p in p0),'segments →',len(pipes))
for name,points in r.items():
 v=np.array(points)
 a=sample_err(v,d['Seeds']['dyadic-ranked'])
 b=dist(v,segs);c=dist(v,pipes);e=np.minimum(b,c)
 row={}
 for k,arr in [('seeds',a),('straight',b),('plane',c),('both_paths',e),('seeds_plus_paths',np.minimum(a,e))]:
  row[k]=[float(np.mean(arr<=t)) for t in (.1,.25,.5,1)]
 res[name]=row
 print(name, {k:round(v[2]*100,1) for k,v in row.items()},flush=True)
json.dump({'straightPaths':straight,'planePaths':plane,'metrics':res},open(out,'w'))
