"""Fit rear inner lip arcs directly in the plane normal to the straight
rear rail. Extract only the actual curved rim between measured parents."""
import numpy as np,json,gzip,math,os
from pathlib import Path
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]),offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion']);rows=[]
for y in np.arange(-8.6,8.6,.25)+.013:
 Q=T[rid==322];d=Q[:,:,1]-y;Q=Q[(d.min(1)<0)&(d.max(1)>0)];pts=[]
 for tri in Q:
  v=tri[:,1]-y
  for a,b in [(0,1),(1,2),(2,0)]:
   if v[a]*v[b]<0:pts.append(tri[a]+v[a]/(v[a]-v[b])*(tri[b]-tri[a]))
 P=np.array(pts);P=P[(P[:,0]>-27.31)&(P[:,0]<-26.95)&(P[:,2]>10.58)&(P[:,2]<10.75)][:,[0,2]] if len(P) else np.empty((0,2));P=np.unique(P.round(8),axis=0)
 if len(P)<7:continue
 train=np.arange(len(P))%3!=0;A=P[train].mean(0);q=P[train]-A;s=np.linalg.lstsq(np.c_[2*q,np.ones(len(q))],np.sum(q*q,axis=1),rcond=None)[0];C=s[:2]+A;r=math.sqrt(max(0,s[2]+s[:2]@s[:2]));e=abs(np.linalg.norm(P[~train]-C,axis=1)-r);rows.append({'y':float(y),'center':C.tolist(),'radius':r,'heldoutP95':float(np.percentile(e,95)),'count':len(P)})
valid=[r for r in rows if .14<r['radius']<.26 and r['heldoutP95']<.002]
print('direct arc stations',len(valid),'/',len(rows),'median r',np.median([r['radius']for r in valid]),'center',np.median([r['center']for r in valid],axis=0),'heldoutP95',np.percentile([r['heldoutP95']for r in valid],95))
Path('rear-inner-lip-arc-evidence.json').write_text(json.dumps({'valid':len(valid),'measured':len(rows),'rows':rows},indent=2))
