"""Recover actual parent surfaces of symmetric 2mm bow apex from measured
normal-plane side profiles. Predict virtual sharp stem and arc, rather than
lofting through the measured rounded apex."""
import numpy as np,json,math
from pathlib import Path
src=Path('front-apex-normal.py').read_text();exec(src[:src.index('rows=[]')])
out=[]
for z in np.linspace(.7,24.8,25):
 o=np.array([stem(z),0.,z]);t=np.array([stem(z+.001)-stem(z-.001),0,.002]);t/=np.linalg.norm(t);ex=np.array([t[2],0,-t[0]]);ey=np.array([0.,1,0]);S=cut(H,o,t);P=S.reshape(-1,3);P=np.stack([(P-o)@ex,(P-o)@ey],1)
 # Fit circle on a tiny independent apex interval, then locate where side
 # leaves that radius. This detects actual tangencies rather than applying
 # a 2mm radius to the entire width.
 q=np.unique(P[(abs(P[:,1])<.65)&(abs(P[:,0])<2)],axis=0);C,R,e=fit(q)
 p=P[(P[:,1]>.15)&(P[:,1]<3.5)&(P[:,0]>-3)]
 # trace nearest front-facing support at each sampled y; reject unrelated
 # far surfaces. Circle departure marks the actual parent side.
 ys=np.linspace(.2,3,121);xs=[]
 for y in ys:
  vals=[]
  for pa,pb in S:
   pa=np.array([(pa-o)@ex,(pa-o)@ey]);pb=np.array([(pb-o)@ex,(pb-o)@ey])
   if min(pa[1],pb[1])<=y<=max(pa[1],pb[1]) and abs(pa[1]-pb[1])>1e-10:
    v=pa[0]+(pb[0]-pa[0])*(y-pa[1])/(pb[1]-pa[1])
    if abs(v)<3:vals.append(v)
  xs.append(max(vals,default=np.nan))
 xs=np.array(xs);res=abs(np.hypot(xs-C,ys)-2.)
 # Detect sustained departure from round (rather than first tessellation blip).
 ids=np.where((ys>.55)&(res>.003)&np.isfinite(xs))[0]
 j=next((i for i in ids if i+2<len(res) and np.all(res[i:i+3]>.003)),None)
 if j is None:continue
 yt=ys[j];mask=(ys>=yt+.08)&(ys<=min(3,yt+1.4))&np.isfinite(xs)
 if sum(mask)<8:continue
 best=None
 for degree in [1,2,3]:
  co=np.polyfit(ys[mask][::2],xs[mask][::2],degree);dc=np.polyder(co);hold=abs(np.polyval(co,ys[mask][1::2])-xs[mask][1::2])
  # Tangency to mirrored parent: center y=0, distance 2 from actual side.
  def f(y):
   m=np.polyval(dc,y);return y+2*m/math.hypot(1,m)
  grid=np.linspace(.1,2.1,200);val=np.array([f(s) for s in grid]);ii=np.flatnonzero(val[:-1]*val[1:]<=0)
  if not len(ii):continue
  j0=ii[np.argmin(abs(grid[ii]-yt))];l,r=grid[j0],grid[j0+1];fl=f(l)
  for _ in range(35):
   m=(l+r)/2
   if f(m)*fl<=0:r=m
   else:l=m;fl=f(l)
  t0=(l+r)/2;slope=np.polyval(dc,t0);xx=np.polyval(co,t0);center=xx-2/math.hypot(1,slope)
  arc=p[(p[:,1]<t0*.96)&(p[:,1]>.22)];err=abs(np.hypot(arc[:,0]-center,arc[:,1])-2)
  if len(err)<3:continue
  score=np.percentile(hold,95)+np.percentile(err,95)+.0005*degree
  if best is None or score<best[0]:best=(score,degree,co,t0,center,np.percentile(hold,95),np.percentile(err,95))
 if best:
  score,deg,co,yt,cc,eh,ea=best;virtual=o+np.polyval(co,0)*ex
  row={'z':float(z),'degree':deg,'coeff':co.tolist(),'virtual':virtual.tolist(),'virtual_extension':float(np.polyval(co,0)),'tangent_y':float(yt),'predicted_center':float(cc),'measured_center':float(C),'parent_heldout_p95':float(eh),'arc_heldout_p95':float(ea)}
  print(row,flush=True);out.append(row)
Path('front-apex-parent-fits.json').write_text(json.dumps(out,indent=2))
