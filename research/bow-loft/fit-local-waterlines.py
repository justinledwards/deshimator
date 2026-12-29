import numpy as np,json,sys
inp,out=sys.argv[sys.argv.index('--')+1:]
rows=json.load(open(inp))
def sections(rows):
 out=[]
 for r in rows:
  p=np.asarray(r['points']);p=p[p[:,0]>=0];p=p[np.argsort(p[:,0])]
  if len(p)<6:continue
  y,ind=np.unique(np.round(p[:,0],5),return_inverse=True)
  x=np.array([np.median(p[ind==i,1]) for i in range(len(y))])
  if y[0]>.20:continue
  if len(y)<5:continue
  # Stem symmetry: even horizontal profile. Interpolate in physical width.
  if y[0]>1e-8:y=np.r_[0,y];x=np.r_[x[0],x]
  out.append({'z':r['x'],'y':y,'x':x,'p':p})
 return out
A=sections(rows)
def E(r,y):
 yy=r['y'];xx=r['x'];v=np.interp(y,yy,xx)
 right=y>yy[-1]
 v[right]=xx[-1]+(y[right]-yy[-1])*(xx[-1]-xx[-2])/max(yy[-1]-yy[-2],1e-6)
 return v
def inter(rows,z,y,cubic):
 zz=np.array([r['z'] for r in rows]);i=max(0,min(len(rows)-2,np.searchsorted(zz,z)-1));t=(z-zz[i])/(zz[i+1]-zz[i]);a,b=E(rows[i],y),E(rows[i+1],y)
 if not cubic:return a*(1-t)+b*t
 h=zz[i+1]-zz[i];lo=max(i-1,0);hi=min(i+2,len(rows)-1)
 m=(b-E(rows[lo],y))/(zz[i+1]-zz[lo]);n=(E(rows[hi],y)-a)/(zz[hi]-zz[i])
 return (2*t**3-3*t*t+1)*a+(t**3-2*t*t+t)*h*m+(-2*t**3+3*t*t)*b+(t**3-t*t)*h*n
def simplify(y,x,tol):
 if len(y)<=2:return y,x
 a=np.array([y[0],x[0]]);b=np.array([y[-1],x[-1]]);P=np.stack([y,x],1);v=b-a;d=np.linalg.norm(P-a-np.clip(((P-a)@v)/max(v@v,1e-20),0,1)[:,None]*v,axis=1);i=np.argmax(d)
 if d[i]<=tol:return y[[0,-1]],x[[0,-1]]
 a,b=simplify(y[:i+1],x[:i+1],tol);c,d=simplify(y[i:],x[i:],tol);return np.r_[a[:-1],c],np.r_[b[:-1],d]
fits=[]
for stride in [4,3,2]:
 tr0=A[::stride];te=[r for i,r in enumerate(A) if i%stride!=0]
 for tol in [.003,.01,.025]:
  tr=[]
  for r in tr0:
   y,x=simplify(r['y'],r['x'],tol);tr.append({'z':r['z'],'y':y,'x':x})
  for cubic in [False,True]:
   es=[];stations=[]
   for r in te:
    if not tr[0]['z']<=r['z']<=tr[-1]['z']:continue
    p=r['p'];e=abs(inter(tr,r['z'],p[:,0],cubic)-p[:,1]);es.extend(e);stations.append([r['z'],float(np.percentile(e,95))])
   es=np.asarray(es);f={'stride':stride,'tol':tol,'cubic':cubic,'p95':float(np.percentile(es,95)),'within_0p1':float(np.mean(es<=.1)),'controls':sum(len(r['x']) for r in tr),'stations':stations,'profiles':[{'z':r['z'],'y':r['y'].tolist(),'x':r['x'].tolist()} for r in tr]}
   fits.append(f);print(stride,tol,cubic,f['p95'],f['within_0p1'],f['controls'],flush=True)
json.dump(fits,open(out,'w'),separators=(',',':'))
