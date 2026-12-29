"""Render the actual raw-STL coupon, with magnified top-view corners.
No invented CAD surfaces; the corner polylines are STL vertex contours."""
import numpy as np,re,math
from pathlib import Path
def get(name):
 p=np.array([[float(x)for x in line.split()[1:]]for line in Path(name+'.stl').read_text().splitlines()if line.startswith('vertex ')]).reshape(-1,3,3);return p
T=get('clean');A=get('ambiguous');pts=np.unique(T.reshape(-1,3),axis=0);top=pts[abs(pts[:,2]-4)<1e-8,:2];top=top[np.linalg.norm(top-[10,8],axis=1)>1];top=top[np.argsort(np.arctan2(top[:,1]-8,top[:,0]-10))]
ta=np.unique(A.reshape(-1,3),axis=0);ta=ta[abs(ta[:,2]-4)<1e-8,:2];ta=ta[np.linalg.norm(ta-[10,8],axis=1)>1];ta=ta[np.argsort(np.arctan2(ta[:,1]-8,ta[:,0]-10))]
parts=['<svg xmlns="http://www.w3.org/2000/svg" width="1600" height="1000" viewBox="0 0 1600 1000">','<rect width="1600" height="1000" fill="#101923"/>']
def text(x,y,s,size=26,fill='#e4ecf5',weight='normal'):
 parts.append(f'<text x="{x}" y="{y}" fill="{fill}" font-family="Arial" font-size="{size}" font-weight="{weight}">{s}</text>')
def poly(p,fill,stroke='#375467',width=1):
 v=' '.join(f'{x:.2f},{y:.2f}' for x,y in p);parts.append(f'<polygon points="{v}" fill="{fill}" stroke="{stroke}" stroke-width="{width}"/>')
def line(p,color,w=2,dash=''):
 v=' '.join(f'{x:.2f},{y:.2f}'for x,y in p);parts.append(f'<polyline points="{v}" fill="none" stroke="{color}" stroke-width="{w}" stroke-linejoin="round" {dash}/>')
text(48,57,'RAW STL HOLDOUT — four corner hypotheses',38,weight='bold');text(48,100,'20 × 16 × 4 mm • 84 triangles • two rounded corners, one chamfer, one sharp corner',24,fill='#a6bacb')
# Actual 3D STL triangles, orthographic iso, depth sorted.
d=np.array([1.3,-1.6,1.7]);d=d/np.linalg.norm(d);r=np.cross([0,0,1],d);r=r/np.linalg.norm(r);u=np.cross(d,r);center=np.array([10,8,2]);light=np.array([.4,-.5,1.]);light/=np.linalg.norm(light)
for tri in sorted(T,key=lambda t:float(t.mean(0)@d)):
 n=np.cross(tri[1]-tri[0],tri[2]-tri[0]);n/=np.linalg.norm(n);b=.45+.55*max(0,n@light);col=('#%02x%02x%02x'%tuple((np.array([79,169,192])*b).astype(int)));p=(tri-center)@np.stack([r,-u],1)*25+[420,388];poly(p,col,stroke='#547684',width=.65)
text(60,660,'Actual 8-segment STL',28,weight='bold');text(60,696,'The microscopic differences are magnified at right.',22,fill='#a6bacb')
# Actual top-view contour segment within local corner window.
cs=[([0,0],'0.20 mm round'),([20,16],'0.10 mm round'),([0,16],'0.17 mm chamfer'),([20,0],'Sharp corner')]
for i,(c,label)in enumerate(cs):
 x=820+(i%2)*380;y=152+(i//2)*385
 parts.append(f'<rect x="{x}" y="{y}" width="350" height="350" rx="20" fill="#182837" stroke="#355267"/>')
 text(x+22,y+38,label,24,weight='bold');c=np.array(c);ss=np.where(c==0,1,-1);p=(top-c)*ss;q=(ta-c)*ss
 # Adjacent actual outline segments, clip via local display window.
 def segment_draw(verts,color,w,dash=''):
  for a,b in zip(verts,np.roll(verts,-1,axis=0)):
   A=a.copy();B=b.copy();d=B-A;lo,hi=0.,1.
   for k in range(2):
    if abs(d[k])<1e-12:
     if not(-.02<=A[k]<=.43):lo=2;break
    else:
     l,h=sorted([(-.02-A[k])/d[k],(.43-A[k])/d[k]]);lo=max(lo,l);hi=min(hi,h)
   if lo<=hi:line(np.array([A+lo*d,A+hi*d])*610+[x+52,y+75],color,w,dash)
 segment_draw(q,'#f5b45c',3,'stroke-dasharray="8 7"');segment_draw(p,'#65dbef',4)
 for a in p:
  if np.all(a>=-.00001)and np.all(a<=.43):parts.append(f'<circle cx="{x+52+610*a[0]:.1f}" cy="{y+75+610*a[1]:.1f}" r="3.5" fill="#65dbef"/>')
 line([[x+52,y+318],[x+113,y+318]],'#a6bacb',3);text(x+120,y+325,'0.1 mm',16,fill='#a6bacb')
text(64,790,'Cyan: actual 8-segment STL',26,fill='#65dbef',weight='bold');text(64,831,'Orange dashed: 1-chord ambiguity control',23,fill='#f5b45c');text(64,882,'A single chord cannot prove a circular design intent.',21,fill='#a6bacb')
parts.append('</svg>');Path('coupon-preview.svg').write_text(''.join(parts))
