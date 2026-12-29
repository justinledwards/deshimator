"""Automated radius search over a continuous rolling surface. The radius
candidates are scaled by the smaller parent curvature radius and socket
radius, not by a fixed millimetre table. Use coherent path support and
source error to identify radius, then re-evaluate the winner at full density.
Research prototype; requires the upstream detected parent operation graph."""
import os,json,numpy as np,math
from pathlib import Path
src=Path('solve-socket-rounded-parent.py').read_text()
# Reuse the pure projected-cylinder/parent operations and offset tracing.
# Coarse grid during model selection, full grid for final verification.
prefix=src[:src.index('results={}')]
prefix=prefix.replace('n=720;m=420','n=GRID_ANGLE;m=GRID_HEIGHT').replace('tt=np.linspace(-1.2,2.22,m+1)','tt=np.linspace(LOW_T,HIGH_T,m+1)')
GRID_ANGLE=180;GRID_HEIGHT=110;LOW_T=0.;HIGH_T=0.
exec(prefix)
scale=min(rr,R);diag=float(np.linalg.norm(T.reshape(-1,3).max(0)-T.reshape(-1,3).min(0)));tol=.00021*diag
# Parent interval inferred from socket's lower outer extent and the upper
# wall support. Allow extension above it so discontinuation is observed.
LOW_T=S['OuterBase']-.35*R;top=json.load(open('rear-inner-lip-recipe.json'))['wallTangentXZ'][1];HIGH_T=min(S['LipStart'],(top+.45*R-o[2])/d[2])
def evaluate(f,stride=2):
 paths=trace(f);out=[]
 for p in paths:
  ps=p[::stride];ps=np.r_[ps,p[-1:]] if not np.array_equal(ps[-1],p[-1])else ps
  c=np.array([pos(a,t,f)for a,t in ps]);length=np.linalg.norm(np.diff(c,axis=0),axis=1)
  scores=[]
  for a,t in ps:
   Q=arc(a,t,f);e=np.array([tree.find_nearest(Vector(x))[3]for x in Q]);scores.append(float(np.percentile(e,95)))
  scores=np.array(scores);mid=(scores[:-1]+scores[1:])/2;good=mid<=tol;total=float(length.sum());covered=float(length[good].sum())
  # Only the longest coherent run counts, never disjoint false-positive
  # hits on unrelated nearby surfaces.
  best=0.;run=0.
  for q,b in zip(length,good):
   run=run+q if b else 0.;best=max(best,run)
  out.append({'path':p.tolist(),'scores':scores.tolist(),'length':total,'coherentLength':best,'coveredLength':covered,'median':float(np.median(scores)),'p90':float(np.percentile(scores,90))})
 q=max(out,key=lambda q:(q['coherentLength'],-q['median'])) if out else None
 return {'radius':float(f),'coherentLength':q['coherentLength'] if q else 0.,'coverage':q['coveredLength']/q['length'] if q else 0.,'median':q['median'] if q else 1e6,'path':q}
trials=[]
def add(values):
 for f in values:
  if any(abs(r['radius']-f)<1e-7 for r in trials):continue
  r=evaluate(float(f));trials.append(r);print(round(f,5),round(r['coherentLength'],4),round(r['coverage'],3),round(r['median'],5),flush=True)
def rank(r):return (r['coherentLength'],-r['median'])
# Geometric candidates relative to the parent, with two refinement passes.
add(scale*np.geomspace(.035,.65,12))
for width in [.055,.015,.004]:
 best=max(trials,key=rank)
 add(np.linspace(max(scale*.01,best['radius']-scale*width),best['radius']+scale*width,7))
best=max(trials,key=rank);GRID_ANGLE=720;GRID_HEIGHT=420
# High-resolution candidate confirmation. Select by median error among
# neighboring radii with comparable coherent support, to avoid preferring
# a longer but less accurate path due to edge effects.
cand=[q for q in trials if q['coherentLength']>=best['coherentLength']*.985];best=min(cand,key=lambda q:q['median'])
final=evaluate(best['radius'],3)
Path('socket-automatic-radius-search.json').write_text(json.dumps({'scale':scale,'tolerance':tol,'interval':[LOW_T,HIGH_T],'coarseToFine':[{k:v for k,v in q.items()if k!='path'}for q in trials],'selected':final},separators=(',',':')))
print('AUTOMATIC WINNER',final['radius'],'coherent length',final['coherentLength'],'coverage',final['coverage'],'median',final['median'],flush=True)
