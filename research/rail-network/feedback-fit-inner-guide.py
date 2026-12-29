"""Golden-remodel feedback adapter: select highest measured inner-parent
hotspot plus its mirror, fit continuous spline-control updates, score
competing candidates on held-out triangles in both directions, emit only
a locally non-regressing candidate. Full model assembly is a separate gate.
The hotspot scanner, not a hand-labelled ROI, selects the location."""
import os,json,gzip,numpy as np,math
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]),offset=84)['v'].astype(float);R=json.load(gzip.open(os.environ['BENCHY_REPORT']));rid=np.array(R['faceRegion'])
G=json.load(open('global-inner-hull-recipe.json'));pole=G['pole'];D=json.load(open(os.environ.get('INNER_INPUT','global-inner-hull-mesh-before-feedback.json')));V0=np.array(D['vertices']);F=np.array(D['faces']);grid=V0.reshape(-1,D['ringSize'],3);theta=np.arctan2(grid[:,0,1],grid[:,0,0]-pole)
def tree(P,F):return BVHTree.FromPolygons([Vector(p)for p in P],F.tolist(),all_triangles=True)
B=tree(V0,F);P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);S=tree(P,I.reshape(-1,3))
hot=json.load(open('automatic-residual-hotspots.json'))['clusters']
# Only the adapter that owns an inner-wall region can change it. Source
# region IDs originated in primitive discovery. In general the ownership
# map comes from the operation graph, not the Benchy label itself.
op=json.load(open('discovered-shell-operations.json'));owned=set(op['shellCandidates'][0]['inner']);owned.update(q['blend'] for q in op['deckCandidates'] if q.get('blend') is not None);owned.update(json.load(open('rear-deck-analytic-recipe.json')).get('supportRegionIds',[]));target=next(q for q in hot if sum(a for i,a in q['regionArea'] if i in owned)>.5*q['area']);bounds=np.array(target['bounds']);C=np.array(target['centroid']);mirror=None
for q in hot:
 if q is target:continue
 c=np.array(q['centroid'])
 if np.linalg.norm(c-C*np.array([1,-1,1]))<.2*np.linalg.norm(bounds[1]-bounds[0]):mirror=q;break
if mirror:
 b=np.array(mirror['bounds']);bounds[0]=np.minimum(bounds[0],b[0]*np.array([1,-1,1]));bounds[1]=np.maximum(bounds[1],b[1]*np.array([1,-1,1]))
# Angle domain from actual spatial hotspot corners; extend slightly to
# provide smooth correction support instead of a rectangular patch seam.
a0=np.arctan2(abs(target['bounds'][0][1]),target['bounds'][0][0]-pole);a1=np.arctan2(abs(target['bounds'][1][1]),target['bounds'][1][0]-pole)
corners=np.array([[x,y]for x in np.array(target['bounds'])[:,0]for y in np.array(target['bounds'])[:,1]])
u=np.abs(np.arctan2(corners[:,1],corners[:,0]-pole));lo=max(0,float(u.min())-.055);hi=min(math.pi,float(u.max())+.055);span=hi-lo
print('automatic target',target['centroid'],'paired mirror',mirror is not None,'angle limits',lo,hi,flush=True)
order=np.argsort(theta);a0=theta[order];top=grid[order,0,2];bottom=grid[order,-1,2]
def heights(a):
 return np.interp(a,np.r_[a0-2*np.pi,a0,a0+2*np.pi],np.tile(top,3)),np.interp(a,np.r_[a0-2*np.pi,a0,a0+2*np.pi],np.tile(bottom,3))
def smooth(q):q=np.clip(q,0,1);return q*q*(3-2*q)
def envelope(a,s):
 return 4*s*(1-s)*smooth((abs(a)-lo)/(.12*span))*smooth((hi-abs(a))/(.12*span))
def bmat(t,n):
 k=np.linspace(0,1,n-2)[1:-1];K=np.r_[[0]*4,k,[1]*4];m=len(K)-1;B=np.zeros((len(t),m))
 for j in range(m):B[:,j]=(t>=K[j])&(t<K[j+1])
 for d in range(1,4):
  Q=np.zeros((len(t),m-d))
  for j in range(m-d):
   if K[j+d]>K[j]:Q[:,j]+=(t-K[j])/(K[j+d]-K[j])*B[:,j]
   if K[j+d+1]>K[j+1]:Q[:,j]+=(K[j+d+1]-t)/(K[j+d+1]-K[j+1])*B[:,j+1]
  B=Q
 B[t>=1]=0;B[t>=1,-1]=1
 return B
def basis(a,s,n,g):
 W=bmat(np.clip((abs(a)-lo)/span,0,1),n);Y=np.polynomial.chebyshev.chebvander(2*s-1,g-1);return (W[:,:,None]*Y[:,None,:]).reshape(len(a),-1)*envelope(a,s)[:,None]
