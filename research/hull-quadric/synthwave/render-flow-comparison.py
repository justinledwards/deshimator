from PIL import Image,ImageDraw,ImageFilter,ImageChops,ImageEnhance
import json,math,sys
C=json.load(open('curves-flow.json'))
W,H=2560,1664
SS=4
def sub(a,b):return tuple(x-y for x,y in zip(a,b))
def dot(a,b):return sum(x*y for x,y in zip(a,b))
def cross(a,b):return (a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0])
def unit(v):
 n=math.sqrt(dot(v,v));return tuple(x/n for x in v)
def mix(a,b,t):return tuple(a[i]+(b[i]-a[i])*t for i in range(3))
# Blue / purple / vivid pink / sherbet / golden amber, like sunset gradient.
palette=[(0.0,(255,225,100)),(.22,(255,141,75)),(.42,(255,49,135)),(.60,(228,47,244)),(.8,(117,76,255)),(1.,(70,154,255))]
def color(z):
 t=max(0,min(1,z/48))
 for (a,c),(b,d) in zip(palette,palette[1:]):
  if t<=b:return mix(c,d,(t-a)/(b-a))
 return palette[-1][1]
def make(direction,filename):
 d=unit(direction);right=unit(cross((0,0,1),d));up=unit(cross(d,right))
 center=(-.5,0,22);distance=156
 def proj(p):
  v=sub(p,center);depth=dot(v,d);fac=distance/(distance-depth)
  return dot(v,right)*fac,dot(v,up)*fac,depth
 projected=[(c['kind'],c['points'],[proj(p) for p in c['points']]) for c in C]
 X=[p[0] for _,_,ps in projected for p in ps];Y=[p[1] for _,_,ps in projected for p in ps]
 scale=min((W-280)/(max(X)-min(X)),(H-230)/(max(Y)-min(Y)))
 cx=(max(X)+min(X))/2;cy=(max(Y)+min(Y))/2
 layers=[];levels={'analytic':(2.8,1),'analytic-guide':(1.2,.45),'rail-guide':(3.6,1.15),'rail-section':(1.7,.80),'hull-guide':(3.4,1.10),'hull-section':(2.,.90),'sweep-candidate':(1.4,.48),'flow-guide':(3.2,1.05)}
 for kind,world,ps in projected:
  width,power=levels.get(kind,(2,1))
  # Thin/dim candidate features remain distinct from the main guide curves.
  for i,(a,b) in enumerate(zip(ps,ps[1:])):
   dep=(a[2]+b[2])*.5;z=(world[i][2]+world[i+1][2])*.5
   if math.dist(a[:2],b[:2])<1e-8:continue
   fade=.40+.60*max(0,min(1,(dep+36)/72))
   c=(75,255,224) if kind=='flow-guide' else color(z)
   val=min(1,fade*power)
   col=tuple(int(x*val) for x in c)
   A=((a[0]-cx)*scale+W/2,H/2-(a[1]-cy)*scale)
   B=((b[0]-cx)*scale+W/2,H/2-(b[1]-cy)*scale)
   layers.append((dep,A,B,col,width,val))
 core=Image.new('RGB',(W*SS,H*SS));glow=Image.new('RGB',(W*SS,H*SS));p=ImageDraw.Draw(core);g=ImageDraw.Draw(glow)
 for dep,A,B,c,w,v in sorted(layers,key=lambda x:x[0]):
  A=tuple(x*SS for x in A);B=tuple(x*SS for x in B)
  g.line([A,B],fill=c,width=max(1,round(w*2.7*SS)))
  p.line([A,B],fill=c,width=max(1,round(w*SS)))
 # Resolve high-resolution coverage before bloom.
 core=core.resize((W,H),Image.Resampling.LANCZOS)
 glow=glow.resize((W,H),Image.Resampling.LANCZOS)
 # Deep black field. Soft broad and near bloom, crisp neon spine.
 broad=ImageEnhance.Brightness(glow.filter(ImageFilter.GaussianBlur(24))).enhance(.85)
 halo=ImageEnhance.Brightness(glow.filter(ImageFilter.GaussianBlur(7))).enhance(1.7)
 img=ImageChops.add(broad,halo);img=ImageChops.add(img,core)
 # Add a very narrow pale-colored highlight to just the principal foreground guide curves.
 # No model surface or triangle edges are rendered.
 img.save(filename,optimize=True)
make((1.2,-1.55,.65),'Benchy-curvature-guide-comparison.png')
