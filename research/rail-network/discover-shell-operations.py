"""Infer opposed wall pairs, thickness and adjacent stepped-deck candidates.
No Benchy region IDs or fixed scene axes. Requires a region/adjacency report
from meshfeatures. Distances are normalized to source diagonal. Report
multiple hypotheses rather than silently commit to a guessed operation."""
import os,sys,json,gzip,math
from pathlib import Path
import numpy as np
from mathutils import Vector
from mathutils.bvhtree import BVHTree
args=sys.argv[sys.argv.index('--')+1:] if '--' in sys.argv else []
stl=args[0] if args else os.environ['BENCHY_STL']
report=args[1] if len(args)>1 else os.environ['BENCHY_REPORT']
out=args[2] if len(args)>2 else 'discovered-shell-operations.json'
D=json.load(gzip.open(report) if report.endswith('.gz') else open(report))
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(stl,'rb').read(),dtype=dt,offset=84)['v'].astype(float)
rid=np.array(D['faceRegion']);regions={r['id']:r for r in D['regions']}
# Normalize in the world frame; no need to guess mesh orientation yet.
P0=T.reshape(-1,3);center=(P0.min(0)+P0.max(0))/2
scale=float(np.linalg.norm(P0.max(0)-P0.min(0)));T=(T-center)/scale
raw=np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]);areas=np.linalg.norm(raw,axis=1)/2;normal=raw/np.maximum(2*areas[:,None],1e-18)
area=float(areas.sum())
def sample(ids,n=512):
 ids=np.flatnonzero(np.isin(rid,ids)&(areas>1e-16))
 if not len(ids):return np.empty((0,3)),np.empty((0,3))
 rng=np.random.default_rng(234);i=rng.choice(ids,n,p=areas[ids]/areas[ids].sum());u=np.sqrt(rng.random(n));v=rng.random(n)
 q=T[i,0]*(1-u[:,None])+T[i,1]*(u*(1-v))[:,None]+T[i,2]*(u*v)[:,None]
 return q,normal[i]
def tree(ids):
 Q=T[np.isin(rid,ids)];p,i=np.unique(Q.reshape(-1,3),axis=0,return_inverse=True)
 return BVHTree.FromPolygons([Vector(q) for q in p],i.reshape(-1,3).tolist(),all_triangles=True)
def mode(d):
 if len(d)<20:return None
 d=np.sort(d)
 # Sliding modal interval, with a relative tolerance and a small
 # scale-normalized noise floor. Optimize support, do not select 2mm.
 best=None
 for i,x in enumerate(d):
  h=max(.00045, .012*x);hi=np.searchsorted(d,x+h,side='right')
  if best is None or hi-i>best[0]:best=(hi-i,i,hi)
 n,l,h=best;d0=np.median(d[l:h]);band=max(.0006,.015*d0);mask=abs(d-d0)<=band;core=d[mask]
 return float(np.median(core)),len(core),float(np.median(abs(core-np.median(core))))
def paired(P,N,B):
 distances=[];align=[]
 for p,n in zip(P,N):
  q,m,k,d=B.ray_cast(Vector(p-1e-7*n),Vector(-n),.25)
  if q is None or d<1e-5:continue
  c=-float(n@np.asarray(m))
  if c<.94:continue
  distances.append(d);align.append(c)
 return np.asarray(distances),np.asarray(align)
# Curved smooth supports are candidates for a shell operation even when
# smaller opposite wall pieces have been segmented into separate regions.
broad=[r for r in regions.values() if r['surface'] in ('freeform','plane','cylinder','cone','sphere') and r['area']>=.007*D['area'] and not r.get('feature')]
broad.sort(key=lambda r:-r['area']);trees={r['id']:tree([r['id']]) for r in broad};samples={r['id']:sample([r['id']]) for r in broad}
candidates=[]
for outer in broad:
 for inner in broad:
  if outer['id']==inner['id'] or outer['area']<inner['area']*.85:continue
  p,n=samples[inner['id']];d,c=paired(p,n,trees[outer['id']]);m=mode(d)
  if m is None:continue
  t,nn,mad=m;score=nn/len(p)
  if score<.2:continue
  candidates.append({'outer':outer['id'],'inner':inner['id'],'thickness':t*scale,'normalizedThickness':t,'support':score,'opposedHitFraction':len(d)/len(p),'MAD':mad*scale,'innerArea':inner['area'],'score':score*inner['area']})
# Combine compatible disjoint inner faces sharing one opposing support.
groups=[]
for a in candidates:
 peers=[b for b in candidates if b['outer']==a['outer'] and abs(b['normalizedThickness']-a['normalizedThickness'])<max(.0006,.015*a['normalizedThickness'])]
 unique=sorted(set(b['inner'] for b in peers))
 if any(g['outer']==a['outer'] and g['inner']==unique for g in groups):continue
 ww=np.array([b['score'] for b in peers]);th=float(np.average([b['thickness'] for b in peers],weights=ww))
 groups.append({'outer':a['outer'],'inner':unique,'thickness':th,'normalizedThickness':th/scale,'supportedArea':float(ww.sum()),'pairs':peers})