q=T.mean(1);aa=np.abs(np.arctan2(q[:,1],q[:,0]-pole));tz,bz=heights(np.arctan2(q[:,1],q[:,0]-pole));m=(aa>=lo)&(aa<=hi)&np.isin(rid,list(owned))&(q[:,2]>=bz-.02)&(q[:,2]<=tz+.02);Q=T[m];N=np.cross(Q[:,1]-Q[:,0],Q[:,2]-Q[:,0]);ar=np.linalg.norm(N,axis=1)/2;g=ar>1e-13;Q=Q[g];ar=ar[g];N=N[g]/(2*ar[:,None])
def sample(train,seed,n):
 rng=np.random.default_rng(seed);ids=np.where((np.arange(len(Q))%4!=0)==train)[0];i=rng.choice(ids,n,p=ar[ids]/ar[ids].sum());u=np.sqrt(rng.random(n));v=rng.random(n);p=Q[i,0]*(1-u[:,None])+Q[i,1]*(u*(1-v))[:,None]+Q[i,2]*(u*v)[:,None];a=np.arctan2(p[:,1],p[:,0]-pole);r=np.hypot(p[:,0]-pole,p[:,1]);tz,bz=heights(a);s=np.sqrt(np.clip((p[:,2]-bz)/(tz-bz),0,1));w=abs(N[i,0]*np.cos(a)+N[i,1]*np.sin(a));sel=(s>.012)&(s<.99)&(envelope(a,s)>.005)&(w>.12);p,a,r,s,w=p[sel],a[sel],r[sel],s[sel],w[sel];y=[];ok=[]
 for j,(a0,p0) in enumerate(zip(a,p)):
  hit=B.ray_cast(Vector((pole,0,float(p0[2]))),Vector((float(np.cos(a0)),float(np.sin(a0)),0)),80)
  if hit[0] is None or abs(hit[3]-r[j])>.8:continue
  y.append(r[j]-hit[3]);ok.append(j)
 j=np.array(ok);return a[j],s[j],p[j],w[j],np.array(y)
a,s,p,w,y=sample(True,231,22000);at,st,pt,wt,yt=sample(False,911,11000);print('probes',len(a),len(at),flush=True)
def errors(B,p):
 e=np.array([B.find_nearest(Vector(v))[3]for v in p]);return {'P95':float(np.percentile(e,95)),'P99':float(np.percentile(e,99)),'rms':float(np.sqrt(np.mean(e*e))),'within01':float(np.mean(e<=.01))}
# Validation on independent candidate triangles within the affected
# physical area. Avoid a false positive that merely removes source area.
fc=V0[F].mean(1);fangle=np.abs(np.arctan2(fc[:,1],fc[:,0]-pole));ix=np.where((fangle>=lo)&(fangle<=hi))[0];rng=np.random.default_rng(56);j=rng.choice(ix,6000);bary=rng.dirichlet([1,1,1],len(j))
def reverse(V):return errors(S,np.einsum('ijk,ij->ik',V[F[j]],bary))
before={'forward':errors(B,pt),'reverse':reverse(V0)};print('before',before,flush=True)
av=np.arctan2(V0[:,1],V0[:,0]-pole);tz,bz=heights(av);sv=np.sqrt(np.clip((V0[:,2]-bz)/np.maximum(tz-bz,1e-9),0,1));idxrow=np.arange(len(V0))%D["ringSize"];mask=(abs(av)>lo)&(abs(av)<hi)&(sv>0)&(sv<1)&(idxrow>0)&(idxrow<D["ringSize"]-1);rows=[];best=None
def score(d):return d['forward']['rms']+d['reverse']['rms']+.5*(d['forward']['P95']+d['reverse']['P95'])
for n,g in [(6,3),(9,4),(12,5),(16,7)]:
 A=basis(a,s,n,g);At=basis(at,st,n,g);nc=A.shape[1]//g;L=np.kron(np.diff(np.eye(nc),n=2,axis=0),np.eye(g));weights=np.maximum(w,.2)
 coef=np.linalg.lstsq(np.r_[A*weights[:,None],.14*L,.08*np.eye(A.shape[1])],np.r_[y*weights,np.zeros(len(L)+A.shape[1])],rcond=None)[0];d0=basis(av[mask],sv[mask],n,g)@coef
 for step in [.4,.7,1.0]:
  V=V0.copy();delta=np.clip(d0*step,-.35,.35);V[mask,0]+=delta*np.cos(av[mask]);V[mask,1]+=delta*np.sin(av[mask]);tree0=tree(V,F);res={'forward':errors(tree0,pt),'reverse':reverse(V)};x={'controls':len(coef),'angular':n,'height':g,'step':step,'maxDisplacement':float(max(abs(delta))),'score':score(res),'metrics':res,'coefficients':coef.tolist()};rows.append(x)
  # Retain only if both directions improve independently.
  okay=res['forward']['rms']<=before['forward']['rms'] and res['reverse']['rms']<=before['reverse']['rms'] and res['forward']['P95']<=before['forward']['P95'] and res['reverse']['P95']<=before['reverse']['P95'] and res['forward']['P99']<=before['forward']['P99'] and res['reverse']['P99']<=before['reverse']['P99']
  x['locallyAccepted']=bool(okay);print(n,g,step,round(x['score'],5),'accepted',okay,flush=True)
  if okay and (best is None or x['score']<best[0]['score']):best=(x,V)
out={'target':target,'mirror':mirror,'angleLimits':[lo,hi],'before':before,'trials':rows,'accepted':best[0]if best else None}
Path('inner-guide-feedback-results.json').write_text(json.dumps(out,indent=2));print('winner',best[0]['metrics'] if best else 'none',flush=True)
if best:
 V=best[1];outD=dict(D);outD['vertices']=V.tolist();outD['scope']='Feedback-adjusted continuous inner guide field; boundary rows pinned.';Path('global-inner-hull-mesh-feedback-trial.json').write_text(json.dumps(outD,separators=(',',':')))
