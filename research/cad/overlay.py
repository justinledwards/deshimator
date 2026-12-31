"""Diagnostic only. Overlay *prior* color classes on their exact stock triangles.
The CAD pipeline does not read the annotations or any output of this script.
"""
import argparse, json,gzip
from collections import defaultdict
from pathlib import Path
import numpy as np
from PIL import Image,ImageDraw,ImageFont
from shellstudy import frame,wall_study,at_z,read_stl,graph,signed

def islands(t,labels,area):
    _,f=np.unique(t.reshape(-1,3),axis=0,return_inverse=True)
    edge=defaultdict(list);adj=defaultdict(list)
    for j,g in enumerate(f.reshape(-1,3).tolist()):
        c=labels[j]
        if c not in (2,6):continue
        adj[j]
        for a,b in zip(g,g[1:]+g[:1]):
            k=c,min(a,b),max(a,b)
            for i in edge[k]:adj[j].append(i);adj[i].append(j)
            edge[k].append(j)
    while adj:
        q=[next(iter(adj))];s=set()
        for i in q:
            if i in adj:s.add(i);q.extend(adj.pop(i))
        ids=sorted(s)
        if area[ids].sum()>area.sum()*.00025:yield ids

def clearance(p,w):
    # Per-height distances to finite wall segments, with inside test.
    c=at_z(np.array(w['base']),np.array(w['slope']),p[:,2])
    edge=np.roll(c,-1,axis=1)-c
    v=p[:,None,:2]-c
    h=np.clip((edge*v).sum(2)/(edge*edge).sum(2),0,1)
    d=np.linalg.norm(v-edge*h[:,:,None],axis=2)
    x=edge[:,:,0]*v[:,:,1]-edge[:,:,1]*v[:,:,0]
    inside=(x.min(1)>=0)|(x.max(1)<=0)
    gap=np.where(inside,-1,1)*d.min(1)
    return dict(minSample=float(gap.min()),median=float(np.median(gap)),inside=int(inside.sum()),
        closestWall=int(d.min(0).argmin()),separationX=max(0,float(c[:,:,0].min()-p[:,0].max()),float(p[:,0].min()-c[:,:,0].max())),
        separationY=max(0,float(c[:,:,1].min()-p[:,1].max()),float(p[:,1].min()-c[:,:,1].max())))

def metrics(e):
    return dict(p95=float(np.quantile(abs(e),.95)),maximum=float(abs(e).max()),meanSigned=float(e.mean()))

def compare(q,model):
    # Independent spatial folds in the small patch. Predict held-out vertices
    # with a standalone local quadratic and a circular sag correction to the
    # extrapolated parent. A ribbon must meet the zero-offset rails. Do not
    # extrapolate a fitted sag past either rail.
    p=np.unique(q.reshape(-1,3),axis=0)
    x,y,z=np.linalg.svd(p-p.mean(0),full_matrices=False)
    u,v=((p-p.mean(0))@z[:2].T).T
    r=signed(model,p)
    a=np.stack([np.ones_like(u),u,v,u*v,u*u,v*v],1)
    b=v-np.mean([v.max(),v.min()]);half=np.ptp(v)/2
    if len(p)<12 or half<=0:return {}
    radii=half*np.geomspace(1.01,1e5,36)
    bow=np.sqrt(np.maximum(0,radii**2-b[:,None]**2))-np.sqrt(radii**2-half**2)
    choices=np.c_[bow,-bow,bow[:,0]*0]
    local=np.zeros_like(r);roll=local.copy();rs=[]
    for j in np.array_split(np.argsort(u),4):
        train=np.ones(len(r),bool);train[j]=False
        if np.linalg.matrix_rank(a[train])<6:return {}
        params=np.linalg.lstsq(a[train],(p@model['Normal'])[train],rcond=None)[0]
        local[j]=(p[j]@model['Normal'])-a[j]@params
        best=np.argmin(np.sum((choices[train]-r[train,None])**2,axis=0))
        roll[j]=r[j]-choices[j,best]
        rs.append(float(np.r_[radii,-radii,0][best]))
    return dict(vertices=len(p),parent=metrics(r),independentQuadratic=metrics(local),ribbon=metrics(roll),foldRadii=rs)

