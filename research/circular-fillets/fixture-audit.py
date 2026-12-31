"""Independent, predeclared meridional probes. Compare written STL to source
at 360 off-grid angle samples at 6 relative heights; do not use solver labels."""
import pathlib,struct,math,json,sys
root=pathlib.Path(sys.argv[1]); cases=json.loads((root/'inputs/truth.json').read_text())
def p95(vals):return sorted(vals)[math.ceil(.95*len(vals))-1]
def dot(a,b):return sum(x*y for x,y in zip(a,b))
def mesh(p,t):
 raw=p.read_bytes(); out=[]
 def inverse(v):
  q=tuple(x-a for x,a in zip(v,t['offset']));return (dot(q,t['u']),dot(q,t['v']),dot(q,t['axis']))
 for f in struct.iter_unpack('<12fH',raw[84:]):
  out.append(tuple(inverse(p) for p in (f[3:6],f[6:9],f[9:12])))
 return out
def section(faces,z,inner):
 s=[]
 for f in faces:
  if min(p[2] for p in f)>=z or max(p[2] for p in f)<=z:continue
  pts=[]
  for a,b in zip(f,f[1:]+f[:1]):
   if (a[2]-z)*(b[2]-z)<0:
    t=(z-a[2])/(b[2]-a[2]);pts.append((a[0]+t*(b[0]-a[0]),a[1]+t*(b[1]-a[1])))
  if len(pts)==2:s.append(pts)
 result=[]
 for k in range(360):
  theta=(k+.317)*math.tau/360;u=(math.cos(theta),math.sin(theta));hits=[]
  for a,b in s:
   dx,dy=b[0]-a[0],b[1]-a[1];det=dx*u[1]-dy*u[0]
   if abs(det)<1e-15:continue
   t=(a[1]*u[0]-a[0]*u[1])/det
   if 0<=t<=1:
    r=(a[0]+t*dx)*u[0]+(a[1]+t*dy)*u[1]
    if r>0:hits.append(r)
  result.append((min(hits) if inner else max(hits)) if hits else None)
 return result
rows=[]
for t in cases:
 if not t['expected']:continue
 z=[t['H']-t['F']*f for f in [.99,.75,.50,.25,.0167,.0033]]
 source=mesh(root/'inputs'/(t['name']+'.stl'),t)
 a=[section(source,h,t['kind']=='inward') for h in z]
 for mode in ['base','loop','bands','adaptive']:
  p=root/'fixture-bench'/(t['name']+'-'+mode+'.stl')
  if not p.exists():continue
  out=mesh(p,t)
  b=[section(out,h,t['kind']=='inward') for h in z]
  err=[[abs(x-y) for x,y in zip(s,r) if x is not None and y is not None] for s,r in zip(a,b)]
  nr=t['R']-t['F'] if t['kind']=='round' else t['R']*.48+t['F']
  v={p for f in out for p in f}; ring=[p for p in v if abs(p[2]-t['H'])<t['F']*.001 and abs(math.hypot(*p[:2])-nr)<t['F']*.01]
  rows.append(dict(name=t['name'],mode=mode,count=len(out),capRingVertices=len(ring),fractions=[.99,.75,.50,.25,.0167,.0033],coverage=[len(e) for e in err],radialP95=[p95(e) if e else None for e in err]))
print(json.dumps(rows,indent=2))
