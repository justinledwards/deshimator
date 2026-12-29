from PIL import Image,ImageDraw,ImageFont
import json,math
m=json.load(open('/tmp/beny-cap-low-mesh.json'));p=m['position'];faces=m['faces'];bands=m['bands']
F='/System/Library/Fonts/Supplemental/Arial.ttf';B='/System/Library/Fonts/Supplemental/Arial Bold.ttf';bg='#101820'
palette=[(225,169,97),(58,214,203),(231,183,99),(94,161,225),(184,133,224),(184,133,224),(184,133,224)]
def dot(a,b):return sum(x*y for x,y in zip(a,b))
def sub(a,b):return tuple(x-y for x,y in zip(a,b))
def mul(a,b):return tuple(x*b for x in a)
def cross(a,b):return (a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0])
def unit(a):l=math.sqrt(dot(a,a)) or 1;return mul(a,1/l)
def text(im,xy,s,n=26,b=False,c='#e6eef5'):ImageDraw.Draw(im).text(xy,s,font=ImageFont.truetype(B if b else F,n),fill=c)
def panel(direction,center,w,h,W,H,both,wire=False):
 im=Image.new('RGB',(W,H),'#14202b');dr=ImageDraw.Draw(im)
 d=unit(direction);r=unit(cross((0,0,1),d));u=unit(cross(d,r));li=unit((.25,-.55,.9))
 def proj(v):
  q=sub(v,center);return ((dot(q,r)/w+.5)*W,(.5-dot(q,u)/h)*H,dot(q,d))
 ops=[]
 for side in ([1,-1] if both else [-1]):
  v=[(x,side*y,z) for x,y,z in p];q=[proj(a) for a in v]
  for f,b in zip(faces,bands):
   pp=[q[i] for i in f];a,c,e=(v[i] for i in f);n=unit(cross(sub(c,a),sub(e,a)))
   if dot(n,d)<0:n=mul(n,-1)
   shade=.54+.46*max(0,dot(n,li));color=tuple(round(k*shade) for k in palette[b])
   ops.append((sum(a[2] for a in pp)/3,[a[:2] for a in pp],color))
 for _,q,c in sorted(ops,key=lambda a:a[0]):
  dr.polygon(q,fill=c)
  if wire:dr.line(q+[q[0]],fill='#22303c',width=1)
 return im
W,H=1650,1160;im=Image.new('RGB',(W,H),bg)
text(im,(25,15),'Benchy · reconstructed gunwale side strips',43,True)
text(im,(27,73),'Rule-based top and outer wall, swept cubic roundovers; generated from a compact curve recipe.',26,c='#adc4d4')
text(im,(25,130),'Two sides · actual generated mesh',31,True)
im.paste(panel((.9,-1.2,.9),(0,0,18),72,39,1600,600,True),(25,178))
text(im,(25,800),'S transition · close-up, with edges visible',30,True)
im.paste(panel((.45,-1,.35),(7.3,-15,17.3),14,8.4,800,300,False,True),(25,836))
text(im,(880,835),'855 stored recipe scalars',31,True)
text(im,(880,880),'1,080 triangles per side',28)
text(im,(880,922),'P95 0.027 mm to original source (right)',25)
text(im,(880,962),'P95 0.025 mm to source after reflection',25)
text(im,(880,1004),'P95 0.033 mm reverse section distance',25)
text(im,(880,1045),'Open attachment edges / end closures pending',23,c='#ffcd77')
# more space for close-up
im.save('Benchy-gunwale-ruled-sweep.png')
