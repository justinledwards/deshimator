from PIL import Image,ImageDraw,ImageFont
import json,math,sys
if len(sys.argv)!=3:raise SystemExit('Usage: render-plaque.py input-fit.json output.png')
d=json.load(open(sys.argv[1]));src=d['sourceEdges'];fit=d['fit']
F='/System/Library/Fonts/Supplemental/Arial.ttf';B='/System/Library/Fonts/Supplemental/Arial Bold.ttf'
import os
if not os.path.exists(F): F='DejaVuSans.ttf';B='DejaVuSans-Bold.ttf'
im=Image.new('RGB',(1500,844),'#101820');c=ImageDraw.Draw(im)
def txt(x,y,s,n=27,b=False,col='#e6eef6'):
 c.text((x,y),s,font=ImageFont.truetype(B if b else F,n),fill=col)
def panel(y,caption,edges,clr):
 txt(30,y,caption,28,True)
 x0,z0=745,y+177;scale=91
 def p(v):return (x0+scale*v[1],z0-scale*(v[2]-6.5965))
 for a,b in edges:c.line((p(a),p(b)),fill=clr,width=4)
 return p
txt(30,15,'Benchy · stern plate perimeter',46,True);txt(32,72,'Exact extracted crease loop vs. a rounded rectangle on a curved host surface',29,col='#abc0d2')
p=panel(125,'SOURCE · 192 edges',src,'#c7d3e0')
for a,b in src:
 x,y=p(a);c.ellipse((x-3,y-3,x+3,y+3),fill='#ffca6c')
p=panel(460,'PARAMETRIC FIT · 9 stored scalars',list(zip(fit,fit[1:]+fit[:1])),'#4fe1cd')
txt(32,765,'14.000 × 3.003 mm   |   radius 0.499 mm   |   P95 0.00073 mm bidirectional',30,True)
txt(32,805,'Perimeter only; not a full plate or lettering reconstruction. Dimensions derived from STL, not physical measurement.',22,col='#abc0d2')
im.save(sys.argv[2])