def collect(a):
    t=read_stl(a.stock);labels=json.load(a.labels.open())['classes']
    if len(t)!=len(labels):raise ValueError('stock STL / class count mismatch')
    k=frame(json.load((a.run/'deck.json').open()));recipe=json.load((a.run/'recipe.json').open())
    fresh=read_stl(a.source)
    membership=np.array(json.load(gzip.open(a.run/'membership.json.gz')))
    v=t@k.T
    w=np.linalg.norm(np.cross(t[:,1]-t[:,0],t[:,2]-t[:,0]),axis=1)*.5
    walls=wall_study(v,k,recipe)
    # Refit using the measured support set minus every vertex of either
    # challenged class. Preserve the independently discovered frame & basis.
    remove=set(map(tuple,t[np.isin(labels,[2,6])].reshape(-1,3)))
    parents=json.load((a.run/'parents.json').open())['Parents']
    for i,m in enumerate(parents):
        train=np.array(sorted(set(map(tuple,fresh[membership==i+1].reshape(-1,3)))-remove))
        M,h=graph(m,train)
        m['Coefficients']=np.linalg.lstsq(M,h,rcond=None)[0].tolist()
    rows=[]
    for ids in islands(t,labels,w):
        tri=t[ids];p=v[ids].reshape(-1,3);cent=p.mean(0)
        samples=np.vstack([p,v[ids].mean(1),((v[ids]+np.roll(v[ids],1,axis=1))*.5).reshape(-1,3)])
        axis=np.linalg.svd((p-cent)[:,[0,2]],full_matrices=False)[2][0]
        angle=(np.degrees(np.arctan2(axis[1],axis[0]))+90)%180-90
        wall={u['feature']+'-'+u['variant']:clearance(samples,u) for u in walls}
        i=min(range(len(parents)),key=lambda j:np.quantile(abs(signed(parents[j],tri.reshape(-1,3))),.95))
        rows.append(dict(color='green' if labels[ids[0]]==2 else 'pink',count=len(ids),area=float(w[ids].sum()),
            center=cent.tolist(),low=p.min(0).tolist(),high=p.max(0).tolist(),principalAngleXZ=float(angle),
            clearance=wall,parentIndex=i,comparison=compare(tri,parents[i]),
            triangleCentres=metrics(signed(parents[i],tri.mean(1)))))
    rows.sort(key=lambda x:x['center'][0])
    data=dict(reference=str(a.stock.name),frame=k.tolist(),classAreas=np.bincount(labels,weights=w).tolist(),
              walls=walls,groups=rows)
    (a.out/'projection.json').write_text(json.dumps(data,indent=2))
    return v,np.array(labels),walls,rows

