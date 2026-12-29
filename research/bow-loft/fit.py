import numpy as np,json,sys
inp,out=sys.argv[sys.argv.index('--')+1:]
rows=json.load(open(inp))
rows=[r for r in rows if r['line_length']>.08 and len(r['points'])>=5]
def trainrow(r,degree):
 q=np.asarray(r['points']);z=(q[:,1]-20)/10
 return np.polynomial.chebyshev.chebfit(z,np.maximum(q[:,0],0)**2,degree)
def interp(x,a,b):
 i=max(0,min(len(a)-2,np.searchsorted(a,x)-1));h=a[i+1]-a[i];t=(x-a[i])/h;c=max(0,i-1);d=min(len(a)-1,i+2)
 m=(b[i+1]-b[c])/(a[i+1]-a[c]);n=(b[d]-b[i])/(a[d]-a[i])
 return (2*t**3-3*t*t+1)*b[i]+(t**3-2*t*t+t)*h*m+(-2*t**3+3*t*t)*b[i+1]+(t**3-t*t)*h*n
res=[]
for stride in [4,3,2]:
 training=rows[::stride];testing=[r for i,r in enumerate(rows) if i%stride!=0]
 X=np.array([r['x'] for r in training])
 for deg in [1,2,3]:
  co=np.array([trainrow(r,deg) for r in training])
  stats=[];all=[]
  for r in testing:
   if not X[0]<=r['x']<=X[-1]:continue
   p=np.asarray(r['points']);z=(p[:,1]-20)/10
   c=interp(r['x'],X,co);e=abs(np.sqrt(np.maximum(0,np.polynomial.chebyshev.chebval(z,c)))-p[:,0]);all.extend(e)
   stats.append([r['x'],float(np.percentile(e,95))])
  v={'stride':stride,'degree':deg,'coefficients':co.tolist(),'x':X.tolist(),'p95':float(np.percentile(all,95)),'within_0p1':float(np.mean(np.asarray(all)<=.1)),'stations':stats}
  res.append(v);print(stride,deg,v['p95'],v['within_0p1'],flush=True)
json.dump({'fits':res},open(out,'w'),separators=(',',':'))
