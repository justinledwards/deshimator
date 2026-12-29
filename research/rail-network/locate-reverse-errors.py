import os,json,gzip,numpy as np
from collections import defaultdict
from mathutils import Vector
from mathutils.bvhtree import BVHTree
D=json.load(gzip.open(os.environ['BENCHY_REPORT']));rid=np.array(D['faceRegion']);R={r['id']:r for r in D['regions']};dt=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);S=BVHTree.FromPolygons([Vector(p)for p in P],I.reshape(-1,3).tolist(),all_triangles=True);M=json.load(open('whole-benchy-closed-candidate.json'));V=np.array(M['vertices']);F=np.array(M['faces']);A=V[F];P=A.mean(1);w=np.linalg.norm(np.cross(A[:,1]-A[:,0],A[:,2]-A[:,0]),axis=1)/2;out=defaultdict(lambda:[0.,0.,0,[]]);
for p,a in zip(P,w):
 q,n,i,e=S.find_nearest(Vector(p));
 if e<=.1:continue
 # region plus position height bands distinguishes missing exterior from
 # unexpected interior floor/ceiling surfaces.
 k=(int(rid[i]),int(p[2]//2)*2);v=out[k];v[0]+=a;v[1]+=a*e;v[2]+=1;v[3].append(p.tolist())
rows=[]
for k,(a,e,n,l)in out.items():
 P=np.array(l);rows.append({'nearestRegion':k[0],'zBand':k[1],'area':float(a),'meanError':float(e/a),'triangles':n,'center':P.mean(0).tolist(),'min':P.min(0).tolist(),'max':P.max(0).tolist()})
rows.sort(key=lambda q:-q['area']);print(rows[:20],flush=True);json.dump(rows,open('whole-benchy-reverse-error-locations.json','w'),indent=2)
