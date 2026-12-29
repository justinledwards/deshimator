"""Golden-remodel outer parent adapter. Select the worst source residual
owned by the detected outer shell, derive support from its spatial bounds,
then optimize local angular/height spline controls. Shared bottom, rail
and bore attachment positions cannot move. Local bidirectional test first,
whole model and topology gate second."""
import os,json,gzip,numpy as np,math
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
src=Path('reconstruct-hawse.py').read_text();exec(src[src.index('recipe=json.load'):src.index("dt=np.dtype")])
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]),offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion']);D=json.load(open(os.environ.get('OUTER_INPUT','hull-with-ultra-bottom.json')));V0=np.array(D['vertices']);F=np.array(D['faces'])
def tree(P,F):return BVHTree.FromPolygons([Vector(p)for p in P],F.tolist(),all_triangles=True)
B=tree(V0,F);P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);S=tree(P,I.reshape(-1,3))
op=json.load(open('discovered-shell-operations.json'));owned={op['shellCandidates'][0]['outer']};hot=json.load(open('automatic-residual-hotspots.json'))['clusters'];target=next(q for q in hot if sum(a for i,a in q['regionArea']if i in owned)>.5*q['area']);bounds=np.array(target['bounds']);corners=np.array([[x,y]for x in bounds[:,0]for y in bounds[:,1]]);a0=abs(np.arctan2(corners[:,1],corners[:,0]-pole));lo=0. if bounds[0,1]<=0<=bounds[1,1] else max(0,float(a0.min())-.055);hi=min(math.pi,float(max(a0))+.055);span=hi-lo
H=json.load(open('hawse-predicted-ring.json'));O=np.array(H['boreOrigin']);axis=np.array(H['boreAxis'])
def smooth(q):q=np.clip(q,0,1);return q*q*(3-2*q)
def envelope(a,s,p):
 Q=p.copy();Q[:,1]=abs(Q[:,1]);d=Q-O;dist=np.linalg.norm(d-(d@axis)[:,None]*axis,axis=1)
 return (s*(1-s))**2*16*smooth((hi-abs(a))/(.16*span))*(smooth((abs(a)-lo)/(.16*span))if lo>0 else 1.)*smooth((dist-3.25)/.8)
def basis(a,v,p,k,g):
 # Cosine chart at the symmetry line forces even displacement; adaptive
 # angular knots preserve the narrow high-curvature stem guide.
 u=(np.cos(lo)-np.cos(abs(a)))/(np.cos(lo)-np.cos(hi));W=bmat(np.clip(u,0,1),k);H=np.polynomial.chebyshev.chebvander(v*2-1,g-1);return (W[:,:,None]*H[:,None,:]).reshape(len(a),-1)*envelope(a,v,p)[:,None]
q=T.mean(1);aa=abs(np.arctan2(q[:,1],q[:,0]-pole));sel=np.isin(rid,list(owned))&(aa>lo)&(aa<hi);Q=T[sel];N=np.cross(Q[:,1]-Q[:,0],Q[:,2]-Q[:,0]);ar=np.linalg.norm(N,axis=1)/2;sel=ar>1e-13;Q=Q[sel];ar=ar[sel];N=N[sel]/(2*ar[:,None])
def sample(train,seed,count):
 rng=np.random.default_rng(seed);ids=np.where((np.arange(len(Q))%4!=0)==train)[0];j=rng.choice(ids,count,p=ar[ids]/ar[ids].sum());u=np.sqrt(rng.random(count));v=rng.random(count);p=Q[j,0]*(1-u[:,None])+Q[j,1]*(u*(1-v))[:,None]+Q[j,2]*(u*v)[:,None];a=np.arctan2(p[:,1],p[:,0]-pole);r=np.hypot(p[:,0]-pole,p[:,1]);z,*_=radii(a);h=p[:,2]/z[:,2];w=abs(N[j,0]*np.cos(a)+N[j,1]*np.sin(a));sel=(h>.002)&(h<.998)&(envelope(a,h,p)>.002)&(w>.1);p,a,r,h,w=p[sel],a[sel],r[sel],h[sel],w[sel];dr=[];ok=[]
 for i,(p0,a0) in enumerate(zip(p,a)):
  hit=B.ray_cast(Vector((pole,0,float(p0[2]))),Vector((float(np.cos(a0)),float(np.sin(a0)),0)),80.)
  if hit[0] is None or abs(hit[3]-r[i])>.5:continue
  dr.append(r[i]-hit[3]);ok.append(i)
 j=np.array(ok);return a[j],h[j],p[j],w[j],np.array(dr)
