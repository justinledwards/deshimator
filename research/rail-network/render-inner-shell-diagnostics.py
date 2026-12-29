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
render([(floor,gold),(inner,green),(blend,cyan),(cap,gray)],'inner-source-isolated')
render([(Fwall,green),(Fblend,cyan),(cap2,gray)],'inner-candidate-isolated')
render([(native,gold)],'native-deck-support',view=(.85,-1.4,.9),center=(0,0,10),width=70,height=44,W=1400,H=880)
# An independent transverse section through broad wall near mid hull, use
# frame recovered by detector. Source opening/deck source only.
long=np.array(D['longitudinal']);up=np.array(D['up']);cross=np.array(D['cross'])
x0= D['planes'][0]['xMedian'];# automatically select center of rear deck
def cut(Q):
 d=Q@long-x0;m=(d.min(1)<0)&(d.max(1)>0);Q=Q[m];d=d[m];N=np.zeros((len(Q),2,3));cnt=np.zeros(len(Q),int)
 for j in range(3):
  a,b=Q[:,j],Q[:,(j+1)%3];da,db=d[:,j],d[:,(j+1)%3];ii=np.flatnonzero((da<0)!=(db<0));u=-da[ii]/(db[ii]-da[ii]);N[ii,cnt[ii]]=a[ii]+u[:,None]*(b[ii]-a[ii]);cnt[ii]+=1
 N=N[cnt==2]
 return np.stack([N@cross,N@up],axis=-1).tolist()
out={'sectionStation':float(x0),'thickness':g['thickness'],'source':{'outer':cut(outer),'inner':cut(inner),'floorBlend':cut(blend),'deck':cut(floor),'cap':cut(cap)},'candidate':{'inner':cut(Fwall),'floorBlend':cut(Fblend),'cap':cut(cap2),'deckSupport':cut(native)}}
Path('inner-shell-section.json').write_text(json.dumps(out,separators=(',',':')))
