"""Locate nonadjacent BVH overlap pairs; distinguish small-area
tessellation contacts from large intersections but do not assert BVH
overlap alone is a proof of a physical error."""
import json,numpy as np
from collections import Counter
from mathutils import Vector
from mathutils.bvhtree import BVHTree
for label,file in [('baseline','whole-benchy-closed-candidate-overlap-base.json'),('plaque','whole-benchy-closed-candidate-plaque-normal.json'),('both','whole-benchy-closed-candidate.json')]:
 C=json.load(open(file));P0=np.array(C['vertices']);F0=np.array(C['faces']);P,I=np.unique(P0,axis=0,return_inverse=True);F=I[F0];B=BVHTree.FromPolygons([Vector(p)for p in P],F.tolist(),all_triangles=True);A=P[F];ar=np.linalg.norm(np.cross(A[:,1]-A[:,0],A[:,2]-A[:,0]),axis=1)/2;ct=Counter();r=[]
 for a,b in B.overlap(B):
  if a>=b or set(F[a])&set(F[b]):continue
  q=(A[a].mean(0)+A[b].mean(0))/2;x,y,z=q
  region='plaque' if x< -26 and abs(y)<7.1 and 5<z<8.2 else 'side rail' if -25<x<5 and abs(y)>8 and 8<z<14 else 'other'
  ct[region]+=1;r.append(min(ar[a],ar[b]))
 print(label,dict(ct),'min-pair-area quantiles',np.percentile(r,[0,25,50,90,100]).tolist(),flush=True)
