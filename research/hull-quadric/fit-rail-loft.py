"""Test upper gunwale underside and lower-hull guide as explicit loft boundaries.
Prototyped on measured positive-side sections; no claim about original CAD history.
Held-out stations are separate from training stations."""
import numpy as np,json,sys,time
source,railfile,out=sys.argv[sys.argv.index('--')+1:]
s=json.load(open(source));r=json.load(open(railfile))
# Existing cap measurements trace to the outer hull underneath cap.
rail=np.array([[v['x'],*v['profile'][-1]] for v in r if len(v['profile'])>2 and v['profile'][-1][0]>0])
rail=rail[np.argsort(rail[:,0])]
def rp(x):return np.array([np.interp(x,rail[:,0],rail[:,k]) for k in [1,2]])
rows=[]
for sec in s['verticalSections']:
 x=sec['x']
 if x<-26 or x>25:continue # endcaps/holes are separate hypotheses
 # Direct sections can fragment where upstream segmentation switches patches;
 # preserve each measured path, skip unresolved endpoints.
 pp=[]
 for p in sec['paths']:
  p=np.asarray(p)
  if len(p)<4:continue
  l=np.r_[0,np.cumsum(np.linalg.norm(np.diff(p,axis=0),axis=1))]
  if l[-1]<.2:continue
  ls=np.linspace(0,l[-1],max(2,int(l[-1]/.05)+1))
  q=np.stack([np.interp(ls,l,p[:,k]) for k in range(3)],1)
  pp.append(q)
 if not pp:continue
 p=np.concatenate(pp)
 p=p[p[:,1]>=-.02]
 if len(p)<30:continue
 bot=p[np.argmin(p[:,2])][1:]
 top=rp(x)
 if x<13 and bot[1]>.05:continue
 if x>14 and bot[0]>.15:continue
 dy=top[0]-bot[0];dz=top[1]-bot[1]
 if dy<1 or dz<2:continue
 t=(p[:,2]-bot[1])/dz
 w=(t>=.015)&(t<=.98);t=t[w];p=p[w]
 if len(t)<30 or t.min()>.15 or t.max()<.6:continue
 # Remove stray unrelated tiny regions below actual hull by robust positivity.
 v=(p[:,1]-bot[0])/dy
 rows.append({'x':x,'bottom':bot.tolist(),'railbase':top.tolist(),'maxT':float(t.max()),'points':np.stack([t,v,p[:,1]],1)})
train=rows[::2];test=rows[1::2]
def design(x,t,orderX,orderT):
 # Boundary-constrained correction to a loft (line segment). Fixed x range,
 # normalized vertical parameter. No unconstrained surface offsets.
 X=(x+0.5)/25
 return np.stack([t*(1-t)*X**i*t**j for i in range(orderX+1) for j in range(orderT+1)],1)
def stack(rows,ox,ot):
 q=[];v=[];w=[]
 for r in rows:
  p=r['points'];t=p[:,0];dy=r['railbase'][0]-r['bottom'][0]
  q.append(design(np.full(len(t),r['x']),t,ox,ot)*dy);v.append((p[:,1]-t)*dy)
 # equal arc length along sampled 1mm stations, not per vertex density.
 return np.concatenate(q),np.concatenate(v)
res=[]
for ox,ot in [(0,0),(0,2),(1,2),(2,2),(3,3),(5,3),(7,4)]:
 A,B=stack(train,ox,ot);c=np.linalg.lstsq(A,B,rcond=None)[0]
 At,Bt=stack(test,ox,ot);e=At@c-Bt
 res.append({'xDegree':ox,'verticalDegree':ot,'params':len(c),'coefficients':c.tolist(),'lateral_p95_mm':float(np.percentile(abs(e),95)),'lateral_mean_mm':float(np.mean(abs(e))),'within_0p1':float(np.mean(abs(e)<=.1))})
 print(res[-1],flush=True)
