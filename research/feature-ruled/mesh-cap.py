import sys,json,numpy as np,math,gzip,bpy,os
from mathutils import Vector
from mathutils.bvhtree import BVHTree
src,fit,out=sys.argv[sys.argv.index('--')+1:]
d=json.load(open(fit));K=np.array(d['cap']['knots']);C=np.array(d['cap']['coeff']).reshape(-1,7,4,2)
# Store only unique shared endpoints and curved segment handles. Straight
# generator handles are derived, and shared patches re-use exact boundaries.
anchors=np.concatenate([C[:,:,0,:],C[:,-1:,3,:]],axis=1)
curved=[0,2,4,5,6];handles=C[:,curved,1:3,:]
K=np.round(K,5);anchors=np.round(anchors,5);handles=np.round(handles,5)
recipe={'kind':'gunwale-side-ruled-sweep','degree':3,'knots':K.tolist(),'anchors':anchors.tolist(),'curvedSegments':curved,'handles':handles.tolist(),'note':'One positive-y side; open attachment edges and end closures, paired side only validated separately.'}
with gzip.open(out+'-recipe.json.gz','wt',compresslevel=9) as f:json.dump(recipe,f,separators=(',',':'))
def basis(x,knot):
 x=np.asarray(x);N=np.stack([(x>=a)&(x<b) for a,b in zip(knot,knot[1:])],axis=1).astype(float)
 for deg in range(1,4):
  n=len(knot)-deg-1;new=np.zeros((len(x),n))
  for j in range(n):
   if knot[j+deg]>knot[j]:new[:,j]+=(x-knot[j])/(knot[j+deg]-knot[j])*N[:,j]
   if knot[j+deg+1]>knot[j+1]:new[:,j]+=(knot[j+deg+1]-x)/(knot[j+deg+1]-knot[j+1])*N[:,j+1]
  N=new
 N[np.isclose(x,knot[-1],rtol=0,atol=1e-10),-1]=1
 return N
def profile(x):
 B=basis(np.array([x]),K)[0];A=np.einsum('i,ijk->jk',B,anchors);H=np.einsum('i,ijkl->jkl',B,handles);out=[]
 for i in range(7):
  a,b=A[i:i+2];c=np.array([a,a+(b-a)/3,a+2*(b-a)/3,b])
  if i in curved:c[1:3]=H[curved.index(i)]
  out.append(c)
 return np.array(out)
def bezier(c,t):u=1-t;return u**3*c[0]+3*u*u*t*c[1]+3*u*t*t*c[2]+t**3*c[3]
def profile_samples(x):
 p=profile(x);return np.array([bezier(c,t) for c in p for t in (0,.25,.5,.75,1)])
def subdiv(a,b,f,tol,maxspan=2.0,depth=0):
 t=(a+b)/2
 pa,pb,pt=f(a),f(b),f(t);err=np.linalg.norm(pt-(pa+pb)/2,axis=-1).max()
 if depth<20 and (err>tol or b-a>maxspan):return subdiv(a,t,f,tol,maxspan,depth+1)[:-1]+subdiv(t,b,f,tol,maxspan,depth+1)
 return [a,b]
xnodes=[]
for a,b in zip(np.unique(K)[:-1],np.unique(K)[1:]):
 q=subdiv(a,b,profile_samples,float(os.environ.get("MESH_X_TOL",".012")),float(os.environ.get("MESH_MAXSPAN","2")));xnodes+=q[:-1]
xnodes.append(K[-1]);profiles=np.array([profile(x) for x in xnodes])
ts=[]
for i in range(7):
 f=lambda t: np.array([bezier(p[i],t) for p in profiles])
 q=subdiv(0.,1.,f,float(os.environ.get("MESH_T_TOL",".008")),1.0)
 ts.append(q)
# Generate strip with exactly shared geometric boundaries between segments.
v=[];f=[];bands=[];ring=(sum(len(t)-1 for t in ts)+1)
for x,p in zip(xnodes,profiles):
 for i,c in enumerate(p):
  for t in ts[i][:-1]:v.append([x,*bezier(c,t)])
 v.append([x,*p[-1,-1]])
for k in range(len(xnodes)-1):
 col=0
 for seg,t in enumerate(ts):
  for j in range(len(t)-1):
   a=k*ring+col;b=a+1;c=a+ring;dd=c+1
   f.extend([[a,b,dd],[a,dd,c]]);bands.extend([seg,seg]);col+=1
v=np.array(v);f=np.array(f)
# Evaluate actual tessellated triangle vertices + centroids against original
# source triangles on both positive and reflected sides.
bpy.ops.wm.read_factory_settings(use_empty=True);bpy.ops.wm.stl_import(filepath=src);o=bpy.context.object
tree=BVHTree.FromPolygons([q.co for q in o.data.vertices],[tuple(q.vertices) for q in o.data.polygons],all_triangles=True)
recon=BVHTree.FromPolygons([Vector(p) for p in v],f.tolist(),all_triangles=True)
def stats(a):a=np.array(a);return {'rms':float(np.sqrt(np.mean(a*a))),'p95':float(np.percentile(a,95)),'max':float(max(a))}
sample=np.concatenate([v,v[f].mean(1)]);e=[tree.find_nearest(Vector(p))[3] for p in sample];left=sample.copy();left[:,1]*=-1;e2=[tree.find_nearest(Vector(p))[3] for p in left]
# Sample the held-out source section curves against actual tessellated strip.
measure={r['x']:r for r in d['stations']};rev=[]
for x,_ in d['sections']:
 p=np.array(measure[x]['profile']);ds=np.r_[0,np.cumsum(np.linalg.norm(np.diff(p,axis=0),axis=1))];t=np.linspace(0,ds[-1],max(10,int(ds[-1]/.05)+1))
 for y,z in np.array([np.interp(t,ds,p[:,i]) for i in range(2)]).T:rev.append(recon.find_nearest(Vector((x,y,z)))[3])
m={'vertices':len(v),'triangles':len(f),'stations':len(xnodes),'ringVertices':ring,'scalarCount':int(K.size+anchors.size+handles.size),'positive':stats(e),'negative':stats(e2),'reversePositive':stats(rev)}
print(json.dumps(m,indent=2),flush=True)
json.dump({'metrics':m,'position':v.tolist(),'faces':f.tolist(),'bands':bands,'xnodes':xnodes,'ts':ts},open(out+'-mesh.json','w'))
