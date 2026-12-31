"""Separate measured circumferential chord faceting from profile/axis error.
Independent measurement. The stock fit is fixed; output is never refit."""
import json,math,struct,sys,pathlib
N=720
tau=math.tau
def dot(a,b):return sum(x*y for x,y in zip(a,b))
def sub(a,b):return tuple(x-y for x,y in zip(a,b))
def cross(a,b):return (a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0])
def unit(a):
 n=math.sqrt(dot(a,a));return tuple(x/n for x in a)
def frame(n):
 k=min(range(3),key=lambda i:abs(n[i]));q=tuple(float(i==k) for i in range(3));u=unit(tuple(q[i]-n[i]*dot(q,n) for i in range(3)));return u,cross(n,u)
def stl(p,center,scale):
 raw=pathlib.Path(p).read_bytes();return [[tuple((x-c)/scale for x,c in zip(f[i:i+3],center)) for i in (3,6,9)] for f in struct.iter_unpack('<12fH',raw[84:])]
def section(faces,c,n,u,v,h,r,band):
 seg=[]
 for f in faces:
  z=[dot(sub(p,c),n)-h for p in f]
  if min(z)>=0 or max(z)<=0:continue
  pts=[]
  for i in range(3):
   j=(i+1)%3
   if z[i]*z[j]>=0:continue
   t=z[i]/(z[i]-z[j]);q=tuple(f[i][k]+t*(f[j][k]-f[i][k])-c[k] for k in range(3));pts.append((dot(q,u),dot(q,v)))
  if len(pts)!=2:continue
  a,b=pts
  if any(abs(math.hypot(*p)-r)>band for p in pts):continue
  turn=math.atan2(a[0]*b[1]-a[1]*b[0],dot(a,b))
  if abs(turn)<1e-9 or abs(turn)>.8:continue
  if turn<0:a,b=b,a;turn=-turn
  seg.append((math.atan2(a[1],a[0])%tau,turn,a,b))
 seg.sort()
 if len(seg)<8 or abs(sum(s[1] for s in seg)-tau)>.035:return None
 # Merge only adjacent, actually collinear contiguous segments. Handle wrap
 # by treating the last/first pair in exactly the same way.
 def canmerge(a,b):
  if math.dist(a[3],b[2])>max(1e-7*r,2e-7):return False
  x,y=sub(a[3],a[2]),sub(b[3],b[2])
  return dot(x,y)/(math.hypot(*x)*math.hypot(*y))>.999999
 def merge(a,b):return (a[0],a[1]+b[1],a[2],b[3])
 merged=[]
 for s in seg:
  if merged and canmerge(merged[-1],s):merged[-1]=merge(merged[-1],s)
  else:merged.append(s)
 if len(merged)>1 and canmerge(merged[-1],merged[0]):
  merged[-1]=merge(merged[-1],merged[0]);merged.pop(0)
 return merged
def radial(seg,r,theta):
 hits=[]
 for start,turn,a,b in seg:
  t=(theta-start)%tau
  if t>turn+1e-9:continue
  u=(math.cos(theta),math.sin(theta));dx,dy=sub(b,a);det=dx*u[1]-dy*u[0]
  if abs(det)<1e-15:continue
  s=(a[1]*u[0]-a[0]*u[1])/det
  if -1e-8<=s<=1+1e-8:
   actual=dot((a[0]+s*dx,a[1]+s*dy),u)
   expected=r*math.cos(turn/2)/math.cos(t-turn/2)
   hits.append((actual,expected-r))
 if len(hits)==1:return hits[0]
 return None
def p95(x):return sorted(x)[math.ceil(.95*len(x))-1] if x else None
def stats(source,out,r,scale):
 raw=[];chord=[];shape=[];missing=0
 for i in range(N):
  a=(i+.317)*tau/N;s=radial(source,r,a);o=radial(out,r,a)
  if s is None or o is None:missing+=1;continue
  diff=(o[0]-s[0])*scale;pred=(o[1]-s[1])*scale;res=diff-pred
  raw.append(abs(diff));chord.append(abs(pred));shape.append(abs(res))
 return dict(coverage=N-missing,rawP95=p95(raw),predictedChordP95=p95(chord),residualP95=p95(shape),residualMax=max(shape) if shape else None,meanRaw=sum(raw)/len(raw) if raw else None,meanResidual=sum(shape)/len(shape) if shape else None)
def polygons(n,r,shift=(0,0),phase=0,oval=0):
 pts=[(shift[0]+r*math.cos(i*tau/n+phase)*(1+oval),shift[1]+r*math.sin(i*tau/n+phase)*(1-oval)) for i in range(n)]
 out=[]
 for a,b in zip(pts,pts[1:]+pts[:1]):
  start=math.atan2(a[1],a[0])%tau;turn=math.atan2(a[0]*b[1]-a[1]*b[0],dot(a,b));out.append((start,turn,a,b))
 return out
def fixtures():
 ref=polygons(360,3.5);return {name:stats(ref,polygons(88,r,shift,phase=.011,oval=oval),3.5,1) for name,r,shift,oval in [('pure faceting',3.5,(0,0),0),('radius +0.025',3.525,(0,0),0),('axis +0.025',3.5,(.025,0),0),('oval 0.5%',3.5,(0,0),.005)]}
def main():
 path=sys.argv[1];report=json.load(open(path));tr=report['Transform'];scale=tr['Scale'];features=report['SourceCircularFillets'];source=stl(sys.argv[2],tr['Center'],scale);outputs=[(pathlib.Path(p).name,stl(p,tr['Center'],scale)) for p in sys.argv[3:]]
 rows=[]
 for kind,fs in [('cap',features['Rings']),('coaxial',features['Coaxial'])]:
  for k,f in enumerate(fs):
   n=f['Axis'];c=f['Center'] if kind=='cap' else f['AxisOrigin'];u,v=frame(n);rf=f['FilletRadius'] if kind=='cap' else f['Radius']
   for frac in (.0033,.0167,.131,.317,.503,.731,.971):
    if kind=='cap':
     h=-frac*rf;r=f['RingRadius']+f['RadialSign']*math.sqrt(max(0,2*rf*(-h)-h*h))
    else:
     h=f['Start'][1]+(f['End'][1]-f['Start'][1])*frac;sgn=1 if (f['Start'][0]+f['End'][0])/2>f['ArcCenter'][0] else -1
     r=f['ArcCenter'][0]+sgn*math.sqrt(max(0,rf*rf-(h-f['ArcCenter'][1])**2))
    s=section(source,c,n,u,v,h,r,.24*rf)
    for name,out in outputs:
     o=section(out,c,n,u,v,h,r,.24*rf)
     row=dict(feature=f'{kind}-{k+1}',fraction=frac,output=name,complete=s is not None and o is not None)
     if s is not None and o is not None:row.update(stats(s,o,r,scale))
     rows.append(row)
 print(json.dumps(dict(synthetic=fixtures(),sections=rows),indent=2))
if __name__=='__main__':main()
