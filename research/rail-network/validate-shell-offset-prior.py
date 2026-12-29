"""Use discovered shell pairs to test radial-normal residual of an exact
normal offset against the independent fitted untrimmed parent."""
import json,gzip,os,numpy as np
from pathlib import Path
exec(Path('untrimmed-hull-parent.py').read_text())
G=json.load(open('discovered-shell-operations.json'))['shellCandidates'][0]
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
H=T[np.isin(rid,G['inner'])];N=np.cross(H[:,1]-H[:,0],H[:,2]-H[:,0]);ar=np.linalg.norm(N,axis=1);good=ar>1e-12;H=H[good];N=N[good]/ar[good,None];ar=ar[good]
rng=np.random.default_rng(17);i=rng.choice(len(H),20000,p=ar/ar.sum());u=np.sqrt(rng.random(len(i)));v=rng.random(len(i));P=H[i,0]*(1-u[:,None])+H[i,1]*(u*(1-v))[:,None]+H[i,2]*(u*v)[:,None];N=N[i]
Q=P-G['thickness']*N
a=np.arctan2(Q[:,1],Q[:,0]-pole);top,*_=radii(a);v=Q[:,2]/top[:,2]
Y=untrimmed(a,v);nr=outward(a,v)
E=np.linalg.norm(Q-Y,axis=1);E2=abs(((Q-Y)*nr).sum(1))
def stat(e):return {'p95':float(np.percentile(e,95)),'median':float(np.median(e)),'max':float(max(e)),'within0p1':float(np.mean(e<=.1))}
for l,h in [(-1e6,-20),(-20,0),(0,4),(4,10),(10,20),(20,1e6)]:
 m=(P[:,0]>=l)&(P[:,0]<h);print('region',l,h,int(sum(m)),stat(E2[m]),flush=True)
q={'thickness':G['thickness'],'samples':len(P),'radial':stat(E),'normal':stat(E2),'outsideOriginalTrim':int(np.sum(v>1))}
print(q,flush=True);Path('shell-offset-prior-validation.json').write_text(json.dumps(q,indent=2))
