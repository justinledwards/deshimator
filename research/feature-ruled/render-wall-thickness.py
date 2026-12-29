import json,math
from PIL import Image,ImageDraw,ImageFont
d=json.load(open('/tmp/beny-wall-thickness.json'));c=json.load(open('/tmp/beny-wall-constant.json'));orth=json.load(open('/tmp/beny-wall-orthogonal.json'))
F='/System/Library/Fonts/Supplemental/Arial.ttf';B='/System/Library/Fonts/Supplemental/Arial Bold.ttf'
W,H=1800,1100;im=Image.new('RGB',(W,H),'#101820');dr=ImageDraw.Draw(im)
def title(x,y,s,n=27,b=False,col='#e6eef5'):dr.text((x,y),s,font=ImageFont.truetype(B if b else F,n),fill=col)
title(28,20,'Gunwale · wall thickness in the local frame',46,True)
title(30,80,'Blue wall tangent boundaries measured from original STL; constant offset candidate tested separately',27,col='#adbfce')
# Side profile zoom: source upper and lower boundary and predicted bottom curve.
x0,y0,pw,ph=80,190,1640,405
xs,zs=(3.5,12.5),(11.7,23.3)
def point(p):return (x0+(p[0]-xs[0])/(xs[1]-xs[0])*pw,y0+(zs[1]-p[2])/(zs[1]-zs[0])*ph)
# draw projected x-z section at same mm/cm scale? Panel width 1640 vs height405 for 9/11.6 means aspect unequal. Set zoom width scaled equal.
# Use x-z equal aspect to preserve angles. region occupies center of full panel.
scale=ph/(zs[1]-zs[0]);left=510
def point(p):return (left+(p[0]-xs[0])*scale,y0+(zs[1]-p[2])*scale)
dr.rectangle((30,150,W-30,615),fill='#172431')
for z in [12,14,16,18,20,22]:
 yy=point((0,0,z))[1];dr.line((left,yy,left+9*scale,yy),fill='#293946',width=1);title(left-42,yy-12,str(z),20,col='#aabcca')
for x in range(4,13):
 xx=point((x,0,0))[0];dr.line((xx,y0,xx,y0+ph),fill='#293946',width=1);title(xx-10,y0+ph+5,str(x),19,col='#aabcca')
for name,col,width in [('top','#6cbefa',5),('bottom','#7ce1c9',5)]:
 p=[point(v) for v in d[name] if xs[0]<=v[0]<=xs[1]];dr.line(p,fill=col,width=width)
p=[point(v) for v in c['offsetLower'] if xs[0]<=v[0]<=xs[1]];dr.line(p,fill='#ffc064',width=3)
# actual fold area: projected loop highlighted separately
q=[point(c['offsetLower'][i]) for i in range(1,len(c['offsetLower'])) if c['offsetLower'][i][0]<c['offsetLower'][i-1][0]];dr.line(q,fill='#ff6980',width=5)
title(60,190,'Inferred upper tangent',25,True,col='#6cbefa');title(60,228,'Inferred lower tangent',25,True,col='#7ce1c9');title(60,266,'Constant normal offset',25,True,col='#ffc064');title(60,304,'Offset reverses here',25,True,col='#ff6980')
title(925,300,'x-z side projection',28,True);title(925,343,'Straight runs: ~1.375 mm',26);title(925,385,'Tight bend: offset must be blended',26)
# Thickness plot
l,t,r,b=105,725,1730,1015
title(30,649,'Fixed-x height vs shortest 3D separation',34,True)
for v in [.75,1,1.375,1.75,2,2.4]:
 y=b-(v-.65)/(2.6-.65)*(b-t);dr.line((l,y,r,y),fill='#344451',width=1);title(30,y-11,f'{v:g}',19,col='#a9bdcf')
def pp(x,v):return (l+(x+26)/54*(r-l),b-(v-.65)/(2.6-.65)*(b-t))
for x in [-25,-20,-15,-10,-5,0,5,10,15,20,25]:
 xx=pp(x,0)[0];dr.line((xx,t,xx,b),fill='#293946',width=1);title(xx-13,b+8,str(x),19,col='#a9bdcf')
for key,col in [('vertical','#ffb965'),('nearest','#5bdaca')]:
 points=[pp(x,y) for x,y in zip(d['x'],d[key]) if -26<=x<=28 and .65<=y<=2.6];dr.line(points,fill=col,width=3)
dr.line([pp(row['x'],row['length']) for row in orth if -26<=row['x']<=28],fill='#7caaff',width=3)
title(780,665,'Fixed-x height',23,True,col='#ffb965');title(1015,665,'Nearest 3D separation',23,True,col='#5bdaca');title(1385,665,'Orthogonal straight run',23,True,col='#7caaff')
title(32,1065,'Orthogonal straight-run measurement uses direct source raycasts; tangent boundaries and the offset candidate are fit-dependent.',23,col='#adbfce')
im.save('Benchy-gunwale-normal-thickness.png')
