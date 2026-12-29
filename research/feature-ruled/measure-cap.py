import numpy as np,sys,struct,json,gzip,math,time
stl,report,out=sys.argv[sys.argv.index('--')+1:]
raw=open(stl,'rb').read();n=struct.unpack_from('<I',raw,80)[0]
dt=np.dtype([('normal','<f4',(3,)),('vert','<f4',(3,3)),('attr','<u2')])
tri=np.frombuffer(raw,dtype=dt,offset=84,count=n)['vert'].astype(float)
d=json.load(gzip.open(report));reg=np.array(d['faceRegion']);assert len(reg)==n
N=np.cross(tri[:,1]-tri[:,0],tri[:,2]-tri[:,0]);N/=np.maximum(np.linalg.norm(N,axis=1)[:,None],1e-20)
# ROI assisted: known gunwale top / roundover region, no other model parts.
# Restrict station to continuous positive-y side; end closures assessed separately.
toplabels=[322,43,35,495,23,592,742,27,619,629]
top=np.isin(reg,toplabels)
labels=np.isin(reg,[322,43,35,495,23,592,742,497,506,534,324,321,404,576])
mask=(tri[:,:,1].max(1)>0)
tri=tri[mask];N=N[mask];r=reg[mask];top=top[mask]
xmin=tri[:,:,0].min(1);xmax=tri[:,:,0].max(1)
def cut(x):
 ids=np.where((xmin<x)&(xmax>x))[0];t=tri[ids]
 # Vectorize plane intersection and collect 2 points per intersecting triangle.
 A=t;B=np.roll(t,-1,axis=1);cross=(A[:,:,0]<x)!=(B[:,:,0]<x)
 denom=B[:,:,0]-A[:,:,0];u=np.divide(x-A[:,:,0],denom,out=np.zeros_like(denom),where=denom!=0)
 P=A+(B-A)*u[:,:,None]
 valid=cross.sum(1)==2;ids=ids[valid];args=P[valid][cross[valid]].reshape(-1,2,3)[:,:,1:]
 use=args[:,:,0].max(1)>.03
 return args[use],N[ids][use],r[ids][use],top[ids][use]
def measure(x):
 a,n,r,t=cut(x)
 if not np.any(t):return None
 z=a[t,:,1].max()
 # Nearby uppermost lateral straight run (normal in x/z plane).
 cand=(a[:,:,1].min(1)>z-.008)&(a[:,:,1].max(1)<z+.008)&(np.abs(n[:,1])<.035)&(n[:,2]>.1)
 if not np.any(cand):return None
 pts=a[cand].reshape(-1,2);lo,hi=pts[:,0].min(),pts[:,0].max()
 # Require a substantial continuously covered run, not isolated triangles.
 y=np.sort(a[cand,:,0],axis=1);y=y[np.argsort(y[:,0])]
 merged=[list(y[0])]
 for u,v in y[1:]:
  if u<=merged[-1][1]+.012:merged[-1][1]=max(merged[-1][1],v)
  else:merged.append([u,v])
 lo,hi=max(merged,key=lambda a:a[1]-a[0]);width=hi-lo
 if width<.12:return None
 # The direct mesh source section interior is evaluated independently later.
 # Trace connected exact source cap by following rounded top edge and wall.
 nodes={};edges=[]
 for i,(u,v) in enumerate(a):
  ids=[]
  for p in (u,v):
   k=tuple(np.round(p,5));idx=nodes.get(k)
   if idx is None:idx=len(nodes);nodes[k]=idx
   ids.append(idx)
  if ids[0]!=ids[1]:edges.append((ids[0],ids[1],int(r[i])))
 pos=np.array(list(nodes.keys()));adj=[[] for _ in pos]
 for i,(u,v,label) in enumerate(edges):adj[u].append((v,i));adj[v].append((u,i))
 # Start at center of uppermost span, trace both directions until meeting
 # inner wall (321/404) or hull (576). Keep source path, not synthetic links.
 start=int(np.argmin(np.linalg.norm(pos-[.5*(lo+hi),z],axis=1)))
 path=[start];seen=set();branches=[]
 slope=float(np.median(-n[cand,0]/np.maximum(n[cand,2],1e-9)))
 innerZ=z-.33*math.sqrt(1+slope*slope)
 lower=(r==324)
 if not np.any(lower):return None
 outerZ=float(a[lower,:,1].min())-.05
 for first,ei in adj[start]:
  if ei in seen:continue
  q=[pos[start]];cur=first;last=ei
  side=pos[first,0]-pos[start,0]
  target=innerZ if side<0 else outerZ
  while True:
   seen.add(last)
   v=pos[cur]
   if v[1]<=target:
    u=q[-1]
    if u[1]>target: q.append(u+(v-u)*(target-u[1])/(v[1]-u[1]))
    else: q.append(v)
    break
   q.append(v)
   if len(q)>2000:break
   choices=[(n,e) for n,e in adj[cur] if e not in seen]
   if not choices:break
   prev=q[-1]-q[-2]
   nxt,e=max(choices,key=lambda r:np.dot(prev,pos[r[0]]-pos[cur])/max(1e-15,np.linalg.norm(pos[r[0]]-pos[cur])))
   cur=nxt;last=e
  branches.append(q)
 if len(branches)>=2:whole=list(reversed(branches[0][1:]))+branches[1]
 elif branches:whole=branches[0]
 else:whole=[pos[start]]
 profile=np.array(whole)
 if profile[0,0]>profile[-1,0]:profile=profile[::-1]
 return {'x':x,'inner':float(lo),'outer':float(hi),'z':float(z),'width':float(width),'flatDeviation':float(np.max(np.abs(pts[:,1]-z))),'profile':profile.tolist()}
t0=time.time();data=[]
for x in np.arange(-29.10,30.731,.10):
 v=measure(float(x)+.00031)
 if v:data.append(v)
print(len(data),'of',len(np.arange(-29.10,30.731,.10)),'stations in',time.time()-t0,flush=True)
for r in data[::25]:print(round(r['x'],2),round(r['inner'],3),round(r['outer'],3),round(r['z'],3),'profile pts',len(r['profile']))
json.dump(data,open(out,'w'))
