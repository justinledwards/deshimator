import os,json,gzip,numpy as np
from mathutils import Vector
from mathutils.bvhtree import BVHTree
from pathlib import Path
D=json.load(open('auto-projected-operations.json'));rec=next(r for r in json.load(open('native-projected-raised/manifest.json')) if r['valid']);op=rec['operation'];cut=next(c for c in D['Cuts'] if c['Accepted'] and c['Plane']==op['TopPlane'] and c['StopPlane']==op['HoleStopPlane'])
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
raw=json.load(open('native-projected-raised/'+rec['key']+'.json'));P=np.array(raw['vertices']);F=np.array(raw['faces']);lo,hi=P.min(0),P.max(0)
ids=set(op['TopWalls']+op['LowerWalls']+[op['TopPlane']]+[r['Region'] for r in op['TopRounds']+op['LowerRounds']])
outer=T[np.isin(rid,list(ids))];m=np.all((outer.mean(1)>=lo-.005)&(outer.mean(1)<=hi+.005),axis=1);outer=outer[m]
inner=T[np.isin(rid,cut['Walls']+[cut['StopPlane']])]
def read(name):
 d=json.load(open(name));return np.array(d['vertices'])[np.array(d['faces'])]
preview=read('native-projected-raised/'+rec['preview']+'.json');cutter=read('native-projected-cuts/'+str(min(cut['Plane'],cut['StopPlane']))+'-'+str(max(cut['Plane'],cut['StopPlane']))+'.json')
def bvh(Q):
 P,I=np.unique(Q.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(p) for p in P],I.reshape(-1,3).tolist(),all_triangles=True)
def render(groups,name):
 trees=[(bvh(Q),np.array(col)) for Q,col in groups];d=Vector((-1,-1,1.8)).normalized();right=Vector((0,0,1)).cross(d).normalized();up=d.cross(right).normalized();org=Vector((lo+hi)/2)+d*65;light=(d*.75+up*.7-right*.4).normalized();W=950;H=850;arr=np.empty((H,W,3),np.uint8);arr[:]=[15,22,31]
 for j in range(H):
  y=(.5-(j+.5)/H)*19
  for i in range(W):
   x=((i+.5)/W-.5)*21;o=org+right*x+up*y;dist=140;col=None
   for tree,c in trees:
    p,n,k,s=tree.ray_cast(o,-d,dist)
    if p is not None and s<dist:
     dist=s
     if n.dot(d)<0:n=-n
     col=c*(.35+.65*max(0,n.dot(light)))
   if col is not None:arr[j,i]=np.minimum(255,col).astype(np.uint8)
 with open(name+'.ppm','wb') as f:f.write(f'P6\n{W} {H}\n255\n'.encode());f.write(arr.tobytes())
gold=(221,190,134);green=(123,211,168);pink=(225,130,170)
render([(outer,gold),(inner,green)],'holder-source')
render([(preview,gold)],'holder-native')
render([(cutter,pink)],'holder-cutter')
