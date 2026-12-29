"""Test the actual rolling intersection geometry of the flagpole socket
against source. Deck and transom support planes, cylinder axis and radius
are independent; optimize the radius after projecting each support."""
import os,json,gzip,numpy as np,math
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
D=json.load(open('auto-projected-operations-socket.json'));s=D['Sockets'][0];o=np.array(s['Origin']);d=np.array(s['Axis']);R=s['OuterRadius'];u=np.cross(d,[0.,1.,0.]);u/=np.linalg.norm(u);v=np.cross(d,u);K=json.load(open('automatic-deck-recipe.json'));N=np.array(K['up'])-K['planes'][0]['slope']*np.array(K['longitudinal']);N/=np.linalg.norm(N);offset=K['planes'][0]['d'];Q=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]),offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion']);P,I=np.unique(Q.reshape(-1,3),axis=0,return_inverse=True);tree=BVHTree.FromPolygons([Vector(p)for p in P],I.reshape(-1,3).tolist(),all_triangles=True)
def arc(center,rad,n,f):
 a=-rad;b=-n;dot=np.clip(a@b,-1,1);ang=math.acos(dot);w=b-a*dot;w/=max(np.linalg.norm(w),1e-12);ts=np.linspace(.08,.92,11)*ang;return center+f*(np.cos(ts)[:,None]*a+np.sin(ts)[:,None]*w)
def err(A):return float(np.percentile([tree.find_nearest(Vector(p))[3]for p in A],95))
# Direct rolling offset intersection, 3-D normals and tilted cylinder axis.
theta=np.linspace(0,2*np.pi,72,endpoint=False);radii=np.r_[.005,np.arange(.025,.81,.025)];floorRows=[]
for a in theta:
 rad=np.cos(a)*u+np.sin(a)*v;anchorT=(offset-(o+R*rad)@N)/(d@N);anchor=o+anchorT*d+R*rad
 scores=[]
 for f in radii:
  t=(offset+f-(o+(R+f)*rad)@N)/(d@N);c=o+t*d+(R+f)*rad;scores.append(err(arc(c,rad,N,f)))
 j=int(np.argmin(scores));floorRows.append({'theta':float(a),'sharpIntersection':anchor.tolist(),'radius':float(radii[j]),'p95':scores[j],'radii':radii.tolist(),'errors':scores})
# Rear wall: actual support patches on either side of socket. Fit plane
# independently and evaluate its distance residual before seeking tangency.
points=np.unique(Q[np.isin(rid,[711,810])].reshape(-1,3),axis=0);train=np.arange(len(points))%3!=0;origin=points[train].mean(0);_,_,vv=np.linalg.svd(points[train]-origin,full_matrices=False);n=vv[-1];n*=np.sign(n[0]);p0=origin@n;pe=abs(points[~train]@n-p0);print('rear support plane',n,p0,'P95',np.percentile(pe,95),flush=True)
# For each axial station, intersect the cylinder offset with the shifted
# wall plane analytically; two branches represent the longitudinal seams.
verticalRows=[];g=np.array([u@n,v@n]);gn=np.linalg.norm(g);alpha=math.atan2(g[1],g[0]);
for t in np.linspace(-.4,3.7,33):
 for sign in [1,-1]:
  scores=[];anchors=[]
  for f in radii:
   z=(p0+f-(o+t*d)@n)/((R+f)*gn)
   if abs(z)>1: scores.append(1e9);anchors.append(None);continue
   a=alpha+sign*math.acos(z);rad=np.cos(a)*u+np.sin(a)*v;c=o+t*d+(R+f)*rad;scores.append(err(arc(c,rad,n,f)));anchors.append(c.tolist())
  j=int(np.argmin(scores));verticalRows.append({'t':float(t),'side':sign,'radius':float(radii[j]),'p95':scores[j],'center':anchors[j],'radii':radii.tolist(),'errors':scores})
for name,rows in [('deck',floorRows),('transom',verticalRows)]:
 good=[r for r in rows if r['p95']<.008];print(name,'supported',len(good),'/',len(rows),'radius distribution',np.unique(np.round([r['radius']for r in good],3),return_counts=True),flush=True);print([(round(r.get('theta',r.get('t')),3),r.get('side',0),round(r['radius'],3),round(r['p95'],4))for r in good],flush=True)
Path('socket-junction-radius-evidence.json').write_text(json.dumps({'deckSupport':{'normal':N.tolist(),'offset':offset},'rearSupport':{'normal':n.tolist(),'offset':float(p0),'heldoutP95':float(np.percentile(pe,95))},'deckRows':floorRows,'verticalRows':verticalRows,'scope':'forward sampled rolling-section hypotheses; confirm contiguous supports and reverse evidence before integrating'},separators=(',',':')))
