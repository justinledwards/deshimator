# Run in Blender's Python runtime (NumPy and constrained Delaunay triangulation).
# Recipe uses analytic surface parameters and boundary loops only, never interior source triangles.
import bpy,numpy as np,math,struct,gzip,json,sys,time,hashlib,collections
from mathutils import Vector
from mathutils.geometry import delaunay_2d_cdt
from mathutils.bvhtree import BVHTree
src,report,out=sys.argv[sys.argv.index('--')+1:]
t0=time.time();raw=open(src,'rb').read();hashid=hashlib.sha256(raw).hexdigest()
dt=np.dtype([('normal','<f4',(3,)),('vert','<f4',(3,3)),('attr','<u2')])
T=np.frombuffer(raw,dtype=dt,offset=84,count=struct.unpack_from('<I',raw,80)[0])['vert'].astype(float)
d=json.load(gzip.open(report));rid=np.array(d['faceRegion'],int);assert len(rid)==len(T)
V,VI=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);F=VI.reshape(-1,3)
N=np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]);area=np.linalg.norm(N,axis=1)*.5;N/=np.maximum(2*area[:,None],1e-20)
valid=(area>1e-10)&(rid>=0)
total=float(area[valid].sum());groups=collections.defaultdict(list)
for i in np.flatnonzero(valid):groups[int(rid[i])].append(int(i))
def unit(v):return v/np.maximum(np.linalg.norm(v,axis=-1,keepdims=True),1e-20)
def frame(m):
 O=np.array(m['origin']);n=unit(np.array(m['axis']));pick=np.eye(3)[int(np.argmin(abs(n)))];u=unit(np.cross(n,pick));v=np.cross(n,u);return O,n,u,v
def ray_circle(phi):
 p=np.sort(phi%(2*np.pi));g=np.diff(np.r_[p,p[0]+2*np.pi]);i=int(np.argmax(g));return float((p[i]+g[i]/2)%(2*np.pi)),float(g[i])
def in_loops(q,polyloops):
 # Even-odd fill after constrained triangulation; handles nested holes.
 result=np.zeros(len(q),bool)
 for p in polyloops:
  a=np.array(p);b=np.roll(a,-1,axis=0)
  hit=np.zeros(len(q),bool)
  for u,v in zip(a,b):
   if abs(v[1]-u[1])<1e-15: continue
   hit ^= ((u[1]>q[:,1])!=(v[1]>q[:,1])) & (q[:,0]<u[0]+(q[:,1]-u[1])*(v[0]-u[0])/(v[1]-u[1]))
  result ^= hit
 return result
def loops(ids):
 edges=collections.Counter()
 unique=set()
 for i in ids:
  f=F[i];k=tuple(sorted(map(int,f)))
  if k in unique:continue
  unique.add(k)
  for j in range(3):edges[tuple(sorted((int(f[j]),int(f[(j+1)%3]))))]+=1
 if any(v>2 for v in edges.values()):raise ValueError('nonmanifold_source_patch')
 graph=collections.defaultdict(list)
 for (a,b),c in sorted(edges.items()):
  if c==1:graph[a].append(b);graph[b].append(a)
 if not graph or any(len(v)!=2 for v in graph.values()):raise ValueError('boundary_not_closed_loops')
 seen=set();out=[]
 for a in sorted(graph):
  if a in seen:continue
  p=[a];seen.add(a);prev=a;cur=min(graph[a])
  while cur!=a:
   if cur in seen:raise ValueError('boundary_intersection')
   p.append(cur);seen.add(cur);nxt=graph[cur][0] if graph[cur][1]==prev else graph[cur][1];prev,cur=cur,nxt
  if len(p)<3:raise ValueError('boundary_too_small')
  out.append(V[p])
 return out
