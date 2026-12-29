"""Compare the actual rear inner cap and shared tangent in measured core,
separate from still-unresolved curved corner transition."""
import json,numpy as np,os
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]),offset=84)['v'].astype(float)
def tree(P,F):return BVHTree.FromPolygons([Vector(p)for p in P],F.tolist(),all_triangles=True)
P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);S=tree(P,I.reshape(-1,3));out={}
for label,file in [('before','closed-cap-global-guide-rear-floor-only.json'),('after','closed-cap-global-guide.json')]:
 D=json.load(open(file));B=np.array(D['vertices']).reshape(-1,D['ringSize'],3);G=B[:,-1];p=B[(G[:,0]<-24)&(abs(G[:,1])<=8.35)&(abs(G[:,1])>=1.9),17:,:].reshape(-1,3);e=np.array([S.find_nearest(Vector(v))[3]for v in p]);out[label]={'coreP95':float(np.percentile(e,95)),'max':float(e.max()),'count':len(e)};print(label,out[label],flush=True)
Path('rear-inner-lip-validation.json').write_text(json.dumps(out,indent=2))
