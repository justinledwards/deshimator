from PIL import Image,ImageDraw,ImageFont
import json,math
W,H=2400,1760;S=2
im=Image.new('RGB',(W*S,H*S),(12,19,28));d=ImageDraw.Draw(im)
def f(n):return ImageFont.truetype('/System/Library/Fonts/Supplemental/Arial.ttf',n*S)
def txt(x,y,t,n=27,c=(228,238,247)):d.text((x*S,y*S),t,font=f(n),fill=c)
def line(p,q,c,w=1):d.line([(p[0]*S,p[1]*S),(q[0]*S,q[1]*S)],fill=c,width=w*S)
txt(55,35,'BOTTOM PLANE / ORIGINAL VS RECONSTRUCTED',46)
txt(55,105,'Orthographic view, identical scale and orientation · original left, independently tessellated fillet right',28)
for j,name in enumerate(['original','adaptive']):
 a=Image.open('bottom-plan-'+name+'.ppm');a.thumbnail((1170,610));im.paste(a.resize((a.width*S,a.height*S)),(j*1200*S,165*S))
 txt(j*1200+40,790,'ORIGINAL' if j==0 else 'RECONSTRUCTED',32)
source=json.load(open('bottom-contact-paths.json'))[0]['points']
D=json.load(open('assembled-trimmed-hull.json'));indices=json.load(open('assembled-boundary-loops.json'))[0];old=[D['vertices'][i] for i in indices]
old=json.load(open('parent-bottom-outline.json'))
new=json.load(open('adaptive-bottom-outline.json'))
# magnified rear corner, two opposite ends of the same outline.
txt(70,860,'REAR EDGE OVERLAY (1 mm grid, 0.1 mm minor lines)',36)
for j,sign in enumerate([1,-1]):
 x0=160+j*1200;y0=1010;ww=1000;hh=620;xmin,xmax=-25.5,-19.5;ymin,ymax=4.3,7.5
 scale=min(ww/(xmax-xmin),hh/(ymax-ymin))
 def proj(p):return x0+(p[0]-xmin)*scale,y0+hh-(p[1]-ymin)*scale
 for u in range(-255,-194):
  x=u/10;line(proj((x,ymin)),proj((x,ymax)),(58,78,92) if u%10==0 else (25,39,50),1)
 for u in range(43,76):
  y=u/10;line(proj((xmin,y)),proj((xmax,y)),(58,78,92) if u%10==0 else (25,39,50),1)
 for x in range(-25,-19):a=proj((x,ymin));txt(a[0]-16,a[1]+15,str(x),22)
 for y in [5,6,7]:a=proj((xmin,y));txt(a[0]-34,a[1]-12,str(y),22)
 for seq,col,w in [(source,(255,231,156),5),(old,(239,92,174),2),(new,(62,244,220),2)]:
  for a,b in zip(seq,seq[1:]+seq[:1]):
   a=(a[0],sign*a[1]);b=(b[0],sign*b[1])
   if all(xmin<=p[0]<=xmax and ymin<=p[1]<=ymax for p in [a,b]):line(proj(a),proj(b),col,w)
 txt(x0,965,'+Y REAR CORNER' if sign>0 else '−Y REAR CORNER (REFLECTED)',25)
txt(55,1705,'Gold: source  ·  Pink: previous actual mesh edge  ·  Cyan: true fillet, independently tessellated',26)
im.resize((W,H),Image.Resampling.LANCZOS).save('Benchy-bottom-corrected-cut.png')
