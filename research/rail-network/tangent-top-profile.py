import os
"""Recover top longitudinal design sketch via tangent operations.
Rear arc, two lines, two circular blends. Radius determined by earlier
independent fit and now fixed to 2 mm to predict both blends."""
import numpy as np,json,math
from pathlib import Path
D=json.load(open('top-profile-primitive-fits.json'));Q=np.array(D['rear circle']['center']);Rb=D['rear circle']['radius'];m1,b1=D['ramp']['coeff'];m2,b2=D['bow']['coeff']
n1=np.array([-m1,1.])/math.hypot(1,m1);n2=np.array([-m2,1.])/math.hypot(1,m2);d1=b1/math.hypot(1,m1);d2=b2/math.hypot(1,m2)
r=2.
# Lower blend inside large rear circle, center on offset ramp.
G=Q+n1*(d1+r-Q@n1);t1=np.array([n1[1],-n1[0]])
dist=np.linalg.norm(G-Q);delta=math.sqrt((Rb-r)**2-dist**2)
cc=[G+i*delta*t1 for i in [-1,1]];C1=min(cc,key=lambda p:np.linalg.norm(p-np.array(D['lower bend']['center'])))
# Upper blend on down side of both ramp and bow planes.
C2=np.linalg.solve(np.stack([n1,n2]),[d1-r,d2-r])
P0=Q+Rb*(C1-Q)/np.linalg.norm(C1-Q);P1=C1-r*n1;P2=C2+r*n1;P3=C2+r*n2
print('tangencies',P0,P1,P2,P3,'centers',C1,C2,'measured offsets',np.linalg.norm(C1-np.array(D['lower bend']['center'])),np.linalg.norm(C2-np.array(D['upper bend']['center'])),flush=True)
def evaluate(x):
 if x<P0[0]:return Q[1]-math.sqrt(max(0,Rb*Rb-(x-Q[0])**2))
 if x<P1[0]:return C1[1]-math.sqrt(max(0,r*r-(x-C1[0])**2))
 if x<P2[0]:return m1*x+b1
 if x<P3[0]:return C2[1]+math.sqrt(max(0,r*r-(x-C2[0])**2))
 return m2*x+b2
def slope(x):
 if x<P0[0]:return (x-Q[0])/math.sqrt(max(1e-12,Rb*Rb-(x-Q[0])**2))
 if x<P1[0]:return (x-C1[0])/math.sqrt(max(1e-12,r*r-(x-C1[0])**2))
 if x<P2[0]:return m1
 if x<P3[0]:return -(x-C2[0])/math.sqrt(max(1e-12,r*r-(x-C2[0])**2))
 return m2
source=json.load(open('../feature-ruled/beny-cap-measurements-v4.json'));P=np.array([[v['x'],v['z']] for v in source if -26.9<v['x']<28.3 and v['flatDeviation']<.01]);error=abs(np.array([evaluate(x) for x in P[:,0]])-P[:,1])
for a,b in [(-26.9,28.3),(4.0,5.5),(9.0,10.4)]:
 e=error[(P[:,0]>=a)&(P[:,0]<=b)];print('error',a,b,'n',len(e),'P95',np.percentile(e,95),'max',max(e),flush=True)
# A normal offset of the exact primitive profile cannot introduce the
# artificial loops that an unconstrained cubic offset introduced.
x=np.linspace(-26.9,30.3,2401);z=np.array([evaluate(a) for a in x]);m=np.array([slope(a) for a in x]);ox=x+1.7*m/np.sqrt(1+m*m);oz=z-1.7/np.sqrt(1+m*m);print('offset nonmonotonic',int(sum(np.diff(ox)<=0)),flush=True)
# Score independent actual adjacent underside strip planes, excluding top.
import gzip
R=json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))));E=json.load(open('../surface-ledger/feature-surface-adjacency.json'))['edges'];ids=[]
for e in E:
 if 324 not in [e['feature_a'],e['feature_b']]:continue
 i=e['feature_a'] if e['feature_b']==324 else e['feature_b'];a=R['regions'][i]
 if a['surface']!='plane':continue
 n=np.array(a['model']['axis'])
 if n[2]<-.5 and abs(n[1])<.05:ids.append(i)
# Use actual STL triangle centroids as evidence, and distance to exact offset
# polyline; no triangle from the 324 fillet used. Restrict to x covered.
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')])
TT=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(R['faceRegion']);A=TT[np.isin(rid,ids)].mean(1)[:,[0,2]]
A=A[(A[:,0]>ox[0]+.1)&(A[:,0]<ox[-1]-.1)]
# offset x monotonic when exact radius > offset
pred=np.interp(A[:,0],ox,oz);err=abs(pred-A[:,1])
print('offset independent centroids n',len(A),'P95',np.percentile(err,95),'max',max(err),flush=True)
recipe={'rearCenter':Q.tolist(),'rearRadius':Rb,'ramp':[m1,b1],'bow':[m2,b2],'blendRadius':r,'blendCenters':[C1.tolist(),C2.tolist()],'tangencies':[p.tolist() for p in [P0,P1,P2,P3]],'offset':1.7}
Path('top-profile-tangent-recipe.json').write_text(json.dumps(recipe,indent=2));Path('top-profile-offset-exact.json').write_text(json.dumps({'x':x.tolist(),'z':z.tolist(),'offset_x':ox.tolist(),'offset_z':oz.tolist(),'slope':m.tolist(),'source':P.tolist(),'error':error.tolist()},separators=(',',':')))
