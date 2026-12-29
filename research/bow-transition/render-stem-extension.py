from PIL import Image,ImageDraw,ImageFont
import math,json
D=json.load(open('stem-extrapolation.json')); S=2;W,H=1600,1120
im=Image.new("RGB",(W*S,H*S),(12,15,22));dr=ImageDraw.Draw(im)
def font(n):return ImageFont.truetype('/System/Library/Fonts/Supplemental/Arial.ttf',n*S)
def txt(x,y,t,s=24,c=(230,237,245)):dr.text((x*S,y*S),t,font=font(s),fill=c)
def xy(p):return ((120+(p[0]-30.27)*1150)*S,(940-(p[1]-25.23)*1150)*S)
def ln(p,c,w=3):dr.line([xy(q) for q in p],fill=c,width=w*S)
def mark(p,c,r=6):a,b=xy(p);dr.ellipse((a-r*S,b-r*S,a+r*S,b+r*S),fill=c)
txt(55,28,"BOW: RECONSTRUCTING THE UNROUNDED CORNER",38)
txt(55,85,"Actual section through the symmetry plane  •  0.2 mm fillet hypothesis",25)
for t in [30.3,30.4,30.5,30.6,30.7]:
 ln([(t,25.23),(t,25.87)],(46,54,66),1);a,b=xy((t,25.23));txt(a/S-24,b/S+15,str(t),18)
for t in [25.3,25.4,25.5,25.6,25.7,25.8]:
 ln([(30.27,t),(30.77,t)],(46,54,66),1);a,b=xy((30.27,t));txt(a/S-70,b/S-12,str(t),18)
F=json.load(open('bow-sections.json'))[0]
for p,i in zip(F['segments'],F['labels']):
 if i==576 and min(q[1] for q in p)>25.23 and max(q[1] for q in p)<25.8:ln(p,(63,224,224),5)
 if i==324:ln(p,(255,215,98),6)
 if i==598:ln(p,(63,224,224),5)
# Previous cubic fitted independently from the fillet points
d=json.load(open('../flowloops-experiment/bow-stem-fits.json'));r=next(r for r in d['fits'] if r['degree']==3 and len(r['knots'])==1)
lo,hi=d['zrange']; x0,x1=d['endpoints'];a,b,c=r['coefficients'];k=r['knots'][0]
def stem(z):
 t=(z-lo)/(hi-lo);return x0+t*(x1-x0)+a*(t*t-t)+b*(t*t*t-t)+c*(max(t-k,0)**3-t*(1-k)**3)
Z=D['unfilleted_intersection'][1]
pts=[(stem(25.25+(Z-25.25)*i/100),25.25+(Z-25.25)*i/100) for i in range(101)]
ln(pts,(215,106,248),2);ln([D['unfilleted_intersection'],D['rail_endpoints'][1]],(215,106,248),2)
C=D['predicted_center'];T=D['predicted_stem_tangent'];U=D['predicted_rail_tangent']
a=math.atan2(T[1]-C[1],T[0]-C[0]);b=math.atan2(U[1]-C[1],U[0]-C[0]);arc=[(C[0]+.2*math.cos(a+(b-a)*i/100),C[1]+.2*math.sin(a+(b-a)*i/100)) for i in range(101)]
ln(arc,(255,245,222),2);ln([C,T],(95,110,130),1);ln([C,U],(95,110,130),1)
mark(D['unfilleted_intersection'],(215,106,248));mark(C,(255,245,222),5);mark(D['center_measured'],(255,215,98),3)
txt(760,200,"Measured stem and ledge",28,(63,224,224));txt(760,265,"Measured fillet",28,(255,215,98));txt(760,330,"Extended sketch and virtual corner",28,(215,106,248));txt(760,395,"Predicted tangent 0.2 mm arc",28,(255,245,222))
txt(760,510,"Extension above measured arc start: 0.1296 mm",23)
txt(760,555,"Predicted vs measured arc center: 0.00130 mm",23)
txt(760,600,"Measured radius: 0.20077 mm",23)
txt(760,710,"The virtual corner is inferred, not present in the mesh.",23)
im.resize((W,H),Image.Resampling.LANCZOS).save("Benchy-bow-fillet-extrapolation.png")
