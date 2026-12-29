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
# Trunk bows naturally from the roots toward a slightly right-leaning crown.
root=(990,1515);crown=(635,425);trunk=path(root,(716,1250),(754,700),crown)
left=[];right=[]
for i,(x,y) in enumerate(trunk):
 j=max(0,i-1);k=min(len(trunk)-1,i+1);dx,dy=unit(trunk[k][0]-trunk[j][0],trunk[k][1]-trunk[j][1]);t=i/(len(trunk)-1);w=29*(1-t)**1.4+11+1.5*math.sin(t*36)
 left.append((x-dy*w,y+dx*w));right.append((x+dy*w,y-dx*w))
poly(left+right[::-1]);poly([(920,1520),(1000,1490),(1062,1526),(1100,1540),(872,1540)])
# Distinct fronds with individually tapered leaflets. Endpoints authored as a
# stylized tropical silhouette; each blade follows its own curved spine.
fronds=[((480,280),(170,180),(105,430),.98),((512,164),(302,51),(170,120),.94),((575,173),(650,60),(765,25),.88),((708,175),(955,130),(1110,260),1.05),((809,265),(1110,336),(1220,570),.97),((790,415),(973,550),(1005,708),.88),((552,455),(395,630),(348,790),.8),((443,357),(238,465),(160,660),.83)]
for ci,(b,c,d,fac) in enumerate(fronds):
 a=crown;pts=path(a,b,c,d,110)
 # Thin central rachis, thickest at crown.
 L=[];R=[]
 for i,(x,y)in enumerate(pts):
  j=max(0,i-1);k=min(110,i+1);dx,dy=unit(pts[k][0]-pts[j][0],pts[k][1]-pts[j][1]);t=i/110;w=12*(1-t)**1.1+1;L.append((x-dy*w,y+dx*w));R.append((x+dy*w,y-dx*w))
 poly(L+R[::-1])
 for i in range(8,105,4):
  t=i/110;x,y=pts[i];dx,dy=unit(pts[i+1][0]-pts[i-1][0],pts[i+1][1]-pts[i-1][1]);nx,ny=-dy,dx
  length=fac*(20+96*math.sin(math.pi*t)**.8)*(1-.52*t)
  for side in (-1,1):
   le=length*(.88+rng.random()*.24)*(1 if side==1 else .85);x1=x+dx*le*.15+side*nx*le*.40;y1=y+dy*le*.15+side*ny*le*.40;x2=x+dx*le*.63+side*nx*le*.80;y2=y+dy*le*.63+side*ny*le*.80;tip=(x+dx*le*.95+side*nx*le*.95,y+dy*le*.95+side*ny*le*.95+le*.14)
   spine=path((x,y),(x1,y1),(x2,y2),tip,14);wmax=6.4*fac*(1-.45*t);q=[];r=[]
   for j,(xx,yy)in enumerate(spine):
    tt=j/14;ww=wmax*math.sin(math.pi*tt)**.75;jj=max(0,j-1);kk=min(14,j+1);tx,ty=unit(spine[kk][0]-spine[jj][0],spine[kk][1]-spine[jj][1]);q.append((xx-ty*ww,yy+tx*ww));r.append((xx+ty*ww,yy-tx*ww))
   poly(q+r[::-1])
p.ellipse(((crown[0]-25)*S,(crown[1]-28)*S,(crown[0]+25)*S,(crown[1]+28)*S),fill=255)
pm=pm.resize((int(W*.94),int(H*.94)),Image.Resampling.LANCZOS)
full=Image.new("L",(W,H));full.paste(pm,(35,44));pm=full
# Green crown backlight fading through lime to sulfur yellow at the roots.
def gradient(sz,stops):
 w,h=sz;im=Image.new('RGB',(1,h));pix=im.load()
 for y in range(h):
  t=y/max(1,h-1)
  for (a,c),(b,d) in zip(stops,stops[1:]):
   if t<=b:pix[0,y]=tuple(round(x+(z-x)*max(0,min(1,(t-a)/(b-a)))) for x,z in zip(c,d));break
  else:pix[0,y]=stops[-1][1]
 return im.resize((w,h))
pg=gradient((W,H),[(0,(44,255,129)),(.38,(85,255,73)),(.68,(199,255,35)),(1,(255,210,34))]);black=Image.new('RGB',(W,H));glow=black.copy()
for radius,power in [(160,.8),(72,.95),(25,.8),(8,.65)]:
 m=pm.filter(ImageFilter.GaussianBlur(radius));m=ImageEnhance.Brightness(m).enhance(power);glow=ImageChops.add(glow,Image.composite(pg,black,m))
glow=Image.composite(black,glow,pm)
# Preserve exact construction outlines and their glow by additive compositing
# onto the palm silhouette, with a deliberate title-safe bottom margin.
ship=Image.open('Benchy-projected-meeting-neon.png').convert('RGB');ship=ship.resize((2350,1469),Image.Resampling.LANCZOS)
sl=black.copy();sl.paste(ship,(535,-5));canvas=ImageChops.add(glow,sl)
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
canvas=ImageChops.lighter(canvas,Image.composite(tg,black,mask));canvas.save('Deshimator-neon-palm-poster.png',optimize=True)
