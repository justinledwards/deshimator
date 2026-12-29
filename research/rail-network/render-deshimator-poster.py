"""Original procedural neon title treatment. The boat is the exact recovered
construction-outline render; black palm cutout and title are vector-like
Pillow paths, not a regenerated interpretation of the geometry."""
from PIL import Image,ImageDraw,ImageFilter,ImageChops,ImageFont,ImageEnhance
import math,random
W,H,S=2800,1800,3
rng=random.Random(77)
# Draw the palm in a supersampled monochrome mask so its cutout is clean.
pm=Image.new('L',(W*S,H*S));p=ImageDraw.Draw(pm)
def poly(points,fill=255):p.polygon([(round(x*S),round(y*S))for x,y in points],fill=fill)
def bez(a,b,c,d,t):return tuple((1-t)**3*a[i]+3*(1-t)**2*t*b[i]+3*(1-t)*t*t*c[i]+t**3*d[i]for i in range(2))
def path(a,b,c,d,n=100):return [bez(a,b,c,d,t/n)for t in range(n+1)]
def unit(x,y):n=math.hypot(x,y);return x/n,y/n
# Monumental, simplified palm logo behind the complete boat and wordmark.
# Thick sweeping trunk and six full, uninterrupted frond silhouettes.
root=(1640,1745);crown=(1298,385)
trunk=path(root,(1275,1530),(1445,790),crown,125)
left=[];right=[]
for i,(x,y) in enumerate(trunk):
 j=max(0,i-1);k=min(len(trunk)-1,i+1);dx,dy=unit(trunk[k][0]-trunk[j][0],trunk[k][1]-trunk[j][1]);t=i/(len(trunk)-1);w=100*(1-t)**1.3+43
 left.append((x-dy*w,y+dx*w));right.append((x+dy*w,y-dx*w))
poly(left+right[::-1])
# Arcade-style fronds: one chunky polygon each, with a few deliberately
# broad angular bite-outs. No delicate leaflets, no rounded banana shapes.
fronds=[
 ((1030,130),(610,60),(170,235),124),
 ((900,250),(470,340),(125,670),145),
 ((1050,390),(755,605),(430,990),119),
 ((1245,175),(1290,80),(1450,40),101),
 ((1510,120),(1940,30),(2580,245),135),
 ((1630,260),(2140,365),(2720,675),145),
 ((1520,390),(1890,650),(2275,980),122),
]
for index,(b,c,tip,width) in enumerate(fronds):
 a=crown
 def frame(t):
  x,y=bez(a,b,c,tip,t);lo=max(0,t-.001);hi=min(1,t+.001);p0=bez(a,b,c,tip,lo);p1=bez(a,b,c,tip,hi);dx,dy=unit(p1[0]-p0[0],p1[1]-p0[1]);return x,y,-dy,dx
 def edge(t,side,factor=1.0,offset=0):
  x,y,nx,ny=frame(min(1,max(0,t+offset)));wd=width*(math.sin(math.pi*t)**.73)*factor
  return x+nx*wd*side,y+ny*wd*side
 # Uneven sawteeth, sharp cut-ins. The substantial central strip remains
 # solid black; on one side deeper bites give the classic ragged fan shape.
 sides=[]
 for side in [-1,1]:
  points=[crown];n=6 if side==1 else 5
  for k in range(n):
   t=.10+(.86/n)*k;u=t+.065;v=t+.116
   points.append(edge(t,side,1.03))
   points.append(edge(u,side,.91))
   points.append(edge(u+.013,side,.30 if (k+index)%3!=1 else .46, -.025))
   points.append(edge(v,side,1.02))
  points.append(tip);sides.append(points)
 poly(sides[0]+sides[1][-2:0:-1])