a,h,p,w,y=sample(True,14,22000);at,ht,pt,wt,yt=sample(False,86,12000);print('target',target['centroid'],'angular support',lo,hi,'probe counts',len(a),len(at),flush=True)
def err(B,p):
 e=np.array([B.find_nearest(Vector(x))[3]for x in p]);return {'P95':float(np.percentile(e,95)),'P99':float(np.percentile(e,99)),'rms':float(np.sqrt(np.mean(e*e))),'within01':float(np.mean(e<=.01))}
fc=V0[F].mean(1);ang=abs(np.arctan2(fc[:,1],fc[:,0]-pole));ix=np.where((ang>lo)&(ang<hi)&(fc[:,2]>0.01))[0];rng=np.random.default_rng(123);j=rng.choice(ix,7000);bary=rng.dirichlet([1,1,1],len(j))
def reverse(V):return err(S,np.einsum('ijk,ij->ik',V[F[j]],bary))
before={'forward':err(B,pt),'reverse':reverse(V0)};print('before',before,flush=True)
av=np.arctan2(V0[:,1],V0[:,0]-pole);top,*_=radii(av);hv=V0[:,2]/np.maximum(top[:,2],1e-6);mask=(abs(av)>=lo)&(abs(av)<hi)&(hv>.001)&(hv<.999);rows=[];best=None
def score(d):return d['forward']['rms']+d['reverse']['rms']+.5*(d['forward']['P95']+d['reverse']['P95'])
for n,g in [(6,4),(10,6),(16,8),(22,10)]:
 k=(np.linspace(0,1,n+1)[1:-1]**1.5).tolist();A=basis(a,h,p,k,g);nc=A.shape[1]//g;L=np.kron(np.diff(np.eye(nc),n=2,axis=0),np.eye(g));weights=np.maximum(w,.15);coef=np.linalg.lstsq(np.r_[A*weights[:,None],.04*L,.025*np.eye(A.shape[1])],np.r_[y*weights,np.zeros(len(L)+A.shape[1])],rcond=None)[0];d0=basis(av[mask],hv[mask],V0[mask],k,g)@coef
 for step in [.5,.8,1.0]:
  V=V0.copy();delta=np.clip(d0*step,-.15,.15);V[mask,0]+=delta*np.cos(av[mask]);V[mask,1]+=delta*np.sin(av[mask]);res={'forward':err(tree(V,F),pt),'reverse':reverse(V)};x={'controls':len(coef),'knots':k,'height':g,'step':step,'maxDisplacement':float(max(abs(delta))),'score':score(res),'metrics':res,'coefficients':coef.tolist()}
  okay=all(res[key][m]<=before[key][m] for key in ['forward','reverse']for m in ['P95','P99','rms']);x['locallyAccepted']=bool(okay);rows.append(x);print(n,g,step,round(x['score'],5),'accepted',okay,flush=True)
  if okay and(best is None or x['score']<best[0]['score']):best=(x,V)
out={'target':target,'angleLimits':[lo,hi],'before':before,'trials':rows,'accepted':best[0]if best else None};Path('outer-guide-feedback-results.json').write_text(json.dumps(out,indent=2));print('winner',best[0]['metrics'] if best else 'none',flush=True)
if best:Path('hull-with-outer-feedback-trial.json').write_text(json.dumps({'vertices':best[1].tolist(),'faces':F.tolist()},separators=(',',':')))
