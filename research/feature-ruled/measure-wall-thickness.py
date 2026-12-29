import numpy as np,json,math,sys,gzip
# Read held source section profiles, use original geometric RDP landmarks from fit-cap.py
d=json.load(open('/tmp/beny-cap-measurements-v4.json'))
code=open('fit-cap.py').read();start=code.index('def distances');end=code.index('rows=[]')
exec(code[start:end])
P=[]
for r in d:
 if not -26.9<r['x']<28.31:continue
 q=profile(r)
 if q is not None:P.append([r['x'],q[1].tolist(),q[2].tolist()])
x=np.array([p[0] for p in P]);a=np.array([[i,*v] for i,v,w in P]);b=np.array([[i,*w] for i,v,w in P])
def near(p,line):
 u=line[:-1];v=line[1:]-u;t=np.clip(((p-u)*v).sum(1)/np.maximum((v*v).sum(1),1e-20),0,1);q=u+t[:,None]*v
 err=np.linalg.norm(q-p,axis=1);i=np.argmin(err);return err[i],q[i]
# Orthogonal nearest boundary distance, sampled source curves rather than mesh vertices.
dist=[];dx=[];dh=[]
for p in a:
 y,q=near(p,b);dist.append(y);dx.append(q[0]-p[0]);dh.append(p[2]-q[2])
dist=np.array(dist);dx=np.array(dx);vertical=a[:,2]-b[:,2];axis=np.linalg.norm(a-b,axis=1)
print('x        fixed-X z span  nearest 3D    shift in x')
for k in [0,4,5,6,7,8,9,10,11,15,20,24,27]:
 i=np.argmin(abs(x-k));print(round(x[i],2),round(vertical[i],3),round(dist[i],3),round(dx[i],3))
def stat(p):
 return [round(float(v),4) for v in np.percentile(p,[5,50,95])]
for label,mask in [('rear',(x>-25)&(x<3)),('ramp',(x>5.5)&(x<9)),('bow',(x>11)&(x<25)),('main',(x>-25)&(x<25))]:
 print(label,'z',stat(vertical[mask]),'normal',stat(dist[mask]))
json.dump({'x':x.tolist(),'top':a.tolist(),'bottom':b.tolist(),'vertical':vertical.tolist(),'nearest':dist.tolist(),'dx':dx.tolist()},open('/tmp/beny-wall-thickness.json','w'))
