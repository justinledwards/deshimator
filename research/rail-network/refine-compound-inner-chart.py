"""Adaptive local tessellation of the existing analytic compound sweep.
Keep the original top/side attachment vertices exactly; add shared floor
guide stations and re-triangulate only the affected inner chart region.
The operation is triggered by model-vs-integration error, not a hand
mesh sculpt. All new positions come from the existing generating recipe."""
import json,numpy as np,math
from pathlib import Path
from mathutils import Vector
from mathutils.geometry import delaunay_2d_cdt
from mathutils.bvhtree import BVHTree
# Reuse source-free generator and rolling patch evaluator.
src=Path('replay-compound-deck-junction.py').read_text();exec(src[:src.index("G=json.load(open('global-inner-hull-mesh-before-compound-feedback.json'))")])
D=json.load(open('global-inner-hull-mesh.json'));B=np.array(D['vertices']).reshape(-1,D['ringSize'],3);Old=np.array(json.load(open('global-inner-hull-mesh-before-compound-feedback.json'))['vertices']).reshape(B.shape);n=B.shape[1];m=len(B)
J=json.load(open('global-inner-hawse-trimmed.json'));V=np.array(J['vertices']);faces=np.array(J['faces']);delta0=np.max(abs(B-Old),axis=(1,2));changed=np.where(delta0>1e-7)[0];runs=np.split(changed,np.where(np.diff(changed)>1)[0]+1)
Vout=V.tolist();Fout=faces.tolist();weld={tuple(np.round(p,7)):i for i,p in enumerate(Vout)}
def vid(p):
 k=tuple(np.round(p,7));j=weld.get(k)
 if j is None:j=len(Vout);Vout.append(np.array(p).tolist());weld[k]=j
 return j
newfloors={}
def evalpt(i,j):
 k=min(int(math.floor(i)),m-2);t=i-k;j0=min(int(math.floor(j)),n-2);q=j-j0
 if abs(i-round(i))<1e-8 and abs(j-round(j))<1e-8:return B[int(round(i)),int(round(j))].copy()
 top=(1-t)*B[k,0]+t*B[k+1,0];bottom=(1-t)*Old[k,-1]+t*Old[k+1,-1];a=np.arctan2(top[1],top[0]-pole);side=np.sign(a);a=abs(a);f=np.clip(min((a-philo)/(.15*delta),(phihi-a)/(.15*delta)),0,1);f=f*f*(3-2*f)
 base=(1-t)*((1-q)*Old[k,j0]+q*Old[k,j0+1])+t*((1-q)*Old[k+1,j0]+q*Old[k+1,j0+1])
 if j<=1e-8:return top
 floor=curve_at(deckcontacts,a);wall=curve_at(wallcontacts,a);floor[1]*=side;wall[1]*=side;newfloor=bottom*(1-f)+floor*f;newfloor[2]=deck(float(newfloor[0]))[0]
 if j>=n-1-1e-8:return newfloor
 ss=(base[2]-bottom[2])/max(top[2]-bottom[2],1e-6);zz=newfloor[2]+(top[2]-newfloor[2])*ss;r0=np.hypot(base[0]-pole,base[1]);target=r0
 if f>0:
  hit=S.ray_cast(Vector((pole,0,float(zz))),Vector((math.cos(a),math.sin(a),0)),80)
  if hit[0] is not None and abs(hit[3]-r0)<.6:target=hit[3]
  elif zz>=wall[2]-.02:
   for _ in range(8):
    x=pole+target*math.cos(a);e=target*math.sin(a)-ywall(x,zz);dx=(ywall(x+1e-4,zz)-ywall(x-1e-4,zz))/2e-4;der=math.sin(a)-dx*math.cos(a);target-=np.clip(e/(np.sign(der)*max(abs(der),.2)), -.3,.3)
   if abs(target-r0)>.6:target=r0
 fad=np.clip((1-ss)/.2,0,1);fad=fad*fad*(3-2*fad);r0+=f*fad*(target-r0)
 return np.array([pole+r0*math.cos(a),side*r0*math.sin(a),zz])
for run in runs:
 lo=max(0,int(run[0])-1);hi=min(m-1,int(run[-1])+1)
 # Existing exact top and left/right interfaces. Subdivide floor by
 # physical chord length and all candidate near-floor angular rows.
 subdiv=[]
 for i in range(lo,hi):
  dist=np.linalg.norm(B[i,-1]-B[i+1,-1]);k=max(2,min(16,int(math.ceil(dist/.035))));subdiv.extend(np.linspace(i,i+1,k+1)[:-1])
 subdiv=np.r_[subdiv,hi]
 coords=[];index={};refs={};edges=[]
 def add(u,v,ref=None):
  k=(round(float(u),8),round(float(v),8));i=index.get(k)
  if i is None:i=len(coords);coords.append(k);index[k]=i
  if ref is not None:refs[i]=ref
  return i
 topids=[add(i,0,B[i,0])for i in range(lo,hi+1)]
 right=[add(hi,j,B[hi,j])for j in range(1,n)]
 botids=[add(i,n-1,evalpt(i,n-1))for i in subdiv[-2::-1]]
 left=[add(lo,j,B[lo,j])for j in range(n-2,0,-1)]
 loop=topids+right+botids+left
 edges.extend(zip(loop,loop[1:]+loop[:1]))
 # Preserve existing interior stations, and add dense angular/height
 # samples towards verified high-curvature rolling strip.
 for i in range(lo+1,hi):
  for j in range(1,n-1):add(i,j,B[i,j])
 for i in subdiv[1:-1]:
  for j in range(1,n-1):
   # z-rows become much denser near the 1 mm fillet (s^2 spacing).
   if j>n*.45 or int(round(i))!=int(math.floor(i)):add(i,j)
  for j in np.arange(n*.55,n-1,.5):add(i,j)
 U,_,ff,orig,*_=delaunay_2d_cdt([Vector((x*4,y))for x,y in coords],edges,[],0,1e-8,True);U=np.array(U);U[:,0]/=4;ff=np.array([f for f in ff if len(f)==3]);P=[]
 for index0,ids in enumerate(orig):
  known=next((refs[k]for k in ids if k in refs),None)
  P.append(known if known is not None else evalpt(*U[index0]))
 pmap=[vid(p)for p in P];oldN=len(Fout);Fout=[f for f in Fout if not(max(f)<m*n and all(lo<=i//n<=hi for i in f))]
 for a,b,c in ff:
  v=np.cross(np.r_[U[b]-U[a],0],np.r_[U[c]-U[a],0])[2];q=[pmap[a],pmap[b],pmap[c]]
  if len(set(q))==3:Fout.append(q if v>0 else q[::-1])
 # All new floor points must appear exactly once in the regenerated deck loop.
 newfloors[lo]=(hi,[evalpt(i,n-1).tolist()for i in subdiv[:-1]])
 print('adaptive patch',lo,hi,'new angular floor stations',len(subdiv),'triangles',len(ff),'replaced',oldN-len(Fout)+len(ff),flush=True)
floor=[];i=0
while i<m:
 if i in newfloors:
  hi,q=newfloors[i];floor.extend(q);i=hi
 else:floor.append(B[i,-1].tolist());i+=1
D['floorAttachment']=floor;J['vertices']=Vout;J['faces']=Fout
Path('global-inner-hull-mesh-refined-compound.json').write_text(json.dumps(D,separators=(',',':')));Path('global-inner-hawse-trimmed-refined-compound.json').write_text(json.dumps(J,separators=(',',':')))
print('final floor nodes',len(floor),'inner tris',len(Fout),flush=True)
