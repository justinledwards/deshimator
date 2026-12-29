"""Fit a monotone inner wall/top guide from observed anatomical-like edge
paths, using the independently projected rear plane in the one unobserved
angular interval. Reconstruct the cap's inner rolling lip from the guide
and exact top support, instead of offsetting a folded parameter grid."""
import os,json,gzip,numpy as np,math
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
recipe=json.load(open('closed-rail-angular-recipe.json'));ns={'recipe':recipe,'np':np,'math':math,'json':json,'R':recipe['radius'],'pole':recipe['pole']};src=Path('replay-closed-rail.py').read_text();exec(src[src.index("P=recipe['profile']"):src.index('P,F,nodes=mesh')],ns);X,Z,M,N=[ns[x]for x in ['X','Z','M','N']];R=recipe['radius'];pole=recipe['pole'];bmat=ns['bmat']
D=json.load(open('inner-loft-guide-evidence.json'));P=np.concatenate([np.array(q['points'])for g in D for q in g['top']]);a=abs(np.arctan2(P[:,1],P[:,0]-pole));r=np.hypot(P[:,0]-pole,P[:,1]);z=P[:,2];Amax=a.max()
# Rear gap: extend the actually fitted transom inner face, from projected
# parent-wall normal offset (not the outer rail plane). The curved corner
# stops the extension as soon as measured guide evidence resumes.
old=np.array(json.load(open('closed-cap-predicted-inner.json'))['innerAttachment']);alpha=abs(np.arctan2(old[:,1],old[:,0]-pole));anchor=old[alpha>2.87];ra=np.hypot(anchor[:,0]-pole,anchor[:,1]);aa=alpha[alpha>2.87];za=anchor[:,2];
# Use bounded local Hermite interpolation rather than an unconstrained
# high-degree fit across sparsely observed angular intervals. Work in
# radius and vertical gap from the analytic top support.
gap=np.interp(P[:,0],X,Z)-z; good=(gap>.075)&(gap<.46)
rr=r[good];zz=gap[good];at=a[good];order=np.argsort(at);rr=rr[order];zz=zz[order];at=at[order]
train=np.arange(len(at))%4!=0;test=~train
# Take medians in angular bins; explicit measured rear plane anchors fill
# the unsampled stern interval without polynomial extrapolation.
def build(step):
 bins=np.floor(at[train]/step).astype(int);data=list(zip(at[train],rr[train],zz[train]));nodes=[]
 for j in sorted(set(bins)):
  vals=np.array([v for i,v in enumerate(data)if bins[i]==j]);nodes.append(np.median(vals,axis=0))
 nodes=np.array(nodes);nodes=np.r_[[[0.,nodes[0,1],nodes[0,2]]],nodes]
 rear=np.linspace(2.873,math.pi,32);x0=-27.09686;rearR=(pole-x0)/(-np.cos(rear));rearGap=np.interp(np.full(len(rear),x0),X,Z)-10.58384;nodes=np.r_[nodes,np.c_[rear,rearR,rearGap]];return nodes
# Fritsch-Carlson shape-preserving cubic Hermite, bounded by neighboring
# control values even through the steep bow/rail profile transitions.
def interp(t,x,y):
 h=np.diff(x);d=np.diff(y)/h;m=np.zeros(len(y));m[0]=d[0];m[-1]=d[-1]
 for i in range(1,len(y)-1):
  if d[i-1]*d[i]>0:
   w1=2*h[i]+h[i-1];w2=h[i]+2*h[i-1];m[i]=(w1+w2)/(w1/d[i-1]+w2/d[i])
 i=np.clip(np.searchsorted(x,t)-1,0,len(x)-2);u=np.clip((t-x[i])/h[i],0,1);return (2*u**3-3*u**2+1)*y[i]+(u**3-2*u**2+u)*h[i]*m[i]+(-2*u**3+3*u**2)*y[i+1]+(u**3-u**2)*h[i]*m[i+1]
out=[]
for step in [.008,.014,.023,.035]:
 nodes=build(step);dr=interp(at[test],nodes[:,0],nodes[:,1])-rr[test];dz=interp(at[test],nodes[:,0],nodes[:,2])-zz[test];e=np.hypot(dr,dz);q={'nodes':nodes.tolist(),'heldoutP95':float(np.percentile(e,95)), 'heldoutMax':float(max(e))};out.append(q);print(step,len(nodes),q['heldoutP95'],q['heldoutMax'],flush=True)
