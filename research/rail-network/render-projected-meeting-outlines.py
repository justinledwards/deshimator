"""Neon view of recovered construction boundaries, not mesh edges or arbitrary slices.
Inputs are projected recipe parameters and previously measured hull intersection curves.
Unresolved lettering and unsupported joins are deliberately absent.
"""
from PIL import Image,ImageDraw,ImageFilter,ImageChops,ImageEnhance
import json, math,sys
from pathlib import Path
J=lambda name:json.loads(Path(name).read_text())
R=J('native-construction-recipe.json'); C=[]
add=lambda a,b: [x+y for x,y in zip(a,b)]
sub=lambda a,b: [x-y for x,y in zip(a,b)]
mul=lambda a,t:[x*t for x in a]
dot=lambda a,b:sum(x*y for x,y in zip(a,b))
cross=lambda a,b:[a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0]]
unit=lambda a:mul(a,1/math.sqrt(dot(a,a)))
def curve(p,kind='primary',closed=False):
 if len(p)<2:return
 p=[list(v) for v in p]
 if closed and math.dist(p[0],p[-1])>1e-8:p.append(p[0])
 C.append({'kind':kind,'points':p})
def poly(p,kind='primary'):curve(p,kind,True)
def matched(a,b,kind='secondary'):
 for p,q in zip(a,b):curve([p,q],kind)
def ring(o,d,r,kind='primary',project=None):
 if r<1e-6:return
 d=unit(d);u=unit(cross(d,[0,1,0] if abs(d[0])>.8 else [1,0,0]));v=cross(d,u)
 p=[add(o,mul(add(mul(u,math.cos(i*math.tau/160)),mul(v,math.sin(i*math.tau/160))),r)) for i in range(160)]
 if project:
  n,k=project;p=[add(x,mul(d,(k-dot(n,x))/dot(n,d))) for x in p]
 poly(p,kind)
def profile(p,kind='primary'):
 if p.get('Corners'):
  # The intersections of nearly parallel trim tangents can be far outside
  # the original part. Use the validated tangent arc when one exists.
  rounds={r['CornerIndex']:r for r in (p.get('Rounds') or [])};points=[]
  for i,q in enumerate(p['Corners']):
   r=rounds.get(i)
   if r:
    a=arc(r);d=unit(r['Axis']);n=p['PlaneNormal'];k=p['PlaneOffset'];a=[add(x,mul(d,(k-dot(n,x))/dot(n,d))) for x in a];a[0]=r['Start'];a[-1]=r['End'];points.extend(a)
   else:points.append(q)
  poly(points,kind)
 elif p.get('CylinderRadius',0):ring(p['CylinderOrigin'],p['CylinderAxis'],p['CylinderRadius'],kind,(p['PlaneNormal'],p['PlaneOffset']))
def arc(r,n=120):
 d=unit(r['Axis']);o=r['Center'];a=sub(r['Start'],o);u=unit(sub(a,mul(d,dot(a,d))));v=cross(d,u)
 p=[add(o,mul(add(mul(u,math.cos(r['SweepRadians']*i/n)),mul(v,math.sin(r['SweepRadians']*i/n))),r['Radius'])) for i in range(n+1)];p[0]=r['Start'];p[-1]=r['End'];return p
# Only sparse hull silhouette / independently recovered mechanical joins.
rail=J('virtual-rail-intersection.json');poly(rail['curve'],'major');poly(rail['hullAttachment'],'fine');poly(rail['ledgeAttachment'],'fine')
hull=J('validated-hull-outline-curves.json');poly(hull['bottom'],'major')
cap=J('closed-cap-predicted-inner.json');poly(cap['innerAttachment'],'primary');poly(cap['outerLedge'],'primary')
# Top outer contact of the recovered radius sweep, and inner top contact.
# Indices follow the documented 26-point cap profile, not triangle edges.
for k,style in [(9,'fine'),(13,'major'),(17,'primary')]:poly(cap['vertices'][k::cap['ringSize']],style)
curve(hull['bow'],'major')
# Draw the measured stern longitudinal support, not intermediate section slices.
stern=J('stern-support-profile.json');curve([[x,0,z] for x,z in stern['train']], 'primary')
for g in J('inner-loft-guide-evidence.json'):
 for sect in ['top','floor']:
  for path in g.get(sect,[]):
   if 'points' in path:curve(path['points'],'secondary')
