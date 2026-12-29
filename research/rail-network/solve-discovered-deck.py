"""Fit an ordered deck profile from automatically discovered plane groups
and tangent cylinder transitions. Source IDs appear only as evidence in
the input discovery graph, never as constants. Recover true sharp
intersections first, then solve each arc and its radius from the source."""
import os,json,gzip,math,sys,numpy as np
from pathlib import Path
args=sys.argv[sys.argv.index('--')+1:] if '--' in sys.argv else []
stl=args[0] if args else os.environ['BENCHY_STL'];rp=args[1] if len(args)>1 else os.environ['BENCHY_REPORT']
disc=args[2] if len(args)>2 else 'discovered-shell-operations.json';output=args[3] if len(args)>3 else 'automatic-deck-recipe.json'
D=json.load(gzip.open(rp));G=json.load(open(disc))['deckCandidates'][0]
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(stl,'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(D['faceRegion']);R={r['id']:r for r in D['regions']}
up=np.array(G['up']);cross0=np.array(G['cross']);linked=sorted({i for t in G['tangentTransitions'] for i in t['pair']})
if len(linked)<2:raise ValueError('No supported deck chain')
# Recover a transverse axis from all measured transition cylinders, not
# from a model-specific global Y axis or skewed sampling of the bottom.
axes=[]
for t in G['tangentTransitions']:
 ax=np.array(R[t['region']]['model']['axis']);ax*=np.sign(ax@cross0);ax-=up*(ax@up);ax/=np.linalg.norm(ax);axes.append(ax)
cross=np.mean(axes,axis=0);cross/=np.linalg.norm(cross);long=np.cross(cross,up)
# Large planar supports have much better-conditioned normals than narrow
# cylinder fits. Refine the longitudinal direction by their normal
# projections and compare against the cylinder-derived axis.
dirs=[];weights=[]
for i in linked:
 for j in G['planeGroups'][i]['regions']:
  r=R[j];n=np.array(r['model']['axis']);n*=np.sign(n@up)
  p=n-up*(n@up);mag=np.linalg.norm(p)
  if mag<.1:continue
  p/=mag;p*=np.sign(p@long);dirs.append(p);weights.append(r['area']*mag)
if dirs:
 long=np.average(dirs,axis=0,weights=weights);long-=up*(long@up);long/=np.linalg.norm(long);cross=np.cross(up,long)

# Determine the longitudinal orientation by signed rise of linked slopes.
if sum(np.dot(G['planeGroups'][i]['normal'],long) for i in linked)>0:long=-long;cross=-cross
def proj(P):return np.stack([P@long,P@up],axis=-1)
planes=[]
for i in linked:
 g=G['planeGroups'][i];m=[];b=[];w=[]
 for j in g['regions']:
  r=R[j];n=np.array(r['model']['axis']);n*=np.sign(n@up);o=np.array(r['model']['origin']);a=-float(n@long)/float(n@up)
  m.append(a);b.append(float(o@up)-a*float(o@long));w.append(r['area'])
 p=T[np.isin(rid,g['regions'])].reshape(-1,3);x=proj(p)[:,0]
 slope=float(np.average(m,weights=w));offset=float(np.average(b,weights=w))
 n=np.array([-slope,1.]);n/=np.linalg.norm(n)
 planes.append({'group':i,'regions':g['regions'],'slope':slope,'intercept':offset,'n':n,'d':offset/math.hypot(1,slope),'xMedian':float(np.median(x)),'xRange':[float(x.min()),float(x.max())]})
planes.sort(key=lambda p:p['xMedian'])
def residual(P,C,r):return abs(np.linalg.norm(P-C,axis=1)-r)
arcs=[]
for a,b in zip(planes,planes[1:]):
 ids=[t['region'] for t in G['tangentTransitions'] if set(t['pair'])=={a['group'],b['group']}]
 if not ids:raise ValueError('Disconnected plane chain')
 M=np.stack([a['n'],b['n']]);d=np.array([a['d'],b['d']]);V=proj(T[np.isin(rid,ids)].reshape(-1,3));V=np.unique(V,axis=0)
 # train/heldout alternating points, no known radius. Select offset sign
 # and optimize one radius; preserve uncertainty in the result.
 r0=float(np.median([R[i]['model']['radius'] for i in ids]))
 def fit(sign,r,train):
  c=np.linalg.solve(M,d+sign*r);e=residual(train,c,r);return float(np.sqrt(np.mean(e*e))),c
 best=None
 for sign in [-1,1]:
  lo,hi=.5*r0,1.5*r0
  for _ in range(40):
   x=lo+(hi-lo)/3;y=hi-(hi-lo)/3
   if fit(sign,x,V[::2])[0]<fit(sign,y,V[::2])[0]:hi=y
   else:lo=x
  r=(lo+hi)/2;loss,c=fit(sign,r,V[::2])
  if best is None or loss<best[0]:best=loss,sign,r,c
 loss,sign,r,c=best;p0=c-sign*r*a['n'];p1=c-sign*r*b['n'];err=residual(V[1::2],c,r)
 sharp=np.linalg.solve(M,d);arcs.append({'beforeGroup':a['group'],'afterGroup':b['group'],'evidenceRegions':ids,'radius':float(r),'sign':sign,'center':c.tolist(),'sharpIntersection':sharp.tolist(),'tangentStart':p0.tolist(),'tangentEnd':p1.tolist(),'heldoutP95':float(np.percentile(err,95)),'heldoutMax':float(max(err)),'observedRadiusMedian':r0})
 print('arc',arcs[-1],flush=True)
# All profile coordinates in recovered orthonormal frame, not hard-coded axes.
def height(x):
 for i,arc in enumerate(arcs):
  p=planes[i];l=arc['tangentStart'][0];h=arc['tangentEnd'][0];c=arc['center'];r=arc['radius']
  if x<l:return p['slope']*x+p['intercept']
  if x<=h:return c[1]-arc['sign']*math.sqrt(max(0,r*r-(x-c[0])**2))
 p=planes[-1];return p['slope']*x+p['intercept']
ids=[j for p in planes for j in p['regions']]+[j for a in arcs for j in a['evidenceRegions']]
V=proj(T[np.isin(rid,ids)].reshape(-1,3));err=abs(np.array([height(x) for x in V[:,0]])-V[:,1])
recipe={'longitudinal':long.tolist(),'up':up.tolist(),'cross':cross.tolist(),'planes':[{k:v.tolist() if isinstance(v,np.ndarray) else v for k,v in p.items()} for p in planes],'arcs':arcs,'range':[float(V[:,0].min()),float(V[:,0].max())],'profileP95':float(np.percentile(err,95)),'profileMax':float(max(err))}
Q=T[rid==G['shellOuter']].reshape(-1,3)
xyz=np.stack([Q@long,Q@cross,Q@up],1);lo=xyz.min(0);hi=xyz.max(0);pad=.025*np.linalg.norm(hi-lo)
recipe['supportBounds']={'lower':(lo-pad).tolist(),'upper':(hi+pad).tolist()}
Path(output).write_text(json.dumps(recipe,indent=2));print('profile',recipe['profileP95'],recipe['profileMax'],flush=True)
