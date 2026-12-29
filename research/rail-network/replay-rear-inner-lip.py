"""Reconstruct rear inner rim from measured rolling circle and projected
top/wall supports, preserving exact outer ledge and full top surface.
Transition into still-unresolved curved corners is bounded."""
import numpy as np,json,math
from pathlib import Path
R=json.load(open('closed-rail-angular-recipe.json'));ns={'recipe':R,'np':np,'math':math,'json':json,'R':R['radius'],'pole':R['pole']};src=Path('replay-closed-rail.py').read_text();exec(src[src.index("P=recipe['profile']"):src.index('P,F,nodes=mesh')],ns)
X,Z,M,N=map(ns.get,['X','Z','M','N'])
D=json.load(open('rear-inner-lip-arc-evidence.json'));good=[q for q in D['rows']if .14<q['radius']<.26 and q['heldoutP95']<.002];C0=np.median([q['center']for q in good],axis=0);radius=float(np.median([q['radius']for q in good]));wall=np.array(json.load(open('rear-deck-analytic-recipe.json'))['wallNormalXZ']);Xoff=X+radius*M/N;Zoff=Z-radius/N;xt=np.interp(C0[0],Xoff,X);m=np.interp(xt,X,M);nt=np.array([-m,1.]);nt/=np.linalg.norm(nt);C=np.array([C0[0],np.interp(C0[0],Xoff,Zoff)]);lo=C+radius*nt;hi=C+radius*wall
cap=json.load(open('closed-cap-incline-guide-trial.json'));B=np.array(cap['vertices']).reshape(-1,cap['ringSize'],3);old=B.copy();ang=math.acos(np.clip(nt@wall,-1,1));v=(wall-nt*(nt@wall))/math.sin(ang)
for i in range(len(B)):
 g=old[i,-1];y=g[1]
 if g[0]>-24:continue
 f=np.clip((9.03-abs(y))/(9.03-8.35),0,1);f=f*f*(3-2*f)
 if f<=0:continue
 t=np.array([lo[0],y,lo[1]]);o=old[i,13];row=[]
 for k in range(1,5):
  p=o+(t-o)*k/4;p[2]=np.interp(p[0],X,Z);row.append(p)
 for k in range(1,9):
  a=ang*k/8;p=C+radius*(math.cos(a)*nt+math.sin(a)*v);row.append([p[0],y,p[1]])
 B[i,14:]=old[i,14:]*(1-f)+np.array(row)*f
cap['vertices']=B.reshape(-1,3).tolist();cap['innerAttachment']=B[:,-1].tolist()
Path('closed-cap-rear-inner-lip-trial.json').write_text(json.dumps(cap,separators=(',',':')))
rec={'radius':radius,'centerMeasuredXZ':C0.tolist(),'centerProjectedXZ':C.tolist(),'topTangentXZ':lo.tolist(),'wallTangentXZ':hi.tolist(),'topNormalXZ':nt.tolist(),'wallNormalXZ':wall.tolist(),'fadeY':[8.35,9.03],'scope':'Rear inner lip direct arc fitted independently and projected to exact top support; straight rear parent only.'}
Path('rear-inner-lip-recipe.json').write_text(json.dumps(rec,indent=2));print(rec,flush=True)
