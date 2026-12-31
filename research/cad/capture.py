"""One-time migration of the saved, GENERATED parametric sweeps to curve controls.
Not invoked in replay or discovery. No triangle indices or reference STL used.
For the long inner rails, use adaptive Chebyshev fits with fixed endpoints.
"""
import json, sys
from pathlib import Path
import numpy as np
from numpy.polynomial.chebyshev import chebfit,chebval
root=Path(sys.argv[1])
def load(key):
    return json.loads((root/(key+'.json')).read_text())
def fit(a):
    t=np.linspace(-1,1,len(a))
    for n in [4,7,10,14,20]:
        if n>=len(a)-1: break
        c=chebfit(t,a,n)
        p=chebval(t,c).T
        p+=np.outer((1-t)/2,a[0]-p[0])+np.outer((1+t)/2,a[-1]-p[-1])
        if max(np.linalg.norm(p-a,axis=1))<.00008:
            return dict(polynomial=c.round(11).tolist(),ends=a[[0,-1]].tolist())
    return dict(polyline=a.tolist())
def sweep(name,compact=False):
    d=load(name)
    paths=np.array(d['vertices']).reshape(-1,d['ringSize'],3)
    if compact:
        return dict(samples=d['ringSize'],stations=list(map(fit,paths)))
    return dict(sections=paths.tolist())
out={}
out['inside']=sweep('global-inner-hull-mesh-before-compound-feedback',True)
out['gunwale']=sweep('closed-cap-global-guide')
out['collar']=sweep('hawse-predicted-ring')
r=load('hawse-predicted-ring')
out['collar'].update({k:r[k]for k in ['boreOrigin','boreAxis','boreRadius']})
out['bow']=load('bow-guide-nudge-recipe')
feedback=load('outer-guide-feedback-results')
out['correction']={'angleLimits':feedback['angleLimits'],'trials':[feedback['trials'][11]]}
out['tessellation']={'sag':.001,'angle':.65}
print(sum('polynomial' in q for q in out['inside']['stations']),'polynomial stations')
Path('guides/sweeps.json').write_text(json.dumps(out,separators=(',',':')))
