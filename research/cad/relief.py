"""Curved relief with nested contours, including islands. Trim a disk in the
host chart, replacing its interior with a common root loop, wall and displaced
face. No union of overlapping prisms or independent coincident caps.
"""
import json,numpy as np
from pathlib import Path
import sys
sys.path.insert(0,str(Path(__file__).resolve().parent))
from contacts import cdt,connect,loops,inside,orient

def densify(loop,spacing):
    out=[]
    for a,b in zip(loop,np.roll(loop,-1,axis=0)):
        n=max(1,int(np.ceil(np.linalg.norm(a-b)/spacing)))
        out.extend(a+(b-a)*i/n for i in range(n))
    return np.array(out)

def relief(p,f,s):
    par=s['host']
    a,b,c=par['quadratic']
    def host(z):
        d=z-par['originZ']
        return (a*d+b)*d+c
    spacing=s['spacing']
    height=s['heightX']
    loops2=[densify(np.array(path),spacing*.75) for path in s['profiles']]
    uv=np.vstack(loops2)
    chart=np.c_[-p[:,1],p[:,2]]
    near=np.all((chart>uv.min(0)-spacing*.7)&(chart<uv.max(0)+spacing*.7),axis=1)
    near&=abs(p[:,0]-host(p[:,2]))<height*.28
    excise=near[f].any(1)
    ring,=loops(f[excise])
    boundary=chart[ring]
    if not inside(uv,boundary).all():raise ValueError('uncovered trim')
    if np.max(abs(p[ring,0]-host(p[ring,2])))>height*.45:raise ValueError('no supported host boundary')
    # Recover feet by intersecting normal rays with the undisplaced quadratic.
    z=uv[:,1];x=host(z)-height
    slope=2*a*(z-par['originZ'])+b
    d=np.full_like(z,height)
    for _ in range(5):d+=(host(z-slope*d)-(x+d))/(1+slope*slope)
    foot=np.c_[uv[:,0],z-slope*d]
    bottom=np.split(foot,np.cumsum(list(map(len,loops2)))[:-1])
    out=[f[~excise]]
    rims=[]
    for raised in (False,True):
        paths=loops2 if raised else [boundary]+bottom
        alluv=np.vstack(paths)
        mn=alluv.min(0);mx=alluv.max(0)
        grid=np.array(np.meshgrid(*(np.arange(l,h,spacing*.72) for l,h in zip(mn,mx)))).reshape(2,-1).T
        ok=np.zeros(len(grid),bool)
        for path in paths:
            ok^=inside(grid,path)
            finite=np.ones(len(grid),bool)
            for l,h in zip(path,np.roll(path,-1,axis=0)):
                w=h-l
                t=np.clip((grid-l)@w/(w@w),0.,1.)
                gridDist=np.linalg.norm(grid-l-w*t[:,None],axis=1)
                finite &= gridDist>=spacing*.07
            ok=ok[finite];grid=grid[finite]
        xy,ff=cdt(paths,grid[ok])
        n=0 if raised else len(ring)
        nxt=np.arange(len(p),len(p)+len(xy)-n)
        ids=nxt if raised else np.r_[ring,nxt]
        y,z=xy[n:].T
        p=np.vstack([p,np.c_[host(z)-(height if raised else 0),-y,z]])
        rims.append(np.split(nxt[:len(uv)],np.cumsum(list(map(len,loops2)))[:-1]))
        out.append(ids[ff])
    for a1,b1 in zip(*rims):out.append(connect(a1,b1))
    print('relief rings',len(loops2),'controls',len(uv),'removed host area chart triangles',sum(excise),flush=True)
    return orient(p,np.vstack(out))

if __name__=='__main__':
    recipe=Path(__file__).resolve().parent.parent/'rail-network/stern-plaque-construction-recipe.json'
    m=json.load(open('trimmed.json'))
    p,f=relief(np.array(m['vertices']),np.array(m['faces']),json.loads(recipe.read_text()))
    json.dump(dict(vertices=p.tolist(),faces=f.tolist()),open('joined.json','w'),separators=(',',':'))