for key,f in R['features'].items():
 p=f['parameters'];k=f['kind']
 if k=='rounded_enclosure_support':
  b,t=p['enclosure']['BaseCorners'],p['topCorners'];poly(b,'primary');poly(t,'primary');matched(b,t,'primary')
 elif k=='roof_plate':
  b,t=p['BottomCorners'],p['TopCorners'];poly(b,'major');poly(t,'major');matched(b,t,'primary')
 elif k=='stepped_cavity':
  for name in ['CeilingCorners','UpperStepCorners','LowerStepCorners','BaseCorners']:poly(p[name],'fine')
  matched(p['UpperStepCorners'],p['CeilingCorners'],'fine');matched(p['LowerStepCorners'],p['BaseCorners'],'fine')
 elif k=='projected_cut':
  profile(p);q=p.get('StopCorners');
  if q:poly(q,'fine')
 elif k=='cylindrical_cut':
  profile(p);ring(p['CylinderEnd'],p['CylinderAxis'],p['CylinderRadius'],'fine')
 elif k=='open_arch_cut':
  a=arc(p['Arch']);curve([p['BaseStart']]+a+[p['BaseEnd']],'primary');sh=sub(p['OppositeBaseStart'],p['BaseStart']);curve([p['OppositeBaseStart']]+[add(x,sh) for x in a]+[p['OppositeBaseEnd']],'fine')
 elif k=='trim':
  profile(p['OuterProfile'],'major')
  if p.get('Opening'):profile(p['Opening'],'primary')
 elif k=='raised_parent':
  a,b,c=[p[n] for n in ['BaseCorners','TransitionCorners','TopCorners']];poly(a,'primary');poly(b,'secondary');poly(c,'major');matched(a,b,'secondary');matched(b,c,'primary')
 elif k=='revolution':
  seen=set()
  for t,r in p['Profile']:
   q=(round(t,5),round(r,5));
   if q not in seen:seen.add(q);ring(add(p['Origin'],mul(p['Axis'],t)),p['Axis'],r,'secondary')
 elif k=='axial_outer':
  seen=set()
  d=unit(p['Axis']);u=unit(cross(d,[0,1,0] if abs(d[0])>.8 else [1,0,0]))
  for side in [-1,1]:
   for seg in p['Segments']:
    path=[seg['Start'],seg['End']]
    if seg['Kind']=='arc':
     # Three-point meridian arc, circular interpolation in the axial plane.
     a,m,b=seg['Start'],seg['Mid'],seg['End'];x,y=a;X,Y=m;u0,v0=b;det=2*(x*(Y-v0)+X*(v0-y)+u0*(y-Y))
     if abs(det)>1e-9:
      cx=((x*x+y*y)*(Y-v0)+(X*X+Y*Y)*(v0-y)+(u0*u0+v0*v0)*(y-Y))/det;cy=((x*x+y*y)*(u0-X)+(X*X+Y*Y)*(x-u0)+(u0*u0+v0*v0)*(X-x))/det;rad=math.hypot(x-cx,y-cy);t0=math.atan2(y-cy,x-cx);tm=(math.atan2(Y-cy,X-cx)-t0)%math.tau;t1=(math.atan2(v0-cy,u0-cx)-t0)%math.tau;dt=t1 if tm<=t1 else t1-math.tau;path=[[cx+rad*math.cos(t0+dt*i/40),cy+rad*math.sin(t0+dt*i/40)] for i in range(41)]
    curve([add(p['Origin'],add(mul(d,t),mul(u,side*r))) for t,r in path],'secondary')
  for s in p['Segments']:
   for t,r in [s['Start'],s['End']]:
    q=(round(t,5),round(r,5));
    if q not in seen:seen.add(q);ring(add(p['Origin'],mul(p['Axis'],t)),p['Axis'],r,'primary')
 elif k=='axial_blind_bore':ring(add(p['Origin'],mul(p['Axis'],p['BoreMax'])),p['Axis'],p['BoreRadius'],'primary')
# Bottom lettering, both sides of the independently measured 0.3mm recess.
relief=J('bottom-ultra-relief-recipe.json')
for l in relief['loops']:
 poly([[x,y,0.] for x,y in l],'letter')
 poly([[x,y,relief['depth']] for x,y in l],'letter-fine')
# Actual engraved cabin contours from the accepted native recipe. Sample
# stored analytic line/arc paths rather than re-reading a font or mesh.
def segpoints(s,norm):
 a,b=s['start'],s['end']
 if s['kind']=='line':return [a,b]
 m=s['mid'];u=unit(sub(b,a));v=unit(cross(norm,u));mx,my=dot(sub(m,a),u),dot(sub(m,a),v);length=math.dist(a,b)
 if abs(my)<1e-10:return [a,b]
 cx=length/2;cy=(mx*mx+my*my-length*mx)/(2*my);rad=math.hypot(cx,cy);t0=math.atan2(-cy,-cx);tm=(math.atan2(my-cy,mx-cx)-t0)%math.tau;t1=(math.atan2(-cy,length-cx)-t0)%math.tau;dt=t1 if tm<=t1 else t1-math.tau
 count=max(4,math.ceil(abs(dt)*24));q=[add(a,add(mul(u,cx+rad*math.cos(t0+dt*i/count)),mul(v,cy+rad*math.sin(t0+dt*i/count))))for i in range(count+1)];q[0]=a;q[-1]=b;return q
