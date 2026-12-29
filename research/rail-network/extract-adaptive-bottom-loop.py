import json,math
from collections import Counter,defaultdict
D=json.load(open('assembled-stern-adaptive-bottom-hull.json'));P=D['vertices'];F=D['faces']
E=Counter(tuple(sorted((a,b))) for f in F for a,b in zip(f,f[1:]+f[:1]))
adj=defaultdict(list)
for (a,b),n in E.items():
 if n==1 and abs(P[a][2])<1e-6 and abs(P[b][2])<1e-6:
  adj[a].append(b);adj[b].append(a)
assert all(len(n)==2 for n in adj.values())
start=min(adj);loop=[start];pre=-1;u=start
while True:
 v=next(i for i in adj[u] if i!=pre)
 if v==start:break
 loop.append(v);pre,u=u,v
assert len(loop)==len(adj)
outline=[P[i] for i in loop]
json.dump([loop],open('adaptive-bottom-boundary-loops.json','w'))
json.dump(outline,open('adaptive-bottom-outline.json','w'))
def dist(p,seg):
 a,b=seg;dx=b[0]-a[0];dy=b[1]-a[1];t=max(0,min(1,((p[0]-a[0])*dx+(p[1]-a[1])*dy)/max(dx*dx+dy*dy,1e-22)))
 return math.hypot(p[0]-a[0]-t*dx,p[1]-a[1]-t*dy)
source=json.load(open('bottom-contact-paths.json'))[0]['points']
q=[p for p in source if p[0]<-23.3 and abs(p[1])>4.795]
for name,pts in [('previous',json.load(open('parent-bottom-outline.json'))),('adaptive',outline)]:
 seg=list(zip(pts,pts[1:]+pts[:1]));e=sorted(min(dist(p,s) for s in seg) for p in q)
 print(name,'outline nodes',len(pts),'rear arc P95',e[int(.95*(len(e)-1))],'max',max(e))
