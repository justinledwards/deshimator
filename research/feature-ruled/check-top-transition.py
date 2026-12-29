# Reuse exact section extraction; don't run its measurement loop.
import sys
exec(open('measure-cap.py').read().split('def measure(x):')[0])
for x in [9.80031,9.90031,10.00031,10.10031,10.20031]:
 a,nn,rr,tt=cut(x);z=a[tt,:,1].max()
 cand=(a[:,:,1].min(1)>z-.008)&(a[:,:,1].max(1)<z+.008)&(np.abs(nn[:,1])<.035)&(nn[:,2]>.1)
 lens=np.linalg.norm(a[:,1]-a[:,0],axis=1)
 print('x',x,'top range',round(a[cand,:,0].min(),5),round(a[cand,:,0].max(),5),'z spread',round(float(np.ptp(a[cand,:,1])),6),'candidate count',int(cand.sum()))
 for id in sorted(set(rr[cand])):
  g=cand&(rr==id);p=a[g];nr=nn[g]
  print(id,'n',int(g.sum()),'length',round(float(lens[g].sum()),4),'y-normal max',round(float(np.max(np.abs(nr[:,1]))),6),'z range',round(float(np.ptp(p[:,:,1])),6),'slopes',np.round([-np.min(nr[:,0]/nr[:,2]),-np.max(nr[:,0]/nr[:,2])],4))
