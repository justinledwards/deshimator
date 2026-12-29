import os
"""Predict the deck longitudinal support from three analytic planes and
two 1mm tangent bends; validate actual source deck triangles and fillets."""
import json,gzip,numpy as np,math
from pathlib import Path
D=json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))))
def line(ids):
 rows=[D['regions'][i]['model'] for i in ids];m=np.mean([-p['axis'][0]/p['axis'][2] for p in rows]);b=np.mean([p['origin'][2]-m*p['origin'][0] for p in rows]);return m,b
m0,b0=line([20]);m1,b1=line([21,22]);m2,b2=line([19,32])
def normal(m,b):return np.array([-m,1.])/math.hypot(1,m),b/math.hypot(1,m)
n0,d0=normal(m0,b0);n1,d1=normal(m1,b1);n2,d2=normal(m2,b2);R=1.
C1=np.linalg.solve(np.stack([n0,n1]),[d0+R,d1+R]);C2=np.linalg.solve(np.stack([n1,n2]),[d1-R,d2-R])
P0=C1-R*n0;P1=C1-R*n1;P2=C2+R*n1;P3=C2+R*n2
print('centers',C1,C2,'tangent points',P0,P1,P2,P3,flush=True)
def top(x):
 if x<P0[0]:return m0*x+b0
 if x<P1[0]:return C1[1]-math.sqrt(max(0,R*R-(x-C1[0])**2))
 if x<P2[0]:return m1*x+b1
 if x<P3[0]:return C2[1]+math.sqrt(max(0,R*R-(x-C2[0])**2))
 return m2*x+b2
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(D['faceRegion']);P=T[np.isin(rid,[20,21,22,19,32,232,235,233,236])].reshape(-1,3)
e=abs(np.array([top(x) for x in P[:,0]])-P[:,2]);print('validation n',len(P),'P95',np.percentile(e,95),'max',max(e),flush=True)
for name,ids in [('lower',[232,235]),('upper',[233,236])]:
 p=T[np.isin(rid,ids)].reshape(-1,3);e=abs(np.array([top(x) for x in p[:,0]])-p[:,2]);print(name,'P95',np.percentile(e,95),'max',max(e),flush=True)
Path('deck-profile-recipe.json').write_text(json.dumps({'rear':[float(m0),float(b0)],'ramp':[float(m1),float(b1)],'bow':[float(m2),float(b2)],'radius':R,'centers':[C1.tolist(),C2.tolist()],'tangencies':[p.tolist() for p in [P0,P1,P2,P3]]},separators=(',',':')))
