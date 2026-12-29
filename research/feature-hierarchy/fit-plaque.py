# Blender Python (bundled NumPy). Isolated experiment from source crease graph.
import numpy as np,json,math,sys
args=sys.argv[sys.argv.index('--')+1:] if '--' in sys.argv else sys.argv[1:]
if len(args)!=2:raise SystemExit('Usage: fit-plaque.py input-loop.json output-fit.json')
d=json.load(open(args[0]))
# Largest closed degree-2 perimeter spanning full plaque width (no lettering).
loops=[c for c in d if len(c['points'])==len(c['edges']) and all(sum(p==a or p==b for a,b in c['edges'])==2 for p in c['points'])]
loop=max(loops,key=lambda c:np.ptp(np.array(c['points'])[:,1]))
p=np.array(loop['points']);e=np.array(loop['edges']);z0=p[:,2].mean()
# Uniform physical sampling for fit validation, no weighting by source tessellation density.
sample=np.concatenate([np.linspace(a,b,max(2,math.ceil(np.linalg.norm(b-a)/.015)+1))[:-1] for a,b in e])
z=sample[:,2]-z0;x=sample[:,0];coef=np.polyfit(z,x,2);lin=np.polyfit(z,x,1)
q,b,c=coef
def arc(z):
 t=2*q*z+b
 F=lambda t:.5*(t*np.sqrt(1+t*t)+np.arcsinh(t))
 return (F(t)-F(b))/(2*q)
uv=np.array([sample[:,1],arc(z)]).T
# signed rounded rectangle distance in unwrapped coordinates
def residual(v,uv=uv):
 u,t,w,h,r=v
 a=np.abs(uv-[u,t])-[w-r,h-r]
 return np.linalg.norm(np.maximum(a,0),axis=1)+np.minimum(np.maximum(a[:,0],a[:,1]),0)-r
def loss(v):
 if v[4]<=0 or v[4]>=min(v[2:4]):return float('inf')
 return float(np.mean(residual(v)**2))
lo=uv.min(0);hi=uv.max(0)
v=np.array([*((lo+hi)/2),*((hi-lo)/2),.5])
step=np.array([.03,.03,.03,.03,.1])
for k in range(45):
 changed=False
 for j in range(len(v)):
  options=[v]
  for sign in [-1,1]:
   a=v.copy();a[j]+=step[j]*sign;options.append(a)
  a=min(options,key=loss)
  if not np.all(a==v):v=a;changed=True
 if not changed:step*=.5
 if step.max()<1e-7:break
u,t,w,h,r=v
def invert_arc(t):
 z=t/np.sqrt(1+b*b)
 for i in range(6):z-=(arc(z)-t)/np.sqrt(1+(2*q*z+b)**2)
 return z
# Exact regular 2D contour sampled at ~.015mm, then mapped to the curved 3D host.
path=[]
for k in range(4):
 theta=np.linspace(k*np.pi/2,(k+1)*np.pi/2,100)
 cu=u+(w-r)*(1 if k in [0,3] else -1);ct=t+(h-r)*(1 if k in [0,1] else -1)
 for a in theta:path.append([cu+r*np.cos(a),ct+r*np.sin(a)])
uv_fit=np.array(path)
# Densify straight spans between corners, so closest distances use actual line segments.
uv_fit=np.concatenate([np.linspace(a,b,max(2,math.ceil(np.linalg.norm(b-a)/.015)+1))[:-1] for a,b in zip(uv_fit,np.roll(uv_fit,-1,axis=0))])
zfit=invert_arc(uv_fit[:,1]);fit=np.stack([np.polyval(coef,zfit),uv_fit[:,0],zfit+z0],axis=1)
def dist2(pts,edges):
 out=[]
 for batch in np.array_split(pts,math.ceil(len(pts)/128)):
  a,b=edges[:,0],edges[:,1];ab=b-a
  u=np.clip(np.sum((batch[:,None,:]-a)*ab,axis=2)/np.maximum(np.sum(ab*ab,axis=1),1e-20),0,1)
  out.extend(np.sqrt(np.min(np.sum((batch[:,None,:]-(a+ab*u[:,:,None]))**2,axis=2),axis=1)))
 return np.array(out)
reverse=dist2(fit,e)
forward=dist2(sample,np.stack([fit,np.roll(fit,-1,axis=0)],axis=1))
def stats(x):return dict(rms=float(np.sqrt(np.mean(x*x))),p95=float(np.percentile(abs(x),95)),max=float(abs(x).max()))
out=dict(sourceVertices=len(p),sourceSegments=len(e),originZ=z0,quadratic=coef.tolist(),plane=lin.tolist(),planeError=stats(np.polyval(lin,z)-x),quadraticError=stats(np.polyval(coef,z)-x),center=[u,t],width=2*w,height=2*h,radius=r,uvError=stats(residual(v)),forward=stats(forward),reverse=stats(reverse),fit=fit.tolist(),sourceEdges=e.tolist())
print(json.dumps({k:v for k,v in out.items() if k not in ('fit','sourceEdges')},indent=2))
json.dump(out,open(args[1],'w'))
