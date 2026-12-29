"""Signed normal and tangential distance map on the original source
surface, using exact nearest points on the current regenerated components.
Positive means the regenerated surface lies outward of the source normal;
negative means inward. Tangential predominance is marked separately.
This is still a component comparison, not a validated closed solid."""
import os,json,numpy as np,math
from mathutils import Vector
from mathutils.bvhtree import BVHTree
from pathlib import Path
files=['construction-replay-current/engrave-10.json','hull-ultra-corrected-stern-cap.json','native-projected-sockets/58-sleeve.json','regenerated-deck-surface.json','projected-hawse-passages.json','pocket-below-deck-surface.json','socket-below-sleeve-surface.json','inner-shell-hawse-trimmed.json']
def tree(P,F):return BVHTree.FromPolygons([Vector(p)for p in P],F,all_triangles=True)
parts=[]
for file in files:
 D=json.load(open(file));parts.append(tree(D['vertices'],D['faces']))
dt=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);source=tree(P,I.reshape(-1,3).tolist());W=1500;H=1010
# Distances are magnitude coded by intensity and saturation, direction by
# hue. Neutral accurate green; amber to scarlet = outward; cyan to cobalt
# = inward; lilac to violet = predominantly tangent. No per-view scaling.
neutral=np.array([38,154,118]);outwarm=np.array([255,190,66]);outstrong=np.array([255,35,32]);incool=np.array([80,209,255]);instrong=np.array([40,63,255]);lat=np.array([210,140,243]);latstrong=np.array([189,28,255]);
def color(e,sd):
 if e<=.01:return neutral
 strength=min(1,max(0,math.log10(e/.01)/math.log10(50)))
 if abs(sd)<.4*e:a,b=lat,latstrong
 elif sd>0:a,b=outwarm,outstrong
 else:a,b=incool,instrong
 # Smoothly vary magnitude as a log scale while keeping direction visible.
 return (1-strength)*a+strength*b
for direction,name in [((1.2,-1.6,.8),'front'),((-1.1,-1.6,1.35),'rear-high')]:
 d=Vector(direction).normalized();right=Vector((0,0,1)).cross(d).normalized();up=d.cross(right).normalized();center=Vector((0,0,22));org=center+d*130;Vs=T.reshape(-1,3);x=Vs@np.array(right);y=Vs@np.array(up);cx=(x.min()+x.max())/2;cy=(y.min()+y.max())/2;scale=min((W-100)/(x.max()-x.min()),(H-100)/(y.max()-y.min()));ox=org+right*(cx-center.dot(right))+up*(cy-center.dot(up));img=np.zeros((H,W,3),np.uint8);img[:]=[12,18,25];light=(d*.75+up*.5-right*.3).normalized();counts=[0]*4
 for j in range(H):
  row=ox+up*((H/2-j-.5)/scale)
  for i in range(W):
   p,n,k,z=source.ray_cast(row+right*((i+.5-W/2)/scale),-d,260)
   if p is None:continue
   nearest=min((q.find_nearest(p)for q in parts),key=lambda r:r[3]);q=nearest[0];err=nearest[3];sd=(q-p).dot(n);c=color(err,sd);shade=.60+.4*abs(n.dot(light));img[j,i]=np.minimum(255,c*shade).astype(np.uint8);counts[0 if err<=.01 else 1 if abs(sd)<.4*err else 2 if sd>0 else 3]+=1
 with open('signed-audit-'+name+'.ppm','wb')as f:f.write(f'P6\n{W} {H}\n255\n'.encode());f.write(img.tobytes())
 print(name,'pixel classes',counts,flush=True)
