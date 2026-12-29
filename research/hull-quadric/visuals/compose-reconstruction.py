from PIL import Image,ImageDraw,ImageFont
from pathlib import Path
F='/System/Library/Fonts/Supplemental/Arial.ttf';B='/System/Library/Fonts/Supplemental/Arial Bold.ttf'
def font(n,b=False):return ImageFont.truetype(B if b else F,n)
def drawview(view,title,filename):
 im=Image.new('RGB',(2300,1000),'#141d26');d=ImageDraw.Draw(im)
 d.text((30,18),'Benchy  •  deterministic feature reconstruction',font=font(44,True),fill='#f0f4f8')
 d.text((32,75),title,font=font(30),fill='#a6bbca')
 d.text((30,130),'Original source  •  225,706 triangles',font=font(32,True),fill='#e5edf2')
 d.text((1160,130),'Regenerated only  •  28,914 triangles',font=font(32,True),fill='#e5edf2')
 # Crop only if needed, same framing for both.
 im.paste(Image.open(view+'-original.ppm'),(30,174));im.paste(Image.open(view+'-regenerated.ppm'),(1160,174))
 # legend compact at lower edge in dedicated band
 d.rectangle((30,935,2290,993),fill='#141d26')
 d.rounded_rectangle((1149,944,1175,970),radius=3,fill='#e9b359')
 d.text((1186,940),'Mirrored hull loft',font=font(26),fill='#e5edf2')
 d.rounded_rectangle((1550,944,1576,970),radius=3,fill='#d58f59')
 d.text((1587,940),'Gunwale',font=font(26),fill='#e5edf2')
 d.rounded_rectangle((1810,944,1836,970),radius=3,fill='#a6bec8')
 d.text((1847,940),'Analytic patches',font=font(26),fill='#e5edf2')
 d.text((32,940),'84.31% validated source surface area • visible gaps are unsolved',font=font(25),fill='#e7c282')
 im.save(filename,optimize=True)
drawview('bow','Front three-quarter view','Benchy-regenerated-v5-bow.png')
drawview('stern','Rear three-quarter view','Benchy-regenerated-v5-stern.png')