def draw(a,t,labels,walls,rows):
    colors=['#868c98','#f6dc51','#a4ed7f','#61cdf1','#be90e5','#f4a657','#f6789a']
    W,H=1740,1450
    bg='#101925';fg='#f2f6fe';quiet='#b3c6d9'
    img=Image.new('RGB',(W,H),bg);pen=ImageDraw.Draw(img)
    def label(x,y,text,size,col=fg,anchor='la'):
        file=next((Path(p)for p in ['/System/Library/Fonts/Supplemental/Arial.ttf','/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf'] if Path(p).exists()),None)
        font=ImageFont.truetype(str(file),size) if file else ImageFont.load_default(size)
        pen.text((x,y),text,fill=col,font=font,anchor=anchor)
    label(63,30,'Do the walls meet the aft bands?',46)
    label(65,97,'Measured lower-wall planes extended down the hull    /    actual stock triangles    /    deck frame in mm',25,quiet)
    cabin='#fff1a3';pocket='#ffa755'
    for x,col,title in [(68,cabin,'Cabin'),(245,pocket,'Attached pocket'),(540,'#a4ed7f','Shallow quadratic'),(855,'#f6789a','Ambiguous')]:
        pen.rectangle((x,150,x+24,174),fill=col);label(x+38,147,title,24)
    label(1185,147,'Dashed = beyond wall ends',24,quiet)
    # Full aft to forward wall. Use the same horizontal scale for all views.
    lo,hi=t[:,:,0].min(),max(max(x[0] for x in w['base']) for w in walls)+4
    sc=(W-163)/(hi-lo)
    def panel(left,top,w,h,dim,side,which,caption):
        l=t[:,:,0].min();m=t[:,:,dim].max()
        if which=="plan":m=max(abs(t[:,:,1].min()),abs(t[:,:,1].max()))
        minY=t[:,:,dim].min()
        scaleY=h/(m-minY)
        scaleX=w/(hi-lo)
        def pix(q):
            return np.stack([(q[...,0]-l)*scaleX,(m-q[...,dim])*scaleY],-1)
        s=2
        plane=Image.new('RGB',(s*w,s*h),'#172333');d=ImageDraw.Draw(plane)
        proj=pix(t)*s
        for j in np.argsort(t[:,:,3-dim].mean(1)*side):
            if t[j,:,0].min()>hi:continue
            xy=list(map(tuple,proj[j]))
            d.polygon(xy,fill=colors[labels[j]],outline='#263948',width=1)
        def stroke(q,color,dashed=False,width=3):
            q=pix(q)*s
            for u,v in zip(q,q[1:]):
                if dashed:
                    length=np.linalg.norm(v-u)
                    if length<1:continue
                    for off in np.arange(0,length,18*s):
                        v1=u+(v-u)*off/length;v2=u+(v-u)*min(length,off+10*s)/length
                        d.line([tuple(v1),tuple(v2)],fill='#162234',width=(width+2)*s)
                        d.line([tuple(v1),tuple(v2)],fill=color,width=width*s)
                else:
                    d.line([tuple(u),tuple(v)],fill='#162234',width=(width+2)*s)
                    d.line([tuple(u),tuple(v)],fill=color,width=width*s)
        for wall in walls:
            if wall['variant']!='draft':continue
            b=np.array(wall['base']);slope=np.array(wall['slope'])
            col=cabin if wall['kind']=='rounded_enclosure_support' else pocket
            if which=='plan':
                z=np.median([r['center'][2] for r in rows if r['color']=='green'])
                q=at_z(b,slope,z)
                for pt in q:
                    if pt[0]<b[:,0].mean():stroke(np.array([[*pt,0],[pt[0],np.sign(pt[1])*m,0]]),col,True,2)
                stroke(np.c_[q[[0,1,2,3,0]],np.zeros(5)],col)
            else:
                # Draw the actual hull intersection with each *extended*
                # end plane. Longitudinal side walls are only shown on
                # their finite intervals. Do not join across missing data.
                for seg in wall['segments']:
                    if abs(seg['normal'][0])>.8:
                        q=np.array(seg['extended'])
                        q=q[q[:,:,1].mean(1)*side>0]
                        if len(q):
                            pts=q.reshape(-1,3);a1=pts[pts[:,2].argmin()];a2=pts[pts[:,2].argmax()]
                            stroke(np.array([a1,a2]),col,True)
                    for line in seg['finite']:
                        if np.mean(np.array(line)[:,1])*side>0:
                            d.line(list(map(tuple,pix(np.array(line))*s)),fill=col,width=5*s)
        img.paste(plane.resize((w,h),Image.Resampling.LANCZOS),(left,top))
        label(left,top-40,caption,26)
        for val in range(int(np.ceil(l/5))*5,int(hi)+1,5):
            x=left+round((val-l)*scaleX)
            pen.line((x,top+h,x,top+h+7),fill=quiet,width=2)
            label(x,top+h+11,str(val),20,quiet,'ma')
        for y in np.arange(np.ceil(minY/5)*5,m,5):
            label(left-10,top+int((m-y)*scaleY),str(int(y)),18,quiet,'rm')
    panel(80,246,1580,240,2,1,'side','Side +Y    /    dashed end planes intersect the shell outside the wall footprint')
    panel(80,587,1580,240,2,-1,'side','Side −Y    /    same longitudinal axis and height scale')
    panel(80,929,1580,389,1,1,'plan','Plan    /    drafted wall footprints at the median height of the green groups')
    label(78,1389,'Solid lines in side views are finite wall contacts. The projected pocket ends are inboard of both aft bands.',23,quiet)
    img.save(a.out/'overlay.png')
if __name__=='__main__':
    p=argparse.ArgumentParser(description=__doc__)
    for arg in ['source','stock','labels','run','out']:p.add_argument(arg,type=Path)
    a=p.parse_args();a.out.mkdir(exist_ok=True)
    draw(a,*collect(a))
