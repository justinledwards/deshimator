import json, math
from pathlib import Path
D=json.load(open('../flowloops-experiment/bow-stem-fits.json'))
r=next(r for r in D['fits'] if r['degree']==3 and len(r['knots'])==1)
lo,hi=D['zrange'];x0,x1=D['endpoints'];a,b,c=r['coefficients'];k=r['knots'][0];span=hi-lo
def stem(z):
 t=(z-lo)/span
 return x0+t*(x1-x0)+a*(t*t-t)+b*(t*t*t-t)+c*(max(t-k,0)**3-t*(1-k)**3)
def slope(z):
 t=(z-lo)/span
 return (x1-x0+a*(2*t-1)+b*(3*t*t-1)+c*(3*max(t-k,0)**2-(1-k)**3))/span
section=json.load(open('bow-sections.json'))[0]
P=[p for s,i in zip(section['segments'],section['labels']) if i==598 for p in s]
p=min(P,key=lambda p:p[0]);q=max(P,key=lambda p:p[0]);m=(q[1]-p[1])/(q[0]-p[0])
def rail(x):return p[1]+m*(x-p[0])
def bisect(f,a,b):
 fa=f(a);fb=f(b);assert fa*fb<=0,(fa,fb)
 for _ in range(60):
  mid=(a+b)*.5
  if f(mid)*fa<=0:b=mid
  else:a=mid;fa=f(a)
 return (a+b)*.5
intersection=bisect(lambda z:z-rail(stem(z)),25,27)
F=json.load(open('fillet-results.json'))[0]['fits'][0];C=F['center'];R=F['radius_mm']
# Measured transition point from measured fillet endpoints.
T0=[F['x_min'],F['z_min']];T1=[F['x_max'],F['z_max']]
def angle(a,b):
 return math.degrees(math.acos(max(-1,min(1,(a[0]*b[0]+a[1]*b[1])/math.hypot(*a)/math.hypot(*b)))))
ang0=angle((slope(T0[1]),1),(-(T0[1]-C[1]),T0[0]-C[0]))
ang0=min(ang0,180-ang0)
ang1=angle((1,m),(-(T1[1]-C[1]),T1[0]-C[0]))
ang1=min(ang1,180-ang1)
def center(z,R):
 d=slope(z);n=math.hypot(1,d)
 return [stem(z)+R/n,z-R*d/n]
def dist(c):return (rail(c[0])-c[1])/math.hypot(1,m)
Rpred=.2
t=bisect(lambda z:dist(center(z,Rpred))-Rpred,25,26)
Cp=center(t,Rpred);Tp=[stem(t),t];Up=[Cp[0]-Rpred*m/math.hypot(1,m),Cp[1]+Rpred/math.hypot(1,m)]
result={'center_measured':C,'radius_measured':R,'stem_tangent_measured':T0,'rail_tangent_measured':T1,'stem_fit_x_error_at_tangent':stem(T0[1])-T0[0],'stem_tangent_angle_error_deg':ang0,'ledge_tangent_angle_error_deg':ang1,'unfilleted_intersection':[stem(intersection),intersection],'extension_height_mm':intersection-T0[1],'extension_x_mm':stem(intersection)-T0[0],'predicted_center':Cp,'predicted_stem_tangent':Tp,'predicted_rail_tangent':Up,'center_error_mm':math.dist(C,Cp),'predicted_stem_tangent_error_mm':math.dist(T0,Tp),'predicted_rail_tangent_error_mm':math.dist(T1,Up),'rail_slope':m,'rail_endpoints':[p,q]}
print(json.dumps(result,indent=2));Path('stem-extrapolation.json').write_text(json.dumps(result,indent=2))
