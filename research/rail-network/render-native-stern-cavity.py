import os,json,gzip,numpy as np,math
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
G=json.load(open('discovered-shell-operations.json'));g=G['shellCandidates'][0];deck=G['deckCandidates'][0];D=json.load(open('automatic-deck-recipe.json'));I=json.load(open('inner-shell-predicted-cap-2.json'));C=json.load(open('closed-cap-predicted-inner.json'));Ndeck=json.load(open('brepjs-auto-deck.json'))
outer=T[rid==g['outer']];inner=T[np.isin(rid,g['inner'])];blend=T[rid==deck['blend']];cap=T[np.isin(rid,[i for i in g['commonBlendCandidates'] if i!=deck['blend']])]
floorids=[j for p in D['planes'] for j in p['regions']]+[j for a in D['arcs'] for j in a['evidenceRegions']]
floor=T[np.isin(rid,floorids)]
def tris(d):return np.array(d['vertices'])[np.array(d['faces'])]
P=tris(I);n=I['ringSize'];F=P.reshape(-1,2,3,3);# pairs are row segments
# face list consists of 2 triangles per cell, each longitudinal strip:
Fwall=[];Fblend=[]
for i,cell in enumerate(F):
 (Fwall if i%(n-1)<24 else Fblend).extend(cell)
Fwall=np.array(Fwall);Fblend=np.array(Fblend);cap2=tris(C);native=tris(Ndeck)
def bvh(Q):
 V,J=np.unique(Q.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(p) for p in V],J.reshape(-1,3).tolist(),all_triangles=True)
def render(groups,name,view=(1.15,-1.25,1.6),center=(0,0,14),width=65,height=42,W=1500,H=970):
 trees=[(bvh(Q),np.array(col)) for Q,col in groups if len(Q)]
 d=Vector(view).normalized();right=Vector((0,0,1)).cross(d).normalized();up=d.cross(right).normalized();org=Vector(center)+d*140;light=(d*.8+up*.7-right*.5).normalized()
 arr=np.empty((H,W,3),np.uint8);arr[:]=[15,22,31]
 for j in range(H):
  yy=(.5-(j+.5)/H)*height
  for i in range(W):
   xx=((i+.5)/W-.5)*width;o=org+right*xx+up*yy;dist=400;col=None
   for tree,c in trees:
    p,n,k,s=tree.ray_cast(o,-d,dist)
    if p is not None and s<dist:
     dist=s
     if n.dot(d)<0:n=-n
     col=c*(.38+.62*max(0,n.dot(light)))
   if col is not None:arr[j,i]=np.minimum(255,col).astype(np.uint8)
 with open(name+'.ppm','wb') as f:f.write(f'P6\n{W} {H}\n255\n'.encode());f.write(arr.tobytes())

gold=(224,183,99);green=(114,209,163);cyan=(66,201,229);gray=(170,181,192)
V=json.load(open('brepjs-stern-deck-operations.json'));full=tris(V)
# Color the native CAD lower surface and all other faces according to
# location, not to the source; it really is one native closed solid.
N=np.cross(full[:,1]-full[:,0],full[:,2]-full[:,0]);N/=np.maximum(np.linalg.norm(N,axis=1),1e-12)[:,None]
mid=full.mean(1);floorMask=(abs(mid[:,2]-D['planes'][0]['intercept'])<.015)&(abs(N[:,2])>.95)
render([(full[~floorMask],green),(full[floorMask],gold)],'native-stern-cavity',view=(-1,-.85,1.5),center=(-23,0,8.5),width=25,height=25,W=1250,H=1250)
# Isolate original rear patch using geometric crop for this local test only.
groups=[]
for Q,col in [(inner,green),(blend,cyan),(floor,gold),(cap,gray)]:
 m=Q.mean(1)[:,0]<-15.5;groups.append((Q[m],col))
render(groups,'source-stern-cavity',view=(-1,-.85,1.5),center=(-23,0,8.5),width=25,height=25,W=1250,H=1250)