# Compact station profile recipes. Adjacent measured sections are blended
# with linear or nonuniform cubic Hermite interpolation. This tests the loft
# hypothesis without forcing a global high-degree polynomial.
def local_design(t,degree,free_top):
 cols=[t] if free_top else []
 cols.extend(t*(1-t)*np.polynomial.chebyshev.chebval(2*t-1,[0]*j+[1]) for j in range(degree+1))
 return np.stack(cols,1)
def coefficients(r,degree,free):
 p=r['points'];t=p[:,0]
 return np.linalg.lstsq(local_design(t,degree,free),p[:,1]-t,rcond=None)[0]
def interpolate(xx,cc,x,method):
 i=max(0,min(len(xx)-2,np.searchsorted(xx,x)-1))
 h=xx[i+1]-xx[i];t=(x-xx[i])/h
 if method=='linear':return (1-t)*cc[i]+t*cc[i+1]
 a=max(0,i-1);b=min(len(xx)-1,i+2)
 m0=(cc[i+1]-cc[a])/(xx[i+1]-xx[a]);m1=(cc[b]-cc[i])/(xx[b]-xx[i])
 return (2*t**3-3*t**2+1)*cc[i]+(t**3-2*t**2+t)*h*m0+(-2*t**3+3*t**2)*cc[i+1]+(t**3-t**2)*h*m1
local=[]
for degree in [1,2,3,4]:
 for free in [False,True]:
  xx=np.array([r['x'] for r in train]);cc=np.array([coefficients(r,degree,free) for r in train])
  for method in ['linear','cubic']:
   es=[];station=[]
   for r in test:
    if not(xx[0]<=r['x']<=xx[-1]):continue
    t=r['points'][:,0];dy=r['railbase'][0]-r['bottom'][0]
    c=interpolate(xx,cc,r['x'],method)
    e=abs((t+local_design(t,degree,free)@c-r['points'][:,1])*dy)
    es.extend(e);station.append({'x':r['x'],'p95_mm':float(np.percentile(e,95))})
   e=np.asarray(es);local.append({'degree':degree,'free_top':free,'interpolation':method,'train_x':xx.tolist(),'coefficients':cc.tolist(),'parameters':int(cc.size),'p95_mm':float(np.percentile(e,95)),'mean_mm':float(e.mean()),'within_0p1':float(np.mean(e<=.1)),'station':station})
   print('local',degree,free,method,round(float(np.percentile(e,95)),4),round(float(np.mean(e<=.1)),4),flush=True)
# Separate guide regeneration error from sweep error, and locate residuals
# by vertical coordinate. Source-only heldout station vertices do not define guides.
degree=4;free=True;xx=np.array([r['x'] for r in train]);cc=np.array([coefficients(r,degree,free) for r in train])
guides=np.array([r['bottom']+r['railbase'] for r in train])
# The aft bottom is an almost exact straight line, excluding the stern blend.
straight=np.array([[r['x'],r['bottom'][0]] for r in train if -23.3<=r['x']<=-.25])
line=np.polyfit(straight[:,0],straight[:,1],1)
aft_test=np.array([[r['x'],r['bottom'][0]] for r in test if -23.3<=r['x']<=-.25])
print('aft straight heldout max',float(np.max(np.abs(np.polyval(line,aft_test[:,0])-aft_test[:,1]))),'line',line,flush=True)
def predguide(x):
 g=interpolate(xx,guides,x,'cubic')
 # Exact straight-guide hypothesis, preserved for validation, not global y=0 clamp.
 if -23.3<=x<=-.25:g[0]=np.polyval(line,x);g[1]=0
 if x>=15:g[0]=0
 return g
