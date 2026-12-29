from PIL import Image,ImageDraw,ImageFont
import json,math
d=json.load(open('/tmp/benchy-cap-sections.json'));width,height=1600,1000;im=Image.new('RGB',(width,height),'#101820');dr=ImageDraw.Draw(im)
f='/System/Library/Fonts/Supplemental/Arial.ttf';bold='/System/Library/Fonts/Supplemental/Arial Bold.ttf'
colors={322:'#efaa60',324:'#da88cf',43:'#3deaee',35:'#3deaee',495:'#3deaee',497:'#8cc8ed',506:'#8cc8ed',534:'#8cc8ed',321:'#84d59f',404:'#84d59f',576:'#82888e'}
for j,x in enumerate([0,5,6,8,10,11,15,24]):
 xx=20+j%4*395;yy=70+j//4*440
 dr.rectangle((xx,yy,xx+375,yy+400),fill='#141e29')
 q=[(a,b,r) for a,b,r in d[str(x)] if r in (322,324,43,35,495,497,506,534)]
 m=max(max(a[2],b[2]) for a,b,r in q if r in (322,43,35,495))
 ym=max(max(a[1],b[1]) for a,b,r in q)
 scale=82
 def p(a):return (xx+330+(a[1]-ym)*scale,yy+75-(a[2]-m)*scale)
 for a,b,r in d[str(x)]:
  u,v=p(a),p(b)
  if all(xx<=z[0]<=xx+375 and yy+30<=z[1]<=yy+400 for z in (u,v)):dr.line((u,v),fill=colors.get(r,'#606878'),width=3)
 dr.text((xx+10,yy+8),f'x = {x} mm',font=ImageFont.truetype(bold,22),fill='#e6eef5')
dr.text((20,15),'Actual gunwale cross-sections · source mesh',font=ImageFont.truetype(bold,36),fill='#e6eef5')
dr.text((20,950),'Cyan = top surface  ·  Orange = cap roundovers  ·  Blue = outer wall  ·  Purple = lower roundover',font=ImageFont.truetype(f,26),fill='#c5d7e5')
im.save('/tmp/beny-cap-x-sections.png')
