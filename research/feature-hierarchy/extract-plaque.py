import struct,json,gzip,math,collections,sys
if len(sys.argv)!=4:raise SystemExit("Usage: extract-plaque.py source.stl classifier-report.json.gz output.json")
s=open(sys.argv[1],'rb').read();d=json.load(gzip.open(sys.argv[2]))
G=collections.defaultdict(set)
for e in d['edges']:
 if e['kind']!='crease':continue
 p=struct.unpack_from('<9f',s,84+50*e['face']+12)
 k=e['side'];l=(k+1)%3
 a,b=tuple(p[k*3:k*3+3]),tuple(p[l*3:l*3+3])
 if not all(-31<x<-26 and abs(y)<7.3 and 5.05<z<8.25 for x,y,z in (a,b)):continue
 G[a].add(b);G[b].add(a)
seen=set(); comps=[]
for p in G:
 if p in seen:continue
 stack=[p];seen.add(p);c=[]
 while stack:
  p=stack.pop();c.append(p)
  for q in G[p]:
   if q not in seen:seen.add(q);stack.append(q)
 comps.append(c)
comps.sort(key=lambda c:len(c),reverse=True)
for i,c in enumerate(comps[:35]):
 print(i,len(c),sum(len(G[p])==2 for p in c),[round(min(p[j] for p in c),4) for j in range(3)],[round(max(p[j] for p in c),4) for j in range(3)])
json.dump([{'points':c,'edges':[(p,q) for p in c for q in G[p] if p<q]} for c in comps],open(sys.argv[3],'w'))
