"""Measure outer side wall at several heights, before the ascent. Use
actual section intersections, not nearest vertices or current guides.
Unrounded top and bottom supports are independently extrapolated."""
import json,numpy as np,math,os
from pathlib import Path
recipe=json.load(open('closed-rail-angular-recipe.json'));ns={'recipe':recipe,'np':np,'math':math,'json':json,'R':recipe['radius'],'pole':recipe['pole']};src=Path('replay-closed-rail.py').read_text();exec(src[src.index("P=recipe['profile']"):src.index('P,F,nodes=mesh')],ns)
X,Z,SX,SZ=[ns[k]for k in ['X','Z','SX','SZ']]
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]),offset=84)['v'].astype(float)
C=json.load(open('closed-cap-global-guide.json'));B=np.array(C['vertices']).reshape(-1,C['ringSize'],3)
def slice_segments(T,x):
 d=T[:,:,0]-x;Q=T[(d.min(1)<0)&(d.max(1)>0)];p=[]
 for tri in Q:
  v=tri[:,0]-x;A=[]
  for i,j in [(0,1),(1,2),(2,0)]:
   if v[i]*v[j]<0:A.append(tri[i]+v[i]/(v[i]-v[j])*(tri[j]-tri[i]))
  if len(A)==2:p.append(A)
 return np.array(p)
def source_at(S,z,side):
 p=S[:,0];q=S[:,1];l=(p[:,2]-z)*(q[:,2]-z)<0;p=p[l];q=q[l];A=p+(z-p[:,2])[:,None]/(q[:,2]-p[:,2])[:,None]*(q-p)
 if not len(A):return np.nan
 return max(side*A[:,1])
def sample(L,x,side):
 D=np.roll(L,-1,axis=0);idx=np.where((L[:,0]-x)*(D[:,0]-x)<0)[0];q=L[idx]+((x-L[idx,0])/(D[idx,0]-L[idx,0]))[:,None]*(D[idx]-L[idx]);return q[np.argmax(side*q[:,1])]
rows=[]
for x in np.arange(3.637,12.75,.125):
 lo=np.interp(x,SX,SZ);hi=np.interp(x,X,Z);S=slice_segments(T,x)
 for side in [-1,1]:
  z=lo+(hi-lo)*np.array([.19,.29,.41,.5,.59,.71,.81]);y=np.array([source_at(S,p,side)for p in z])
  if not np.isfinite(y).all():continue
  A=np.c_[np.ones(len(z)),z-(hi+lo)/2];coeff=np.linalg.lstsq(A,y,rcond=None)[0];pred=A@coeff;res=np.max(abs(y-pred));yt=coeff[0]+coeff[1]*(hi-lo)/2;yb=coeff[0]-coeff[1]*(hi-lo)/2
  cb=sample(B[:,7],x,side);ct=sample(B[:,9],x,side)
  # Evaluate source support exactly at candidate tangency elevations.
  b=coeff[0]+coeff[1]*(cb[2]-(hi+lo)/2);t=coeff[0]+coeff[1]*(ct[2]-(hi+lo)/2)
  rows.append(dict(x=float(x),side=side,sourceLowerSharp=float(yb),sourceUpperSharp=float(yt),slope=float(coeff[1]),fitResidual=float(res),bottomShift=float(b-side*cb[1]),topShift=float(t-side*ct[1]),sourceBottomAtTangent=float(b),sourceTopAtTangent=float(t)))
for i in range(0,len(rows),8):
 r=rows[i];print(round(r['x'],3),'lower shift',round(r['bottomShift'],4),'upper shift',round(r['topShift'],4),'fit residual',round(r['fitResidual'],4),flush=True)
Path('incline-cap-support-measurements.json').write_text(json.dumps(rows,indent=2))
