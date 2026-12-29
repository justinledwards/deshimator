# Blender Python. Cross sections from exact original STL and classifier region labels.
import numpy as np,sys,struct,json,gzip,math
stl,report,out=sys.argv[sys.argv.index('--')+1:]
raw=open(stl,'rb').read();n=struct.unpack_from('<I',raw,80)[0]
dt=np.dtype([('normal','<f4',(3,)),('vert','<f4',(3,3)),('attr','<u2')])
tris=np.frombuffer(raw,dtype=dt,offset=84,count=n)['vert'].astype(float)
d=json.load(gzip.open(report));reg=np.array(d['faceRegion']);assert len(reg)==n
for id in [19,35,41,43,321,322,324,404,441,495,497,506,526,534,535,576]:
 t=tris[reg==id];p=t.reshape(-1,3);v=np.cross(t[:,1]-t[:,0],t[:,2]-t[:,0]);A=np.linalg.norm(v,axis=1);normals=v/np.maximum(A[:,None],1e-15)
 print(id,len(t),'center',np.round(p.mean(0),3),'normal med',np.round(np.median(normals,axis=0),3),'up fraction',round(float(A[normals[:,2]>.7].sum()/A.sum()),3))
res={}
for x in [-27,-25,-20,-15,-10,-5,0,4,5,6,7,8,9,10,11,12,15,18,21,24,27,29,30]:
 inds=np.where((tris[:,:,0].min(1)<x)&(tris[:,:,0].max(1)>x))[0];outlines=[]
 for i in inds:
  t=tris[i];points=[]
  for k in range(3):
   a,b=t[k],t[(k+1)%3]
   if (a[0]<x)!=(b[0]<x):points.append(a+(b-a)*(x-a[0])/(b[0]-a[0]))
  if len(points)==2 and max(points[0][1],points[1][1])>0.1:
   outlines.append([points[0].tolist(),points[1].tolist(),int(reg[i])])
 res[str(x)]=outlines
json.dump(res,open(out,'w'))
