"""Recover the stern plaque relief contours in the previously fitted
quadratic host chart. This is a ROI-assisted experiment: not yet a general
curved relief recognizer or native Boolean. Boundary loops are measured from
plate surface incidence, not inferred from a font."""
import os,numpy as np,json,math
from collections import Counter,defaultdict
from pathlib import Path
D=json.load(open('../feature-hierarchy/plaque-fit.json'));T=np.frombuffer(open(os.environ.get('BENCHY_STL','/tmp/benchy-test/3DBenchy.stl'),'rb').read(),dtype=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]),offset=84)['v'].astype(float)
a,b,c=D['quadratic'];z=T[:,:,2]-D['originZ'];x=a*z*z+b*z+c;res=T[:,:,0]-x
roi=np.all((T[:,:,0]<-26)&(abs(T[:,:,1])<=7.005)&(T[:,:,2]>5.11)&(T[:,:,2]<8.1),axis=1)
# The displaced face is about 0.1 mm along the locally tilted normal.
# Solve the distribution before extracting its connected surface.
q=res[roi].ravel();shift=float(np.median(q[q<-.075]));print('outward displacement measured',shift)
mask=roi&np.all(abs(res-shift)<.004,axis=1);P,I=np.unique(T[mask].reshape(-1,3),axis=0,return_inverse=True);F=I.reshape(-1,3);E=Counter(tuple(sorted((int(a),int(b)))) for f in F for a,b in zip(f,np.roll(f,-1))if a!=b);G=defaultdict(list)
for (a,b),n in E.items():
 if n==1:G[a].append(b);G[b].append(a)
seen=set();loops=[];open_count=0
for p,ns in G.items():
 for q in ns:
  if tuple(sorted((p,q)))in seen:continue
  path=[p];i,j=p,q
  while True:
   seen.add(tuple(sorted((i,j))));path.append(j)
   if j==p:break
   nxt=[k for k in G[j]if tuple(sorted((j,k)))not in seen]
   if len(nxt)!=1:break
   i,j=j,nxt[0]
  if path[-1]==p and len(path)>3:
   w=P[path[:-1]];A=.5*abs(np.sum(w[:,1]*np.roll(w[:,2],-1)-np.roll(w[:,1],-1)*w[:,2]));loops.append({'areaProjected':float(A),'points':w.tolist()})
  else:open_count+=1
loops.sort(key=lambda q:-q['areaProjected']);print('triangles',sum(mask),'closed contours',len(loops),'open',open_count,'areas',[round(r['areaProjected'],4)for r in loops]);Path('stern-plaque-relief-contours.json').write_text(json.dumps({'host':{k:v for k,v in D.items() if k in ['originZ','quadratic','width','height','radius']},'offsetX':shift,'loops':loops,'openPaths':open_count,'scope':'ROI-assisted detected plate-surface meeting contours; native construction and full validation pending'},separators=(',',':')))
