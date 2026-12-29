from PIL import Image,ImageDraw,ImageFont
import json,math
d=json.load(open('certified-benchy-native.json'));r=d['Result'];p=d['Crease']+d['Plane'];strict={i for pair in r['StrictPairs'] for i in (pair['A'],pair['B'])}
F='/System/Library/Fonts/Supplemental/Arial.ttf';B='/System/Library/Fonts/Supplemental/Arial Bold.ttf'
import os
if not os.path.exists(F): F='DejaVuSans.ttf';B='DejaVuSans-Bold.ttf'
im=Image.new('RGB',(1760,940),'#101820')
def text(x,y,s,n=28,b=False,c='#e5edf5'):ImageDraw.Draw(im).text((x,y),s,font=ImageFont.truetype(B if b else F,n),fill=c)
def dot(a,b):return sum(x*y for x,y in zip(a,b))
def unit(a):n=math.sqrt(dot(a,a));return [x/n for x in a]
def cross(a,b):return [a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0]]
def panel(x,y,dr,right,center,width,height,W,H):
 img=Image.new('RGB',(W,H),'#141e29');draw=ImageDraw.Draw(img);d=unit(dr);r=unit(right);u=unit(cross(d,r))
 def proj(v):
  q=[v[i]-center[i] for i in range(3)];return ((dot(q,r)/width+.5)*W,(.5-dot(q,u)/height)*H,dot(d,q))
 for only in [False,True]:
  ops=[]
  for i,path in enumerate(p):
   if (i in strict)!=only:continue
   col=('#5ce4ef' if sum(v[1] for v in path['Points'])>0 else '#ffcb68') if only else '#475561'
   for a,b in zip(path['Points'],path['Points'][1:]):
    a,b=proj(a),proj(b);ops.append(((a[2]+b[2])/2,a[:2],b[:2],col))
  for _,a,b,c in sorted(ops,key=lambda q:q[0]):draw.line((a,b),fill=c,width=3 if only else 1)
 img=img.resize((W,H));im.paste(img,(x,y))
text(25,20,'Benchy · found reflective feature pairs',45,True);text(27,78,'Automatically discovered center plane y = 0; continuous polyline agreement certified in both directions.',26,c='#a9bdcf')
text(25,128,'Top view',32,True);text(890,128,'Oblique view',32,True)
panel(25,177,(0,0,1),(1,0,0),(-1,0,24),67,54,845,680)
v=(-1,-.9,.65);panel(890,177,v,cross((0,0,1),v),(-1,0,22),78,63,845,680)
text(25,875,'132 certified pairs ≤ 0.025 mm',31,True,c='#e5edf5');text(640,875,'Blue / gold = matched sides; gray = retained independently.',28,c='#a9bdcf')
im.save('Benchy-certified-mirrored-paths.png')
