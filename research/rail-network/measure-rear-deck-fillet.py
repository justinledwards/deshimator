"""Test projected parent intersections and radius in transverse rear-wall
sections. Report evidence coverage, not classifier vote count."""
import os,json,gzip,numpy as np,math
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]),offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
def slices(T,y):
 d=T[:,:,1]-y;Q=T[(d.min(1)<0)&(d.max(1)>0)];P=[]
 for tri in Q:
  v=tri[:,1]-y;A=[]
  for i,j in [(0,1),(1,2),(2,0)]:
   if v[i]*v[j]<0:A.append(tri[i]+v[i]/(v[i]-v[j])*(tri[j]-tri[i]))
  if len(A)==2:P.extend(A)
 return np.unique(np.asarray(P).round(8),axis=0) if len(P) else np.empty((0,3))
def tree(T):
 P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(p)for p in P],I.reshape(-1,3).tolist(),all_triangles=True)
S=tree(T);M=json.load(open('whole-benchy-closed-candidate.json'));V=np.array(M['vertices']);F=np.array(M['faces']);B=tree(V[F]);rows=[]
for y in np.arange(-8.973,9,.25):
 # Local exact wall support observed above fillet, outside socket.
 W=slices(T[np.isin(rid,[711,810])],y);W=W[(W[:,2]>9.25)&(W[:,2]<10.5)&(W[:,0]<-26)]
 if len(W)<4:continue
 P=W[:,[0,2]];m,intercept=np.linalg.lstsq(np.c_[P[:,1],np.ones(len(P))],P[:,0],rcond=None)[0];n=np.array([1.,-m]);n/=np.linalg.norm(n);off=intercept*n[0];zdeck=8.5
 # Independent parent intersection; rolling arc tangent normals face air.
 def curve(r):
  z=zdeck+r;x=(off+r-n[1]*z)/n[0];C=np.array([x,z]);a=np.array([0.,-1.]);b=-n;ang=math.acos(np.clip(a@b,-1,1));v=(b-a*(a@b))/math.sin(ang);t=np.linspace(0,ang,27);q=C+r*(np.cos(t)[:,None]*a+np.sin(t)[:,None]*v);return np.c_[q[:,0],np.full(len(q),y),q[:,1]]
 # Fit candidate by source nearest distances in the actual local section,
 # and test independent interior arc samples (alternating fit/test).
 rs=np.linspace(.05,1.6,156);e=[]
 for r in rs:
  q=curve(r);e.append(np.mean([S.find_nearest(Vector(p))[3]**2 for p in q[1:-1:2]]))
 j=np.argmin(e);r=float(rs[j]);q=curve(r);test=q[2:-1:2];err=np.array([S.find_nearest(Vector(p))[3]for p in test]);prev=np.array([B.find_nearest(Vector(p))[3]for p in test]);rows.append({'y':float(y),'wallSlope':float(m),'wallIntercept':float(intercept),'projectedSharpX':float((off-n[1]*zdeck)/n[0]),'radius':r,'sourceP95':float(np.percentile(err,95)),'candidateP95':float(np.percentile(prev,95)),'arc':q.tolist()})
good=[r for r in rows if r['sourceP95']<.012 and .5<r['radius']<1.5]
print('station coverage',len(good),'/',len(rows),'radius median',np.median([q['radius']for q in good]),'source P95 range',np.percentile([q['sourceP95']for q in good],[0,50,95,100]),'candidate P95',np.percentile([q['candidateP95']for q in good],[0,50,95,100]),flush=True)
for q in rows[::5]:print(round(q['y'],3),q['radius'],round(q['sourceP95'],4),round(q['candidateP95'],4),flush=True)
Path('rear-deck-fillet-measurements.json').write_text(json.dumps({'stations':rows,'acceptedStations':len(good),'supportStations':len(rows),'scope':'Source parent-wall and floor projected rolling-circle test at 0.25 mm sections; no inference of entire perimeter coverage.'},indent=2))
