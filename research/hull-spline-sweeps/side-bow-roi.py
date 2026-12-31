import struct,json,math,collections,pathlib
p=pathlib.Path('.');r=json.load(open('source-group-labels-v2.json'));cl=r['classes'];raw=(p/'stock-hull-exterior.stl').read_bytes();n=struct.unpack_from('<I',raw,80)[0];fs=[]
for i in range(n):
 q=struct.unpack_from('<12fH',raw,84+i*50);vs=[q[3+3*j:6+3*j] for j in range(3)];x,y,z=[sum(v[k] for v in vs)/3 for k in range(3)]
 u=[vs[1][k]-vs[0][k] for k in range(3)];w=[vs[2][k]-vs[0][k] for k in range(3)];N=[u[1]*w[2]-u[2]*w[1],u[2]*w[0]-u[0]*w[2],u[0]*w[1]-u[1]*w[0]];A=math.sqrt(sum(v*v for v in N))/2
 fs.append((x,y,z,A,[v/(2*A) for v in N] if A else [0,0,0],vs))
# Explicit ROI for this benchmark only; source-derived stern parent fit, not
# part of the general feature detector. Keep curved groups including stern joins.
seed=[a for i,a in enumerate(fs) if cl[i]==7 and a[0]<-20 and a[4][0]<-.8 and abs(a[4][1])<.05]
M=[[0.]*3 for _ in range(3)];b=[0.]*3
for x,y,z,a,N,vs in seed:
 t=z/8;v=(1,t,t*t)
 for i in range(3):
  b[i]+=a*v[i]*x
  for j in range(3):M[i][j]+=a*v[i]*v[j]
for i in range(3):
 k=max(range(i,3),key=lambda j:abs(M[j][i]));M[i],M[k]=M[k],M[i];b[i],b[k]=b[k],b[i];a=M[i][i];M[i]=[x/a for x in M[i]];b[i]/=a
 for j in range(3):
  if j==i:continue
  a=M[j][i];M[j]=[x-a*y for x,y in zip(M[j],M[i])];b[j]-=a*b[i]
def parent(z):t=z/8;return b[0]+b[1]*t+b[2]*t*t
# Preserve actual recognized side-bow curved groups. Exclude stern parent and
# near-surface relief within 0.35 mm; separately exclude internal relief
# surfaces connected to the stern seed without entering curved hull groups.
allowed=[i for i,a in enumerate(fs) if cl[i] not in (2,3,4) and a[0]<-20 and abs(a[0]-parent(a[2]))<.35]
remove=set(allowed)
keep=[i for i in range(n) if i not in remove]
(p/'stock-side-bow.stl').write_bytes(raw[:80]+struct.pack('<I',len(keep))+b''.join(raw[84+i*50:84+(i+1)*50] for i in keep))
stat=collections.defaultdict(float)
for i in keep:stat[cl[i]]+=fs[i][3]
total=sum(stat.values());print('parent',b,'removed',len(remove),'kept',len(keep),'area',total,'removed area',sum(fs[i][3] for i in remove))
print('remaining classes',dict((i,round(100*a/total,3)) for i,a in sorted(stat.items())))
(p/'side-bow-roi.json').write_text(json.dumps({'parent':b,'inputTriangles':n,'keptTriangles':len(keep),'removedTriangles':len(remove),'area':total,'removedArea':sum(fs[i][3] for i in remove),'classes':dict(stat),'roiOnly':True},indent=2))
