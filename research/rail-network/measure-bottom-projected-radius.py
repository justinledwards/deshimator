import json,numpy as np,math
P=np.array(json.load(open('bottom-contact-paths.json'))[0]['points'])
for sign in [1,-1]:
 Q=P.copy();Q[:,1]*=sign
 side=Q[(Q[:,0]>-22.5)&(Q[:,0]<-15.5)&(Q[:,1]>0),:2]
 m,b=np.polyfit(side[:,0],side[:,1],1)
 rear=Q[(Q[:,0]<-24.99)&(Q[:,1]>0.1)&(Q[:,1]<4.5),:2];x=np.median(rear[:,0]);corner=np.array([x,m*x+b])
 A=Q[(Q[:,0]>x+.008)&(Q[:,0]<-23.37)&(Q[:,1]>4.8)&(Q[:,1]<m*Q[:,0]+b-.003),:2]
 r0=A.mean(0);Z=A-r0
 a=np.linalg.lstsq(np.c_[2*Z,np.ones(len(Z))],(Z*Z).sum(1),rcond=None)[0];C=a[:2]+r0;R=np.sqrt(a[2]+np.dot(a[:2],a[:2]));error=np.abs(np.linalg.norm(A-C,axis=1)-R)
 # exact tangency to both support lines with radius R; optimize 1D.
 direction=np.array([1,(m-np.sqrt(1+m*m))])
 rows=[]
 for rr in np.linspace(1.6,2.2,6001):
  cc=corner+rr*direction;err=np.abs(np.linalg.norm(A-cc,axis=1)-rr);rows.append((np.mean(err**2),rr,np.percentile(err,95),np.max(err)))
 best=min(rows);print('sign',sign,'N',len(A),'straight side m,b',m,b,'corner',corner,'unconstrained circle',R,'center',C,'p95',np.percentile(error,95),'tangent circle',best,'center',corner+best[1]*direction)
 # infer ellipse as general conic, principal radii (trimmed horizontal slice).
 xx=Z[:,0];yy=Z[:,1]
 c=np.linalg.lstsq(np.c_[xx*xx,2*xx*yy,yy*yy,xx,yy],np.ones(len(Z)),rcond=None)[0]
 M=np.array([[c[0],c[1]],[c[1],c[2]]]);center=-.5*np.linalg.solve(M,c[3:]);s=1+center@M@center;ev,U=np.linalg.eigh(M/s);print('ellipse axes',1/np.sqrt(ev),'center',center+r0)
