# Cross-section perpendicular to a fitted *upper cap boundary*, not x slices.
import bpy,sys,numpy as np,json,math
from mathutils import Vector
from mathutils.bvhtree import BVHTree
src,fit,out=sys.argv[sys.argv.index('--')+1:]
d=json.load(open(fit));K=np.array(d['top']['knots']);C=np.array(d['top']['coeff'])
s=open('mesh-cap.py').read();exec(s[s.index('def basis('):s.index('def profile(')])
def upper(x):
 v=basis(np.array([x]),K)[0]@C
 return np.array([x,v[1],v[2]])
bpy.ops.wm.read_factory_settings(use_empty=True);bpy.ops.wm.stl_import(filepath=src);o=bpy.context.object
tree=BVHTree.FromPolygons([v.co for v in o.data.vertices],[tuple(f.vertices) for f in o.data.polygons],all_triangles=True)
rows=[]
for x in np.r_[np.arange(-25,4.01,1),np.arange(4.1,11.91,.1),np.arange(12,27.01,1)]:
 c=upper(x);t=upper(x+.001)-upper(x-.001);t/=np.linalg.norm(t)
 down=np.array([0,0,-1.]);down-=t*np.dot(t,down);down/=np.linalg.norm(down);outward=np.cross(t,down);outward/=np.linalg.norm(outward)
 vs=np.arange(0,2.05,.005);us=[]
 for v in vs:
  origin=c+v*down+outward*15;hit,_,_,_=tree.ray_cast(Vector(origin),Vector(-outward),20)
  if hit is None:us.append(float('nan'));continue
  us.append(np.dot(np.array(hit)-c,outward))
 us=np.array(us)
 # Look for longest measured straight wall run between top and lower
 # roundovers. Candidate interval restricted to cap neighborhood.
 best=None
 for st in range(8,min(100,len(vs)-1)):
  if not np.isfinite(us[st]) or abs(us[st])>.65:continue
  for en in range(min(len(vs)-1,365),st+80,-1):
   if best and vs[en]-vs[st]<=best[0]:break
   q=us[st:en+1]
   if not np.all(np.isfinite(q)) or abs(us[en])>.65:continue
   slope=(us[en]-us[st])/(vs[en]-vs[st])
   if abs(slope)>.40:continue
   residual=np.abs(q-(us[st]+slope*(vs[st:en+1]-vs[st])))
   if residual.max()>.004:continue
   best=(vs[en]-vs[st],st,en,slope,float(residual.max()))
   break
 if best:
  span,a,b,slope,e=best;length=math.hypot(vs[b]-vs[a],us[b]-us[a])
  rows.append({'x':float(x),'length':length,'upper':float(vs[a]),'lower':float(vs[b]),'normalError':e})
  if round(x,1) in [0,4,5,6,7,8,9,9.4,9.7,10,10.2,10.5,11,12,15,20,24]:print(round(x,2),round(length,4),round(vs[a],3),round(vs[b],3),round(slope,3),flush=True)
for label,lo,hi in [('rear',-25,3.1),('S ramp',5.5,9.1),('upper bend',9.1,11),('bow',11,27.1)]:
 a=[r['length'] for r in rows if lo<=r['x']<hi]
 if a:print(label,len(a),np.round(np.percentile(a,[5,50,95]),4),flush=True)
json.dump(rows,open(out,'w'))