def simpl(p,tol=.003):
 if len(p)<=4:return p
 # Closed-loop RDP; anchor at lexicographic minimum, split at opposite point.
 p=np.array(p);i=int(np.lexsort((p[:,1],p[:,0]))[0]);p=np.roll(p,-i,axis=0);j=int(np.argmax(np.linalg.norm(p-p[0],axis=1)))
 def rdp(a):
  if len(a)<=2:return a
  v=a[-1]-a[0];t=np.clip(((a[1:-1]-a[0])@v)/max(np.dot(v,v),1e-20),0,1)
  e=np.linalg.norm(a[1:-1]-(a[0]+t[:,None]*v),axis=1);i=int(np.argmax(e))+1
  if e[i-1]<=tol:return a[[0,-1]]
  return np.concatenate([rdp(a[:i+1])[:-1],rdp(a[i:])])
 a=rdp(p[:j+1]);b=rdp(np.concatenate([p[j:],p[:1]]));q=np.concatenate([a[:-1],b[:-1]])
 return q if len(q)>=3 else p
def triangulate(poly):
 v=[];edges=[]
 for loop in poly:
  i=len(v);v.extend(loop);edges.extend((i+k,i+(k+1)%len(loop)) for k in range(len(loop)))
 a,_,f,*_=delaunay_2d_cdt([Vector(p) for p in v],edges,[],0,1e-7,False)
 a=np.array(a);f=np.array([p for p in f if len(p)==3],int)
 if len(f)==0:raise ValueError('empty_CDT')
 return a,f[in_loops(a[f].mean(1),poly)]
def lift(p,recipe):
 m=recipe['model'];O,n,u,v=frame(m);s=recipe['surface']
 if s=='plane':return O+p[:,0,None]*u+p[:,1,None]*v
 r=m['radius'];a=p[:,0]/recipe['scale']+recipe['seam'];rad=np.cos(a)[:,None]*u+np.sin(a)[:,None]*v
 if s=='torus':
  v0=p[:,1]/r+recipe['minorSeam'];return O+(m['majorRadius']+r*np.cos(v0))[:,None]*rad+(r*np.sin(v0))[:,None]*n
 radius=r+m.get('slope',0)*p[:,1]
 return O+radius[:,None]*rad+p[:,1,None]*n
def refine(p,f,recipe):
 # Conforming midpoint subdivisions only where angular sagitta warrants them.
 if recipe['surface']=='plane':return p,f
 pts=p.tolist();faces=f.tolist();r=recipe['scale'];du=r*min(.4,math.sqrt(8*.008/max(r,.008)))
 dv=float('inf') if recipe['surface']!='torus' else recipe['model']['radius']*min(.4,math.sqrt(8*.008/recipe['model']['radius']))
 for iteration in range(15):
  marks={}
  for tri in faces:
   for i in range(3):
    a,b=tri[i],tri[(i+1)%3];k=tuple(sorted((a,b)));q,z=pts[a],pts[b]
    if abs(q[0]-z[0])>du or abs(q[1]-z[1])>dv:
     if k not in marks:marks[k]=len(pts);pts.append([(q[0]+z[0])/2,(q[1]+z[1])/2])
  if not marks:break
  if len(pts)>100000:raise ValueError('refinement_budget')
  out=[]
  for a,b,c in faces:
   x=marks.get(tuple(sorted((a,b))));y=marks.get(tuple(sorted((b,c))));z=marks.get(tuple(sorted((c,a))))
   k=sum(v is not None for v in (x,y,z))
   if k==0:out.append([a,b,c])
   elif k==3:out.extend([[a,x,z],[x,b,y],[z,y,c],[x,y,z]])
   elif k==1:
    if x is not None:out.extend([[a,x,c],[x,b,c]])
    elif y is not None:out.extend([[b,y,a],[y,c,a]])
    else:out.extend([[c,z,b],[z,a,b]])
   else:
    if x is None:out.extend([[c,z,y],[z,a,b],[z,b,y]])
    elif y is None:out.extend([[a,x,z],[x,b,c],[x,c,z]])
    else:out.extend([[b,y,x],[y,c,a],[y,a,x]])
  faces=out
 return np.array(pts),np.array(faces)
