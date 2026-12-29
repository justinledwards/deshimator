"""Compare one/three/five independently weighted height guide curves
in a continuous symmetric bow chart. Fit radial parent correction on
area-weighted held-out source triangles, preserving exact boundaries and
collar joins. Source is evidence only, not retained in compact recipe."""
import os,json,gzip,numpy as np,math
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
src=Path('reconstruct-hawse.py').read_text();exec(src[src.index('recipe=json.load'):src.index("dt=np.dtype")])
SOURCE=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]),offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
D=json.load(open('hull-with-ultra-bottom.json'));P0=np.array(D['vertices']);F0=np.array(D['faces'])
def tree(P,F):return BVHTree.FromPolygons([Vector(p)for p in P],F.tolist(),all_triangles=True)
B=tree(P0,F0);H=json.load(open('hawse-predicted-ring.json'));O=np.array(H['boreOrigin']);ax=np.array(H['boreAxis']);amax=1.18
def smooth(q):q=np.clip(q,0,1);return q*q*(3-2*q)
def envelope(a,v,P):
 # Exact v endpoints, zero first derivative at the rail and floor. Fade
 # around each measured collar: the projected trim rings must not move.
 Q=P.copy();Q[:,1]=abs(Q[:,1]);d=Q-O;dist=np.linalg.norm(d-(d@ax)[:,None]*ax,axis=1);fade=smooth((dist-3.25)/1.0)
 return (v*(1-v))**2*16*smooth((amax-abs(a))/.12)*fade
def basis(a,v,P,k,g):
 u=(1-np.cos(a))/(1-math.cos(amax));W=bmat(np.clip(u,0,1),k);Y=np.polynomial.chebyshev.chebvander(v*2-1,g-1);return (W[:,:,None]*Y[:,None,:]).reshape(len(a),-1)*envelope(a,v,P)[:,None]
ids=[576,31,38,39,40,37,36,42,24,28,34,29,30,25,26,33,45,406,461]
T=SOURCE[np.isin(rid,ids)];lab=rid[np.isin(rid,ids)];mid=T.mean(1);norm=np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]);ar=np.linalg.norm(norm,axis=1)/2;sel=(mid[:,0]>8)&(ar>1e-12);T=T[sel];lab=lab[sel];ar=ar[sel];norm=norm[sel]/(2*ar[:,None])
# Independent triangle groups, not repeated probes on the same triangles.
def sample(which,seed,count):
 rng=np.random.default_rng(seed);i0=np.where((np.arange(len(T))%4!=0)==which)[0];j=rng.choice(i0,count,p=ar[i0]/ar[i0].sum());u=np.sqrt(rng.random(len(j)));v=rng.random(len(j));P=T[j,0]*(1-u[:,None])+T[j,1]*(u*(1-v))[:,None]+T[j,2]*(u*v)[:,None];N=norm[j];a=np.arctan2(P[:,1],P[:,0]-pole);r=np.hypot(P[:,0]-pole,P[:,1]);top,*_=radii(a);v=P[:,2]/top[:,2];mask=(abs(a)<amax)&(v>.004)&(v<.995)&(envelope(a,v,P)>.005);P,N,a,r,v=P[mask],N[mask],a[mask],r[mask],v[mask]
 q=[];good=[]
 for i,(p,t) in enumerate(zip(P,a)):
  h,n,k,distance=B.ray_cast(Vector((pole,0,float(p[2]))),Vector((float(np.cos(t)),float(np.sin(t)),0)),80.)
  if h is None:continue
  # Source-supported ray match only. Avoid an unrelated trim, overhang,
  # or interior hit being interpreted as a parent guide correction.
  if abs(distance-r[i])>.35:continue
  q.append(r[i]-distance);good.append(i)
 j=np.array(good);w=abs(N[j,0]*np.cos(a[j])+N[j,1]*np.sin(a[j]));return a[j],v[j],P[j],np.array(q),w
a,v,p,y,w=sample(True,81,40000);at,vt,pt,yt,wt=sample(False,94,24000);print('training/heldout radial probes',len(a),len(at),flush=True)
def stat(e):return {'P95':float(np.percentile(abs(e),95)),'P99':float(np.percentile(abs(e),99)),'rms':float(np.sqrt(np.mean(e*e))),'within01':float(np.mean(abs(e)<=.01))}
rows=[];baseline=stat(yt*wt);print('before',baseline,flush=True)
for g in [1,3,5]:
 for intervals in [8,14,22]:
  # Denser angular knots near the centerline; true symmetry uses cos(a).
  k=(np.linspace(0,1,intervals+1)[1:-1]**1.7).tolist();A=basis(a,v,p,k,g);At=basis(at,vt,pt,k,g);n=A.shape[1]//g;L=np.diff(np.eye(n),n=2,axis=0);pen=np.kron(L,np.eye(g));reg=.035;W=np.maximum(w,.2);C=np.linalg.lstsq(np.r_[A*W[:,None],reg*pen, .015*np.eye(A.shape[1])],np.r_[y*W,np.zeros(len(pen)+A.shape[1])],rcond=None)[0];e=(At@C-yt)*wt;rec={'guides':g,'knots':k,'controls':C.tolist(),'count':len(C),'heldout':stat(e),'maxPrediction':float(np.max(abs(At@C)))};rows.append(rec);print(g,intervals,rec['heldout'],rec['maxPrediction'],flush=True)
best=min(rows,key=lambda q:q['heldout']['P95']+.000015*q['count']);best.update({'angularLimit':amax,'pole':pole,'collarOrigin':O.tolist(),'collarAxis':ax.tolist(),'baseline':baseline,'scope':'Source-derived radial guide corrections; zero displacement and slope at bottom/top; mirrored collar joins untouched.'});Path('bow-guide-nudge-recipe.json').write_text(json.dumps(best,indent=2));Path('bow-guide-nudge-fit-results.json').write_text(json.dumps(rows,indent=2));print('selected',best['guides'],best['count'],best['heldout'],flush=True)
# Evaluate on the actual previously generated exterior. The compact recipe
# modifies generating spline positions; no source vertices are copied.
a=np.arctan2(P0[:,1],P0[:,0]-pole);top,*_=radii(a);v=P0[:,2]/np.maximum(top[:,2],1e-6);m=(abs(a)<amax)&(v>0)&(v<1)&(P0[:,0]>8);delta=np.zeros(len(P0));delta[m]=basis(a[m],v[m],P0[m],best['knots'],best['guides'])@np.array(best['controls']);V=P0.copy();V[:,0]+=delta*np.cos(a);V[:,1]+=delta*np.sin(a)
print('changed vertices',np.sum(abs(delta)>1e-9),'max displacement',np.max(abs(delta)),flush=True)
Path('hull-with-bow-guide-nudges.json').write_text(json.dumps({'vertices':V.tolist(),'faces':F0.tolist()},separators=(',',':')))
