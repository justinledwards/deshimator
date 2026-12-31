"""Independent, symmetric quadrature over the actual serialized binary STL.
Same three area-weighted probes/triangle as the historical audit. Unsigned
distances and signed normal residuals are kept separate. No geometry changes.
"""
import numpy as np
import json,gzip,sys,math
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
T=np.dtype([('n','3f4'),('v','(3,3)f4'),('a','u2')])
def load(path):
    v=np.fromfile(path,dtype=T,offset=84)['v'].astype(float)
    if len(v)!=int.from_bytes(Path(path).read_bytes()[80:84],'little'):raise ValueError('binary STL required')
    return v

def stat(e,w,sd):
    if not len(w) or not w.sum():return {}
    j=np.argsort(e)
    cum=np.cumsum(w[j]);total=w.sum()
    v=e[j]
    def q(f):return float(v[np.searchsorted(cum,total*f)])
    return dict(area=float(total),p95=q(.95),p99=q(.99),maximum=float(max(e)),meanSigned=float(sd@w/total),
                coverage=min(1.,float(w[e<=goal].sum()/total)),tight=min(1.,float(w[e<=fine].sum()/total)))

def directed(a,b,save=None,reverse=None):
    # Build the comparison tree from serialized float coordinates only.
    p,i=np.unique(b.reshape(-1,3),axis=0,return_inverse=True)
    tree=BVHTree.FromPolygons([Vector(x) for x in p],i.reshape(-1,3).tolist(),all_triangles=True)
    n=np.cross(a[:,1]-a[:,0],a[:,2]-a[:,0])
    w=np.linalg.norm(n,axis=1)
    n/=np.maximum(w[:,None],1e-25)
    pts=(.5*a+.5*a.mean(1)[:,None,:]).reshape(-1,3)
    out=np.empty((len(pts),4))
    for i,x in enumerate(pts):
        q,_,_,d=tree.find_nearest(Vector(x))
        out[i,:3]=q;out[i,3]=d
    e=out[:,3]
    sd=np.sum((out[:,:3]-pts)*np.repeat(n,3,axis=0),axis=1)
    weight=np.repeat(w/6,3)
    measures=stat(e,weight,sd)
    print('area probes',len(pts),measures,flush=True)
    if save:
        np.savez_compressed(save,signed=sd.reshape(-1,3).mean(1).astype('f4'),distance=e.reshape(-1,3).mean(1).astype('f4'))
    if reverse:
        np.savez_compressed(reverse,signed=sd.reshape(-1,3).mean(1).astype('f4'),distance=e.reshape(-1,3).mean(1).astype('f4'))
    return measures,e,weight,sd,tree

def regions(a,e,w,sd,report):
    # Each region is counted once. A geometric match is evidence of surface
    # coverage, not proof of operation intent. Do not count degenerate area.
    ids=np.repeat(np.array(report['faceRegion']),3)
    order=np.argsort(ids,kind='stable')
    keys,k=np.unique(ids[order],return_index=True)
    lookup={r['id']:r for r in report['regions']}
    rows=[];totals=dict(solved=0.,ambiguous=0.,missing=0.)
    for key,sel in zip(keys,np.split(order,k[1:])):
        if not w[sel].sum():continue
        s=stat(e[sel],w[sel],sd[sel])
        r=lookup.get(int(key),{})
        status='solved' if s['p95']<=fine and s['coverage']>=.999 else ('missing' if s['coverage']<.5 else 'ambiguous')
        totals[status]+=s['area']
        s.update(id=int(key),surface=r.get('surface'),feature=r.get('feature'),status=status,
                 outside=s['area']*(1-s['coverage']),fraction=s['area']/w.sum())
        rows.append(s)
    rows.sort(key=lambda r:(-r['outside'],-r['p95'],r['id']))
    return dict(percent={k:min(100.,100*x/w.sum()) for k,x in totals.items()},regions=rows)

def clusters(a,e,w,sd):
    # Rank signed residuals by connected source edge and integrated excess.
    # Split by sign to separate overbuild from missing material.
    err=e.reshape(-1,3).mean(1)
    sense=sd.reshape(-1,3).mean(1)
    weight=w.reshape(-1,3).sum(1)
    ids=np.where((err>fine)&(weight>0))[0]
    sub=a[ids]
    _,indices=np.unique(sub.reshape(-1,3),axis=0,return_inverse=True)
    edges={};adj={int(i):set() for i in ids}
    for i,face in zip(ids,indices.reshape(-1,3)):
        for j,k in zip(face,np.roll(face,1)):
            key=min(j,k),max(j,k),sense[i]>0
            if key in edges:
                h=edges[key];adj[i].add(h);adj[h].add(i)
            else:edges[key]=i
    result=[]
    while adj:
        stack=[next(iter(adj))];v=[]
        while stack:
            k=stack.pop()
            if k in adj:v.append(k);stack.extend(sorted(adj.pop(k)))
        ix=np.array(v)
        p=a[ix].reshape(-1,3)
        signed=sense[ix]
        result.append(dict(area=float(weight[ix].sum()),excess=float(weight[ix]@(err[ix]-fine)),
                           meanSigned=float(np.average(signed,weights=weight[ix])),peak=float(err[ix].max()),
                           signedP95=float(np.quantile(signed,.95)),
                           signedMin=float(signed.min()),signedMax=float(signed.max()),
                           signedMaxAbs=float(np.max(np.abs(signed))),
                           lo=p.min(0).tolist(),hi=p.max(0).tolist()))
    return sorted(result,key=lambda r:-r['excess'])[:40]

if __name__=='__main__':
    ref,output,folder,*reports=sys.argv[sys.argv.index('--')+1:]
    dst=Path(folder);dst.mkdir(parents=True,exist_ok=True)
    a=load(ref);b=load(output)
    goal=float(reports[1]) if len(reports)>1 else np.linalg.norm(np.ptp(a.reshape(-1,3),axis=0))*.0012
    fine=goal/10
    fw,e,w,sd,tree=directed(a,b,dst/'residuals.npz')
    d=dict(goal=goal,fine=fine,forward=fw,clusters=clusters(a,e,w,sd))
    if reports and reports[0]!='-':
        d.update(regions(a,e,w,sd,json.load(gzip.open(reports[0]))))
    del tree
    d['reverse']=directed(b,a,reverse=dst/'reverse.npz')[0]
    (dst/'area.json').write_text(json.dumps(d,indent=2))
