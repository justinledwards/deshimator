import os
"""Identify bore and its rounded parent transitions; probe axes from source
cylinder, not world planes. Radius fits here are evidence, not final recipe."""
import numpy as np,json,gzip,math
from pathlib import Path
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')])
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);D=json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))));rid=np.array(D['faceRegion'])
b=D['regions'][51]['model'];o=np.array(b['origin']);axis=np.array(b['axis']);U=np.cross(axis,[0,0,1]);U/=np.linalg.norm(U);V=np.cross(axis,U)
def cut(Q,o,t):
 d=(Q-o)@t;mask=(d.min(1)<0)&(d.max(1)>0);Q=Q[mask];d=d[mask];n=np.full((len(Q),2,3),np.nan);cnt=np.zeros(len(Q),int)
 for j in range(3):
  a,b=Q[:,j],Q[:,(j+1)%3];da,db=d[:,j],d[:,(j+1)%3];ii=np.flatnonzero((da<0)!=(db<0));u=-da[ii]/(db[ii]-da[ii]);n[ii,cnt[ii]]=a[ii]+u[:,None]*(b[ii]-a[ii]);cnt[ii]+=1
 return n[cnt==2]
def circle(p):
 c0=p.mean(0);q=p-c0;c=np.linalg.lstsq(np.c_[2*q,np.ones(len(q))],(q*q).sum(1),rcond=None)[0];C=c[:2]+c0;R=np.sqrt(c[2]+(c[:2]**2).sum());e=abs(np.linalg.norm(p-C,axis=1)-R);return C,R,np.percentile(e,95)
rows=[]
for th in np.linspace(0,2*math.pi,24,endpoint=False):
 E=U*math.cos(th)+V*math.sin(th);N=np.cross(axis,E)
 row={'theta':float(th),'parts':[]}
 for i in [51,434,438,576]:
  seg=cut(T[rid==i],o,N);P=np.stack([(seg-o)@E,(seg-o)@axis],2);P=P[(P[:,:,0].mean(1)>1.65)&(P[:,:,0].mean(1)<4)&(abs(P[:,:,1].mean(1))<6)]
  if len(P)==0:continue
  p=np.unique(P.reshape(-1,2),axis=0);q={'region':i,'segments':P.tolist(),'n':len(P),'min':p.min(0).tolist(),'max':p.max(0).tolist()}
  if len(p)>4 and i in [434,438]:
   C,R,e=circle(p);q.update(center=C.tolist(),radius=float(R),p95=float(e))
  row['parts'].append(q)
 rows.append(row)
 print('theta',round(th,2),[(q['region'],round(q.get('radius',0),4),round(q.get('p95',0),4),q['min'],q['max']) for q in row['parts'] if q['region']!=576],flush=True)
Path('hawse-profiles.json').write_text(json.dumps({'origin':o.tolist(),'axis':axis.tolist(),'basis_u':U.tolist(),'basis_v':V.tolist(),'boreRadius':b['radius'],'sections':rows},separators=(',',':')))
