"""Single-boundary trims on the generated workpiece. Blender provides CDT.
The implicit region cut is evaluated on the measured local cylinder, with
conforming refinement and ONE loop shared by support and rolled sleeve.
"""
from pathlib import Path
import sys, math, json
import numpy as np
from mathutils import Vector
from mathutils.geometry import delaunay_2d_cdt
sys.path.insert(0,str(Path(__file__).resolve().parent))
from deck import loops,inside

def unit(v):
    return v/np.linalg.norm(v)

def cdt(paths,points):
    vertices=[];edges=[]
    for q in paths:
        edges.extend([(len(vertices)+i,len(vertices)+(i+1)%len(q)) for i in range(len(q))])
        vertices.extend(q)
    vertices.extend(points)
    uv=np.array(vertices)
    a,_,ff,ids,*_=delaunay_2d_cdt([Vector(x) for x in uv],edges,[],1,1e-9,True)
    if len(a)!=len(uv) or any(len(t)!=1 for t in ids):
        raise ValueError('non-simple trim or collapsed control in constrained chart')
    f=np.array([i for i in ff if len(i)==3])
    f=np.array([i[0] for i in ids])[f]
    if len(paths)==1:return uv,f
    q=uv[f].mean(1)
    ok=np.zeros(len(f),bool)
    for p in paths:ok^=inside(q,p)
    return uv,f[ok]

def connect(a,b):
    return np.vstack([np.c_[a,np.roll(a,-1),b],np.c_[b,np.roll(a,-1),np.roll(b,-1)]])

def orient(p,f):
    # Propagate orientation from an unchanged exterior triangle over new patches.
    edges={}
    adj=[[] for _ in range(len(f))]
    for i,(a,b,c) in enumerate(f.tolist()):
        for x,y in ((a,b),(b,c),(c,a)):
            k=(x,y) if x<y else (y,x)
            if k in edges:
                j,d=edges.pop(k)
                r=d==(x<y)
                adj[i].append((j,r));adj[j].append((i,r))
            else:edges[k]=(i,x<y)
    if edges:print('unpaired',list(edges)[:4],flush=True)
    if edges:raise ValueError(f'{len(edges)} unpaired trim edges')
    sign=[None]*len(adj)
    sign[0]=False;stack=[0]
    while stack:
        i=stack.pop()
        for j,r in adj[i]:
            if sign[j] is None:
                sign[j]=r^sign[i];stack.append(j)
            elif sign[j]!=(r^sign[i]):raise ValueError('inconsistent winding')
    if None in sign:raise ValueError('disconnected output')
    f[sign]=f[sign,::-1]
    return p,f

def split_selected(p,f,mask,limit):
    # Conforming longest-edge refinements. The same midpoint is inserted on
    # both incident faces, including those outside the classification band.
    t=f[mask]
    e=np.sort(np.vstack([t[:,[0,1]],t[:,[1,2]],t[:,[2,0]]]),axis=1)
    long=np.linalg.norm(p[e[:,1],:2]-p[e[:,0],:2],axis=1)>limit
    e=np.unique(e[long],axis=0)
    if not len(e):return p,f,False
    split={tuple(q):i+len(p) for i,q in enumerate(e.tolist())}
    m=np.zeros(len(p),bool)
    m[e]=True
    near=(m[f].sum(1)>=2)
    pf=np.vstack([p,p[e].mean(1)])
    out=[]
    for a,b,c in f[near].tolist():
        u=split.get((min(a,b),max(a,b)))
        v=split.get((min(b,c),max(b,c)))
        w=split.get((min(c,a),max(c,a)))
        if u and v and w:
            out.extend(((a,u,w),(b,v,u),(c,w,v),(u,v,w)))
        elif not (u or v or w):
            out.append((a,b,c))
        else:
            while not u or (w and not v):
                a,b,c=b,c,a;u,v,w=v,w,u
            if v:
                out.extend(((b,v,u),(a,u,c),(u,v,c)))
            else:out.extend(((a,u,c),(u,b,c)))
    return pf,np.vstack([f[~near],out]),True

