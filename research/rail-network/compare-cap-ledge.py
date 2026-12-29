import json,numpy as np,math
from pathlib import Path
R=json.load(open('closed-rail-angular-recipe.json'));pole=R['pole'];recipe=R;R=recipe['radius']
src=Path('replay-closed-rail.py').read_text();exec(src[src.index("P=recipe['profile']"):src.index('P,F,nodes=mesh')])
D=json.load(open('cap-top-radial.json'));th=np.array([r['phi'] for r in D]);ro=np.array([r['outer'] for r in D]);ri=np.array([r['inner'] for r in D])
xo=pole+ro*np.cos(th);yo=ro*np.sin(th);xi=pole+ri*np.cos(th);yi=ri*np.sin(th)
z=np.interp(xo,X,Z);m=np.interp(xo,X,M);E=np.stack([-m,np.zeros_like(m),np.ones_like(m)],1);E/=np.linalg.norm(E,axis=1)[:,None];T=np.c_[xo,yo,z];Q=T-1.7*E
# Measure true nearest distance to closed ledge curve, not a constant same-plane offset.
ph=np.linspace(-math.pi,math.pi,3601);L=geometry(ph,recipe,5)[:,-1,:]
def nearest_dist(P):
 # Bounded memory, exact closest segment distances.
 res=[];near=[]
 a=L[:-1];v=L[1:]-a;l=(v*v).sum(1)
 for p in P:
  t=np.clip(((p-a)*v).sum(1)/np.maximum(l,1e-14),0,1);q=a+t[:,None]*v;d=np.linalg.norm(q-p,axis=1);i=np.argmin(d);res.append(float(d[i]));near.append(q[i].tolist())
 return np.array(res),np.array(near)
dist,near=nearest_dist(Q);width=np.linalg.norm(T-np.c_[xi,yi,np.interp(xi,X,Z)],axis=1)
for name,mask in [('all',np.ones(len(xo),bool)),('front',xo>11),('S',(xo>3)&(xo<11)),('rear',xo<3)]:
 print(name,'ledge',np.percentile(dist[mask],[5,50,95,100]),'top width radial',np.percentile(width[mask],[5,50,95]),flush=True)
Path('cap-ledge-comparison.json').write_text(json.dumps({'theta':th.tolist(),'top_outer':T.tolist(),'top_inner':np.c_[xi,yi,np.interp(xi,X,Z)].tolist(),'bottom_candidate':Q.tolist(),'nearest_ledge':near.tolist(),'ledge_distance':dist.tolist()},separators=(',',':')))
