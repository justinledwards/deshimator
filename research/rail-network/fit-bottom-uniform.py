"""Fit a sparse closed bottom guide from its largest exact boundary loop.
Use the same horizontal pole as the rail, with reflection and tangent
continuity at bow/stern. Fit on alternating contour samples."""
import numpy as np,json,math
from pathlib import Path
D=json.load(open('closed-rail-angular-recipe.json'));pole=D['pole']
P=np.array(json.load(open('bottom-contact-paths.json'))[0]['points'])[:-1]
S=np.r_[0,np.cumsum(np.linalg.norm(np.diff(np.r_[P,P[:1]],axis=0),axis=1))]
ss=np.linspace(0,S[-1],501,endpoint=False);P=np.stack([np.interp(ss,S,np.r_[P[:,i],P[0,i]]) for i in range(3)],1)
ph=np.arctan2(P[:,1],P[:,0]-pole);t=abs(ph)/math.pi;rad=np.hypot(P[:,0]-pole,P[:,1]);train=np.arange(len(P))%2==0;test=~train
def bmat(t,k,p=3):
 t=np.atleast_1d(t);K=np.array([0.]*(p+1)+list(k)+[1.]*(p+1));n=len(K)-1
 B=np.zeros((len(t),n))
 for j in range(n):B[:,j]=(t>=K[j])&(t<K[j+1])
 for d in range(1,p+1):
  Q=np.zeros((len(t),n-d))
  for j in range(n-d):
   if K[j+d]>K[j]:Q[:,j]+=(t-K[j])/(K[j+d]-K[j])*B[:,j]
   if K[j+d+1]>K[j+1]:Q[:,j]+=(K[j+d+1]-t)/(K[j+d+1]-K[j+1])*B[:,j+1]
  B=Q
 B[t>=1]=0;B[t>=1,-1]=1
 return B
def solve(k):
 B0=bmat(t,k);B=B0[:,1:-1].copy();B[:,0]+=B0[:,0];B[:,-1]+=B0[:,-1]
 c=np.linalg.lstsq(B[train],rad[train],rcond=None)[0];e=abs(B@c-rad);return np.r_[c[0],c,c[-1]],e
k=np.linspace(0,1,17)[1:-1].tolist();rows=[]
for j in range(45):
 c,e=solve(k);r={'knots':k.copy(),'controls':c.tolist(),'heldout_p95':float(np.percentile(e[test],95)),'heldout_max':float(max(e[test]))}
 rows.append(r);print(j,len(c),r['heldout_p95'],r['heldout_max'],flush=True)
 if r['heldout_p95']<.015 and r['heldout_max']<.08:break
 intervals=[]
 for a,b in zip([0.]+k,k+[1.]):
  mask=train&(t>=a)&(t<=b)
  if np.count_nonzero(mask)>=3 and b-a>.004:intervals.append((np.sum(e[mask]**2),a,b))
 if not intervals:break
 _,a,b=max(intervals);k=sorted(k+[(a+b)/2])
Path('bottom-guide-uniform-seed-recipe.json').write_text(json.dumps(dict(rows[-1],pole=pole),separators=(',',':')));Path('bottom-guide-uniform-seed-validation.json').write_text(json.dumps(rows,separators=(',',':')))
