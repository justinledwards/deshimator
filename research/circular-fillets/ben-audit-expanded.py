"""Independent radial comparison of the classic regression, with a fixed
source-derived circular frame. No values are fed to the detector/reducer."""
import math, struct, sys, json, pathlib, collections
def read(fn):
    b=pathlib.Path(fn).read_bytes()
    n=struct.unpack_from('<I',b,80)[0]
    assert len(b)==84+50*n
    faces=[(f[3:6],f[6:9],f[9:12]) for f in struct.iter_unpack('<12fH',b[84:])]
    return faces
def section(faces,z):
    segments=[]
    for f in faces:
        if min(p[2] for p in f)>=z or max(p[2] for p in f)<=z:continue
        pts=[]
        for a,b in zip(f,f[1:]+f[:1]):
            if (a[2]-z)*(b[2]-z)<0:
                t=(z-a[2])/(b[2]-a[2]); pts.append((a[0]+t*(b[0]-a[0])+4,a[1]+t*(b[1]-a[1])))
        if len(pts)==2:segments.append(pts)
    result=[]
    for k in range(720):
        theta=(k+.317)*math.tau/720; u=(math.cos(theta),math.sin(theta));hits=[]
        for a,b in segments:
            dx,dy=b[0]-a[0],b[1]-a[1]; det=dx*u[1]-dy*u[0]
            if abs(det)<1e-15:continue
            t=(a[1]*u[0]-a[0]*u[1])/det
            if 0<=t<=1:
                r=(a[0]+t*dx)*u[0]+(a[1]+t*dy)*u[1]
                if r>0:hits.append(r)
        result.append(max(hits) if hits else None)
    return result
def p95(values):
    return sorted(values)[math.ceil(.95*len(values))-1]
heights=[44.723,44.77,44.85,44.97,45.005,45.007,45.05,45.15,45.25,45.299,47.699,47.75,47.85,47.95,47.995,47.999]
out=[]
ref=None
for fn in sys.argv[1:]:
    faces=read(fn); verts={p for f in faces if max(p[2] for p in f)>47.69 for p in f}
    ring=[p for p in verts if abs(p[2]-48)<.0001 and abs(math.hypot(p[0]+4,p[1])-3.2)<.003]
    angles=sorted(math.atan2(p[1],p[0]+4)%math.tau for p in ring)
    gap=max((b-a)%math.tau for a,b in zip(angles,angles[1:]+angles[:1]))*180/math.pi if len(angles)>1 else 360
    sections={z:section(faces,z) for z in heights}
    if ref is None:ref=sections
    rows=[]
    for z,values in sections.items():
        errors=[abs(a-b) for a,b in zip(values,ref[z]) if a is not None and b is not None]
        rows.append(dict(z=z,coverage=len(errors),radialP95=p95(errors),radialMax=max(errors)))
    count=sum(min(p[2] for p in f)>47.699 and max(p[2] for p in f)>47.7001 and min(p[2] for p in f)<47.99999 and all(math.hypot(p[0]+4,p[1])>3.1 for p in f) for f in faces)
    out.append(dict(file=pathlib.Path(fn).name,faces=len(faces),lipTriangles=count,capRingVertices=len(ring),maxAngularGap=gap,sections=rows))
print(json.dumps(out,indent=2))