groups.sort(key=lambda g:-g['supportedArea'])
# Favor nonplanar shell hypotheses that have a common blend neighbor.
for g in groups:
 inn=g['inner'];common=set.intersection(*(set(regions[i]['neighbors']) for i in inn)) if inn else set()
 blends=[regions[i] for i in common if regions[i].get('feature') in ('blend','fillet')]
 g['commonBlendCandidates']=[r['id'] for r in sorted(blends,key=lambda r:-r['area'])]
 g['outerSurface']=regions[g['outer']]['surface']
 g['operationScore']=g['supportedArea']*(1.4 if g['commonBlendCandidates'] else 1.)*(1.3 if g['outerSurface']!='plane' else 1.)
groups.sort(key=lambda g:-g['operationScore'])
print('best shell candidates',[(g['outer'],g['inner'],round(g['thickness'],5),round(g['supportedArea'],1),g['commonBlendCandidates'][:5]) for g in groups[:8]],flush=True)
# Derive base orientation from a broad planar patch adjacent to outer.
# A candidate deck joins the same inner-wall blend; filter by normal
# direction and connected tangent transitions. This is a topology-based
# hypothesis for stepped interior floors, not an assumption of one.
def region_normal(i):
 mask=(rid==i)&(areas>1e-16);n=(normal[mask]*areas[mask,None]).sum(0);return n/max(np.linalg.norm(n),1e-18)
deck=[]
for g in groups[:4]:
 outer=regions[g['outer']]
 bases=[regions[i] for i in outer['neighbors'] if regions[i]['surface']=='plane']
 if not bases:continue
 base=max(bases,key=lambda r:r['area']);up=-region_normal(base['id'])
 V=T[rid==base['id']].reshape(-1,3);V-=V.mean(0);proj=V-(V@up)[:,None]*up
 _,_,vh=np.linalg.svd(proj,full_matrices=False);long=vh[0];cross=np.cross(up,long)
 for j in g['commonBlendCandidates']:
  blend=regions[j];planes=[]
  for i in blend['neighbors']:
   r=regions[i]
   if r['surface']!='plane':continue
   n=region_normal(i)
   if n@up<.35 or abs(n@cross)>.08:continue
   if r['area']<.0004*D['area']:continue
   # Group coplanar pieces, not individual classifier fragments.
   o=np.array(r['model']['origin']);offset=float(n@(o-center))/scale
   planes.append({'region':i,'normal':n.tolist(),'offsetNormalized':offset,'area':r['area']})
  clusters=[]
  for p in sorted(planes,key=lambda p:-p['area']):
   hit=next((c for c in clusters if np.dot(c['normal'],p['normal'])>.9998 and abs(c['offsetNormalized']-p['offsetNormalized'])<.0003),None)
   if hit:hit['regions'].append(p['region']);hit['area']+=p['area']
   else:clusters.append({'regions':[p['region']],'normal':p['normal'],'offsetNormalized':p['offsetNormalized'],'area':p['area']})
  flat={i:k for k,c in enumerate(clusters) for i in c['regions']}
  transitions=[]
  for r in regions.values():
   if r.get('feature')!='fillet' or len(r.get('supports',[]))!=2:continue
   i,jj=r['supports']
   if i not in flat or jj not in flat or flat[i]==flat[jj]:continue
   m=r.get('model',{});axis=np.array(m.get('axis',[0,0,0]))
   if abs(axis@cross)<.97:continue
   transitions.append({'region':r['id'],'pair':sorted([flat[i],flat[jj]]),'radius':m.get('radius')})
  score=sum(c['area'] for c in clusters if any(k in t['pair'] for t in transitions for k in [clusters.index(c)]))
  deck.append({'shellOuter':g['outer'],'blend':blend['id'],'base':base['id'],'up':up.tolist(),'longitudinal':long.tolist(),'cross':cross.tolist(),'planeGroups':clusters,'tangentTransitions':transitions,'linkedArea':score})
deck.sort(key=lambda r:-r['linkedArea'])
if deck:print('best deck',deck[0],flush=True)
# A through-wall cylinder that touches a discovered inner support is
# an operation candidate, rather than a decorative patch on the cavity.
bores=[]
for g in groups[:3]:
 for r in regions.values():
  if r['surface']!='cylinder' or r.get('feature')!='bore':continue
  touched=sorted(set(r['neighbors'])&set(g['inner']))
  if not touched:continue
  m=r.get('model',{})
  if m.get('sweepDegrees',0)<300 or m.get('radius',0)<=0:continue
  bores.append({'shellOuter':g['outer'],'region':r['id'],'innerContacts':touched,'axis':m['axis'],'origin':m['origin'],'radius':m['radius'],'span':m.get('span'),'evidence':'full cylindrical bore adjacent to recovered inner wall'})
print('through-wall bore candidates',[(r['region'],r['radius'],r['innerContacts']) for r in bores],flush=True)
Path(out).write_text(json.dumps({'sourceDiagonal':scale,'shellCandidates':groups,'deckCandidates':deck,'wallBoreCandidates':bores},indent=2))
