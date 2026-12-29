"""Source-free replay of projected rolling compound-deck patch.
Generate dense continuous offset-intersection sweep; regenerate the
affected inner-wall/floor guide together, retaining original shared cap.
This is a parametric re-evaluation, not source-triangle copying."""
import json,numpy as np,math
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
K=json.load(open('automatic-deck-recipe.json'));D=json.load(open('compound-deck-junction-evidence.json'));xc,z0=D['origin'];xscale,zscale=D['scales'];deg=D['wallParentDegree'];coef=np.array(D['wallParentCoefficients']);r=D['best']['radius'];pole=json.load(open('global-inner-hull-recipe.json'))['pole']
# Pure fitted parent and rolling-section functions.
src=Path('solve-compound-deck-junction.py').read_text()
start=src.index('def terms(');mid=src.index('x=(Q[:,0]-xc)');exec(src[start:mid]);start=src.index('def ywall(');end=src.index('# Search radius');code=src[start:end].replace('np.linspace(.02,.98,21)','np.linspace(0,1,41)');exec(code)
stations=np.linspace(min(D['stations']),max(D['stations']),240);rows=[];deckcontacts=[];wallcontacts=[]
for x in stations:
 C,nd,nw,arc=section(float(x),r);rows.append(arc);deckcontacts.append(C-r*nd);wallcontacts.append(C-r*nw)
A=np.array(rows);V=A.reshape(-1,3);N=A.shape[1];F=[]
for i in range(len(A)-1):
 for j in range(N-1):
  a=i*N+j;b=(i+1)*N+j;F.extend([[a,b,b+1],[a,b+1,a+1]])
S=BVHTree.FromPolygons([Vector(p)for p in V],F,all_triangles=True)
def curve_at(Q,a):
 phi=np.arctan2(Q[:,1],Q[:,0]-pole);order=np.argsort(phi);phi=phi[order];Q=Q[order];return np.array([np.interp(a,phi,Q[:,j])for j in range(3)])
deckcontacts=np.array(deckcontacts);wallcontacts=np.array(wallcontacts)
phi=np.arctan2(deckcontacts[:,1],deckcontacts[:,0]-pole);philo,phihi=phi.min(),phi.max();delta=phihi-philo
G=json.load(open('global-inner-hull-mesh-before-compound-feedback.json'));B=np.array(G['vertices']).reshape(-1,G['ringSize'],3);old=B.copy();modified=0;miss=0
for i in range(len(B)):
 top=B[i,0].copy();bottom=B[i,-1].copy();a=np.arctan2(top[1],top[0]-pole);side=np.sign(a);a=abs(a)
 if a<=philo or a>=phihi:continue
 w=np.clip(min((a-philo)/(.15*delta),(phihi-a)/(.15*delta)),0,1);w=w*w*(3-2*w)
 if w==0:continue
 floor=curve_at(deckcontacts,a);wall=curve_at(wallcontacts,a);floor[1]*=side;wall[1]*=side
 # Exact common deck tangent is reconstructed from the projected parent.
 # Blend at support limits through the existing measured floor outline.
 newfloor=bottom*(1-w)+floor*w
 # The deck's actual z(x) is authoritative at the shared boundary.
 newfloor[2]=deck(float(newfloor[0]))[0]
 ss=(B[i,:,2]-bottom[2])/max(top[2]-bottom[2],1e-6);z=newfloor[2]+(top[2]-newfloor[2])*ss
 r0=np.hypot(B[i,:,0]-pole,B[i,:,1]);ra=r0.copy()
 for j,zz in enumerate(z):
  if j==0:continue
  if j==len(z)-1:ra[j]=np.hypot(newfloor[0]-pole,newfloor[1]);continue
  hit=S.ray_cast(Vector((pole,0,float(zz))),Vector((math.cos(a),math.sin(a),0)),80.)
  if hit[0] is not None and abs(hit[3]-r0[j])<.6:target=hit[3]
  elif zz>=wall[2]-.02:
   target=r0[j]
   for _ in range(8):
    x=pole+target*math.cos(a);err=target*math.sin(a)-ywall(x,zz);dx=(ywall(x+1e-4,zz)-ywall(x-1e-4,zz))/2e-4;target-=np.clip(err/max(abs(math.sin(a)-dx*math.cos(a)),.2)*np.sign(math.sin(a)-dx*math.cos(a)),-.3,.3)
   if abs(target-r0[j])>.6:target=r0[j];miss+=1
  else:target=r0[j];miss+=1
  capfade=np.clip((1-ss[j])/.2,0,1);capfade=capfade*capfade*(3-2*capfade);ra[j]=r0[j]+w*capfade*(target-r0[j])
 B[i]=np.c_[pole+ra*np.cos(a),side*ra*np.sin(a),z];B[i,0]=top;B[i,-1]=newfloor;modified+=1
G['vertices']=B.reshape(-1,3).tolist();G['upperAttachment']=B[:,0].tolist();G['floorAttachment']=B[:,-1].tolist();Path('global-inner-hull-mesh-compound-trial.json').write_text(json.dumps(G,separators=(',',':')));print('compound rows',modified,'unmatched inner samples',miss,'max adjustment',np.max(np.linalg.norm(B-old,axis=2)),flush=True)
