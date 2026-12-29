"""Measure rail-following, obliquely oriented section curves on original hull."""
import numpy as np,json,gzip,sys,time,math
from collections import defaultdict
src,report,out=sys.argv[sys.argv.index('--')+1:]
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')])
T0=np.frombuffer(open(src,'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.asarray(json.load(gzip.open(report))['faceRegion'])
V,F=np.unique(T0.reshape(-1,3),axis=0,return_inverse=True);F=F.reshape(-1,3)
# Welded true contact edges, no coordinate bound or inferred straight joins.
sides={}
for i in np.flatnonzero(np.isin(rid,[576,324])):
 f=F[i]
 for j,a in enumerate(f):
  b=f[(j+1)%3];k=tuple(sorted((int(a),int(b))))
  sides[k]=sides.get(k,0)|(1 if rid[i]==576 else 2)
edges=[k for k,v in sides.items() if v==3]
def trace(edges):
 g=defaultdict(set)
 for a,b in edges:
  if a!=b:g[a].add(b);g[b].add(a)
 paths=[];seen=set()
 for a in sorted(g,key=lambda a:(len(g[a])==2,a)):
  for b in sorted(g[a]):
   if (min(a,b),max(a,b)) in seen:continue
   q=[a];i,j=a,b
   while True:
    seen.add((min(i,j),max(i,j)));q.append(j)
    if j==a or len(g[j])!=2:break
    nxt=[v for v in sorted(g[j]) if (min(v,j),max(v,j)) not in seen]
    if not nxt:break
    i,j=j,nxt[0]
   if len(q)>1:paths.append(q)
 return paths
def lengths(p):return np.r_[0,np.cumsum(np.linalg.norm(np.diff(p,axis=0),axis=1))]
def at(p,s,t):return np.array([np.interp(t,s,p[:,i]) for i in range(3)])
paths=[V[p] for p in trace(edges)];paths.sort(key=lambda p:-lengths(p)[-1])
print('contact chains',[(len(p),round(lengths(p)[-1],2),p[0].tolist(),p[-1].tolist()) for p in paths[:10]],flush=True)
guide=paths[0];ss=lengths(guide);L=ss[-1]
# Narrow ROI near bow for testing first, but guide itself strictly from contact.
T=T0[rid==576]
def sections(p,tan):
 v=(T-p)@tan;idx=np.flatnonzero((v.min(1)<0)&(v.max(1)>0));q=T[idx];v=v[idx]
 if len(q)==0:return []
 seg=np.full((len(q),2,3),np.nan);count=np.zeros(len(q),int)
 for j in range(3):
  a,b=q[:,j],q[:,(j+1)%3];va,vb=v[:,j],v[:,(j+1)%3];i=np.flatnonzero((va<0)!=(vb<0))
  k=-va[i]/(vb[i]-va[i]);seg[i,count[i]]=a[i]+k[:,None]*(b[i]-a[i]);count[i]+=1
 seg=seg[count==2]
 P,I=np.unique(np.round(seg.reshape(-1,3),6),axis=0,return_inverse=True)
 r=trace(I.reshape(-1,2).tolist())
 return [P[q] for q in r]
def choose(p,paths):
 if not paths:return None
 paths=sorted(paths,key=lambda q:min(np.linalg.norm(q[0]-p),np.linalg.norm(q[-1]-p)))
 q=paths[0]
 if np.linalg.norm(q[-1]-p)<np.linalg.norm(q[0]-p):q=q[::-1]
 if np.linalg.norm(q[0]-p)>.15:return None
 return q
def simplify(q,tol):
 if len(q)<=2:return q
 a,b=q[0],q[-1];d=b-a;e=np.linalg.norm(q-a-np.clip(((q-a)@d)/max(d@d,1e-20),0,1)[:,None]*d,axis=1);i=int(np.argmax(e))
 if e[i]<=tol:return q[[0,-1]]
 return np.concatenate([simplify(q[:i+1],tol)[:-1],simplify(q[i:],tol)])
rows=[]
for atS in np.arange(.25,L-.2,.35):
 p=at(guide,ss,atS)
 # Nominal tangent from symmetric arc length neighbors; refine candidates
 # rotated along guide, with independent source section consistency.
 d=at(guide,ss,atS+.25)-at(guide,ss,atS-.25);d/=np.linalg.norm(d)
 # Do not force a single universal angle; compare 3D normal with horizontal tilt.
 if p[0]<16:continue
 r=[]
 for yaw in [-15,-7.5,0,7.5,15]:
  a=math.radians(yaw);tan=np.array([math.cos(a)*d[0]-math.sin(a)*d[1],math.sin(a)*d[0]+math.cos(a)*d[1],d[2]]);tan/=np.linalg.norm(tan)
  q=choose(p,sections(p,tan))
  if q is None or len(q)<8:continue
  q2=simplify(q,.012);s=lengths(q)
  r.append({'yaw':yaw,'normal':tan.tolist(),'bottom':q[-1].tolist(),'length':float(s[-1]),'controls':len(q2),'path':q2.tolist(),'dense':q.tolist()})
 if r:rows.append({'s':float(atS),'guide':p.tolist(),'tangent':d.tolist(),'candidates':r})
print('rows',len(rows),flush=True)
for r in rows[::max(1,len(rows)//12)]:
 q=next((d for d in r['candidates'] if d['yaw']==0),r['candidates'][0]);print('s',round(r['s'],2),'guide',np.round(r['guide'],2),'end',np.round(q['bottom'],2),'controls',q['controls'],flush=True)
json.dump({'guide':simplify(guide,.006).tolist(),'guide_length':float(L),'rows':rows},open(out,'w'),separators=(',',':'))
