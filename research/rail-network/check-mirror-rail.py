import json,numpy as np
from mathutils import Vector
from mathutils.bvhtree import BVHTree
D=json.load(open('closed-rail-angular-mesh.json'));P=np.array(D['vertices']);F=np.array(D['faces']);tree=BVHTree.FromPolygons([Vector(v) for v in P],F.tolist(),all_triangles=True);Q=P.copy();Q[:,1]*=-1;e=np.array([tree.find_nearest(Vector(p))[3] for p in Q]);print('mirror p95',np.percentile(e,95),'max',max(e))
