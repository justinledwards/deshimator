"""Retain the exact shared contact of a trimmed BRep with the swept deck.
Strip only BRep faces incident on the outer support box. Fill the annulus
between the actual BRep wires and measured inside boundary on the recovered
rolling deck. No proximity welding across those interfaces.
"""
from pathlib import Path
import json, numpy as np
from mathutils.geometry import delaunay_2d_cdt
from mathutils import Vector

def loops(f):
    e=np.vstack([f[:,[i,(i+1)%3]] for i in range(3)])
    e,counts=np.unique(np.sort(e,axis=1),axis=0,return_counts=True)
    assert max(counts)==2
    edges={}
    for a,b in e[counts==1]:
        edges.setdefault(a,[]).append(b)
        edges.setdefault(b,[]).append(a)
    assert edges and all(len(k)==2 for k in edges.values()),'branched contact loop'
    paths=[]
    while edges:
        a=next(iter(edges))
        path=[]
        while a in edges:
            path.append(a)
            b,c=edges.pop(a)
            a=b if b in edges else c
        paths.append(path)
    return paths

def exterior(m,k):
    p,i=np.unique(np.array(m['vertices']),axis=0,return_inverse=True)
    f=i[np.array(m['faces'])]
    frame=np.array([k['longitudinal'],k['cross'],k['up']])
    uv=p@frame.T
    lo=np.array(k['supportBounds']['lower'])
    hi=np.array(k['supportBounds']['upper'])
    eps=np.linalg.norm(hi-lo)*1e-6
    keep=np.ones(len(f),bool)
    for g in m['groups']:
        a=g['start']//3
        b=a+g['count']//3
        q=uv[f[a:b]]
        if np.any(abs(q-lo)<eps) or np.any(abs(q[:,:,:2]-hi[:2])<eps):
            keep[a:b]=False
    f=f[keep]
    paths=loops(f)
    print('extracted contact loops',list(map(len,paths)),flush=True)
    return p,f,[p[q] for q in paths]

def inside(points,loop):
    x,y=points.T
    hit=np.zeros(len(points),bool)
    for a,b in zip(loop,np.roll(loop,-1,axis=0)):
        if b[1]!=a[1]:
            hit^=((a[1]>y)!=(b[1]>y))&(x<(b[0]-a[0])*(y-a[1])/(b[1]-a[1])+a[0])
    return hit

def annulus(k,paths,height):
    frame=np.array([k['longitudinal'],k['cross'],k['up']])
    pts=[];edges=[]
    for path in paths:
        n=len(pts)
        edges.extend([(n+i,n+(i+1)%len(path)) for i in range(len(path))])
        pts.extend((path@frame.T)[:,:2].tolist())
    exact=np.vstack(paths)
    xy=[(path@frame.T)[:,:2] for path in paths]
    def material(q):
        m=inside(q,xy[0])
        for w in xy[1:]:m^=inside(q,w)
        return m
    # Control chord sag locally. Avoid nearly coincident interior stations
    # exactly next to trim edges, whose endpoints are already constrained.
    for arc in k['arcs']:
        y=np.arange(xy[0][:,1].min(),xy[0][:,1].max(),.24*arc['radius'])
        x=np.linspace(arc['tangentStart'][0],arc['tangentEnd'][0],33)
        q=np.array(np.meshgrid(x,y)).reshape(2,-1).T
        q=q[material(q)]
        for w in xy:
            for a,b in zip(w,np.roll(w,-1,axis=0)):
                d=b-a
                u=np.clip(((q-a)@d)/(d@d),0.,1.)
                q=q[np.linalg.norm(q-a-u[:,None]*d,axis=1)>.004*arc['radius']]
        pts.extend(q.tolist())
    a,_,ff,origin,*_=delaunay_2d_cdt([Vector(x) for x in pts],edges,[],0,1e-8,True)
    a=np.array(a);f=np.array([q for q in ff if len(q)==3])
    f=f[material(a[f].mean(1))]
    p=np.c_[a,height(a[:,0])]@frame
    for i,ids in enumerate(origin):
        for j in ids:
            if j<len(exact):
                p[i]=exact[j]
    return p,f

def assemble():
    rail=Path(__file__).resolve().parent.parent/'rail-network'
    original=(rail/'assemble-hull-shared-boundaries.py').read_text()
    start=original[:original.index('# Blind cavity guide')]
    end=original[original.index('V=np.array(V);F=np.array(F)'):]
    ns={}
    exec(start,ns)
    m=json.loads(Path('support.json').read_text())
    p,f,paths=exterior(m,ns['K'])
    ns['append'](p,f)
    p,f=annulus(ns['K'],[ns['boundary']]+paths,ns['zdeck'])
    ns['append'](p,f)
    exec(end,ns)
    s=ns['result']
    if s['edgeCounts']!={2:3*len(ns['F'])//2} or s['components']!=1 or s['orientationConflicts']:
        raise ValueError('shared deck connectivity failed')
if __name__=='__main__':assemble()
