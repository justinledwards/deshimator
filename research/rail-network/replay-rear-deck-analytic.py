"""Source-free, closed chart re-evaluation of rear floor-wall parent.
Both the deck border and rounded wall are constructed from the same
tangent. Existing exact cap ring remains unchanged."""
import numpy as np,json
from pathlib import Path
C=json.load(open('rear-deck-analytic-recipe.json'));D=json.load(open('global-inner-hull-mesh-before-rear-analytic.json'));B=np.array(D['vertices']).reshape(-1,D['ringSize'],3);old=B.copy();newTop=np.array(json.load(open('closed-cap-global-guide.json'))['innerAttachment']);B[:,0]=newTop;n=np.array(C['wallNormalXZ']);x0,z0=C['centerXZ'];r=C['radius'];wx,wz=C['wallTangentXZ'];pole=C['pole'];a=np.arctan2(B[:,0,1],B[:,0,0]-pole);start,end=C['fadeY']
for i in range(len(B)):
 if np.cos(a[i])>=0:continue
 y=abs(B[i,0,1]);f=np.clip((end-y)/(end-start),0,1);f=f*f*(3-2*f)
 if f==0:continue
 z=B[i,:,2];x=np.where(z<=wz,x0-np.sqrt(np.maximum(0,r*r-(z-z0)**2)),wx-n[1]/n[0]*(z-wz))
 # Cap guide is independent; avoid moving its exact shared boundary.
 # Apply a smooth tiny correction only in the uppermost straight portion.
 q=np.clip((z-wz)/(B[i,0,2]-wz),0.,1.);q=q*q*(3-2*q);x+=q*(B[i,0,0]-x[0])
 rr=(x-pole)/np.cos(a[i]);p=np.c_[x,rr*np.sin(a[i]),z];B[i]=old[i]*(1-f)+p*f;B[i,0]=newTop[i]
B[:,0]=newTop;D['vertices']=B.reshape(-1,3).tolist();D['upperAttachment']=B[:,0].tolist();D['floorAttachment']=B[:,-1].tolist();D['scope']='Global inner shell with independently fitted tangent rear floor/wall parent and shared cap/deck boundaries.';Path('global-inner-hull-mesh.json').write_text(json.dumps(D,separators=(',',':')))
print('changed stations',np.sum(np.max(abs(B-old),axis=(1,2))>1e-9),'maximum displacement',np.max(np.linalg.norm(B-old,axis=2)))
