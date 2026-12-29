from PIL import Image,ImageDraw,ImageFont,ImageFilter,ImageChops
import json,math
D=json.load(open('closed-rail-angular-mesh.json'));P=D['vertices'];F=D['faces'];n=len(P)//5
guide=json.load(open('hull-combined-contact-paths.json'))
W,H=2400,1500;SS=3
core=Image.new('RGB',(W*SS,H*SS),(7,9,13));dr=ImageDraw.Draw(core)
def font(n):return ImageFont.truetype('/System/Library/Fonts/Supplemental/Arial.ttf',n*SS)
def text(x,y,t,s=30,c=(228,235,244)):dr.text((x*SS,y*SS),t,font=font(s),fill=c)
def dot(a,b):return sum(x*y for x,y in zip(a,b))
def cross(a,b):return(a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0])
def unit(a):
 n=math.sqrt(dot(a,a));return tuple(x/n for x in a)
def drawview(dir,box):
 d=unit(dir);r=unit(cross((0,0,1) if abs(d[2])<.99 else (0,1,0),d));u=unit(cross(d,r))
 xy=[(dot(p,r),dot(p,u),dot(p,d)) for p in P]
 lo=[min(p[i] for p in xy) for i in range(2)];hi=[max(p[i] for p in xy) for i in range(2)]
 x0,y0,w,h=box;s=min((w-60)/max(hi[0]-lo[0],1),(h-60)/max(hi[1]-lo[1],1))
 def proj(p):
  a,b=dot(p,r),dot(p,u);return ((x0+w/2+(a-(lo[0]+hi[0])/2)*s)*SS,(y0+h/2-(b-(lo[1]+hi[1])/2)*s)*SS)
 # Render actual generated mesh, with edges from the two shared boundary loops.
 for f in sorted(F,key=lambda f:sum(xy[i][2] for i in f)):
  pts=[proj(P[i]) for i in f];dr.polygon(pts,fill=(52,79,91))
 for g in guide:dr.line([proj(p) for p in g['points']],fill=(91,111,131),width=1*SS)
 for k,col in [(0,(255,101,198)),(4,(73,245,221))]:
  q=[proj(P[i*5+k]) for i in range(n)];dr.line(q+[q[0]],fill=col,width=3*SS)
 # Show only generated crosswise sample connections at a restrained interval.
 for i in range(0,n,5):dr.line([proj(P[i*5+k]) for k in range(5)],fill=(233,174,86),width=1*SS)
text(60,35,'ONE CLOSED RAIL GUIDE / SHARED TANGENT-FILLET SWEEP',47)
text(60,103,'Actual geometry, 1,600 triangles · entire perimeter · two shared attachment loops',29)
drawview((0,0,1),(100,180,2200,500));drawview((1.1,-1.6,.7),(100,730,2200,620))
text(75,690,'TOP VIEW',27);text(75,1350,'PERSPECTIVE VIEW',27)
text(720,1410,'Pink: hull attachment    Cyan: ledge attachment    Gold: sparse sweep ribs',27)
core.resize((W,H),Image.Resampling.LANCZOS).save('Benchy-closed-rail-exact-top.png')
