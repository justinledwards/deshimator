"""Create a provisional native revolve and repeated pocket recipe from depth probes.
No STL triangles or source mesh are required by the replay."""
import sys,json,math
from pathlib import Path
import numpy as np
p=Path(sys.argv[-1]);d=json.load(open(p/'polar.json'));q=np.load(p/'polar-depth.npz')
# Relative feature scale; the dimensionless trial thresholds below are
# calibrated to radius, not absolute model units.
unit=d['largestRadius']/7.6341
D=q['depth']/unit;rr=q['radius']/unit;ang=q['angles'];Q=q['envelope']/unit;t=q['axial']/unit;lo,hi=np.array(d['axialLimits'])/unit;R=d['largestRadius']/unit
# Localized shallow depth removes back-wheel visibility outliers.
S=np.minimum(D,2.0);S-=np.median(S,axis=-1,keepdims=True)
rows=np.std(S,axis=-1)>.025
scores=[]
for n in range(2,17):
 k=np.arange(len(ang))+len(ang)/n;i=np.floor(k).astype(int)%len(ang);f=k-np.floor(k);a=S[...,i]*(1-f)+S[...,(i+1)%len(ang)]*f
 scores.append((float(np.sqrt(np.mean((S-a)[rows]**2))),n))
scores.sort();N=scores[0][1]
signal=float(np.sqrt(np.mean(S[rows]**2))) if np.any(rows) else 0
if signal<.025 or scores[0][0]>.45*signal or scores[0][0]>.65*scores[1][0]:
 raise ValueError('insufficient independent repeat evidence')
# Fold by interpolation so counts not divisible into 720 remain eligible.
period=round(len(ang)/N)
sample_grid=(np.arange(N)[:,None]+np.arange(period)[None,:]/period)*len(ang)/N
i=np.floor(sample_grid).astype(int)%len(ang);f=sample_grid-np.floor(sample_grid)
clipped=np.minimum(D,2.0)
fold=np.median(clipped[...,i]*(1-f)+clipped[...,(i+1)%len(ang)]*f,axis=2)
base=np.quantile(fold,.10,axis=-1)
variation=np.max(fold,axis=-1)-base
# Recover the axisymmetric face depth, then remove periodic pockets separately.
def simplify(a,tol):
 a=np.asarray(a)
 if len(a)<=2:return a
 dx=a[-1]-a[0]; L=np.dot(dx,dx);F=np.clip((a-a[0])@dx/max(L,1e-30),0,1)
 err=np.linalg.norm(a-(a[0]+F[:,None]*dx),axis=1);i=int(err.argmax())
 if err[i]<=tol:return a[[0,-1]]
 return np.concatenate([simplify(a[:i+1],tol)[:-1],simplify(a[i:],tol)])
qmed=np.nanmedian(Q,axis=1);klo=int(np.nanargmax(qmed[:len(t)//2]));khi=len(t)//2+int(np.nanargmax(qmed[len(t)//2:]))
# Use measured endpoints for actual radius maximum and profile connection.
outer=np.array([(r,z) for z,r in zip(t[klo:khi+1],qmed[klo:khi+1]) if np.isfinite(r)])
fronts=[]
for e,s in [(0,1),(1,-1)]:
 z=lo if e==0 else hi
 edge=outer[0 if e==0 else -1]
 a=np.array([[0,z+s*base[e,0]]]+[[float(r),float(z+s*h)] for r,h in zip(rr,base[e]) if r<edge[0]-.025]+[edge.tolist()])
 fronts.append(simplify(a,.018))
profile=np.concatenate([fronts[0][:-1],simplify(outer,.025),fronts[1][-2::-1]])
# Find one contiguous periodic pocket centered around its weighted peak.
# Construct section contour by sampling the depth field on rays from its centroid.
pockets=[]
for e,s in [(0,1),(1,-1)]:
 delta=fold[e]-base[e,:,None];mask=delta>.15
 weights=np.maximum(delta-.15,0)*rr[:,None]
 zangle=2*np.pi*np.arange(period)/(N*period)
 phase=np.angle(np.sum(weights*np.exp(1j*N*zangle)[None,:]))/N
 # Lift periodic angles to nearest branch around mean.
 shifted=(zangle-phase+np.pi/N)%(2*np.pi/N)-np.pi/N+phase
 if weights.sum()<=1e-12:raise ValueError('no periodic pocket on axial end')
 cx=float(np.sum(weights*rr[:,None]*np.cos(shifted)[None,:])/weights.sum())
 cy=float(np.sum(weights*rr[:,None]*np.sin(shifted)[None,:])/weights.sum())
 def sample(x,y):
  r=math.hypot(x,y);a=math.atan2(y,x)%(2*np.pi/N);j=a*N*period/(2*np.pi);j0=int(j)%period;fj=j-int(j)
  i=(r-rr[0])/(rr[1]-rr[0]);i0=int(math.floor(i));fi=i-i0
  if i0<0 or i0>=len(rr)-1:return 0.
  return float((delta[i0,j0]*(1-fj)+delta[i0,(j0+1)%period]*fj)*(1-fi)+(delta[i0+1,j0]*(1-fj)+delta[i0+1,(j0+1)%period]*fj)*fi)
 def outline(level):
  points=[]
  for a in np.linspace(0,2*np.pi,48,endpoint=False):
   dx,dy=np.cos(a),np.sin(a);L=0.;H=.02
   while H<4 and sample(cx+H*dx,cy+H*dy)>level:H+=.02
   for _ in range(12):
    m=(L+H)/2
    if sample(cx+m*dx,cy+m*dy)>level:L=m
    else:H=m
   points.append([cx+L*dx,cy+L*dy])
  return points
 peak=sample(cx,cy)
 if peak<.25:raise RuntimeError('no resolved repeated pocket center')
 # Offset outward section to cross the host face, then interpolate shrinking contours.
 levels=[.025,.20,.50,.85,1.15,min(peak*.92,1.35)]
 levels=sorted(set(x for x in levels if 0<x<peak*.98))
 sections=[{'depth':-.12,'xy':outline(levels[0])}]+[{'depth':float(h),'xy':outline(h)} for h in levels]
 # Close the deepest part with a small but nonzero section. Uncertainty explicit.
 last=sections[-1]['xy']
 if '--point-floor' in sys.argv:
  terminal=[[cx+.08*(x-cx),cy+.08*(y-cy)] for x,y in last]
 else:
  terminal=outline(peak*.985)
 sections.append({'depth':float(peak),'xy':terminal})
 pockets.append({'end':e,'sign':s,'axial':lo if e==0 else hi,'repeat':N,'phase':float(phase),'depth':float(peak),'sections':sections})
# Return to source units for kernel replay.
profile=profile*unit
for q in pockets:
 q['axial']*=unit;q['depth']*=unit
 for sec in q['sections']:
  sec['depth']*=unit;sec['xy']=[[x*unit,y*unit] for x,y in sec['xy']]
recipe={'schema':'measured.cad.radial-pocket.1','featureScale':unit,'relativeGoal':.00136,'axis':d['axis'],'axisOrigin':d['axisOrigin'],'basisU':d['basisU'],'basisV':d['basisV'],'profile':profile.tolist(),'pockets':pockets,'repeatScores':scores,'note':'Provisional native revolve + periodic loft cut candidates; no topology/accuracy acceptance implied.'}
(p/'recipe.json').write_text(json.dumps(recipe,indent=2,allow_nan=False))
print('repeat',N,'profile points',len(profile),'pocket depth',[x['depth'] for x in pockets], 'scores',scores[:4])
