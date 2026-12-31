"""Test a shell graph in its measured frame. Never infer a Boolean cut from a color."""
from pathlib import Path
import gzip,json,sys
import numpy as np

def read_stl(file):
    return np.fromfile(file,offset=84,dtype=[('n','<3f4'),('v','(3,3)<f4'),('a','<u2')])['v'].astype(float)

def frame(k):return np.array([k['longitudinal'],k['cross'],k['up']])

def monomials(x,y):
    return np.stack([x**i*y**j for i,j in [(0,0),(1,0),(0,1),(2,0),(1,1),(0,2),(3,0),(2,1),(1,2),(0,3),(2,2),(3,1),(1,3),(3,2),(2,3),(3,3)]],axis=-1)

def graph(a,t):
    q=(t-np.array(a['Center']))/a['Size']
    return monomials(q@a['U'],q@a['V'])[...,:len(a['Coefficients'])],q@a['Normal']

def signed(a,t):
    if 'Bernstein' in a:
        b=a['Bernstein']
        z=(t-a['Center'])@np.array([a['U'],a['V'],a['Normal']]).T
        uv=(z[...,:2]-b['domainOrigin'])/b['span']
        def bern(x):return np.stack([(1-x)**4,4*x*(1-x)**3,6*x*x*(1-x)**2,4*x**3*(1-x),x**4],-1)
        return z[...,2]-np.einsum('...i,...j,ij->...',bern(uv[...,0]),bern(uv[...,1]),b['height'])
    m,h=graph(a,t)
    return (h-m@a['Coefficients'])*a['Size']

def walls(recipe,f):
    for key,node in recipe['features'].items():
        p=node['parameters']
        if node['kind']=='rounded_enclosure_support':
            b,t=p['enclosure']['BaseCorners'],p['topCorners']
        elif node['kind']=='raised_parent':
            b,t=p['BaseCorners'],p['TransitionCorners']
        else:continue
        b=np.array(b)@f.T;t=np.array(t)@f.T
        if np.any(abs(t[:,2]-b[:,2])<recipe['sourceDiagonal']*1e-6):continue
        yield key,node['kind'],b,(t[:,:2]-b[:,:2])/(t[:,2:]-b[:,2:])

def at_z(b,slopes,z):
    return b[:,:2]+(np.asarray(z)[...,None,None]-b[:,2:])*slopes

def project_wall(t,b,s,d):
    """Intersect an actual triangle soup with a finite, downward extended
    enclosure. Use the lower wall plane, clip the result at adjacent corners.
    Return diagnostic segments, including transverse wall *extensions*.
    """
    pts=t.reshape(-1,3)
    segs=[]
    for k in range(len(b)):
        j=(k+1)%len(b)
        u=b[j]-b[k];v=np.r_[s[k],1]
        n=np.cross(u,v);n/=np.linalg.norm(n)
        # Verify all four control points are coplanar to fitting precision.
        skew=float(abs(n@np.r_[s[j],1])*np.ptp(t[:,:,2]))
        val=((pts-b[k])@n).reshape(-1,3)
        ids=(val.min(1)<=0)&(val.max(1)>0)
        a=t[ids];h=val[ids]
        i,l=np.where((h>0)!=(np.roll(h,-1,axis=1)>0))
        m=(l+1)%3
        q=a[i,l]+(a[i,m]-a[i,l])*(h[i,l]/(h[i,l]-h[i,m]))[:,None]
        seg=q.reshape(-1,2,3)
        if not len(seg):continue
        # Clip by the two planes perpendicular to the base edge at its drafted ends.
        lower=np.zeros(len(seg));upper=lower+1
        for end,sign in [(k,1),(j,-1)]:
            delta=seg[:,:,:2]-b[end,:2]-(seg[:,:,2:]-b[end,2])*s[end]
            w=(delta@u[:2])*sign
            good=np.max(w,axis=1)>=0
            lower[~good]=2
            cross=(w[:,0]<0)!=(w[:,1]<0)
            t0=w[cross,0]/(w[cross,0]-w[cross,1])
            lower[cross]=np.where(w[cross,0]<0,np.maximum(lower[cross],t0),lower[cross])
            upper[cross]=np.where(w[cross,1]<0,np.minimum(upper[cross],t0),upper[cross])
        clipped=seg[:,0:1]+(seg[:,1:]-seg[:,0:1])*np.stack([lower,upper],axis=1)[:,:,None]
        finite=clipped[(lower<upper)&(skew<d*.0001)]
        segs.append(dict(edge=k,normal=n.tolist(),wallMismatch=skew,
                         extended=seg.tolist(),finite=finite.tolist()))
    return segs