def assess_guides(regen):
 vals=[];ss=[]
 for r in test:
  x=r['x'];p=r['points']
  if not xx[0]<=x<=xx[-1]:continue
  b=np.array(r['bottom']);a=np.array(r['railbase'])
  z=b[1]+p[:,0]*(a[1]-b[1]);y=p[:,2]
  g=predguide(x) if regen else np.array(r['bottom']+r['railbase'])
  t=np.clip((z-g[1])/(g[3]-g[1]),0,1)
  c=interpolate(xx,cc,x,'cubic')
  yh=g[0]+(g[2]-g[0])*(t+local_design(t,degree,free)@c)
  e=abs(y-yh)
  vals.extend(zip(p[:,0],e,np.full(len(e),x)))
  ss.append({'x':x,'p95':float(np.percentile(e,95)),'top_delta':float(np.linalg.norm(g[2:]-a)),'bottom_delta':float(np.linalg.norm(g[:2]-b))})
 v=np.array(vals);bins=[]
 for lo,hi in [(0,.1),(.1,.25),(.25,.5),(.5,.75),(.75,.9),(.9,1.01)]:
  e=v[(v[:,0]>=lo)&(v[:,0]<hi),1]
  bins.append({'t':[lo,hi],'n':len(e),'p95':float(np.percentile(e,95)),'mean':float(e.mean())})
 print('guide regen',regen,'p95',float(np.percentile(v[:,1],95)),'bins',bins,flush=True)
 return {'p95_mm':float(np.percentile(v[:,1],95)),'within_0p1':float(np.mean(v[:,1]<=.1)),'bins':bins,'stations':ss}
comparison={'measured_guides':assess_guides(False),'generated_guides':assess_guides(True)}
guide_recipe={'x':xx.tolist(),'guides':guides.tolist(),'coefficients':cc.tolist(),'degree':degree,'free_top':free,'aft_line':line.tolist(),'aft_line_interval':[-23.3,-.25],'stem_y_zero_from_x':15}
# On bow cross-sections the bottom is no longer on the flat z=0 plane:
# it is the smooth symmetry-axis stem. z behaves quadratically in y there.
# sqrt(t) is therefore the natural coordinate. Compare two families without
# forcing a radius where the original has a planar cut.
def bow_coord(t,x):
 return np.sqrt(np.maximum(t,0)) if x>=14.5 else t
def fit_new(r,degree):
 p=r['points'];t=bow_coord(p[:,0],r['x'])
 return np.linalg.lstsq(local_design(t,degree,True),p[:,1]-t,rcond=None)[0]
bow_variants=[]
for dd in [2,3,4,5]:
 c2=np.array([fit_new(r,dd) for r in train]);vals=[];stations=[]
 for r in test:
  x=r['x'];p=r['points']
  if not xx[0]<=x<=xx[-1]:continue
  b=np.array(r['bottom']);a=np.array(r['railbase']);z=b[1]+p[:,0]*(a[1]-b[1]);y=p[:,2]
  g=predguide(x)
  t0=np.clip((z-g[1])/(g[3]-g[1]),0,1);t=bow_coord(t0,x)
  sub=(xx>=14.5) if x>=14.5 else (xx<14.5)
  c=interpolate(xx[sub],c2[sub],x,'cubic')
  yh=g[0]+(g[2]-g[0])*(t+local_design(t,dd,True)@c)
  e=abs(y-yh);vals.extend(zip(p[:,0],e,np.full(len(e),x)));stations.append({'x':x,'p95':float(np.percentile(e,95))})
 v=np.array(vals);bins=[]
 for lo,hi in [(0,.1),(.1,.25),(.25,.5),(.5,.75),(.75,.9),(.9,1.01)]:
  e=v[(v[:,0]>=lo)&(v[:,0]<hi),1]
  bins.append({'t':[lo,hi],'n':len(e),'p95':float(np.percentile(e,95)),'mean':float(e.mean())})
 e=v[:,1]
 bow_variants.append({'degree':dd,'p95_mm':float(np.percentile(e,95)),'within_0p1':float(np.mean(e<=.1)),'bins':bins,'stations':stations,'coefficients':c2.tolist()})
 print('stem coordinate',dd,round(float(np.percentile(e,95)),5),bins,flush=True)
# For bow stations parameterize lateral width directly instead, and fit z(y)
# with zero first derivative at the symmetry axis. Evaluate nearest segment
# distance, not just lateral coordinate error (which exaggerates errors near
# horizontal tangency). Each source point still comes from heldout stations.
def zdesign(u,degree):
 return np.stack([u*u]+[u*u*(1-u)*np.polynomial.chebyshev.chebval(2*u-1,[0]*j+[1]) for j in range(degree+1)],1)
