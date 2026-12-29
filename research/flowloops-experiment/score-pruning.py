import json,random,math,statistics
from pathlib import Path
D=json.load(open('bow-stem-fits.json'));z=D['z'];x=D['reference']
# Candidate operations: remove knot, merge adjacent controls, or reduce polynomial
# degree. For this pilot compare only the observed structural operations.
# Paired moving-block bootstrap preserves local correlation among validation
# errors. The support is the empirical fraction of resamples satisfying BOTH
# a tolerance and an allowed loss relative to the currently richer candidate.
# Neither this metric nor the bootstrap is a calibrated probability of CAD intent.
def quantile(a,q):return sorted(a)[int((len(a)-1)*q)]
ids=list(range(2,len(z),4));rng=random.Random(392)
variants=[r for r in D['fits'] if r['degree']==3]
variant={len(r['knots']):r for r in variants}
rows=[]
for richer,smaller in [(2,1),(1,0),(3,2)]:
 a=variant[richer];b=variant[smaller]
 E=[abs(a['pred'][i]-x[i]) for i in ids];F=[abs(b['pred'][i]-x[i]) for i in ids]
 for tol in [.005,.01,.1]:
  # Use paired resampled contiguous blocks (20 source positions each).
  # The absolute allowed accuracy loss is a user-tunable fraction of tolerance.
  hits=0;delta=.25*tol
  for _ in range(1000):
   si=[]
   while len(si)<len(ids):
    j=rng.randrange(len(ids)-9);si.extend(range(j,j+10))
   si=si[:len(ids)]
   pe,pf=quantile([E[i] for i in si],.95),quantile([F[i] for i in si],.95)
   hits+=pf<=tol and pf-pe<=delta
  rows.append(dict(operation='remove one spline knot',from_knots=richer,to_knots=smaller,p95_richer=a['p95'],p95_simpler=b['p95'],target=tol,allowed_loss=delta,bootstrap_support=hits/1000))
print(*rows,sep='\n')
Path('bow-stem-prune-scores.json').write_text(json.dumps(rows,indent=2))
