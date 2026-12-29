import numpy as np,json,gzip,sys
src,report,out=sys.argv[sys.argv.index('--')+1:]
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')])
T=np.frombuffer(open(src,'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.asarray(json.load(gzip.open(report))['faceRegion']);T=T[rid==576];T=T[T[:,:,1].max(1)>=0]
rows=[]
for x in np.arange(10.5,25.56,.15):
 v=T[(T[:,:,2].min(1)<x)&(T[:,:,2].max(1)>x)]
 if not len(v):continue
 p=np.full((len(v),2,3),np.nan);cnt=np.zeros(len(v),int)
 for j in range(3):
  a,b=v[:,j,:],v[:,(j+1)%3,:];idx=np.flatnonzero((a[:,2]<x)!=(b[:,2]<x))
  u=(x-a[idx,2])/(b[idx,2]-a[idx,2]);p[idx,cnt[idx]]=a[idx]+u[:,None]*(b[idx]-a[idx]);cnt[idx]+=1
 p=p[cnt==2][:,:,[1,0]];P,I=np.unique(np.round(p.reshape(-1,2),5),axis=0,return_inverse=True);E=I.reshape(-1,2)
 g=[set() for _ in P]
 for a,b in E:
  if a!=b:g[a].add(b);g[b].add(a)
 seen=set();paths=[]
 for a in sorted(range(len(g)),key=lambda i:(len(g[i])!=1,i)):
  for b in sorted(g[a]):
   if tuple(sorted((a,b))) in seen:continue
   u,v=a,b;q=[a]
   while True:
    seen.add(tuple(sorted((u,v))));q.append(v)
    nxt=[n for n in sorted(g[v]) if tuple(sorted((n,v))) not in seen]
    if not nxt:break
    u,v=v,nxt[0]
   paths.append(P[q])
 # pick longest connected section, then test whether all other fragments lie
 # on the same straight generator or are a true discontinuity
 A=np.concatenate(paths);A=A[(A[:,0]>=-.001)&(A[:,1]>=23.50)];
 if len(A)<4:continue
 lo=A[np.argmin(A[:,1])];hi=A[np.argmax(A[:,1])]
 v=hi-lo;l=np.linalg.norm(v)
 if l<.1:continue
 unit=v/l;e=np.abs((A-lo)@np.array([-unit[1],unit[0]]))
 rows.append({'x':float(x),'bottom':lo.tolist(),'top':hi.tolist(),'paths':len(paths),'line_length':float(l),'p95':float(np.percentile(e,95)),'max':float(e.max()),'points':A.tolist()})
print('rows',len(rows))
for r in rows[::15]:print(r['x'],r['bottom'],r['top'],r['paths'],r['p95'],r['max'])
json.dump(rows,open(out,'w'),separators=(',',':'))
