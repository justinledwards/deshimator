import numpy as np,json
D=json.load(open('stern-support-profile.json'));a=np.array(D['train']);b=np.array(D['test']);c=np.array(D['test_far'])
o=a.mean(0);s=np.ptp(a,axis=0).max()/2
def mat(P):
 p=(P-o)/s;x,z=p.T;return np.stack([x*x,x*z,z*z,x,z,np.ones(len(x))],1)
def grad(P,k):
 p=(P-o)/s;x,z=p.T;return np.stack([2*k[0]*x+k[1]*z+k[3],k[1]*x+2*k[2]*z+k[4]],1)/s
def fit(P):
 M=mat(P);w=np.ones(len(P))
 for _ in range(8):
  _,v=np.linalg.eigh((M*w[:,None]).T@M);k=v[:,0];g=np.linalg.norm(grad(P,k),axis=1);w=1/np.maximum(g,.01)**2;w/=w.mean()
 return k
def stat(P,k):
 e=abs(mat(P)@k)/np.maximum(np.linalg.norm(grad(P,k),axis=1),1e-9);return {'p95':float(np.percentile(e,95)),'max':float(max(e))}
for low in [0,.1,.5,1.0]:
 tr=a[::2];tr=tr[tr[:,1]>=low];k=fit(tr);print(low,'conic',k,'heldout',stat(b[b[:,1]>=low],k),'far',stat(c[c[:,1]>=low],k))