def outline_union(polygons):
 # Derive a trim outline from projected region coverage, not interior faces.
 coordinates=[];indices={};fs=[]
 for face in polygons:
  ids=[]
  for p in face:
   k=tuple(np.round(p,7))
   if k not in indices:indices[k]=len(coordinates);coordinates.append(k)
   if not ids or ids[-1]!=indices[k]:ids.append(indices[k])
  if len(ids)>2 and ids[-1]==ids[0]:ids.pop()
  if len(set(ids))>=3:fs.append(ids)
 a,_,faces,_,_,orig=delaunay_2d_cdt([Vector(p) for p in coordinates],[],fs,0,1e-6,True)
 pts=np.array(a);counts=collections.Counter();directions={}
 for f,ids in zip(faces,orig):
  if not ids:continue
  if len(f)<3:continue
  q=pts[f];signed=sum(q[i,0]*q[(i+1)%len(q),1]-q[(i+1)%len(q),0]*q[i,1] for i in range(len(q)))
  if signed<0:f=list(reversed(f))
  for i,v in enumerate(f):
   w=f[(i+1)%len(f)];k=tuple(sorted((v,w)));counts[k]+=1;directions[k]=(v,w)
 outgoing=collections.defaultdict(list);incoming=collections.Counter()
 for k,c in sorted(counts.items()):
  if c==1:
   a,b=directions[k];outgoing[a].append(b);incoming[b]+=1
 if not outgoing or any(len(v)!=incoming[k] for k,v in outgoing.items()):raise ValueError('union_boundary_not_closed_loops')
 # A valid union may have boundaries touching at one vertex. Trace directed
 # cycles around the interior side rather than arbitrarily connecting at a
 # degree-four junction; CDT later handles coincident corner endpoints.
 seen=set();out=[]
 for a in sorted(outgoing):
  for b in sorted(outgoing[a]):
   if (a,b) in seen:continue
   p=[a];prev=a;cur=b;guard=0
   while cur!=a:
    if (prev,cur) in seen:raise ValueError('union_boundary_intersection')
    seen.add((prev,cur));p.append(cur)
    opts=[w for w in outgoing[cur] if (cur,w) not in seen]
    if not opts:raise ValueError('union_boundary_open')
    rev=pts[prev]-pts[cur];angle=math.atan2(rev[1],rev[0])
    def turn(w):
     x=pts[w]-pts[cur];return (angle-math.atan2(x[1],x[0]))%(2*math.pi)
    nxt=min(opts,key=lambda w:(turn(w),w));prev,cur=cur,nxt
    guard+=1
    if guard>len(counts):raise ValueError('union_cycle_guard')
   seen.add((prev,cur))
   if len(p)>=3:out.append(simpl(pts[p]).round(6).tolist())
 if not out:raise ValueError('empty_union')
 return out
def clip_x(p,k,sign):
 out=[]
 for a,b in zip(p,np.roll(p,-1,axis=0)):
  ca=(a[0]-k)*sign>=-1e-12;cb=(b[0]-k)*sign>=-1e-12
  if ca:out.append(a)
  if ca!=cb:out.append(a+(b-a)*(k-a[0])/(b[0]-a[0]))
 return np.asarray(out)
def periodic_outline(proj,tri,period):
 p=proj(tri.reshape(-1,3)).reshape(-1,3,2);out=[]
 for a in p:
  a=a.copy()
  if np.ptp(a[:,0])>period/2:a[a[:,0]>period/2,0]-=period
  for k in (-1,0,1):
   b=a.copy();b[:,0]+=k*period
   if b[:,0].max()<=0 or b[:,0].min()>=period:continue
   b=clip_x(b,0,1)
   if len(b)>2:b=clip_x(b,period,-1)
   if len(b)>2:out.append(b)
 return outline_union(out)
