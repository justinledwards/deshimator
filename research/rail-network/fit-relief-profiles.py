"""Fit compact line/circular-arc paths to observed planar relief contours.
Tolerance scales with source diagonal and recovered relief depth. Both
curve-to-polyline and polyline-to-curve distances must pass."""
import json,math
from pathlib import Path
sub=lambda a,b:[x-y for x,y in zip(a,b)]
add=lambda a,b:[x+y for x,y in zip(a,b)]
mul=lambda a,s:[x*s for x in a]
dot=lambda a,b:sum(x*y for x,y in zip(a,b))
cross=lambda a,b:[a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0]]
unit=lambda a:mul(a,1/math.sqrt(dot(a,a)))
def distseg(p,a,b):
 v=sub(b,a);t=max(0,min(1,dot(sub(p,a),v)/max(dot(v,v),1e-30)));return math.dist(p,add(a,mul(v,t)))
def fitloop(world,n,tol):
 a=world[0];u=unit(cross(n,[0,1,0] if abs(n[0])>.8 else [1,0,0]));v=cross(n,u)
 P=[[dot(sub(q,a),u),dot(sub(q,a),v)] for q in world];P.append(P[0]);N=len(P)
 def to3(x):return add(a,add(mul(u,x[0]),mul(v,x[1])))
 def line(i,j):
  if math.dist(P[i],P[j])<1e-8:return None
  e=max(distseg(x,P[i],P[j]) for x in P[i:j+1]);return {'kind':'line','start':to3(P[i]),'end':to3(P[j]),'error':e} if e<=tol else None
 def arc(i,j):
  if j-i<3:return None
  q=P[i:j+1];x,y=q[0];X,Y=q[len(q)//2];xx,yy=q[-1];den=2*(x*(Y-yy)+X*(yy-y)+xx*(y-Y))
  if abs(den)<1e-9:return None
  cx=((x*x+y*y)*(Y-yy)+(X*X+Y*Y)*(yy-y)+(xx*xx+yy*yy)*(y-Y))/den;cy=((x*x+y*y)*(xx-X)+(X*X+Y*Y)*(x-xx)+(xx*xx+yy*yy)*(X-x))/den;center=[cx,cy];r=math.dist(q[0],center)
  t0=math.atan2(y-cy,x-cx);raw=[(math.atan2(b-cy,a-cx)-t0)%math.tau for a,b in q];dt=raw[-1];sgn=1 if raw[len(raw)//2]<=dt else -1
  if sgn<0:raw=[(-i)%math.tau for i in raw];dt=raw[-1]
  if dt<.02 or dt>math.pi*1.05 or any(b+tol/r<a for a,b in zip(raw,raw[1:])):return None
  e=max(abs(math.dist(p,center)-r) for p in q)
  # Check the actual arc against the entire observed path at sample midpoints.
  for k in range(1,max(6,2*len(q))):
   t=t0+sgn*dt*k/(max(6,2*len(q)));p=[cx+r*math.cos(t),cy+r*math.sin(t)];e=max(e,min(distseg(p,a,b) for a,b in zip(q,q[1:])))
   if e>tol:return None
  mid=[cx+r*math.cos(t0+sgn*dt/2),cy+r*math.sin(t0+sgn*dt/2)]
  return {'kind':'arc','start':to3(q[0]),'mid':to3(mid),'end':to3(q[-1]),'error':e} if e<=tol else None
 # Dynamic program, penalize arcs slightly so near-straight segments stay lines.
 dp=[(math.inf,[]) for _ in P];dp[0]=(0,[])
 for j in range(1,N):
  for i in range(max(0,j-48),j):
   if not math.isfinite(dp[i][0]):continue
   l=line(i,j)
   for op,cost in [(l,1),(arc(i,j) if not l else None,1.12)]:
    if op and dp[i][0]+cost<dp[j][0]:dp[j]=(dp[i][0]+cost,dp[i][1]+[op])
 return dp[-1][1]
D=json.load(open('auto-projected-operations-relief.json'));output=[]
for r in (D.get('Reliefs') or []):
 t=min(D['Diagonal']*9e-6,abs(r['SignedDepth'])*.045)
 C=[fitloop(l,r['Normal'],t) for l in r['Loops']]
 if not all(C):continue
 q={k:v for k,v in r.items() if k!='Loops'};q['Paths']=C;q['FitTolerance']=t;q['FitMax']=max(x['error'] for l in C for x in l);output.append(q)
print('components',len(output),'input points',sum(len(l)for r in D['Reliefs']for l in r['Loops']),'segments',sum(len(l)for r in output for l in r['Paths']),'arcs',sum(x['kind']=='arc' for r in output for l in r['Paths'] for x in l),'max error',max(r['FitMax'] for r in output))
Path('relief-construction-profiles.json').write_text(json.dumps(output,separators=(',',':')))
