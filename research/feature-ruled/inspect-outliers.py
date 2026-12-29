import numpy as np,json,sys,math
d=json.load(open('/tmp/beny-cap-fit.json'));lookup={r['x']:r for r in d['stations']}
def dist2poly(points,q):
 u=q[:-1];v=q[1:]-u;t=np.clip(np.sum((points[:,None,:]-u)*v,axis=2)/np.maximum(np.sum(v*v,axis=1),1e-20),0,1)
 return np.sqrt(np.min(np.sum((points[:,None,:]-u-t[:,:,None]*v)**2,axis=2),axis=1))
err=[]
for x,q in d['sections']:
 p=np.array(lookup[x]['profile']);v=dist2poly(p,np.array(q))
 if v.max()>.08:err.append((x,float(v.max()),p[np.argmax(v)].tolist(),p[0].tolist(),p[-1].tolist()))
for a in sorted(err,key=lambda x:-x[1])[:40]:print(*a)