p.ellipse(((crown[0]-72)*S,(crown[1]-65)*S,(crown[0]+72)*S,(crown[1]+65)*S),fill=255)
pm=pm.resize((W,H),Image.Resampling.LANCZOS)
# Two gigantic side silhouettes frame the boat from the rear layer. The
# middle is reserved for the neon construction lines, palms overlap the
# far edges and wordmark instead of obscuring the cabin.
left=pm.resize((int(W*.67),int(H*.92)),Image.Resampling.LANCZOS)
right=pm.transpose(Image.Transpose.FLIP_LEFT_RIGHT).resize((int(W*.62),int(H*.86)),Image.Resampling.LANCZOS)
pm=Image.new('L',(W,H));m2=Image.new('L',(W,H));pm.paste(left,(-590,120));m2.paste(right,(W-right.width+520,210));pm=ImageChops.lighter(pm,m2)
# Green crown backlight fading through lime to sulfur yellow at the roots.
def gradient(sz,stops):
 w,h=sz;im=Image.new('RGB',(1,h));pix=im.load()
 for y in range(h):
  t=y/max(1,h-1)
  for (a,c),(b,d) in zip(stops,stops[1:]):
   if t<=b:pix[0,y]=tuple(round(x+(z-x)*max(0,min(1,(t-a)/(b-a)))) for x,z in zip(c,d));break
  else:pix[0,y]=stops[-1][1]
 return im.resize((w,h))
pg=gradient((W,H),[(0,(11,57,29)),(.38,(21,74,35)),(.68,(62,72,14)),(1,(111,84,13))]);black=Image.new('RGB',(W,H));glow=black.copy()
for radius,power in [(290,.85),(150,.4),(65,.13)]:
 m=pm.filter(ImageFilter.GaussianBlur(radius));m=ImageEnhance.Brightness(m).enhance(power);glow=ImageChops.add(glow,Image.composite(pg,black,m))
glow=Image.composite(black,glow,pm)
# Preserve exact construction outlines and their glow by additive compositing
# onto the palm silhouette, with a deliberate title-safe bottom margin.
ship=Image.open('Benchy-projected-meeting-neon-corrected.png').convert('RGB');ship=ship.resize((2300,1438),Image.Resampling.LANCZOS)
sl=black.copy();sl.paste(ship,((W-2300)//2,12));canvas=ImageChops.screen(glow,sl)
# Heavy custom letter-spaced italic title with horizontal negative-space cuts.
fontfile='/System/Library/Fonts/Supplemental/Arial Bold Italic.ttf';font=ImageFont.truetype(fontfile,305*S);label='DESHIMATOR';tmp=Image.new('L',(W*S,410*S));dr=ImageDraw.Draw(tmp)
font_size=305*S
while dr.textlength(label,font=font)>(W-220)*S:
 font_size-=6*S;font=ImageFont.truetype(fontfile,font_size)
box=dr.textbbox((0,0),label,font=font,stroke_width=0);tw=box[2]-box[0];th=box[3]-box[1];dr.text(((tmp.width-tw)/2-box[0],20*S-box[1]),label,font=font,fill=255)
# Stripes taper in thickness/density toward the lower half, while upper
# letter caps remain legible. Make actual cutouts, not overlaid black strokes.
for frac,w in [(.36,3.8),(.43,4.1),(.50,4.8),(.57,5.5),(.64,6.6),(.71,7.3),(.78,8.2),(.85,9.3)]:
 yy=20*S+th*frac;dr.rectangle((0,int(yy),tmp.width,int(yy+w*S)),fill=0)
# Trim unused mask and place text across the lower margin.
mask=Image.new('L',(W*S,H*S));mask.paste(tmp,(0,1465*S));mask=mask.resize((W,H),Image.Resampling.LANCZOS)
tg=gradient((W,H),[(0,(80,215,255)),(.80,(167,104,255)),(.85,(255,81,230)),(.92,(255,109,113)),(1,(255,225,89))])
for rad,amp in [(24,.62),(9,.70),(3,.55)]:
 m=ImageEnhance.Brightness(mask.filter(ImageFilter.GaussianBlur(rad))).enhance(amp);canvas=ImageChops.add(canvas,Image.composite(tg,black,m))
canvas=ImageChops.lighter(canvas,Image.composite(tg,black,mask));canvas.save('Deshimator-neon-palm-poster-corrected.png',optimize=True)