best=min(out,key=lambda q:q['heldoutP95']+len(q['nodes'])*.00004);nodes=np.array(best['nodes']);print('chosen',len(nodes),best['heldoutP95'],flush=True)
cap=json.load(open('stern-rail-planar-cap-candidate.json'));O=np.array(cap['vertices']).reshape(-1,cap['ringSize'],3);L=np.array(cap['outerLedge']);t=np.arctan2(L[:,1],L[:,0]-pole)
def guide(t):
 rr=interp(abs(t),nodes[:,0],nodes[:,1]);xx=pole+rr*np.cos(t);gg=interp(abs(t),nodes[:,0],nodes[:,2]);return np.c_[xx,rr*np.sin(t),np.interp(xx,X,Z)-gg]
G=guide(t);eps=1e-5;tg=guide((t+eps+math.pi)%(2*math.pi)-math.pi)-guide((t-eps+math.pi)%(2*math.pi)-math.pi);tg[:,2]=0;tg/=np.linalg.norm(tg,axis=1)[:,None];inward=np.c_[-tg[:,1],tg[:,0],np.zeros(len(t))];rad=np.c_[G[:,0]-pole,G[:,1],np.zeros(len(t))];inward*=np.where(np.sum(inward*rad,axis=1)>0,-1,1)[:,None]
Xoff=X+R*M/N;Zoff=Z-R/N
rows=[];noRoot=0;maxMiss=0
for i,(g,h) in enumerate(zip(G,inward)):
 def center(phi):
  n=h*math.cos(phi)+np.array([0,0,math.sin(phi)]);c=g-R*n;return c,n,c[2]-np.interp(c[0],Xoff,Zoff)
 ph=np.linspace(-1.28,1.28,129);f=np.array([center(x)[2]for x in ph]);indices=np.where(f[:-1]*f[1:]<=0)[0]
 if len(indices):
  j=min(indices,key=lambda j:abs(ph[j]));a0,b0=ph[j],ph[j+1];f0=f[j]
  for _ in range(28):
   m=(a0+b0)/2;fm=center(m)[2]
   if f0*fm<=0:b0=m
   else:a0=m;f0=fm
  phi=(a0+b0)/2
 else:phi=ph[np.argmin(abs(f))];noRoot+=1
 c,n,miss=center(phi);maxMiss=max(maxMiss,abs(miss));xt=np.interp(c[0],Xoff,X);m=np.interp(xt,X,M);nt=np.array([-m,0.,1.]);nt/=np.linalg.norm(nt);contact=c+R*nt;contact[2]=np.interp(contact[0],X,Z)
 row=list(O[i,:14]);outer=row[-1];
 for f in [.25,.5,.75,1]:
  p=outer*(1-f)+contact*f;p[2]=np.interp(p[0],X,Z);row.append(p)
 dot=np.clip(nt@n,-1,1);angle=math.acos(dot);v=n-nt*dot;v/=max(np.linalg.norm(v),1e-12)
 for f in np.linspace(0,1,9)[1:]:row.append(c+R*(math.cos(angle*f)*nt+math.sin(angle*f)*v))
 row[-1]=g;rows.append(row)
rows=np.array(rows);n=rows.shape[1];F=[]
for i in range(len(rows)):
 j=(i+1)%len(rows)
 for k in range(n-1):a=i*n+k;b=j*n+k;F.extend([[a,b,b+1],[a,b+1,a+1]])
print('unbracketed tangent solves',noRoot,'worst center mismatch',maxMiss,flush=True)
Path('inner-cap-guide-recipe.json').write_text(json.dumps({'guide':best,'rearSupportEvidence':anchor.tolist(),'unbracketed':noRoot,'maxCenterMismatch':maxMiss,'notes':'Monotone angular guide from observed inner-wall top boundary and projected rear support.'},separators=(',',':')))
Path('closed-cap-global-guide.json').write_text(json.dumps({'vertices':rows.reshape(-1,3).tolist(),'faces':F,'ringSize':n,'innerAttachment':G.tolist(),'outerLedge':L.tolist()},separators=(',',':')))
