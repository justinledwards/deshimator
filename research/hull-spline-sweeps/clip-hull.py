"""Testing-only region: lower exterior shell from a verified stock reference.
Clip both ends on predeclared horizontal planes; preserve the actual mesh,
don't reconstruct or cap. Output is an intentional open surface."""
import struct,math,sys,pathlib
src=pathlib.Path(sys.argv[1]);dst=pathlib.Path(sys.argv[2]); lo,hi=map(float,sys.argv[3:5])
def inter(a,b,h):
 if a>b:a,b=b,a
 t=(h-a[2])/(b[2]-a[2])
 return (a[0]+t*(b[0]-a[0]),a[1]+t*(b[1]-a[1]),h)
def clip(p,h,lower):
 out=[]
 for a,b in zip(p,p[1:]+p[:1]):
  A=(a[2]>=h if lower else a[2]<=h); B=(b[2]>=h if lower else b[2]<=h)
  if A:out.append(a)
  if A!=B:out.append(inter(a,b,h))
 return out
def f32(p):return struct.unpack('<3f',struct.pack('<3f',*p))
def cross(a,b):return (a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0])
def sub(a,b):return tuple(x-y for x,y in zip(a,b))
srcbytes=src.read_bytes();out=[]
for f in struct.iter_unpack('<12fH',srcbytes[84:]):
 p=list((f[3:6],f[6:9],f[9:12]));p=clip(p,lo,True)
 if len(p)<3:continue
 p=clip(p,hi,False)
 if len(p)<3:continue
 p=list(map(f32,p))
 for j in range(1,len(p)-1):
  a,b,c=p[0],p[j],p[j+1]
  if len({a,b,c})<3:continue
  n=cross(sub(b,a),sub(c,a));l=math.sqrt(sum(x*x for x in n))
  if l<=1e-10:continue
  out.append(struct.pack('<12fH',*(x/l for x in n),*a,*b,*c,0))
dst.write_bytes(b'Stock outer hull clip, no cap'.ljust(80,b'\0')+struct.pack('<I',len(out))+b''.join(out))
print('source faces',struct.unpack_from('<I',srcbytes,80)[0],'clipped',len(out),'planes',lo,hi)