def wall_study(t,f,r):
    d=r['sourceDiagonal'];out=[]
    for key,kind,b,s in walls(r,f):
        for variant,slope in [('vertical',s*0),('draft',s)]:
            segs=project_wall(t,b,slope,d)
            total=sum(len(v['finite']) for v in segs)
            out.append(dict(feature=key,kind=kind,variant=variant,base=b.tolist(),slope=slope.tolist(),
                            finiteSegments=total,segments=segs))
    return out

def lateral(a,f,x,z):
    """Intersect rays through x,z with the polynomial graph. No domain clipping."""
    x,z=np.broadcast_arrays(x,z)
    o=np.array(a['Center'])@f.T
    p=np.stack([x,z*0+o[1],z],-1)@f
    m=np.array(a['Normal'])@f.T
    step=a['Size']*1e-6
    good=np.abs(m[1])>.05
    for _ in range(9):
        e=signed(a,p)
        grad=(signed(a,p+step*f[1])-e)/step
        good=good&(abs(grad)>.08)
        p-=np.clip(e/np.where(good,grad,1),-a['Size'],a['Size'])[...,None]*f[1]
        if np.max(abs(e))<step*.001:break
    return np.where(good&(abs(signed(a,p))<step),p@f[1],np.nan)

def refine(m,t,d):
    """First sufficient degree wins. Hold out complete narrow longitudinal
    strips and compare both candidates on identical sites of the grown patch.
    This tests interpolation within a known trim, not unseen part discovery.
    """
    if not m['Patch']:return dict(status='no unbranched trim')
    p=np.unique(t.reshape(-1,3),axis=0)
    axes=np.array([m['U'],m['V'],m['Normal']])
    q=(p-m['Center'])@axes.T
    lo=q.min(0)[:2];span=np.ptp(q,axis=0)[:2]
    sel=np.floor((q[:,1]-lo[1])/span[1]*35).astype(int)%5==2
    if sel.sum()<32 or (~sel).sum()<120:return dict(status='insufficient independent stations')
    # Vertex folds and held-out face interiors test different error modes.
    centers=t.mean(1)
    hold=centers[np.floor(((centers-m['Center'])@axes[1]-lo[1])/span[1]*35).astype(int)%5==2]
    if not len(hold):return dict(status='no interior witnesses')
    test=np.vstack([p[sel],hold])
    def stats(e):
        return dict(p95=float(np.quantile(abs(e),.95)),peak=float(abs(e).max()),signed=float(np.mean(e)))
    old=stats(signed(m,test))
    summary=dict(stations=int(sel.sum()),interiors=len(hold),seedOnGrowth=old,adopted=False)
    if old['p95']<.00008*d and old['peak']<.00025*d:return summary
    def fit(degree):
        u,v=((q[~sel,:2]-lo)/span).T
        import math
        def b(t):return np.stack([math.comb(degree,i)*t**i*(1-t)**(degree-i) for i in range(degree+1)],1)
        A=(b(u)[:,:,None]*b(v)[:,None,:]).reshape(len(v),-1)
        c,_,rank,s=np.linalg.lstsq(A,q[~sel,2],rcond=None)
        data=(test-m['Center'])@axes.T
        x,y=((data[:,:2]-lo)/span).T
        e=data[:,2]-np.einsum('ki,kj,ij->k',b(x),b(y),c.reshape(degree+1,degree+1))
        return c,dict(**stats(e),rank=int(rank),condition=float(s[0]/s[-1]))
    _,base=fit(3);h,upgrade=fit(4)
    summary.update(cubic=base,quartic=upgrade)
    if (upgrade['rank']!=25 or upgrade['condition']>5000 or abs(h).max()>m['Size']
        or upgrade['p95']>=min(base['p95'],old['p95'])*.8 or upgrade['peak']>=min(base['peak'],old['peak'])
        or upgrade['p95']>.0001*d or upgrade['peak']>.00035*d):return summary
    uv=np.stack(np.meshgrid(*([np.linspace(0,1,5)]*2),indexing='ij'),-1).reshape(-1,2)
    ctrl=np.c_[lo+span*uv,h]@axes+m['Center']
    m['Patch']['Control']=ctrl.reshape(5,5,3).tolist()
    m['Bernstein']=dict(domainOrigin=lo.tolist(),span=span.tolist(),height=h.reshape(5,5).tolist())
    summary['adopted']=True
    return summary

