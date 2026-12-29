import os
"""One whole-shell candidate in natural radial chart. Exact shared top
attachment loop, independently fitted bottom loop and joint cross-profile
basis. Dense source samples are evaluation/fit evidence, not curve records.
This test compares compact global fields; it does not fill holes as a final
mesh or claim an original construction sequence."""
import numpy as np,math,json,gzip
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
recipe=json.load(open('closed-rail-angular-recipe.json'));R=recipe['radius'];pole=recipe['pole']
src=Path('replay-closed-rail.py').read_text();exec(src[src.index("P=recipe['profile']"):src.index('P,F,nodes=mesh')])
rail_geometry=geometry;rail_mesh=mesh
B0=json.load(open('bottom-guide-uniform-seed-recipe.json'))
# Guide correspondence: one angular path around hull, with a numerically
# invertible azimuth mapping between fillet center and tangent contact.
phi=np.linspace(-math.pi,math.pi,4097);A=rail_geometry(phi,recipe,5)[:,0,:]
az=np.unwrap(np.arctan2(A[:,1],A[:,0]-pole));order=np.argsort(az);az=az[order];phi=phi[order]
def top_at(a):
 p=np.interp(a,az,phi);v=rail_geometry(p,recipe,5)[:,0,:];return v,p
def radii(a):
 T,_=top_at(a);rT=np.hypot(T[:,0]-pole,T[:,1]);rB=bmat(abs(a)/math.pi,B0['knots'])@np.array(B0['controls']);return T,rT,rB
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')])
TT=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))))['faceRegion'])
# Keep the primary outer smooth hull together with adjoining outside stern
# planar patches. Hawse/rudder details are withheld as trims/holes, not
# reconstruction fill claims.
ids=[576,31,38,39,40,37,36,42,24,28,34,29,30,25,26,33,45]
T=TT[np.isin(rid,ids)];N=np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]);ar=np.linalg.norm(N,axis=1)/2;T=T[ar>1e-12];N=N[ar>1e-12];ar=ar[ar>1e-12];N/=2*ar[:,None]
def sample(seed,n):
 rng=np.random.default_rng(seed);i=rng.choice(len(T),n,p=ar/ar.sum());u=np.sqrt(rng.random(n));v=rng.random(n)
 P=T[i,0]*(1-u[:,None])+T[i,1]*(u*(1-v))[:,None]+T[i,2]*(u*v)[:,None]
 return P,N[i]
def chart(P):
 a=np.arctan2(P[:,1],P[:,0]-pole);rad=np.hypot(P[:,0]-pole,P[:,1]);T,rt,rb=radii(a);v=P[:,2]/np.maximum(T[:,2],1e-6);base=rb+(rt-rb)*v
 # Outlier/near trim definition is independent of fitted residual.
 m=(v>=.002)&(v<=.998)
 return a[m],v[m],rad[m]-base[m],P[m]
a,v,y,ptrain=chart(sample(873,42000)[0]);at,vt,yt,ptest=chart(sample(621,24000)[0])
def design(a,v,k,degree):
 W=bmat(abs(a)/math.pi,k);H=np.stack([v*(1-v)*np.polynomial.chebyshev.chebval(2*v-1,[0]*i+[1]) for i in range(degree)],1)
 return (W[:,:,None]*H[:,None,:]).reshape(len(a),-1)
def stat(e):return {'p95':float(np.percentile(abs(e),95)),'max':float(np.max(abs(e))),'rms':float(np.sqrt(np.mean(e*e))),'within_0p1':float(np.mean(abs(e)<=.1))}
results=[]
for n in [5,9,15,23,31]:
 k=np.linspace(0,1,n-2).tolist()[1:-1]
 for deg in [1,2,3,4,6]:
  M=design(a,v,k,deg);c=np.linalg.lstsq(M,y,rcond=None)[0];e=design(at,vt,k,deg)@c-yt
  q={'controls':len(c),'radial_knots':k,'profile_degree':deg,'coeff':c.tolist(),'heldout_radial':stat(e)}
  results.append(q);print(n,deg,q['heldout_radial'],flush=True)
best=min(results,key=lambda r:r['heldout_radial']['p95'])
Path('loft-network-fits.json').write_text(json.dumps(results,separators=(',',':')))
print('best',best['controls'],best['heldout_radial'],flush=True)
