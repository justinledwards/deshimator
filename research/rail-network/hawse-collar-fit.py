import os
import numpy as np,math,json,gzip
from pathlib import Path
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
D=json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))));rid=np.array(D['faceRegion']);b=D['regions'][51]['model'];o=np.array(b['origin']);axis=np.array(b['axis']);U=np.cross(axis,[0,0,1]);U/=np.linalg.norm(U);V=np.cross(axis,U)
def stat(e):return dict(p95=float(np.percentile(abs(e),95)),max=float(max(abs(e))),rms=float(np.sqrt(np.mean(e*e))))
rows=[]
for id in [434,438]:
 Q=T[rid==id];P=np.unique(Q.reshape(-1,3),axis=0);A=P-o;x,y,z=A@U,A@V,A@axis;r=np.hypot(x,y);theta=np.arctan2(y,x);m=((np.arange(len(P))%2)==0)
 c=P[m].mean(0);_,_,n=np.linalg.svd(P[m]-c,full_matrices=False);plane=stat((P[~m]-c)@n[-1]);print(id,'plane',plane,'n',n[-1],flush=True)
 for mode,Y,X in [('axial plane/cone',z,np.stack([np.ones(len(r)),r,x,y],1)),('radius cylinder/cone',r,np.stack([np.ones(len(r)),z,x/np.maximum(r,1e-9),y/np.maximum(r,1e-9)],1)),('radial surface',z,np.stack([np.ones(len(r)),r,r*r,x,y,x*r,y*r],1)),('coaxial pure cone',r,np.stack([np.ones(len(r)),z],1))]:
  c=np.linalg.lstsq(X[m],Y[m],rcond=None)[0];e=stat(X[~m]@c-Y[~m]);print(mode,e,c,flush=True);rows.append({'region':id,'mode':mode,'fit':c.tolist(),'heldout':e})
Path('hawse-collar-fits.json').write_text(json.dumps(rows,indent=2))