def joint(f,a,b,marks):
    """Extend both supports in each waterline. Intersect parallel offsets,
    sweep both possible tangent branches and compare with actual transition
    centroids. A sectional circle is not evidence of a 3D rolling-ball fillet.
    """
    scale=min(a['Size'],b['Size'])
    if len(marks)<25 or np.ptp(marks[:,2])<.04*scale:return None
    anchors=np.median(marks[:,0]);w=max(.24*scale,np.ptp(marks[:,0])*.9)
    x=np.linspace(anchors-w,anchors+w,401)
    z=np.linspace(marks[:,2].min(),marks[:,2].max(),41)
    A,B=[lateral(m,f,x[None,:],z[:,None]) for m in [a,b]]
    if not np.isfinite(A+B).all():return dict(reason='lateral graph not single-valued on trial grid')
    gx=np.gradient(A,x,axis=1);gy=np.gradient(B,x,axis=1)
    def offsets(y,g,r):
        t=r/np.sqrt(1+g*g)
        return x-g*t,y+t
    def roots(a,b,u,v):
        if (np.diff(a)<=0).any() or (np.diff(u)<=0).any():return []
        l=max(a[0],u[0]);h=min(a[-1],u[-1])
        k=x[(x>=l)&(x<=h)]
        if len(k)<3:return []
        err=np.interp(k,a,b)-np.interp(k,u,v)
        i=np.where((err[1:]>0)!=(err[:-1]>0))[0]
        X=k[i]+(k[i+1]-k[i])*err[i]/(err[i]-err[i+1])
        return [(xx,np.interp(xx,a,b),np.interp(xx,a,x),np.interp(xx,u,x))for xx in X]
    # Compare a C1 Hermite ribbon between two transverse trims. Use both
    # neighboring claimed surfaces as guards outside the disputed band.
    X,Y,Z=marks.T
    check=np.floor((Z-z[0])/np.ptp(z)*15).astype(int)%3==1
    if not check.any() or check.all():return dict(reason='no test strip')
    train=X[~check]
    l,h=np.quantile(train,[.05,.95]);width=h-l
    def scores(err):
        return dict(train=float(np.quantile(abs(err[~check]),.95)),holdout=float(np.quantile(abs(err[check]),.95)),
                    signed=float(err[check].mean()),peak=float(abs(err[check]).max()))
    left=lateral(a,f,X,Z);right=lateral(b,f,X,Z)
    err0=np.where(abs(Y-left)<abs(Y-right),Y-left,Y-right)
    bridges=[]
    step=.0002*scale
    for lo in l+width*np.array([-.25,0,.25]):
        for hi in h+width*np.array([-.25,0,.25]):
            if hi-lo<.001*scale:continue
            def ends(m,u):
                q=lateral(m,f,u,Z)
                du=(lateral(m,f,u+step,Z)-lateral(m,f,u-step,Z))/(2*step)
                return q,du*(hi-lo)
            y0,g0=ends(a,lo);y1,g1=ends(b,hi)
            s=np.clip((X-lo)/(hi-lo),0,1)
            y=(2*s+1)*(1-s)**2*y0+s*(1-s)**2*g0+s*s*(3-2*s)*y1+s*s*(s-1)*g1
            y=np.where(X<lo,left,np.where(X>hi,right,y))
            if np.all(np.isfinite(y)):bridges.append(dict(limits=[float(lo),float(hi)],**scores(Y-y)))
    g1=min(bridges,key=lambda v:v['train']) if bridges else None
    summary=[];crossings=[];counts=[]
    for r in [0,*np.ravel([[u,-u] for u in np.geomspace(.005*scale,scale,9)])]:
        xa,ya=offsets(A,gx,r);xb,yb=offsets(B,gy,r)
        stations=[roots(*s) for s in zip(xa,ya,xb,yb)]
        counts.append([float(r),sum(bool(q) for q in stations),sum(len(q)>1 for q in stations)])
        if r==0:
            crossings=[[[float(xx),float(yy),float(zz)] for xx,yy,_,_ in row] for zz,row in zip(z,stations)]
        if min(map(len,stations))<1 or max(map(len,stations))!=min(map(len,stations)):continue
        for j in range(len(stations[0])):
            cx,cy,p,q=np.array([row[j] for row in stations]).T
            if (p>q+scale*1e-8).any():continue
            # Reject a root jumping between branches or too far from evidence.
            if abs(np.diff(cx)).max()>.1*scale or abs(np.median(cx)-anchors)>.9*w:continue
            X,Y,Z=marks.T
            start,stop,mx,my=[np.interp(Z,z,y) for y in (p,q,cx,cy)]
            mask=(X>=start)&(X<=stop)
            if r and mask.sum()<6:continue

            if r:
                # Compare all alternatives in the SAME lateral distance coordinate.
                arc=my-np.sign(r)*np.sqrt(np.maximum(0,r*r-(X-mx)**2))
            else:arc=my
            err=Y-np.where(X<start,lateral(a,f,X,Z),np.where(X>stop,lateral(b,f,X,Z),arc))
            if not np.isfinite(err).all():continue
            check=(np.floor((Z-z[0])/np.ptp(z)*15).astype(int)%3==1)
            if not check.any() or check.all():continue
            summary.append(dict(branch=j,signedRadius=float(r),arcWitnesses=int(mask.sum()),
                 train=float(np.quantile(abs(err[~check]),.95)),holdout=float(np.quantile(abs(err[check]),.95)),
                 signed=float(err[check].mean()),peak=float(abs(err[check]).max())))
    best=min(summary,key=lambda u:u['train']) if summary else None
    return dict(stations=crossings,offsetCoverage=counts,trials=summary,winner=best,hermiteStudy=bridges,hermiteWinner=g1,oracleNearest=scores(err0),heldOutOfSeeds=len(marks),accepted=False,
               reason='sectional proposals only, no unambiguous shared 3D trim')

