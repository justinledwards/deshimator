"""Trace shared shell contacts and infer parallel recess tools without fixed IDs.
Run with the fresh meshes' detector reports. Never closes across an unobserved gap.
"""
from collections import defaultdict, Counter
from pathlib import Path
import sys, gzip, json
import numpy as np

def paths(edges):
    adj=defaultdict(set)
    for u,v in edges:
        if u!=v:adj[u].add(v);adj[v].add(u)
    seen=set()
    for closed in [False,True]:
        for a in sorted(adj):
            if not closed and len(adj[a])==2:continue
            for b in sorted(adj[a]):
                if (a,b) in seen:continue
                walk=[a]
                u,v=a,b
                while True:
                    walk.append(v)
                    seen.update([(u,v),(v,u)])
                    if len(adj[v])!=2 or v==a:break
                    nxt=next((w for w in adj[v] if w!=u),None)
                    if nxt is None or (v,nxt) in seen:break
                    u,v=v,nxt
                yield walk

def simplify(q,t):
    if len(q)<=2:return q
    d=q[-1]-q[0]
    x=q-q[0]
    e=np.linalg.norm(x-np.outer(np.clip((x@d)/max(d@d,1e-30),0,1),d),axis=1)
    i=e.argmax()
    if e[i]<=t:return q[[0,-1]]
    return np.vstack([simplify(q[:i+1],t)[:-1],simplify(q[i:],t)])

def chains(p,f,ids,report,eps):
    # Use shared edges instead of vertex co-occurrence. Keep branches and
    # interruptions as separate paths rather than inferring a closing segment.
    deck=report['deckCandidates'][0]
    g=next(r for r in report['shellCandidates'] if r['outer']==deck['shellOuter'])
    floor=deck['blend']
    top=set(g['commonBlendCandidates'])-{floor}
    inc=defaultdict(set)
    for (a,b,c),r in zip(f.tolist(),ids):
        if r not in top and r!=floor and r not in g['inner']:continue
        for u,v in ((a,b),(b,c),(c,a)):
            if u!=v:inc[tuple(sorted((u,v)))].add(r)
    out=[]
    for side in g['inner']:
        for role,others in [('floor',{floor}),('lip',top)]:
            row=[]
            for index in paths(e for e,labels in inc.items() if side in labels and others&labels):
                x=p[index]
                row.append(dict(closed=index[0]==index[-1],length=float(np.linalg.norm(np.diff(x,axis=0),axis=1).sum()),
                                guide=simplify(x,eps).tolist()))
            row.sort(key=lambda q:-q['length'])
            out.append(dict(owner=side,boundary=role,paths=row))
    return out

def recesses(p,f,regions,deck,scale,K):
    # Floor candidates on the material side of the broad base. A repeated
    # nonzero offset must be supported by multiple parallel bounded regions.
    base=regions[deck['base']]
    o=np.array(base['model']['origin'])
    n=np.array(K['up'])
    heights=[]
    for r in regions.values():
        if r['surface']!='plane' or r['area']<base['area']*.00025:continue
        h=r['model']
        if abs(n@h['axis'])<.99999:continue
        z=(np.array(h['origin'])-o)@n
        if scale*1e-5<z<scale*.02:heights.append(z)
    if len(heights)<2:return None
    h=np.array(sorted(heights));eps=scale*2e-6
    mode=max(h,key=lambda q:int((abs(h-q)<eps).sum()))
    group=h[abs(h-mode)<eps]
    if len(group)<2:return None
    depth=float(np.median(group));dist=(p-o)@n
    selected=f[(abs(dist[f]-depth)<eps).all(1)]
    edges=Counter(tuple(sorted((a,b))) for x in selected.tolist() for a,b in zip(x,x[1:]+x[:1]) if a!=b)
    # Require correspondence with vertical wall endpoints on the host plane.
    uv=np.array([K['longitudinal'],K['cross']])
    xy=(p-o)@uv.T
    low=xy[np.abs(dist)<eps]
    if not len(low):return None
    raw=list(paths(e for e,nfaces in edges.items() if nfaces==1))
    routes=[];rejected=0
    for index in raw:
        if index[0]!=index[-1] or len(index)<4:rejected+=1;continue
        q=xy[index]
        err=[np.min(np.linalg.norm(low-v,axis=1))for v in q[:-1]]
        if np.quantile(err,.95)>scale*1e-4:rejected+=1;continue
        simple=simplify(q,min(depth*.006,scale*2e-5))[:-1]
        if len(simple)<3:rejected+=1;continue
        routes.append(simple.tolist())
    return dict(plane=deck['base'],base=o.tolist(),directions=uv.tolist(),axis=n.tolist(),depth=depth,offsetSupports=len(group),
                paths=routes,rejected=rejected)

