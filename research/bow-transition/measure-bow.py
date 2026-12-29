# Actual source-section and local curvature measurements; no guessed fillet.
import numpy as np,json,gzip,sys
src,report,out=sys.argv[sys.argv.index('--')+1:]
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')])
T=np.frombuffer(open(src,'rb').read(),dtype=dt,offset=84)['v'].astype(float)
data=json.load(gzip.open(report));rid=np.array(data['faceRegion'])
mask=(T[:,:,0].max(1)>27)&(T[:,:,2].max(1)>19)
T=T[mask];rid=rid[mask]
sections=[]
for y in [0.0001,.1,.25,.5,1,1.5,2,3,4,5]:
 sel=(T[:,:,1].min(1)<y)&(T[:,:,1].max(1)>y)
 t=T[sel];r=rid[sel];p=np.full((len(t),2,3),np.nan);cnt=np.zeros(len(t),int)
 for j in range(3):
  a,b=t[:,j,:],t[:,(j+1)%3,:]
  ii=np.flatnonzero((a[:,1]<y)!=(b[:,1]<y));u=(y-a[ii,1])/(b[ii,1]-a[ii,1]);p[ii,cnt[ii]]=a[ii]+u[:,None]*(b[ii]-a[ii]);cnt[ii]+=1
 p=p[cnt==2][:,:,[0,2]];r=r[cnt==2]
 w=(p[:,:,0].max(1)>27.0)&(p[:,:,1].max(1)>19.0);p=p[w];r=r[w]
 sections.append({'y':y,'segments':p.tolist(),'labels':r.tolist()})
 print('Y',y, 'max X',p[:,:,0].max())
 if y<.26:
  for a in sorted(set(r)):
   q=p[r==a];print(' region',a,'nseg',len(q),'x',q[:,:,0].min(),q[:,:,0].max(),'z',q[:,:,1].min(),q[:,:,1].max())
json.dump(sections,open(out,'w'))