def run():
    import traces
    src=sys.argv[-1];t=read_stl(src)
    recipe=json.load(open('recipe.json'))
    data=json.load(open('parents.json'));p=data['Parents'] or []
    k=json.load(open('deck.json'));f=frame(k)
    own=np.array(json.load(gzip.open('membership.json.gz')))
    seg=json.load(gzip.open('regions.json.gz'));shell=json.load(open('shell.json'));deck=shell['deckCandidates'][0]
    d=recipe['sourceDiagonal']
    v,i=np.unique(t.reshape(-1,3),axis=0,return_inverse=True);idx=i.reshape(-1,3)
    chains=traces.chains(v,idx,seg['faceRegion'],shell,d*1.5e-5)
    relief=traces.recesses(v,idx,{r['id']:r for r in seg['regions']},deck,d,k)
    emboss=traces.curved(v,idx,seg,f,d)
    paths=dict(contacts=chains,recess=relief,curved=emboss)
    Path('traces.json').write_text(json.dumps(paths,indent=2))
    from copy import deepcopy
    cubic=deepcopy(p)
    scope=np.array(seg['faceRegion'])==deck['shellOuter']
    outer=t[scope]@f.T
    outer=outer[outer[:,:,2].mean(1)<k['planes'][0]['intercept']]
    walls=wall_study(outer,f,recipe)
    links=[];nodes=[]
    for j,m in enumerate(p):
        m['fitStudy']=refine(m,t[own==j+1],d)
        nodes.append(dict(id='surface-'+str(j),operation='tensor_support',dependsOn=['deck']))
        nodes.append(dict(id='uv-trim-'+str(j),operation='uv_prism_trim',dependsOn=['surface-'+str(j)]))
    pts=t[own==-1].mean(1)@f.T
    normals=np.array([f@u['Normal'] for u in p])
    for i,a in enumerate(p):
        for j,b in enumerate(p):
            if (f@(np.array(a['Center'])-b['Center']))[0]>=0 or normals[i,1]*normals[j,1]<=0:continue
            q=pts[((pts[:,1]-(f@a['Center'])[1])*normals[i,1]>-a['Size']*.45)]
            q=q[(abs(signed(a,q@f))<d*.0007)&(abs(signed(b,q@f))<d*.0007)]
            link=joint(f,a,b,q)
            if link:
                old=joint(f,cubic[i],cubic[j],q)
                links.append(dict(parents=[i,j],initialCubic=old,**link))
                nodes.append(dict(id='joint-%d-%d'%(i,j),operation='trial_parent_extension',dependsOn=['surface-'+str(i),'surface-'+str(j)],accepted=False))
    for v in walls:
        nodes.append(dict(id='test-'+v['variant']+'-'+v['feature'],operation='project_down',dependsOn=[v['feature']]+['surface-'+str(i) for i in range(len(p))],finiteSegments=v['finiteSegments'],action='diagnostic only'))
    Path('intersections.json').write_text(json.dumps(dict(walls=walls,joints=links),indent=2,allow_nan=False))
    recipe['shellStudy']=dict(parents=p,graph=nodes,contacts=chains,recess=relief,curved=emboss,joints=links,
            status='detached support faces, no solid evaluated',cleanup='no automatic history inference')
    Path('recipe.json').write_text(json.dumps(recipe,indent=2,allow_nan=False))
    print('merged',len(p),'fit', [u['fitStudy'].get('adopted')for u in p])
    print('joints',[(x.get('winner'),[len(q)for q in x.get('stations',[])])for x in links])
    print('relief',relief and len(relief['paths']),emboss and len(emboss['paths']))
if __name__=='__main__':
    sys.path.insert(0,str(Path(__file__).parent))
    run()