def recipe_for(region,ids,force_trim=False):
 m=region['model'];typ=region['surface'];O,n,u,v=frame(m)
 points=V[np.unique(F[ids])];q=points-O
 rec={'id':int(region['id']),'surface':typ,'model':m}
 if typ=='plane':
  proj=lambda p:np.c_[(p-O)@u,(p-O)@v]
 else:
  phi=np.arctan2(q@v,q@u);seam,gap=ray_circle(phi);scale=float(m.get('majorRadius',m['radius']));rec.update(scale=scale,seam=seam)
  full=m.get('sweepDegrees',0)>350 and gap<.30
  if typ=='torus':
   v0=np.arctan2(q@n,np.linalg.norm(np.c_[q@u,q@v],axis=1)-m['majorRadius'])
   seam2,gap2=ray_circle(v0);rec['minorSeam']=seam2
   proj=lambda p:np.c_[((np.arctan2((p-O)@v,(p-O)@u)-seam)%(2*np.pi))*scale,((np.arctan2((p-O)@n,np.linalg.norm(np.c_[(p-O)@u,(p-O)@v],axis=1)-m['majorRadius'])-seam2)%(2*np.pi))*m['radius']]
  else:proj=lambda p:np.c_[((np.arctan2((p-O)@v,(p-O)@u)-seam)%(2*np.pi))*scale,(p-O)@n]
  if full:
   if force_trim:rec.update(kind='trimmed-chart',loops=periodic_outline(proj,T[ids],2*np.pi*scale),trim_method='periodic_union');return rec
   vv=proj(points)[:,1];rec.update(kind='full-revolution',bounds=[float(vv.min()),float(vv.max())]);return rec
 # Explicit trim loops, no source interior triangles used.
 rec['kind']='trimmed-chart'
 try:rec['loops']=[simpl(proj(p)).round(6).tolist() for p in loops(ids)]
 except ValueError:
  rec['loops']=outline_union(proj(T[ids].reshape(-1,3)).reshape(-1,3,2));rec['trim_method']='projected_union'
 return rec
def reconstruct(recipe):
 if recipe['kind']=='full-revolution':
  m=recipe['model'];r=recipe['scale'];lo,hi=recipe['bounds'];n=int(max(16,math.ceil(2*math.pi/max(.02,min(.35,math.sqrt(8*.008/r))))));u=np.linspace(0,2*math.pi*r,n+1)
  if recipe['surface']=='torus':
   rr=m['radius'];nv=max(1,int(math.ceil((hi-lo)/(rr*min(.35,math.sqrt(8*.008/rr))))))
  else:nv=1
  v=np.linspace(lo,hi,nv+1);p=np.array([(a,b) for b in v for a in u]);f=[]
  for j in range(nv):
   for i in range(n):
    a=j*(n+1)+i;b=a+1;c=a+n+1;e=c+1;f.extend([[a,b,e],[a,e,c]])
  return lift(p,recipe),np.array(f)
 p,f=triangulate(recipe['loops']);p,f=refine(p,f,recipe);return lift(p,recipe),f
def bvh(v,f):return BVHTree.FromPolygons([Vector(p) for p in v],np.asarray(f).tolist(),all_triangles=True)
def weighted_quantile(x,w,p):
 i=np.argsort(x);return float(x[i[min(len(i)-1,np.searchsorted(np.cumsum(w[i]),p*np.sum(w)))]] )
BARY=np.array([[1/3,1/3,1/3],[.6,.2,.2],[.2,.6,.2],[.2,.2,.6]])
def validate(A,tree,normals=None):
 n=np.cross(A[:,1]-A[:,0],A[:,2]-A[:,0]);w=np.linalg.norm(n,axis=1)*.5;n=unit(n)
 valid=w>1e-12
 p=np.einsum('kj,ijl->ikl',BARY,A[valid]).reshape(-1,3)
 ns=np.repeat(n[valid],4,axis=0);ws=np.repeat(w[valid]/4,4)
 ds=[];dots=[]
 for q,z in zip(p,ns):
  hit,nn,_,dd=tree.find_nearest(Vector(q))
  ds.append(dd if hit is not None else 1e9);dots.append(float(Vector(z).dot(nn)) if hit is not None else -1.)
 ds=np.array(ds);dots=np.array(dots);tot=ws.sum()
 return dict(area=float(tot),coverage_100=float(ws[ds<=.1].sum()/tot),coverage_050=float(ws[ds<=.05].sum()/tot),coverage_025=float(ws[ds<=.025].sum()/tot),p95=weighted_quantile(ds,ws,.95),max=float(ds.max()),normal_10=float(ws[abs(dots)>=math.cos(math.radians(10))].sum()/tot),oriented_normal=float(np.sum(ws*dots)/tot))
