"""Whole source-to-current-component audit; not a watertight final model.
Every nondegenerate source triangle contributes area-weighted samples.
The native cabin/holder, reconstructed hull skin/cap/underside and unjoined
socket sleeve are audited independently from the provisional inner wall.
Report missed source areas, duplicate/unsupported candidate surfaces and
region-level errors rather than counting operation successes alone."""
import os,json,gzip,math,numpy as np
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
D=json.load(gzip.open(os.environ['BENCHY_REPORT']));rid=np.array(D['faceRegion']);R={r['id']:r for r in D['regions']};dt=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
def tree(P,F):return BVHTree.FromPolygons([Vector(x)for x in P],F.tolist(),all_triangles=True)
def srcTree(T):
 P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);return tree(P,I.reshape(-1,3))
source=srcTree(T);parts=[]
for name,file,prov in [('native-upper','construction-replay-current/engrave-10.json',False),('outer-hull-cap-bottom','hull-ultra-with-cap.json',False),('untrimmed-socket-sleeve','native-projected-sockets/58-sleeve.json',False),('deck-parametric-surface','regenerated-deck-surface.json',False),('projected-hawse-passages','projected-hawse-passages.json',False),('rectangular-pocket-below-deck','pocket-below-deck-surface.json',False),('socket-blind-bore-below-sleeve','socket-below-sleeve-surface.json',False),('provisional-trimmed-inner-shell','inner-shell-hawse-trimmed.json',True)]:
 d=json.load(open(file));P=np.array(d['vertices']);F=np.array(d['faces']);parts.append((name,tree(P,F),P[F],prov))
# One sample at each of three interior quadrature locations on every triangle.
area=np.linalg.norm(np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]),axis=1)/2
indices=np.repeat(np.arange(len(T)),3);bary=np.tile(np.array([[2/3,1/6,1/6],[1/6,2/3,1/6],[1/6,1/6,2/3]]),(len(T),1));Q=np.einsum('ijk,ij->ik',T[indices],bary);W=area[indices]/3;regions=rid[indices]
errors=[]
for name,B,_,prov in parts:
 print('sampling',name,len(Q),flush=True);errors.append(np.array([B.find_nearest(Vector(p))[3]for p in Q]))
E=np.min([e for e,p in zip(errors,parts)if not p[3]],axis=0);P=np.min(errors,axis=0)
def stats(e,w):
 order=np.argsort(e);v=e[order];ww=w[order];cw=np.cumsum(ww);tot=cw[-1];return {'P95':float(v[np.searchsorted(cw,tot*.95)]),'maxSampledError':float(max(v)),'areaWithin0p1Percent':float(100*np.sum(w[e<=.1])/tot),'areaWithin0p05Percent':float(100*np.sum(w[e<=.05])/tot),'areaOutside0p1':float(np.sum(w[e>.1])),'area':float(tot)}
rows=[]
for j in sorted(set(regions)):
 m=regions==j
 if W[m].sum()<=0:continue
 x=R.get(int(j),{});q=stats(E[m],W[m]);q['withProvisionalInner']=stats(P[m],W[m]);q.update({'region':int(j),'surface':x.get('surface','unassigned'),'feature':x.get('feature',''),'min':x.get('min'),'max':x.get('max')});rows.append(q)
rows.sort(key=lambda q:-q['withProvisionalInner']['areaOutside0p1']);
# Reverse candidate surface -> source check, irrespective of which candidate
# happens to cover the reference. Keep exposed untrimmed and provisional
# surface errors explicit; no masked artificial cap exclusions.
rng=np.random.default_rng(779);reverse={}
for name,B,T0,prov in parts:
 a=np.linalg.norm(np.cross(T0[:,1]-T0[:,0],T0[:,2]-T0[:,0]),axis=1)/2;i=rng.choice(len(T0),30000,p=a/a.sum());u=np.sqrt(rng.random(len(i)));v=rng.random(len(i));q=T0[i,0]*(1-u[:,None])+T0[i,1]*(u*(1-v))[:,None]+T0[i,2]*(u*v)[:,None];e=np.array([source.find_nearest(Vector(p))[3]for p in q]);reverse[name]=stats(e,np.full(len(e),a.sum()/len(e)))
report={'sourceTriangles':len(T),'sourceArea':float(area.sum()),'sourceSamples':len(Q),'acceptedComponents':stats(E,W),'includingProvisionalInner':stats(P,W),'reverseByComponent':reverse,'nativeWholeSolid':False,'componentAssemblyOnly':True,'missingFeatures':rows,'notes':'Nearest surface match of separately regenerated components is not a proof of a complete model. No native full-hull union; deck boundary, transom badge and final parent integration of the socket/pocket remain unresolved. Provisional inner shell has known bad projections.'}
Path('whole-benchy-component-audit.json').write_text(json.dumps(report,indent=2));print('full',report['acceptedComponents'],report['includingProvisionalInner'],flush=True);print('top misses',[(x['region'],x['surface'],x['withProvisionalInner']['areaOutside0p1'],x['withProvisionalInner']['P95'])for x in rows[:12]],flush=True)
# Per-face error for source-reference heatmaps (worst of the three interior
# quadrature probes). Separate maps for accepted / with provisional.
np.savez_compressed('whole-benchy-audit-face-errors.npz',accepted=E.reshape(-1,3).max(1),provisional=P.reshape(-1,3).max(1))
# Fully independent source view heatmap: raycast exact original triangles,
# shade by sampled face error. Only the original is rendered, no overlay
# that could hide missing source geometry.
F=max(1200,int(os.environ.get('AUDIT_MAP_WIDTH','1200')));H=int(F*.72)
for dir,name in [((1.2,-1.6,.8),'front'),((-1.1,-1.6,1.35),'rear-high')]:
 d=Vector(dir).normalized();right=Vector((0,0,1)).cross(d).normalized();up=d.cross(right).normalized();center=Vector((0,0,22));org=center+d*130
 Vs=T.reshape(-1,3);x=Vs@np.array(right);y=Vs@np.array(up);cx=(x.min()+x.max())/2;cy=(y.min()+y.max())/2;scale=min((F-90)/(x.max()-x.min()),(H-80)/(y.max()-y.min()));ox=org+right*(cx-float(center.dot(right)))+up*(cy-float(center.dot(up)));colors=np.array([[24,185,126],[255,195,55],[255,77,65],[184,61,245]])
 img=np.zeros((H,F,3),np.uint8);img[:]=[12,18,25]
 for j in range(H):
  row=ox+up*((H/2-j-.5)/scale)
  for i in range(F):
   h,n,k,z=source.ray_cast(row+right*((i+.5-F/2)/scale),-d,260)
   if h is None:continue
   # Direct distances for each visible source hit, not nearest region label.
   err=min(q[1].find_nearest(h)[3]for q in parts)
   c=colors[0] if err<=.05 else colors[1]if err<=.1 else colors[2]if err<=.5 else colors[3]
   light=.43+.57*abs(n.dot((d*.75+up*.5-right*.3).normalized()));img[j,i]=np.clip(c*light,0,255)
 with open('whole-audit-'+name+'.ppm','wb')as f:f.write(f'P6\n{F} {H}\n255\n'.encode());f.write(img.tobytes())
