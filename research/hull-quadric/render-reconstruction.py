# Actual triangle BVH renders (not image generation). No original triangles
# included in reconstruction view. Distinct surfaces colored by recipe family.
import sys,os,json,numpy as np,math
from mathutils import Vector
from mathutils.bvhtree import BVHTree
src,analytic,gunwale,hull,out=sys.argv[sys.argv.index('--')+1:]
os.makedirs(out,exist_ok=True)
dtype=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')])
T=np.frombuffer(open(src,'rb').read(),dtype=dtype,offset=84)['v'].astype('f8')
valid=np.linalg.norm(np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]),axis=1)>1e-12
V,idx=np.unique(T[valid].reshape(-1,3),axis=0,return_inverse=True);F=idx.reshape(-1,3)
source=BVHTree.FromPolygons([Vector(v) for v in V],F.tolist(),all_triangles=True)
p=[];f=[];tags=[]
def add(m,col,mirror=False):
 v=np.array(m['position']);a=np.array(m['faces'])
 if mirror:v[:,1]*=-1;a=a[:,[0,2,1]]
 f.extend((a+len(p)).tolist());p.extend(v.tolist());tags.extend([col]*len(a))
for part in json.load(open(analytic)):add(part,'analytic')
cap=json.load(open(gunwale));add(cap,'rail');add(cap,'rail',True)
add(json.load(open(hull)),'hull')
print('actual reconstruction faces',len(f),flush=True)
r=BVHTree.FromPolygons([Vector(v) for v in p],f,all_triangles=True)
palette={'hull':np.asarray([233,179,89]),'rail':np.asarray([213,143,89]),'analytic':np.asarray([166,190,200]),'original':np.asarray([180,190,200])}
def render(tree,direction,viewname,w,h,W,H,labels=None):
 d=Vector(direction).normalized();right=Vector((0,0,1)).cross(d).normalized();up=d.cross(right).normalized()
 center=Vector((-1,0,22));origin=center+d*160
 li=(-right*.5+up*.9+d*.65).normalized();li2=(right*.7+up*.18+d*.3).normalized()
 arr=np.empty((H,W,3),dtype=np.uint8);arr[:]=[19,28,37]
 for j in range(H):
  y=(.5-(j+.5)/H)*h
  for i in range(W):
   x=((i+.5)/W-.5)*w
   pos,n,k,_=tree.ray_cast(origin+right*x+up*y,-d,320)
   if pos is None:continue
   if n.dot(d)<0:n=-n
   tag=labels[k] if labels else 'original'
   # Real geometry gets a soft directional lighting cue and self-shadow.
   lit=1.
   if n.dot(li)>0:
    p2,_,_,dist=tree.ray_cast(pos+n*.012,li,120)
    if p2 is not None:lit=.58
   s=.40+.50*max(0,n.dot(li))*lit+.15*max(0,n.dot(li2))
   arr[j,i]=np.minimum(255,palette[tag]*s).astype(np.uint8)
 with open(os.path.join(out,viewname+'.ppm'),'wb') as g:
  g.write(f'P6\n{W} {H}\n255\n'.encode());g.write(arr.tobytes())
 print(viewname,flush=True)
for v,d in [('bow',(1,-1.35,.75)),('stern',(-1.1,-1.55,.8))]:
 render(source,d,v+'-original',77,55,1120,800)
 render(r,d,v+'-regenerated',77,55,1120,800,tags)
