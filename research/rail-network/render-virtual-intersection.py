from PIL import Image,ImageDraw,ImageFont,ImageFilter,ImageChops
import json,math
D=json.load(open('virtual-rail-intersection.json'));C=D['curve'];H=D['hullAttachment'];L=D['ledgeAttachment']
W,Hh=2400,1600;SS=3
im=Image.new('RGB',(W*SS,Hh*SS),(5,8,13));dr=ImageDraw.Draw(im)
def font(n):return ImageFont.truetype('/System/Library/Fonts/Supplemental/Arial.ttf',n*SS)
def text(x,y,t,s=28,c=(228,235,244)):dr.text((x*SS,y*SS),t,font=font(s),fill=c)
def dot(a,b):return sum(x*y for x,y in zip(a,b))
def cross(a,b):return(a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0])
def unit(a):
 n=math.sqrt(dot(a,a));return tuple(x/n for x in a)
def view(dir,box,comparison=False):
 d=unit(dir);r=unit(cross((0,0,1) if abs(d[2])<.99 else (0,1,0),d));u=unit(cross(d,r))
 xy=[(dot(p,r),dot(p,u)) for p in C];lo=[min(p[i] for p in xy) for i in range(2)];hi=[max(p[i] for p in xy) for i in range(2)]
 x0,y0,w,h=box;s=min((w-60)/max(hi[0]-lo[0],1),(h-60)/max(hi[1]-lo[1],1))
 def proj(p):
  a,b=dot(p,r),dot(p,u);return ((x0+w/2+(a-(lo[0]+hi[0])/2)*s)*SS,(y0+h/2-(b-(lo[1]+hi[1])/2)*s)*SS)
 if comparison:
  for A,c in [(H,(243,78,173)),(L,(57,183,211))]:
   q=[proj(p) for p in A];dr.line(q+[q[0]],fill=c,width=2*SS)
 q=[proj(p) for p in C];dr.line(q+[q[0]],fill=(255,228,132),width=4*SS)
text(65,40,'THE INFERRED SHARP INTERSECTION / BEFORE THE FILLET',48)
text(65,110,'Gold is the original-parent intersection hypothesis, computed from the tangent supports',29)
view((0,0,1),(80,195,2240,540));text(70,760,'EXACT OVERHEAD · SINGLE CLOSED CURVE',28,(255,228,132))
view((1.1,-1.6,.7),(80,820,2240,645),True)
text(65,1475,'PERSPECTIVE  ·  GOLD = VIRTUAL CORNER    PINK / CYAN = FILLET CONTACTS',26)
im.resize((W,Hh),Image.Resampling.LANCZOS).save('Benchy-virtual-rail-intersection.png')
