"""Independent rotational controls. Each fixture is closed and highly sampled."""
import math,struct,pathlib,json,sys
root=pathlib.Path(sys.argv[1]);root.mkdir(parents=True,exist_ok=True)
cases=[
 ("round-large","round",20,2,30,120,16,False,1.0),
 ("round-small-tilted","round",8,.6,18,96,14,True,1.0),
 ("round-fat-tilted","round",30,6,45,160,20,True,1.0),
 ("inward-round","inward",16,1.2,20,120,16,True,1.0),
 ("sharp","sharp",20,2,30,120,16,False,1.0),
 ("chamfer","chamfer",20,2,30,120,16,True,1.0),
 ("shallow-chamfer","shallow",20,2,30,120,16,True,1.0),
 ("elliptic","round",20,2,30,120,16,True,1.25),
]
def unit(v):
 d=math.sqrt(sum(x*x for x in v));return tuple(x/d for x in v)
def cross(a,b):return (a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0])
def sub(a,b):return tuple(x-y for x,y in zip(a,b))
truth=[]
for name,kind,R,f,H,N,M,rot,ellipse in cases:
 profile=[]
 if kind=="inward": # closed tube meridian, top outer to top inner, down bore
  inner=R*.48
  profile=[(R,H)]+[(inner+f-f*math.sin(i*math.pi/2/M),H-f+f*math.cos(i*math.pi/2/M)) for i in range(M+1)]
  profile += [(inner,(H-f)*(1-i/16)) for i in range(1,17)]
  profile += [(R,0)]+[(R,H*i/16) for i in range(1,16)]
 else:
  if kind=="round":profile=[(R-f+f*math.sin(i*math.pi/2/M),H-f+f*math.cos(i*math.pi/2/M)) for i in range(M+1)]
  elif kind in ("chamfer","shallow"):profile=[(R-f+f*i/M,H-f*i/M*(.1 if kind=="shallow" else 1)) for i in range(M+1)]
  else:profile=[(R,H)]
  z=profile[-1][1];profile += [(R,z*(1-i/16)) for i in range(1,17)]
 P=[];F=[]
 axis=unit((.3,-.7,.5)) if rot else (0,0,1)
 u=unit(cross((0,1,0),axis)); v=cross(axis,u)
 offset=(13,-5,7) if rot else (0,0,0)
 def pose(x,y,z):return tuple(offset[k]+u[k]*x*ellipse+v[k]*y+axis[k]*z for k in range(3))
 for r,z in profile:
  for i in range(N):a=i*math.tau/N;P.append(pose(r*math.cos(a),r*math.sin(a),z))
 for j in range(len(profile) if kind=="inward" else len(profile)-1):
  for i in range(N):
   k=(i+1)%N;a=j*N+i;b=j*N+k;c=((j+1)%len(profile))*N+i;d=((j+1)%len(profile))*N+k
   F.extend([(a,b,c),(b,d,c)] if kind=="inward" else [(a,c,b),(b,c,d)])
 if kind!="inward":
  top=len(P);P.append(pose(0,0,H));bottom=len(P);P.append(pose(0,0,0));k=(len(profile)-1)*N
  for i in range(N):j=(i+1)%N;F.extend([(top,i,j),(bottom,k+j,k+i)])
 with (root/(name+'.stl')).open('wb') as out:
  out.write(b'CIRCULAR-FILLET-CONTROL'.ljust(80,b'\0'));out.write(struct.pack('<I',len(F)))
  for a,b,c in F:
   p,q,s=P[a],P[b],P[c];n=unit(cross(sub(q,p),sub(s,p)));out.write(struct.pack('<12fH',*n,*p,*q,*s,0))
 truth.append(dict(name=name,kind=kind,R=R,F=f,H=H,N=N,M=M,rotation=rot,ellipse=ellipse,axis=axis,u=u,v=v,offset=offset,expected=int(kind in ("round","inward") and ellipse==1),faces=len(F)))
(root/'truth.json').write_text(json.dumps(truth,indent=2))
