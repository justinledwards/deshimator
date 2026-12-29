import os,json,gzip,numpy as np
from mathutils import Vector
from mathutils.bvhtree import BVHTree
from pathlib import Path
D=json.load(open('auto-projected-operations.json'));rec=next(r for r in json.load(open('native-projected-enclosures/manifest.json')) if r['valid']);op=rec['operation'];c=next(q for q in D['Cavities'] if q['Valid'] and q['CeilingPlane']==op['CeilingPlane'])
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
M=json.load(open('native-projected-cabin/'+rec['key']+'.json'));P=np.array(M['vertices']);F=np.array(M['faces']);lo,hi=P.min(0),P.max(0)
outer=set(i for g in op['OuterPlaneGroups'] for i in g);outer.update(f['Region'] for f in op['Rounds']);inner=set(c['UpperWalls']+c['LowerWalls']+[c['StepPlane']]);linked=outer|inner;hole=set()
for w in D['Cuts']:
 if w['Accepted'] and 'through_cut' in w['Kind'] and (w['Plane'] in linked or w['StopPlane'] in linked):hole.update(w['Walls'])
for w in D['OpenCuts']:
 if w['Valid'] and (w['Plane'] in linked or w['OppositePlane'] in linked):hole.update(w['Legs']+[w['Arch']['Region']])
outer=T[np.isin(rid,list(outer))];inner=T[np.isin(rid,list(inner))];hole=T[np.isin(rid,list(hole))];trim=T[np.isin(rid,[t['Plane'] for t in D['Trims']])];whe=T[np.isin(rid,[j for q in D['Revolved'] if len(q['CylinderRegions'])==3 for j in q['CylinderRegions']+q['PlaneRegions']])]
def bvh(Q):
 P,I=np.unique(Q.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(p) for p in P],I.reshape(-1,3).tolist(),all_triangles=True)
def render(groups,name):
 trees=[(bvh(Q),np.array(col)) for Q,col in groups];d=Vector((1,-1,.8)).normalized();right=Vector((0,0,1)).cross(d).normalized();up=d.cross(right).normalized();org=Vector((lo+hi)/2)+d*65;light=(d*.75+up*.7-right*.4).normalized();W=950;H=850;arr=np.empty((H,W,3),np.uint8);arr[:]=[15,22,31]
 for j in range(H):
  y=(.5-(j+.5)/H)*45
  for i in range(W):
   x=((i+.5)/W-.5)*45;o=org+right*x+up*y;dist=140;col=None
   for tree,c in trees:
    p,n,k,s=tree.ray_cast(o,-d,dist)
    if p is not None and s<dist:
     dist=s
     if n.dot(d)<0:n=-n
     col=c*(.35+.65*max(0,n.dot(light)))
   if col is not None:arr[j,i]=np.minimum(255,col).astype(np.uint8)
 with open(name+'.ppm','wb') as f:f.write(f'P6\n{W} {H}\n255\n'.encode());f.write(arr.tobytes())
gold=(221,190,134);green=(123,211,168);pink=(225,130,170)
render([(outer,gold),(inner,green),(hole,pink),(trim,gold),(whe,gold)],'cabin-trim-source')
render([(P[F],gold)],'cabin-trim-native')
