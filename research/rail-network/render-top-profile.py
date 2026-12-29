from PIL import Image,ImageDraw,ImageFont
import json,math
D=json.load(open('top-profile-offset-exact.json'));r=json.load(open('top-profile-tangent-recipe.json'))
W,H=1780,1140;S=2;im=Image.new('RGB',(W*S,H*S),(10,13,20));dr=ImageDraw.Draw(im)
def font(n):return ImageFont.truetype('/System/Library/Fonts/Supplemental/Arial.ttf',n*S)
def text(x,y,t,s=24,c=(230,235,243)):dr.text((x*S,y*S),t,font=font(s),fill=c)
def view(xmin,xmax,zmin,zmax,x0,y0,w,h):
 def proj(p):return ((x0+(p[0]-xmin)/(xmax-xmin)*w)*S,(y0+h-(p[1]-zmin)/(zmax-zmin)*h)*S)
 def line(p,color,width=3):dr.line([proj(v) for v in p],fill=color,width=width*S)
 def clip(seq):return [p for p in seq if xmin<=p[0]<=xmax and zmin<=p[1]<=zmax]
 top=list(zip(D['x'],D['z']));bottom=list(zip(D['offset_x'],D['offset_z']))
 line(clip(top),(72,239,220),4);line(clip(bottom),(254,186,70),4)
 # Fillet centerline: 1.9 from exact top, not independently fitted from arc.
 center=[(x+1.9*m/math.hypot(1,m),z-1.9/math.hypot(1,m)) for x,z,m in zip(D['x'],D['z'],D['slope'])]
 line(clip(center),(235,107,255),3)
 for p in D['source']:
  if xmin<=p[0]<=xmax and zmin<=p[1]<=zmax:
   a,b=proj(p);dr.ellipse((a-2*S,b-2*S,a+2*S,b+2*S),fill=(245,245,245))
 for p in r['tangencies']:
  if xmin<=p[0]<=xmax and zmin<=p[1]<=zmax:
   a,b=proj(p);dr.ellipse((a-5*S,b-5*S,a+5*S,b+5*S),outline=(255,255,255),width=2*S)
text(50,30,'GUNWALE: FIVE TANGENT PRIMITIVES, NOT OFFSET SLICES',36)
text(50,83,'Rear arc + ramp + forward line  /  two 2 mm blends  /  constant normal thickness',25)
view(-27,30,7.8,28,65,150,1100,580)
text(55,740,'White: source measurement      Cyan: recovered top      Gold: 1.7 mm underside      Purple: 1.9 mm centerline',24)
text(1180,180,'Upper S · magnified',28);view(8.6,11.4,18.6,21.7,1210,240,475,460)
text(1180,720,'Centerline bend radius: 0.1 mm',23,(235,107,255))
text(60,820,'Top profile: 0.00039 mm P95',30,(72,239,220))
text(60,875,'Independent underside: 0.00080 mm P95',30,(254,186,70))
text(60,945,'The exact 2 mm radius eliminates the nonmonotonic offset from the previous cubic.',26)
text(60,1000,'This is a recovered section sketch used by a ruled sweep, not a claim of original CAD history.',23)
im.resize((W,H),Image.Resampling.LANCZOS).save('Benchy-rail-primitive-sketch.png')
