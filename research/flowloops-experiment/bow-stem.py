# One center-plane sketch, inferred from measured reflection plane. This is
# not a fixed section family. Fit sparsity on withheld points, not sample density.
import numpy as np,json
from pathlib import Path
v=[];segments=[]
for line in Path('inputs/benchy-original-rot.obj').open():
 if line.startswith('v '):
  a,b,c=map(float,line.split()[1:4]);v.append((-b,a,c))
 elif line.startswith('f '):
  p=[v[int(x.split('/')[0])-1] for x in line.split()[1:4]]
  if max(t[0] for t in p)<13 or min(t[2] for t in p)>25.53:continue
  q=[]
  for a,b in zip(p,p[1:]+p[:1]):
   if abs(a[1])<1e-8:q.append((a[0],a[2]))
   if a[1]*b[1]<0:
    t=-a[1]/(b[1]-a[1]);q.append((a[0]+t*(b[0]-a[0]),a[2]+t*(b[2]-a[2])))
  q=list(set(q))
  if len(q)==2 and abs(q[0][1]-q[1][1])>1e-8:segments.append(q)
def front(z):
 return max((a[0]+(b[0]-a[0])*(z-a[1])/(b[1]-a[1]) for a,b in segments if min(a[1],b[1])<=z<=max(a[1],b[1])),default=float('nan'))
lo,hi=.01,25.51
z=np.linspace(lo,hi,601);x=np.array([front(a) for a in z]);assert np.isfinite(x).all()
t=(z-lo)/(hi-lo);base=x[0]+t*(x[-1]-x[0]);train=np.arange(len(t))%4==0;test=np.arange(len(t))%4==2
# C2 cubic splines with free internal knot location; exact endpoint positions.
# Subtract the linear interpolant from arbitrary basis columns.
def matrix(t,deg,ks):
 cols=[t**i-t for i in range(2,deg+1)]
 for k in ks:cols.append(np.maximum(t-k,0)**3-t*(1-k)**3)
 return np.stack(cols,axis=1)
def fit(deg,ks):
 A=matrix(t,deg,ks);c=np.linalg.lstsq(A[train],(x-base)[train],rcond=None)[0];pred=base+A@c;e=np.abs(pred-x)
 return dict(degree=deg,knots=list(ks),coefficients=c.tolist(),p95=float(np.percentile(e[test],95)),max=float(e[test].max()),rms=float(np.sqrt(np.mean(e[test]**2))),pred=pred.tolist())
rows=[fit(deg,[]) for deg in range(2,8)]
# rank by training error only to keep withheld points genuinely withheld
def choose(ks):
 A=matrix(t,3,ks);c=np.linalg.lstsq(A[train],(x-base)[train],rcond=None)[0];return float(np.mean((A[train]@c-(x-base)[train])**2))
grid=np.linspace(.12,.88,39)
one=min(([a] for a in grid),key=choose)
two=min(([a,b] for a in grid for b in grid if b-a>.10),key=choose)
three=min(([a,b,c] for a in grid[::2] for b in grid[::2] for c in grid[::2] if b-a>.10 and c-b>.10),key=choose)
for k in [one,two,three]:rows.append(fit(3,k))
for r in rows:print({k:v for k,v in r.items() if k not in ['pred','coefficients']})
out={'axis':'reflection plane y=0','zrange':[lo,hi],'endpoints':[float(x[0]),float(x[-1])],'z':z.tolist(),'reference':x.tolist(),'fits':rows,'test':'held out every fourth evaluation point; breakpoint choice training only'}
Path('bow-stem-fits.json').write_text(json.dumps(out,separators=(',',':')))
