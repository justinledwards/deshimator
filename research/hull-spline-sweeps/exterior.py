import struct,sys,pathlib,collections,math
p=pathlib.Path(sys.argv[1]);raw=p.read_bytes();faces=list(struct.iter_unpack('<12fH',raw[84:]));ids={};par=[]
def find(x):
 while par[x]!=x:par[x]=par[par[x]];x=par[x]
 return x
def idx(p):
 if p not in ids:ids[p]=len(par);par.append(len(par))
 return ids[p]
per=[]
for f in faces:
 a,b,c=[idx(tuple(f[i:i+3])) for i in (3,6,9)]
 for q in (b,c):par[find(q)]=find(a)
 per.append(a)
counts=collections.Counter(find(i) for i in per);main=counts.most_common(1)[0][0];selected=[f for i,f in zip(per,faces) if find(i)==main]
pathlib.Path(sys.argv[2]).write_bytes(b'Exterior stock hull band, open'.ljust(80,b'\0')+struct.pack('<I',len(selected))+b''.join(struct.pack('<12fH',*x) for x in selected))
print('components',list(counts.values()),'exterior',len(selected))
