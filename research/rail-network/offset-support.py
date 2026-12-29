import os
import json,numpy as np,math,gzip
from pathlib import Path
D=json.load(open('../feature-ruled/beny-cap-fit-20.json'))['top'];K=np.array(D['knots']);C=np.array(D['coeff'])
print(C.shape,len(K))
def basis(x,knot):
 x=np.asarray(x);N=np.stack([(x>=a)&(x<b) for a,b in zip(knot,knot[1:])],axis=1).astype(float)
 for deg in range(1,4):
  n=len(knot)-deg-1;new=np.zeros((len(x),n))
  for j in range(n):
   if knot[j+deg]>knot[j]:new[:,j]+=(x-knot[j])/(knot[j+deg]-knot[j])*N[:,j]
   if knot[j+deg+1]>knot[j+1]:new[:,j]+=(knot[j+deg+1]-x)/(knot[j+deg+1]-knot[j+1])*N[:,j+1]
  N=new
 N[np.isclose(x,knot[-1],rtol=0,atol=1e-10),-1]=1
 return N
x=np.linspace(K[0]+.0001,K[-1]-.0001,5000)
z=(basis(x,K)@C)[:,2];m=np.gradient(z,x)
ox=x+1.7*m/np.sqrt(1+m*m);oz=z-1.7/np.sqrt(1+m*m)
print('offset x nonmonotonic',sum(np.diff(ox)<=0), 'x range',ox.min(),ox.max(),flush=True)
R=json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))))
E=json.load(open('../surface-ledger/feature-surface-adjacency.json'))['edges']
for e in E:
 if 324 not in [e['feature_a'],e['feature_b']]:continue
 i=e['feature_a'] if e['feature_b']==324 else e['feature_b'];a=R['regions'][i]
 if a['surface']!='plane':continue
 n=np.array(a['model']['axis']);p=np.array(a['model']['origin']);dist=np.hypot(ox-p[0],oz-p[2]);k=np.argmin(dist)
 if n[2]<-.5 and abs(n[1])<.05:print(i,round(a['area'],2),np.round(p,3),np.round(n,3),round(dist[k],4),flush=True)
# Compare support lower-contact guide to predicted offset support, not fit.
Q=np.array(json.load(open('hull-contact-paths.json'))[0]['points']);d=[]
for p in Q:
 v=np.hypot(ox-p[0],oz-p[2]);d.append(float(v.min()))
for a in [-14,-10,-5,0,2,4,6,8,10,12,20,27]:
 v=np.array(d)[abs(Q[:,0]-a)<.35]
 if len(v): print('guide offset dist',a,len(v),np.percentile(v,[10,50,90]))
Path('offset-support.json').write_text(json.dumps({'x':x.tolist(),'top_z':z.tolist(),'offset_x':ox.tolist(),'offset_z':oz.tolist(),'nonmonotonic':int(sum(np.diff(ox)<=0))},separators=(',',':')))