def fit_z(r,degree):
 p=r['points'];u=p[:,1];t=p[:,0]
 return np.linalg.lstsq(zdesign(u,degree),t,rcond=None)[0]
def segdistance(p,q):
 a=q[:-1];v=q[1:]-a
 w=p[:,None,:]-a[None,:,:]
 t=np.clip(np.einsum('ijk,jk->ij',w,v)/np.maximum(np.sum(v*v,1),1e-20),0,1)
 return np.sqrt(np.sum((w-t[:,:,None]*v)**2,2).min(1))
geom=[]
for variant in ['vertical','bow_sqrt','bow_lateral']:
 for dd in ([2,3,4] if variant=='bow_lateral' else [4]):
  if variant=='bow_lateral':
   cbow=np.array([fit_z(r,dd) for r in train if r['x']>=14.5])
  else:
   c2=np.array([fit_new(r,dd) for r in train])
  vals=[];stats=[]
  for r in test:
   x=r['x'];p=r['points']
   if not xx[0]<=x<=xx[-1]:continue
   b=np.array(r['bottom']);a=np.array(r['railbase']);z=b[1]+p[:,0]*(a[1]-b[1]);y=p[:,2]
   g=predguide(x);u=np.linspace(0,1,241)
   if variant=='bow_lateral' and x>=14.5:
    sub=xx>=14.5;c=interpolate(xx[sub],cbow,x,'cubic');g[0]=0
    v=zdesign(u,dd)@c
    q=np.stack([g[0]+(g[2]-g[0])*u,g[1]+(g[3]-g[1])*v],1)
   elif variant=='bow_sqrt' and x>=14.5:
    sub=xx>=14.5;c=interpolate(xx[sub],c2[sub],x,'cubic');q=np.stack([g[0]+(g[2]-g[0])*(u+local_design(u,dd,True)@c),g[1]+(g[3]-g[1])*u*u],1)
   else:
    c=interpolate(xx,cc,x,'cubic')
    q=np.stack([g[0]+(g[2]-g[0])*(u+local_design(u,degree,True)@c),g[1]+(g[3]-g[1])*u],1)
   e=segdistance(np.stack([y,z],1),q);vals.extend(zip(p[:,0],e,np.full(len(e),x)));stats.append({'x':x,'p95':float(np.percentile(e,95))})
  v=np.array(vals);e=v[:,1]
  b=v[v[:,0]<.1,1]
  result={'variant':variant,'degree':dd,'p95_mm':float(np.percentile(e,95)),'lower10_p95_mm':float(np.percentile(b,95)),'within_0p1':float(np.mean(e<=.1)),'stations':stats}
  if variant=='bow_lateral':result['bow_coefficients']=cbow.tolist()
  geom.append(result)
  print('section geometric',variant,dd,result['p95_mm'],result['lower10_p95_mm'],result['within_0p1'],flush=True)
# Intermediate boundary start is intentionally not forced at the rail
# classifier's patch transitions. Later trim fillet must be solved explicitly.
# Exact linear footprint test on the aft straight run.
b=np.array([[v['x'],v['bottom'][0]] for v in rows if -25<=v['x']<=0])
coef=np.polyfit(b[:,0],b[:,1],1)
print('aft bottom',coef,'maximum error',max(abs(np.polyval(coef,b[:,0])-b[:,1])))
o={'trainStations':len(train),'testStations':len(test),'rows':[{k:v for k,v in r.items() if k!='points'} for r in rows], 'aftBottomFit':coef.tolist(),'aftBottomMaxErrorMM':float(max(abs(np.polyval(coef,b[:,0])-b[:,1]))),'fits':res,'local_loft':local,'guide_comparison':comparison,'guide_recipe':guide_recipe,'bow_variants':bow_variants,'geometric_sections':geom}
open(out,'w').write(json.dumps(o,indent=2))
