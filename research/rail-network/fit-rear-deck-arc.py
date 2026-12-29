"""Directly fit the actual rolling arc, not the region's truncated endpoint.
Independent held-out samples and separate parent-wall measurements determine
radius, center and tangent support. No default fillet size."""
import numpy as np,json,os,gzip,math
from pathlib import Path
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]),offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
def points(T,y):
 d=T[:,:,1]-y;Q=T[(d.min(1)<0)&(d.max(1)>0)];P=[]
 for tri in Q:
  v=tri[:,1]-y
  for a,b in [(0,1),(1,2),(2,0)]:
   if v[a]*v[b]<0:P.append(tri[a]+v[a]/(v[a]-v[b])*(tri[b]-tri[a]))
 return np.unique(np.array(P).round(8),axis=0) if P else np.empty((0,3))
R=[]
for y in np.r_[np.arange(-7.83,-1.8,.25),np.arange(1.827,7.9,.25)]:
 P=points(T[rid==321],y);P=P[(P[:,0]<-25.74)&(P[:,0]>-26.78)&(P[:,2]>8.499)&(P[:,2]<9.21)][:,[0,2]]
 if len(P)<12:continue
 train=np.arange(len(P))%3!=0;A=P[train].mean(0);q=P[train]-A;s=np.linalg.lstsq(np.c_[2*q,np.ones(len(q))],np.sum(q*q,axis=1),rcond=None)[0];C=s[:2]+A;r=math.sqrt(max(0,s[2]+s[:2]@s[:2]));e=abs(np.linalg.norm(P[~train]-C,axis=1)-r)
 R.append({'y':float(y),'center':C.tolist(),'radius':float(r),'heldoutP95':float(np.percentile(e,95)),'samples':len(P)})
good=[q for q in R if q['heldoutP95']<.003 and .8<q['radius']<1.2]
C=np.median([q['center']for q in good],axis=0);r=float(np.median([q['radius']for q in good]));print('valid direct arc',len(good),'/',len(R),'center',C,'radius',r,'P95 heldout',np.percentile([q['heldoutP95']for q in good],95))
# Plane tangent constrained to the exact recovered arc; the deck tangent is
# on the actual z=8.5 floor. Fit the undisturbed wall direction separately
# (source local section line), then project that line back onto the circle.
D=json.load(open('rear-deck-fillet-measurements.json'));G=[q for q in D['stations']if q['sourceP95']<.012 and abs(q['y'])<7.5];m=float(np.median([q['wallSlope']for q in G]));n=np.array([1.,-m]);n/=np.linalg.norm(n)
# A known exact deck plane fixes z-center at radius above it. The source
# unconstrained fit is retained as evidence, not a source triangle.
deck=8.5;center=[float(C[0]),deck+r];t=(np.array(center)-r*n).tolist()
rec={'radius':r,'centerXZ':center,'wallNormalXZ':n.tolist(),'wallTangentXZ':t,'directFitCenterXZ':C.tolist(),'directStations':R,'validStations':len(good),'validSpan':[min(q['y']for q in good),max(q['y']for q in good)],'fadeY':[7.4,8.55],'pole':4.,'scope':'Independent rolling circle fit, exact deck tangent, projected tangent wall; center masked by socket, extrapolate original uninterrupted rear parent before reattaching socket.'}
Path('rear-deck-analytic-recipe.json').write_text(json.dumps(rec,indent=2));print('wall tangent',t,'wall projected',float(n@np.array(t)))
