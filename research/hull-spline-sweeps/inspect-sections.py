import numpy as np,struct, pathlib,collections
raw=pathlib.Path('stock-hull-exterior.stl').read_bytes()
t=np.frombuffer(raw[84:],dtype=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]))['v'].astype(np.float64)
def loops(z):
 f=t[(t[:,:,2].min(axis=1)<z)&(t[:,:,2].max(axis=1)>z)]
 pts=[]
 for i,j in ((0,1),(1,2),(2,0)):
  a,b=f[:,i],f[:,j];m=(a[:,2]-z)*(b[:,2]-z)<0
  q=np.full((len(f),2),np.nan);q[m]=a[m,:2]+((z-a[m,2])/(b[m,2]-a[m,2]))[:,None]*(b[m,:2]-a[m,:2]);pts.append(q)
 p=np.stack(pts,axis=1);p=p[np.isfinite(p[:,:,0])].reshape(-1,2,2)
 adj=collections.defaultdict(list)
 for a,b in p:
  a=tuple(np.round(a,7));b=tuple(np.round(b,7))
  if a==b:continue
  adj[a].append(b);adj[b].append(a)
 if set(map(len,adj.values()))!={2}:return (),collections.Counter(map(len,adj.values()))
 visited=set();out=[]
 for start in adj:
  if start in visited:continue
  prev=None;node=start;loop=[]
  while node not in visited:
   loop.append(node);visited.add(node);next=adj[node][0] if adj[node][0]!=prev else adj[node][1];prev,node=node,next
  if node!=start:raise ValueError('bad cycle')
  out.append(np.array(loop))
 return out,None
for z in np.linspace(.400001,8.199999,33):
 a,e=loops(z);print(round(z,4),[(len(q),round(float(np.abs(np.sum(q[:,0]*np.roll(q[:,1],-1)-q[:,1]*np.roll(q[:,0],-1))*.5)),3)) for q in a],e)
