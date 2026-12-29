import json,math
from PIL import Image,ImageDraw,ImageFont
D=json.load(open('virtual-rail-intersection.json'));P=D['curve'];W,H=2200,1400;S=3
im=Image.new('RGB',(W*S,H*S),(7,11,17));d=ImageDraw.Draw(im)
def font(n):return ImageFont.truetype('/System/Library/Fonts/Supplemental/Arial.ttf',n*S)
def txt(x,y,t,n=24,c=(227,235,246)):d.text((x*S,y*S),t,font=font(n),fill=c)
def draw(a,b,c,w=1):d.line([(a[0]*S,a[1]*S),(b[0]*S,b[1]*S)],fill=c,width=w*S)
def distance(p,q):
 return math.hypot(p[0]-q[0],p[1]-q[1])
def segdist(p,a,b):
 v=[b[i]-a[i] for i in range(2)];w=[p[i]-a[i] for i in range(2)];t=max(0,min(1,sum(v[i]*w[i] for i in range(2))/max(1e-20,sum(x*x for x in v))))
 return distance(p,[a[i]+t*v[i] for i in range(2)])
err=[min(segdist((p[0],-p[1]),a,b) for a,b in zip(P,P[1:]+P[:1])) for p in P]
print('virtual reflected max xy',max(err))
def panel(x0,y0,w,h,ymin,ymax,overlay=False):
 xmin,xmax=-32,34;scale=min(w/(xmax-xmin),h/(ymax-ymin));cx=x0+w/2;cy=y0+h/2;yc=(ymin+ymax)/2;xc=(xmin+xmax)/2
 def proj(p):return cx+(p[0]-xc)*scale,cy-(p[1]-yc)*scale
 for x in range(-30,35):
  if x%5==0:
   a,b=proj((x,ymin)),proj((x,ymax));draw(a,b,(49,64,78),1);txt(a[0]-13,b[1]-32,str(x),20)
  else:draw(proj((x,ymin)),proj((x,ymax)),(25,34,45),1)
 for y in range(math.ceil(ymin),math.floor(ymax)+1):
  a,b=proj((xmin,y)),proj((xmax,y));draw(a,b,(106,132,150) if y==0 else (49,64,78) if y%5==0 else (25,34,45),2 if y==0 else 1)
  if y%5==0:txt(a[0]-45,a[1]-12,str(y),20)
 def ln(A,col,width=3):
  for a,b in zip(A,A[1:]+A[:1]):draw(proj(a),proj(b),col,width)
 if not overlay:
  # Exact split. For center crossing segments both endpoint signs agree or one is zero.
  for a,b in zip(P,P[1:]+P[:1]):
   col=(255,107,191) if (a[1]+b[1])/2>=0 else (73,236,230)
   draw(proj(a),proj(b),col,4)
 else:
  for sign,col,wid in [(1,(255,107,191),6),(-1,(73,236,230),2)]:
   for a,b in zip(P,P[1:]+P[:1]):
    if sign*(a[1]+b[1])>=-1e-9:
     draw(proj((a[0],abs(a[1]))),proj((b[0],abs(b[1]))),col,wid)
 txt(x0+w-95,y0+h+14,'x (mm)',19);txt(x0-45,y0-40,'y (mm)',19)
txt(55,25,'PRE-FILLET INTERSECTION · REFLECTION CHECK',43)
txt(55,87,'Exact overhead  |  pink = +Y half  ·  cyan = −Y half  |  1 mm grid; major lines every 5 mm',27)
panel(165,175,1900,650,-17,17)
txt(55,890,'REFLECTED OVERLAY (+Y half over the mirrored −Y half)',29)
panel(165,970,1900,340,0,17,True)
txt(55,1350,'Virtual curve mirrored by construction; independently, original STL blend reflection P95 = 0.00055 mm.',25)
im.resize((W,H),Image.Resampling.LANCZOS).save('Benchy-intersection-symmetry-grid.png')
