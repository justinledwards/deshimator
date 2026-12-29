"""Quick hypothesis comparison: error coherent along S sweep guide vs world X.
Fit a single localized profile correction; use a distinct held-out sample.
No new geometry credited or committed."""
import json,numpy as np
src=open('tangent-loft-network.py').read();exec(src[:src.index('# Single joint solve')])
row=next(r for r in json.load(open('tangent-loft-fits.json')) if r['controls']==130)
c=np.array(row['coeff']);e=y-design(a,v,row['radial_knots'],row['profile_degree'])@c;et=yt-design(at,vt,row['radial_knots'],row['profile_degree'])@c
xTop=top_at(a)[0][:,0];xtTop=top_at(at)[0][:,0]
# Track the error in actual physical coordinates, and top-guide coordinates.
print('baseline',stat(et*wt),flush=True)
m=abs(e*w)>.10;print('large error counts',sum(m),'world x',np.percentile(ptrain[m,0],[0,25,50,75,100]),'guide x',np.percentile(xTop[m],[0,25,50,75,100]),flush=True)
def F(x,v,center,width,skew):
 q=(x+skew*(1-v)-center)/width;am=np.exp(-.5*q*q)*v*(1-v)**2
 return np.stack([am,am*(2*v-1),am*(2*v-1)**2],1)
rows=[]
for name,x,xt in [('world',ptrain[:,0],ptest[:,0]),('sweep-guide',xTop,xtTop)]:
 best=None
 for center in np.linspace(7,15,17):
  for width in [.4,.8,1.5,2.4]:
   for skew in [-4,-2,0,2,4]:
    B=F(x,v,center,width,skew);W=np.maximum(w,.15);c=np.linalg.lstsq(B*W[:,None],e*W,rcond=None)[0]
    loss=float(np.mean(((e-B@c)*w)**2))
    if best is None or loss<best[0]:best=(loss,center,width,skew,c)
 loss,center,width,skew,c=best;v0=stat((et-F(xt,vt,center,width,skew)@c)*wt)
 q={'mode':name,'center':float(center),'width':width,'skew':skew,'coeff':c.tolist(),'heldout_normal_proxy':v0,'train_rms':float(np.sqrt(loss))};print(q,flush=True);rows.append(q)
Path('swept-s-hypothesis-test.json').write_text(json.dumps(rows,indent=2))
