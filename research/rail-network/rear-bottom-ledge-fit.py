"""Independent rear underside parent fit in cross-sections; region 324
is the detected rolling hull/ledge transition, not the vertical cap."""
import json,numpy as np,gzip,math,os
from pathlib import Path
recipe=json.load(open('closed-rail-angular-recipe.json'));ns={'recipe':recipe,'np':np,'math':math,'json':json,'R':recipe['radius'],'pole':recipe['pole']};src=Path('replay-closed-rail.py').read_text();exec(src[src.index("P=recipe['profile']"):src.index('P,F,nodes=mesh')],ns)
X,Z,M,N,SX,SZ=[ns[x] for x in ['X','Z','M','N','SX','SZ']]
D=json.load(gzip.open(os.environ['BENCHY_REPORT']));rid=np.array(D['faceRegion']);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]),offset=84)['v'].astype(float)
# Get all piecewise-linear section endpoints from the source. Independent
# of the previous loft and no assumption that the stern width is constant.
def slice_pts(T,axis,p):
 v=T[:,:,axis]-p;mask=(v.min(1)<0)&(v.max(1)>0);P=[]
 for tri,d in zip(T[mask],v[mask]):
  for a,b in [(0,1),(1,2),(2,0)]:
   if d[a]*d[b]<0:P.append(tri[a]+d[a]/(d[a]-d[b])*(tri[b]-tri[a]))
 return np.unique(np.round(P,9),axis=0)
rows=[]
for y in np.linspace(-9.25,9.25,75)+.0037:
 pts=slice_pts(T[rid==324],1,y);pts=pts[pts[:,0]<-26]
 if len(pts)<8: continue
 P=pts[:,[0,2]];a=P.mean(0);q=P-a;sol=np.linalg.lstsq(np.c_[2*q,np.ones(len(q))],np.sum(q*q,axis=1),rcond=None)[0];C=sol[:2]+a;radius=math.sqrt(max(0,sol[2]+np.dot(sol[:2],sol[:2])))
 radial=np.linalg.norm(P-C,axis=1);err=abs(radial-radius);sweep=np.ptp(np.unwrap(np.arctan2(q[:,1],q[:,0])))
 # Fixed-radius center fit, held-out samples, verify that the arc actually
 # supports this radius, rather than selecting a partial source boundary.
 R=.2;train=np.arange(len(P))%3!=0
 cf=C.copy()
 for _ in range(12):
  d=cf-P[train];l=np.linalg.norm(d,axis=1);cf-=np.linalg.lstsq(d/l[:,None],l-R,rcond=None)[0]
 e=abs(np.linalg.norm(P[~train]-cf,axis=1)-R)
 xt=np.interp(cf[0],SX,X);m=np.interp(xt,X,M);n=np.array([-m,1.]);n/=np.linalg.norm(n);L=cf+R*n
 gap=L[1]-np.interp(L[0],SX,SZ)
 rows.append(dict(y=float(y),center=cf.tolist(),unconstrainedRadius=float(radius),heldoutP95=float(np.percentile(e,95)),ledge=L.tolist(),ledgeGap=float(gap),count=len(P)))
for row in rows[::5]:print(round(row['y'],3),np.round(row['ledge'],5),round(row['unconstrainedRadius'],5),round(row['heldoutP95'],5),round(row['ledgeGap'],5))
Path('rear-bottom-ledge-fit.json').write_text(json.dumps(rows,indent=2))
