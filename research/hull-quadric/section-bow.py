import numpy as np, gzip,json,sys,struct,time
from collections import defaultdict
src,classification,out=sys.argv[sys.argv.index('--')+1:]
d=json.load(gzip.open(classification));regions=np.asarray(d['faceRegion'])
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')])
T=np.frombuffer(open(src,'rb').read(),dtype=dt,offset=84)['v'].astype(float)[regions==576]
area=np.linalg.norm(np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]),axis=1)*.5;T=T[area>1e-10]
def cut(z,axis):
 v=T[(T[:,:,axis].min(1)<z)&(T[:,:,axis].max(1)>z)]
 seg=np.full((len(v),2,3),np.nan);count=np.zeros(len(v),int)
 for k in range(3):
  a,b=v[:,k,:],v[:,(k+1)%3,:]
  ii=np.flatnonzero((a[:,axis]<z)!=(b[:,axis]<z))
  t=(z-a[ii,axis])/(b[ii,axis]-a[ii,axis]);seg[ii,count[ii]]=a[ii]+t[:,None]*(b[ii]-a[ii]);count[ii]+=1
 seg=seg[count==2]
 # Weld at tiny tolerance, then traverse actual measured section graph.
 P,ids=np.unique(np.round(seg.reshape(-1,3),5),axis=0,return_inverse=True);E=ids.reshape(-1,2)
 g=defaultdict(set)
 for a,b in E:
  if a!=b:g[int(a)].add(int(b));g[int(b)].add(int(a))
 paths=[];seen=set()
 for i in sorted(g,key=lambda k:(len(g[k])!=1,k)):
  for j in sorted(g[i]):
   k=(min(i,j),max(i,j))
   if k in seen:continue
   q=[i];a,b=i,j
   while True:
    seen.add((min(a,b),max(a,b)));q.append(b)
    nxt=[v for v in sorted(g[b]) if (min(b,v),max(b,v)) not in seen]
    if not nxt:break
    a,b=b,nxt[0]
   paths.append(P[q])
 return paths,seg
def resample(p,step=.05):
 d=np.r_[0,np.cumsum(np.linalg.norm(np.diff(p,axis=0),axis=1))]
 if d[-1]<1e-7:return p
 t=np.linspace(0,d[-1],max(2,int(d[-1]/step)+1))
 return np.stack([np.interp(t,d,p[:,k]) for k in range(3)],axis=1)
def fit_circle(p):
 x,y=p[:,0],p[:,1]
 # center restricted to symmetry plane, solve x²+y²=2 cx*x + c
 a=np.stack([2*x,np.ones(len(x))],1);cx,c=np.linalg.lstsq(a,x*x+y*y,rcond=None)[0]
 r=np.sqrt(max(0,c+cx*cx));e=np.abs(np.sqrt((x-cx)**2+y*y)-r)
 return {'cx':float(cx),'radius':float(r),'p95_mm':float(np.percentile(e,95))}
rows=[];all_slices=[]
for z in np.arange(.25,T[:,:,2].max(),.5):
 paths,_=cut(z,2)
 if not paths:continue
 # Find the front-most path(s), keeping source geometry rather than inferred shape.
 mx=max(p[:,0].max() for p in paths)
 pp=np.concatenate([resample(p) for p in paths if p[:,0].max()>mx-4])
 # Remove any stray loops well behind bow. Symmetric circle fit intentionally
 # restricted to center-plane-near area; multiple windows reveal transition.
 fits={}
 for h in [.5,1,2,3,4]:
  p=pp[(np.abs(pp[:,1])<h)&(pp[:,0]>mx-4)]
  if len(p)<8 or np.ptp(p[:,1])<h:continue
  c=fit_circle(p)
  # compare even parabola and even quartic; sample area is uniform arc length.
  for degree in [2,4]:
   cols=[np.ones(len(p))]+[p[:,1]**k for k in range(2,degree+1,2)]
   Q=np.stack(cols,1);c0=np.linalg.lstsq(Q,p[:,0],rcond=None)[0]
   e=np.abs(Q@c0-p[:,0]);c['even'+str(degree)]={'coefs':c0.tolist(),'p95_x_mm':float(np.percentile(e,95))}
  fits[str(h)]=c
 if fits:
  rows.append({'z':float(z),'front_x':float(mx),'near_y0':float(np.min(np.abs(pp[:,1]))),'fit':fits})
 all_slices.append({'z':float(z),'paths':[p[::max(1,len(p)//600)].tolist() for p in paths]})
print('z front, circle @2mm:');print([(round(x['z'],2),round(x['front_x'],3),round(x['fit'].get('2',{}).get('radius',-1),3),round(x['fit'].get('2',{}).get('p95_mm',-1),3),round(x['near_y0'],3)) for x in rows])
# Vertical cross sections at X; compare U profiles and detect breakpoints.
xs=[]
for x in np.arange(-28.25,30.5,1):
 paths,_=cut(x,0)
 if paths:xs.append({'x':float(x),'paths':[p[::max(1,len(p)//500)].tolist() for p in paths]})
open(out,'w').write(json.dumps({'bow':rows,'waterlines':all_slices,'verticalSections':xs},separators=(',',':')))