def socket(p,f,s):
    o=np.array(s['Origin']);z=unit(np.array(s['Axis']))
    x=unit(np.cross(np.eye(3)[np.argmin(abs(z))],z));y=np.cross(z,x)
    r=s['OuterRadius'];b=s['BoreRadius'];basis=np.array([x,y,z])
    q=(p-o)@basis.T
    stop=s['BoreMin'];lo=(s['OuterBase']+stop)/2
    # Split all faces potentially straddling the circle including long edges
    # whose endpoints both lie outside. Reject reaching another sheet.
    for i in range(13):
        u=q[f]
        a=u[:,:,:2]
        dist=np.linalg.norm(np.maximum(np.maximum(a.min(1),-a.max(1)),0),axis=1)
        mask=(u[:,:,2].max(1)>lo)&(dist<r)&(np.max(np.sum(a*a,axis=2),axis=1)>r*r)
        q,f,more=split_selected(q,f,mask,.041*r)
        if not more:break
    if more:raise ValueError('non-converging socket chart')
    radial=np.linalg.norm(q[:,:2],axis=1)
    use=q[:,2]>lo
    hit=use&(abs(radial-r)<r*.00015)
    q[hit,:2]*=(r/radial[hit])[:,None]
    below=use&(radial<r)&~hit
    n=below[f].sum(1)
    border=f[(n>0)&(n<3)]
    if len(border)==0 or q[border,2].min()<=lo:raise ValueError('ambiguous socket')
    coords=q.tolist()
    seen={}
    def contact(a,b):
        if hit[a]:return a
        if hit[b]:return b
        key=(min(a,b),max(a,b))
        if key not in seen:
            j,k=(a,b) if below[a] else (b,a)
            m=q[j];d=q[k]-m
            A=d[:2]@d[:2];B=m[:2]@d[:2];C=m[:2]@m[:2]-r*r
            u=(-B+math.sqrt(B*B-A*C))/A
            assert 0<=u<=1
            seen[key]=len(coords);coords.append(m+d*u)
        return seen[key]
    cuts=[]
    for tri in border.tolist():
        poly=[]
        for a,b1 in zip(tri,tri[1:]+tri[:1]):
            if not below[a]:poly.append(a)
            if below[a]!=below[b1]:poly.append(contact(a,b1))
        poly=list(dict.fromkeys(poly))
        for i in range(1,len(poly)-1):cuts.append((poly[0],poly[i],poly[i+1]))
    q=np.array(coords)
    f=np.vstack((f[n==0],cuts))
    path,=loops(f)
    # Develop the cylinder. Angle reversals are allowed along the contact.
    # Cut the chart on a meridian crossing the wire only once.
    path=np.array(path);rim=q[path]
    for h in np.argsort(rim[:,2]):
        ids=np.roll(path,-h)
        phi=np.unwrap(np.arctan2(q[ids,1],q[ids,0]))
        if phi[-1]<phi[0]:
            ids=np.r_[ids[0],ids[:0:-1]]
            phi=np.unwrap(np.arctan2(q[ids,1],q[ids,0]))
        if min(phi)>=phi[0] and max(phi)<phi[0]+math.tau:break
    else:raise ValueError('no single-valued seam')
    H=s['LipStart']
    if max(rim[:,2])>=H:raise ValueError('socket has no full rim')
    count=192
    top=phi[0]+np.arange(count)*math.tau/count
    lower=np.c_[np.r_[phi,phi[0]+math.tau]*r,q[np.r_[ids,ids[0]],2]]
    upper=np.c_[np.r_[top,top[0]+math.tau]*r,np.full(count+1,H)]
    contour=np.vstack([lower,upper[::-1]])
    # Adapt cylindrical span near sloping contact while limiting chord error.
    yy=np.arange(lower[:,1].min(),H-r*.02,r*.06)
    uv=np.array(np.meshgrid(top*r,yy)).reshape(2,-1).T
    uv=uv[inside(uv,contour)&(uv[:,0]>lower[0,0]+1e-6)]
    for a in lower:uv=uv[np.linalg.norm(uv-a,axis=1)>.012*r]
    uv,ff=cdt([contour],uv)
    duv=uv[ff,0].ptp(axis=1) if hasattr(uv,'ptp') else np.ptp(uv[ff,0],axis=1)
    print('socket contacts',len(ids),'largest angular chord',max(duv)/r,flush=True)
    def circle(a,h,R):
        return np.c_[R*np.cos(a),R*np.sin(a),np.broadcast_to(h,a.shape)]
    start=len(q)
    band=uv[len(contour):]
    q=np.vstack([q,circle(top,H,r),circle(band[:,0]/r,band[:,1],r)])
    cur=start+np.arange(count)
    new=np.r_[ids,ids[0],cur[0],cur[::-1],np.arange(start+count,len(q))]
    parts=[f,new[ff]]
    lip=s['LipRadius']
    for t in np.linspace(0,math.pi/2,13)[1:]:
        after=len(q)+np.arange(count)
        q=np.vstack([q,circle(top,H+lip*math.sin(t),s['LipTopRadius']+lip*math.cos(t))])
        parts.append(connect(cur,after));cur=after
    for h in [s['BoreMax'],stop]:
        after=len(q)+np.arange(count)
        q=np.vstack([q,circle(top,h,b)])
        parts.append(connect(cur,after));cur=after
    parts.append(np.c_[cur,np.roll(cur,-1),np.full(count,len(q))])
    q=np.vstack([q,[0,0,stop]])
    v=q@basis+o
    # Preserve coordinates of unmodified support.
    v[:len(p)][~hit[:len(p)]]=p[~hit[:len(p)]]
    return v,np.vstack(parts)

if __name__=='__main__':
    m=json.load(open('global-hull-assembled.json'))
    p=np.array(m['vertices']);f=np.array(m['faces'])
    recipe=json.load(open('native-construction-recipe.json'))
    for s in recipe['pendingHullSockets']:p,f=socket(p,f,s)
    p,f=orient(p,f)
    json.dump(dict(vertices=p.tolist(),faces=f.tolist()),open('trimmed.json','w'),separators=(',',':'))
