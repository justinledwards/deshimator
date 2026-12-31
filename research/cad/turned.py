"""Conservative family solver. Recover a ruled concentric outer wall and arbitrary
parallel cylindrical cuts between planar supports. No named parts or fixed axes."""
import math

def dot(a,b):return sum(x*y for x,y in zip(a,b))
def sub(a,b):return [x-y for x,y in zip(a,b)]
def add(a,b,s):return [x+s*y for x,y in zip(a,b)]

def infer(regions,primitive,d):
    caps=[x for x in regions if x['surface']=='plane']
    sides=[x for x in regions if x['surface'] in ('cone','cylinder')]
    bore=[x for x in sides if x.get('feature')=='bore']
    outer=[x for x in sides if x not in bore]
    if len(outer)!=1 or len(caps)!=2 or not bore or len(caps+sides)!=len(regions):return None
    if any('model' not in x or x['model'].get('maxError',math.inf)>d*2e-5 for x in regions):return None
    if any(set(x.get('neighbors',[]))!=set(c['id'] for c in caps) for x in sides):return None
    m=outer[0]['model'];axis=m['axis'];o=m['origin']
    if any(abs(dot(r['model']['axis'],axis))<.999999 for r in caps+sides):return None
    def pos(c):
        h=c['model'];return dot(sub(h['origin'],o),h['axis'])/dot(h['axis'],axis)
    lo,hi=sorted(map(pos,caps))
    radii=[m['radius']+m.get('slope',0)*t for t in (lo,hi)]
    if min(radii)<=0 or hi-lo<d*1e-5:return None
    root=add(o,axis,lo)
    nodes=[dict(id='body',operation='meridian',axis=axis,base=root,height=hi-lo,radii=radii,dependsOn=[],evidence=[c['id'] for c in caps+outer])]
    for j,r in enumerate(bore):
        h=r['model'];v=h['origin'];radius=h['radius']
        # Require agreement with the separate held-out analytic detector.
        def matches(c):
            if c['kind']!='cylinder' or c['heldOutVertexP95']>d*2e-5:return False
            p=add(c['origin'],axis,dot(sub(v,c['origin']),axis))
            return abs(c['radiusAtOrigin']-radius)<d*2e-5 and math.dist(v,p)<d*2e-5 and abs(dot(c['axis'],axis))>.999999
        proof=next((c for c in primitive.get('regions',[]) if matches(c)),None)
        if not proof:return None
        base=add(v,axis,dot(sub(root,v),axis))
        if min(radii)<=math.dist(base,root)+radius:return None
        if any(math.dist(base,e['base'])<=radius+e['radius'] for e in nodes[1:]):return None
        nodes.append(dict(id='bore-'+str(j),operation='drill',radius=radius,base=base,dependsOn=[nodes[-1]['id']],evidence=[r['id']],primitive=proof['stableId']))
    return dict(schema='measured.cad.turned.1',sourceDiagonal=d,nodes=nodes,outputs=[nodes[-1]['id']],unresolved=[])
