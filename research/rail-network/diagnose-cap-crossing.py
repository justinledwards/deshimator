import json,numpy as np
from mathutils import Vector
from mathutils.bvhtree import BVHTree
D=json.load(open('hull-with-cap-candidate.json'));P=np.array(D['vertices']);F=np.array(D['faces']);B=BVHTree.FromPolygons([Vector(p) for p in P],F.tolist(),all_triangles=True)
over=B.overlap(B);a=[]
for i,j in over:
 if i>=j or set(F[i])&set(F[j]):continue
 p=P[F[i]].mean(0);q=P[F[j]].mean(0);a.append((i,j,p.tolist(),q.tolist()))
print('nonadjacent overlap candidates',len(a))
for r in a[:35]:print(r)