recipes=[];rows=[];meshes=[]
for j,region in enumerate(d['regions']):
 i=int(region['id']);ids=groups.get(i,[]);typ=region['surface'];a=float(area[ids].sum());row=dict(feature_id=i,feature_type=typ,source_triangles=len(ids),source_area_mm2=a,source_area_pct=100*a/total,detected_analytic=typ in ('plane','cylinder','cone','torus','sphere'),recipe_generated=False,validated=False,solved_area_mm2=0.,solved_area_pct=0.,status='unresolved_freeform',recipe_bytes=None,triangles_out=None,forward_p95_mm=None,reverse_p95_mm=None,forward_coverage_100_pct=None,reverse_coverage_100_pct=None,forward_coverage_050_pct=None,reverse_coverage_050_pct=None,forward_normal_10_pct=None,reverse_normal_10_pct=None,area_ratio=None)
 rows.append(row)
 if not ids or a<1e-8:row['status']='invalid_source';continue
 if typ not in ('plane','cylinder','cone','torus'):continue
 try:
  vf=V[np.unique(F[ids])];_,inverse=np.unique(F[ids],return_inverse=True);source=bvh(vf,inverse.reshape(-1,3))
  trial=[]
  for force in [False,True]:
   if force and (not trial or trial[-1][1].get('kind')!='full-revolution'):break
   try:
    rec=recipe_for(region,ids,force);p,f=reconstruct(rec)
    if len(f)==0:raise ValueError('no_triangles')
    target=bvh(p,f);check=validate(T[ids],target);rev=validate(p[f],source)
    rec['flip_winding']=rev['oriented_normal']<0
    if rec['flip_winding']:f=f[:,[0,2,1]]
    ratio=rev['area']/check['area']
    ok=(min(check['coverage_100'],rev['coverage_100'])>=.99 and max(check['p95'],rev['p95'])<=.05 and min(check['normal_10'],rev['normal_10'])>=.95 and abs(ratio-1)<=.025)
    trial.append((ok,rec,p,f,check,rev,ratio))
    if ok:break
   except (ValueError,RuntimeError,IndexError,KeyError,TypeError):
    if not trial:raise
  ok,rec,p,f,check,rev,ratio=max(trial,key=lambda v:(v[0],min(v[4]['coverage_100'],v[5]['coverage_100']),-abs(v[6]-1)))
  row.update(recipe_generated=True,recipe_bytes=len(json.dumps(rec,separators=(',',':'))),triangles_out=len(f),forward_p95_mm=check['p95'],reverse_p95_mm=rev['p95'],forward_coverage_100_pct=100*check['coverage_100'],reverse_coverage_100_pct=100*rev['coverage_100'],forward_coverage_050_pct=100*check['coverage_050'],reverse_coverage_050_pct=100*rev['coverage_050'],forward_normal_10_pct=100*check['normal_10'],reverse_normal_10_pct=100*rev['normal_10'],area_ratio=ratio)
  row['validated']=ok;row['status']='validated_patch' if ok else 'validation_failed'
  if ok:
   row['solved_area_mm2']=a*check['coverage_100'];row['solved_area_pct']=100*row['solved_area_mm2']/total
   recipes.append(rec);meshes.append(dict(id=i,surface=typ,position=p.tolist(),faces=f.tolist()))
 except (ValueError,RuntimeError,IndexError,KeyError,TypeError) as e:row['status']=str(e)[:100]
 if j%100==0:print(j,'/',len(d['regions']),'validated',sum(x['validated'] for x in rows),'area',round(sum(x['solved_area_pct'] for x in rows),2),flush=True)
# complete ledger, all region areas, portable deterministic recipes; separate geometry for visual review.
result=dict(source_hash=hashid,source_area_mm2=total,source_faces=int(valid.sum()),rows=rows)
json.dump(result,open(out+'-ledger.json','w'),sort_keys=True,separators=(',',':'))
json.dump({'source_hash':hashid,'recipes':recipes},open(out+'-recipes.json','w'),sort_keys=True,separators=(',',':'))
json.dump(meshes,open(out+'-meshes.json','w'),separators=(',',':'))
print('done seconds',time.time()-t0,'solved',sum(row['solved_area_pct'] for row in rows),sum(row['validated'] for row in rows),flush=True)
