"""Project measured endpoints into the exact matched camera (X-ray overlay)."""
import math,json
from pathlib import Path
from PIL import Image,ImageDraw,ImageFont
root=Path('results');r=json.load(open(root/'benchy-guard-abs025-report.json'));tr=r['Transform'];features=r['SourceCircularFillets']['Rings']+r['SourceCircularFillets']['Coaxial']
center=(-4,0,46.8);delta=(10,-16,15);w,h=1400,1240;scale=9
def dot(a,b):return sum(x*y for x,y in zip(a,b))
def cross(a,b):return (a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0])
def unit(a):
 n=math.sqrt(dot(a,a));return tuple(x/n for x in a)
fw=unit(tuple(-x for x in delta));right=unit(cross(fw,(0,0,1)));up=cross(right,fw)
def project(p):
 v=tuple(p[i]*tr['Scale']+tr['Center'][i]-center[i] for i in range(3))
 return (w/2+dot(v,right)*w/scale,h/2-dot(v,up)*w/scale)
fonts='/System/Library/Fonts/Supplemental/'
title=ImageFont.truetype(fonts+'Arial Bold.ttf',45);f=ImageFont.truetype(fonts+'Arial Bold.ttf',37);small=ImageFont.truetype(fonts+'Arial.ttf',27);num=ImageFont.truetype(fonts+'Arial Bold.ttf',22)
out=Image.new('RGB',(2*w+60,h+320),(12,18,27));d=ImageDraw.Draw(out)
d.text((20,14),'Maximum circular flat length — measured facets on written geometry',font=title,fill=(225,239,250))
for i,(side,png,col) in enumerate([('Source','chimney-stock.png',(255,157,58)),('Output','chimney-guard.png',(55,242,218))]):
 x=20+i*(w+20);base=Image.open(root/png).convert('RGB');dd=ImageDraw.Draw(base)
 d.text((x+8,82),('STOCK / repaired reference' if i==0 else 'EXPERIMENT • 30,000 triangles • 0.25 mm cap'),font=f,fill=col)
 for j,ft in enumerate(features):
  m=ft['Flat'][side];a,b=project(m['A']),project(m['B']);mid=((a[0]+b[0])/2,(a[1]+b[1])/2)
  dd.line([a,b],fill=(0,0,0),width=12);dd.line([a,b],fill=col,width=7)
  for p in [a,b]:dd.ellipse((p[0]-5,p[1]-5,p[0]+5,p[1]+5),fill=col,outline=(0,0,0),width=2)
  label=(mid[0]+24,mid[1]-24)
  dd.line([mid,label],fill=col,width=3);dd.ellipse((label[0]-14,label[1]-14,label[0]+14,label[1]+14),fill=(18,25,32),outline=col,width=3)
  dd.text(label,str(j+1),font=num,fill=col,anchor='mm')
 d.text((x+8,133),' / '.join(f'{k+1}: {ft["Flat"][side]["MaxChord"]*tr["Scale"]:.4f} mm' for k,ft in enumerate(features)),font=small,fill=(205,217,233))
 out.paste(base,(x,192))
d.text((22,h+215),'Actual measured chord endpoints, X-ray projection (may include hidden facets). Seven complete cross-sections per detected fillet.',font=small,fill=(195,211,228))
d.text((22,h+255),'All three output maxima < 0.25 mm. This is a sampled circumferential limit, not a global analytic maximum guarantee.',font=small,fill=(195,211,228))
out.save(root/'circular-flat-chord-overlay.png')
out.resize((1430,780),Image.Resampling.LANCZOS).save('/tmp/circular-flat-preview.png')