if __name__=='__main__':
    file=sys.argv[-1]
    data=json.load(gzip.open('regions.json.gz'))
    report=json.load(open('shell.json'))
    deck=report['deckCandidates'][0];k=json.load(open('deck.json'))
    scale=report['sourceDiagonal']
    a=np.fromfile(file,dtype=[('n','3f4'),('v','(3,3)f4'),('a','u2')],offset=84)['v'].astype(float)
    p,i=np.unique(a.reshape(-1,3),axis=0,return_inverse=True);f=i.reshape(-1,3)
    rails=chains(p,f,data['faceRegion'],report,scale*1.5e-5)
    cut=recesses(p,f,{r['id']:r for r in data['regions']},deck,scale,k)
    print('inner supports',[(r['boundary'],len(r['paths']),sum(q['closed'] for q in r['paths'])) for r in rails])
    print('recess',cut and (cut['depth'],len(cut['paths']),cut['rejected']))
    Path('traces.json').write_text(json.dumps(dict(contacts=rails,recess=cut),indent=2))

def curved(p,f,seg,axes,d):
    """A dense curved stamped floor with two consistent offset modes."""
    ids=np.array(seg['faceRegion'])
    xyz=p@axes.T
    for q in sorted(seg['regions'],key=lambda x:-x['triangles']):
        if q['surface']!='freeform' or q['triangles']<60 or not q.get('detail'):continue
        a=xyz[np.unique(f[ids==q['id']])]
        w,h=np.ptp(a[:,1:],axis=0)
        if w<h or h<d*.005:continue
        co=np.polyfit(a[:,2],a[:,0],2)
        delta=xyz[:,0]-np.polyval(co,xyz[:,2])
        if np.quantile(abs(delta[np.unique(f[ids==q['id']])]),.95)>d*.0001:continue
        near=delta[np.all((xyz[:,1:]>a[:,1:].min(0)-.25*h)&(xyz[:,1:]<a[:,1:].max(0)+.25*h),axis=1)]
        binwidth=d*.0001
        vals=near[(abs(near)<.015*d)&(abs(near)>2*binwidth)]
        if len(vals)<.3*len(near):continue
        mode,count=np.unique(np.round(vals/binwidth),return_counts=True)
        if count.max()<.2*len(near):continue
        shift=float(np.median(vals[abs(vals-mode[count.argmax()]*binwidth)<binwidth]))
        selected=f[(abs(delta[f])<binwidth*.5).all(1)]
        edges=Counter(tuple(sorted((a,b))) for x in selected.tolist() for a,b in zip(x,x[1:]+x[:1]) if a!=b)
        raw=list(paths(e for e,n in edges.items() if n==1))
        if not raw or any(r[0]!=r[-1] or len(r)<4 for r in raw):continue
        return dict(direction='longitudinal',crossSection=co.tolist(),axialOffset=shift,region=q['id'],
                    status='unverified contour candidate',paths=[simplify(xyz[r,1:],d*1e-5)[:-1].tolist() for r in raw])
