import math,json,os,sys
from PIL import Image,ImageDraw,ImageFont
root=sys.argv[1];base=sys.argv[2].rstrip('/')+'/'
data=json.load(open(base+'diagnostic.json'));heat=json.load(open(base+'heat-lines.json'))
F='/System/Library/Fonts/Supplemental/Arial.ttf';B='/System/Library/Fonts/Supplemental/Arial Bold.ttf'
import os
if not os.path.exists(F): F='DejaVuSans.ttf';B='DejaVuSans-Bold.ttf'
BG='#121a24';T='#e5edf5';SUB='#a9bdcf'
def text(im,xy,s,n=26,b=False,col=T):ImageDraw.Draw(im).text(xy,s,font=ImageFont.truetype(B if b else F,n),fill=col)
def dot(a,b):return sum(x*y for x,y in zip(a,b))
def cross(a,b):return (a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0])
def unit(a):l=math.sqrt(dot(a,a));return tuple(x/l for x in a)
def proj(center,dr,w,h,W,H,right=None):
 d=unit(dr);r=unit(right or cross((0,0,1),d));u=unit(cross(d,r))
 def p(v):
  q=tuple(v[i]-center[i] for i in range(3));return ((dot(q,r)/w+.5)*W,(.5-dot(q,u)/h)*H,dot(q,d))
 return p
stops=(0,.125,.25,.5,1,1.5);cols=((31,73,160),(30,135,205),(37,207,173),(248,216,61),(241,115,30),(181,24,40))
def col(v):
 for i in range(1,len(stops)):
  if v<=stops[i]:
   a=max(0,(v-stops[i-1])/(stops[i]-stops[i-1]));return tuple(round(x+(y-x)*a) for x,y in zip(cols[i-1],cols[i]))
 return cols[-1]
def panel(lines,projection,W,H,lw=3):
 im=Image.new('RGB',(W,H),BG);d=ImageDraw.Draw(im);ops=[]
 for a,b,c in lines:
  x,y=projection(a),projection(b)
  if max(x[0],y[0])<0 or min(x[0],y[0])>=W or max(x[1],y[1])<0 or min(x[1],y[1])>=H:continue
  ops.append(((x[2]+y[2])/2,x[:2],y[:2],c))
 for _,a,b,c in sorted(ops,key=lambda p:p[0]):d.line((a,b),fill=c,width=lw)
 return im
# Whole model, all traced geometry (no source triangles)
W=1700;H=940;im=Image.new('RGB',(W,H),'#0e141d');text(im,(30,20),'Benchy · continuous feature traces',44,True);text(im,(30,78),'Independent of section planes. Color identifies detection method, not error.',27,col=SUB)
for i,(k,label) in enumerate([('straight','193 long crease paths'),('planes','764 plane-region boundary paths')]):
 x=25+i*840;text(im,(x,135),label,32,True);lines=[(a,b,'#79cafa' if i==0 else '#efc477') for path in data[k] for a,b in zip(path['Points'],path['Points'][1:])]
 p=proj((-1,0,23),(-1,-.75,.55),74,65,825,720);im.paste(panel(lines,p,825,720,3),(x,180))
text(im,(30,910),'Source-derived polylines; no solid mesh. These are candidates, not all certified semantic features.',23,col=SUB)
im.save(root+'/Benchy-continuous-feature-traces.png')
W=2070;H=1875;im=Image.new('RGB',(W,H),'#0e141d');text(im,(25,15),'Benchy · missed-edge coverage',42,True);text(im,(25,69),'Same measured reference lines; previous seeds vs. seeds plus continuous geometry.',28,col=SUB)
text(im,(25,120),'Previous · 1,024 seeds',33,True);text(im,(1045,120),'Seeds + crease & plane paths',33,True)
# 800px tall main view, 330px bottom view, 350px roof panorama close-up.
views=[
 ('Whole model',(-1,0,20),(-1,-.75,.55),74,56,1000,710,None,[(a,b,e,f) for a,b,e,f in heat]),
 ('Bottom perimeter · 8% → 73% within 0.5 mm',(-5.7,0,0),(0,0,-1),44,16.5,1000,375,(1,0,0),[(a,b,e,f) for a,b,e,f in heat if max(a[2],b[2])<.5]),
 ('Rear roof transition · 0% → 100% within 0.5 mm',(-8.7,0,36.9),(-1,0,.05),19,6,1000,316,None,[(a,b,e,f) for a,b,e,f in heat if max(a[0],b[0])<-7.9 and min(a[2],b[2])>34.7])]
y=170
for label,center,d,w,h,pw,ph,right,lines in views:
 text(im,(25,y),label,26,True,col='#ffcb57');y+=36
 p=proj(center,d,w,h,pw,ph,right)
 for i in range(2):
  data0=[(a,b,col([e,f][i])) for a,b,e,f in lines];im.paste(panel(data0,p,pw,ph,3),(25+i*1020,y))
 y+=ph+16
draw=ImageDraw.Draw(im);x0=460;rw=1490
text(im,(25,y),'Distance (mm)',27,True)
for x in range(rw):draw.line((x0+x,y+3,x0+x,y+27),fill=col(x/(rw-1)*1.5))
for v in stops:
 x=x0+round(rw*v/1.5);draw.text((x,y+31),str(v)+('+' if v==1.5 else ''),font=ImageFont.truetype(F,23),anchor='mt',fill='white')
text(im,(25,H-42),'Native Benchy. Distances to seeds and detected paths, not final surface error. Added path records are not budget-equivalent.',22,col=SUB)
im.save(root+'/Benchy-continuous-coverage-heatmap.png')