for f in R['features'].values():
 if f['kind']!='planar_relief':continue
 p=f['parameters'];n=p['Normal']
 for path in p['Paths']:
  pts=[q for seg in path for q in segpoints(seg,n)[:-1]]
  poly(pts,'letter');poly([add(q,mul(n,p['SignedDepth'])) for q in pts],'letter-fine')
# Rear plaque: validated quadratic perimeter and newly detected closed
# surface-relief contours. The latter are inspection evidence, not yet
# accepted native Boolean operations.
for i,r in enumerate(J('stern-plaque-relief-contours.json')['loops']):poly(r['points'],'primary' if i==0 else 'letter')
# De-duplicate exact curve traces. Retain independently different outlines.
unique={}
for c in C:
 a=tuple(tuple(round(x,4) for x in p) for p in c['points']);key=min(a,a[::-1]);unique.setdefault(key,c)
C=list(unique.values());Path('projected-meeting-outlines.json').write_text(json.dumps(C,separators=(',',':')))
print(len(C),'construction curves')
W,H,SS=2560,1600,3
# GTA/Vice City: peach/gold hull, hot pink cabin, purple/blue upper outlines.
pal=[(0,(255,201,75)),(.22,(255,127,76)),(.42,(255,44,138)),(.63,(227,60,255)),(.82,(120,94,255)),(1,(75,191,255))]
def color(z):
 t=max(0,min(1,z/48));
 for (lo,a),(hi,b) in zip(pal,pal[1:]):
  if t<=hi:return [int(a[i]+(b[i]-a[i])*(t-lo)/(hi-lo)) for i in range(3)]
 return pal[-1][1]
def make(direction,filename):
 d=unit(direction);right=unit(cross([0,0,1],d));up=unit(cross(d,right));center=[0,0,22];dist=156
 def proj(p):
  v=sub(p,center);dep=dot(v,d);f=dist/(dist-dep);return dot(v,right)*f,dot(v,up)*f,dep
 projC=[(c['kind'],c['points'],[proj(p) for p in c['points']]) for c in C]
 X=[p[0] for _,_,ps in projC for p in ps];Y=[p[1] for _,_,ps in projC for p in ps];scale=min((W-240)/(max(X)-min(X)),(H-220)/(max(Y)-min(Y)));cx=(max(X)+min(X))/2;cy=(max(Y)+min(Y))/2
 levels={'major':(3.2,1.0),'primary':(2.6,.96),'secondary':(1.8,.72),'fine':(1.35,.55),'letter':(1.35,.92),'letter-fine':(.85,.46)};layers=[]
 for kind,world,ps in projC:
  width,power=levels[kind]
  for i,(a,b) in enumerate(zip(ps,ps[1:])):
   dep=(a[2]+b[2])/2;z=(world[i][2]+world[i+1][2])/2;fade=.46+.54*max(0,min(1,(dep+33)/66));col=tuple(int(c*min(1,fade*power)) for c in color(z));A=((a[0]-cx)*scale+W/2,H/2-(a[1]-cy)*scale);B=((b[0]-cx)*scale+W/2,H/2-(b[1]-cy)*scale);layers.append((dep,A,B,col,width))
 core=Image.new('RGB',(W*SS,H*SS));halo=Image.new('RGB',core.size);pd=ImageDraw.Draw(core);gd=ImageDraw.Draw(halo)
 for _,a,b,col,w in sorted(layers,key=lambda p:p[0]):
  a=tuple(x*SS for x in a);b=tuple(x*SS for x in b);gd.line((a,b),col,width=round(w*2.8*SS));pd.line((a,b),col,width=round(w*SS))
 core=core.resize((W,H),Image.Resampling.LANCZOS);halo=halo.resize((W,H),Image.Resampling.LANCZOS)
 out=ImageChops.add(ImageEnhance.Brightness(halo.filter(ImageFilter.GaussianBlur(22))).enhance(.8),ImageEnhance.Brightness(halo.filter(ImageFilter.GaussianBlur(5))).enhance(.95));out=ImageChops.add(out,core);out.save(filename,optimize=True)
make((1.25,-1.75,.74),'Benchy-projected-meeting-neon-corrected.png')
make((-1.25,-1.75,.83),'Benchy-projected-meeting-neon-rear-corrected.png')
