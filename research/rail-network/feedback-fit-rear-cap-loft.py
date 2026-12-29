"""Compete constant offset versus independent top/bottom guide loft
from actual outer cap support crossings in the ranked rear-corner errors.
Parent-radius circles stay intact. Correction is continuous in angular
coordinate; independent wall guide terms are tested on held-out sections."""
import os,json,numpy as np,math
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
recipe=json.load(open('closed-rail-angular-recipe.json'));ns={'recipe':recipe,'np':np,'math':math,'json':json,'R':recipe['radius'],'pole':recipe['pole']};src=Path('replay-closed-rail.py').read_text();exec(src[src.index("P=recipe['profile']"):src.index('P,F,nodes=mesh')],ns);pole=recipe['pole'];bmat=ns['bmat']
D=json.load(open(os.environ.get('CAP_INPUT','closed-cap-global-guide.json')));B=np.array(D['vertices']).reshape(-1,D['ringSize'],3);F=np.array(D['faces']);V0=B.reshape(-1,3)
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]),offset=84)['v'].astype(float);P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True)
def tree(P,F):return BVHTree.FromPolygons([Vector(p)for p in P],F.tolist(),all_triangles=True)
S=tree(P,I.reshape(-1,3));C=tree(V0,F)
h=json.load(open('automatic-residual-hotspots.json'))['clusters'];targets=[r for r in h if r['centroid'][0]<-20 and any(i==322 for i,a in r['regionArea'])]
# The ranked hotspots include rear top/outer join and floor; choose the
# rear region with the highest fraction of actual cap surface.
target=max(targets,key=lambda q:sum(a for i,a in q['regionArea']if i==322)/q['area'])
bounds=np.array(target['bounds']);P2=np.array([[x,y]for x in bounds[:,0]for y in bounds[:,1]]);a0=abs(np.arctan2(P2[:,1],P2[:,0]-pole));lo=max(0,float(a0.min())-.06);hi=min(math.pi,float(a0.max())+.06);span=hi-lo
print('automatic cap target',target['centroid'],'angular window',lo,hi,flush=True)
def guide(L,a):
 phi=np.arctan2(L[:,1],L[:,0]-pole);idx=np.argsort(phi);phi=phi[idx];q=L[idx];return np.c_[[np.interp(a,np.r_[phi-2*np.pi,phi,phi+2*np.pi],np.tile(q[:,k],3))for k in range(3)]].T
def ray(B,a,z):
 u=np.array([np.cos(a),np.sin(a),0.]);p=np.array([pole,0,z])+u*80.;h,n,i,d=B.ray_cast(Vector(p),Vector(-u),80.)
 if h is None:return np.nan
 return 80.-d
rows=[]
for a in np.linspace(lo+.0001,hi-.0001,110):
 for sign in [-1,1]:
  theta=a*sign;bot=guide(B[:,7],theta)[0];top=guide(B[:,9],theta)[0];z=bot[2]+(top[2]-bot[2])*np.array([.06,.18,.33,.5,.67,.82,.94]);old=np.array([ray(C,theta,p)for p in z]);new=np.array([ray(S,theta,p)for p in z]);delta=new-old
  good=np.isfinite(delta)&(abs(delta)<.45)
  if np.count_nonzero(good)<5:continue
  h0=np.array([.06,.18,.33,.5,.67,.82,.94]);coef=np.linalg.lstsq(np.c_[np.ones(good.sum()),h0[good]],delta[good],rcond=None)[0];rows.append((a,coef[0],coef.sum(),float(np.max(abs(np.c_[np.ones(good.sum()),h0[good]]@coef-delta[good])))))
rows=np.array(rows);print('sections',len(rows),'median section residual',np.median(rows[:,3]),flush=True)
def smooth(q):q=np.clip(q,0,1);return q*q*(3-2*q)
def interp(a,k,c):
 u=np.clip((a-lo)/span,0,1);return bmat(u,k)@c
aa=rows[:,0];Y=rows[:,1:3];train=np.arange(len(rows))%4!=1;opts=[]
for mode in ['singleOffset','independentLoft']:
 for count in [6,10,16]:
  k=np.linspace(0,1,count+1)[1:-1].tolist();A=bmat((aa-lo)/span,k);Y0=Y.mean(1)[:,None]if mode=='singleOffset'else Y;L=np.diff(np.eye(A.shape[1]),n=2,axis=0);c=np.linalg.lstsq(np.r_[A[train],.07*L],np.r_[Y0[train],np.zeros((len(L),Y0.shape[1]))],rcond=None)[0];pred=A[~train]@c;err=abs(pred-Y[~train]);p95=float(np.percentile(err,95));opts.append({'mode':mode,'knots':k,'controls':c.tolist(),'heldoutP95':p95,'max':float(err.max())});print(mode,count,p95,flush=True)
best=min(opts,key=lambda q:q['heldoutP95']+.0001*len(q['controls']));print('preferred',best['mode'],best['heldoutP95'],flush=True)
def offset(L,j):
 a=abs(np.arctan2(L[:,1],L[:,0]-pole));pred=interp(a,best['knots'],np.array(best['controls']));c=pred[:,min(j,pred.shape[1]-1)];q=smooth((a-lo)/(.12*span))*smooth((hi-a)/(.12*span));phi=np.arctan2(L[:,1],L[:,0]-pole);return np.c_[c*q*np.cos(phi),c*q*np.sin(phi),np.zeros(len(a))]
loShift=offset(B[:,7],0);hiShift=offset(B[:,9],1)
# Preserve swept arc shape and shared ledge. A constant top/bottom
# displacement is tested against genuinely independent loft guides.
d=B[:,3,:2]-B[:,0,:2];width=np.linalg.norm(d,axis=1);u=d/np.maximum(width[:,None],1e-12);proj=np.sum(loShift[:,:2]*u,axis=1);floor=np.minimum(.009,width*.85);bad=width+proj<floor;loShift[bad]*=((width[bad]-floor[bad])/np.maximum(-proj[bad],1e-12))[:,None]
for j in range(1,18):
 if j<=3:shift=loShift*j/3
 elif j<=7:shift=loShift
 elif j==8:shift=(hiShift+loShift)/2
 elif j<=13:shift=hiShift
 else:shift=hiShift*(17-j)/4
 B[:,j]+=shift
V=B.reshape(-1,3);N=tree(V,F);q=T.mean(1);a=abs(np.arctan2(q[:,1],q[:,0]-pole));sel=(a>lo)&(a<hi)&(q[:,0]<-20)&(q[:,2]>8.5)&(q[:,2]<11.5);Q=T[sel];v=Q.mean(1);sel=np.array([C.find_nearest(Vector(p))[3]<.35 for p in v]);Q=Q[sel];v=Q.reshape(-1,3)
def stat(B,p):
 e=np.array([B.find_nearest(Vector(q))[3]for q in p]);return {'P95':float(np.percentile(e,95)),'P99':float(np.percentile(e,99)),'rms':float(np.sqrt(np.mean(e*e)))}
res={'before':stat(C,v),'after':stat(N,v),'best':best,'boundsClipped':int(bad.sum())};print('local',res['before'],res['after'],flush=True);Path('rear-cap-loft-feedback-results.json').write_text(json.dumps({'target':target,'angleLimits':[lo,hi],'candidates':opts,'validation':res},indent=2))
D['vertices']=V.tolist();Path('rear-cap-loft-feedback-trial.json').write_text(json.dumps(D,separators=(',',':')))
