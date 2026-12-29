from PIL import Image,ImageDraw,ImageFont
import math
def dot(a,b): return sum(x*y for x,y in zip(a,b))
def unit(a): return [x/math.sqrt(dot(a,a)) for x in a]
def cross(a,b): return [a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0]]
from pathlib import Path
lines=Path("inputs/benchy-25k-rot.path").read_text().splitlines()
n=int(lines[0].split()[1]); v=[list(map(float,x.split())) for x in lines[1:n+1]]
v=[[-p[1],p[0],p[2]] for p in v]
paths=[]
for s in lines[n+1:]:
 if s.startswith("P "):paths.append((s.endswith(" S"),[]))
 elif s.strip():paths[-1][1].append(int(s))
W,H=2400,1400; ss=2
im=Image.new("RGB",(W*ss,H*ss),(8,10,15)); dr=ImageDraw.Draw(im)
def view(d,x0,w):
 d=unit(d);r=unit(cross([0,0,1],d));u=cross(d,r)
 xy=[(dot(p,r),dot(p,u)) for p in v];z=[dot(p,d) for p in v]
 lo=[min(p[i] for p in xy) for i in range(2)];hi=[max(p[i] for p in xy) for i in range(2)];s=min((w-80)/(hi[0]-lo[0]),(H-170)/(hi[1]-lo[1]));xy=[((p[0]-(lo[0]+hi[0])/2)*s+x0+w/2,-(p[1]-(lo[1]+hi[1])/2)*s+H/2+30) for p in xy]
 zmin,zmax=min(z),max(z)
 seg=[]
 for sharp,p in paths:
  for i,j in zip(p,p[1:]):
   seg.append(((z[i]+z[j])/2,i,j,sharp))
 for depth,i,j,sharp in sorted(seg):
  fade=.4+.6*(depth-zmin)/(zmax-zmin)
  col=tuple(int(c*fade) for c in ([255,123,203] if sharp else [70,232,232]))
  dr.line([tuple(c*ss for c in xy[i]),tuple(c*ss for c in xy[j])],fill=col,width=int((1.8 if sharp else 1.25)*ss))
view((1.2,-1.55,.65),0,W//2);view((-.4,-2,.2),W//2,W//2)
try: font=ImageFont.truetype("/System/Library/Fonts/Supplemental/Arial.ttf",36*ss)
except: font=ImageFont.load_default()
dr.text((60*ss,32*ss),"FLOWLOOPS: 1,236 PATHS  |  PINK = SHARP FEATURES  /  CYAN = FIELD TRACES",font=font,fill=(230,235,240))
im.resize((W,H),Image.Resampling.LANCZOS).save("Benchy-FlowLoops-paths.png")
