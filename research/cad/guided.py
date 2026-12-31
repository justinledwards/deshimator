"""Decode the December measured example. This is ONLY the guided replay path.
Run in a new working directory under Blender. No input mesh or region map.
"""
from pathlib import Path
import sys, json, os, shutil, math
import numpy as np
from numpy.polynomial.chebyshev import chebval

here=Path(__file__).resolve().parent
rail=here.parent/'rail-network'
def read(name):
    return (rail/name).read_text()
def save(k,obj):
    Path(k+'.json').write_text(json.dumps(obj,separators=(',',':')))
def evaluate(name,section=None,**kwargs):
    # Fixed, trusted repository programs. Never execute a user-provided recipe.
    code=read(name)
    if section: code=code[:code.index(section)]
    exec(compile(code,name,'exec'),dict(__name__='generator',**kwargs))
def sweep(data):
    if 'sections' in data:
        p=np.array(data['sections'])
    else:
        t=np.linspace(-1,1,data['samples'])
        def decode(path):
            if 'polyline' in path:return path['polyline']
            p=chebval(t,np.array(path['polynomial'])).T
            a,b=path['ends']
            p+=np.outer((1-t)/2,a-p[0])+np.outer((1+t)/2,b-p[-1])
            p[0]=a
            p[-1]=b
            return p
        p=np.array([decode(s) for s in data['stations']])
    m,n,_=p.shape
    faces=[]
    for i in range(m):
        for j in range(n-1):
            a=i*n+j
            b=(i+1)%m*n+j
            faces.extend([[a,b,b+1],[a,b+1,a+1]])
    return dict(vertices=p.reshape(-1,3).tolist(),ringSize=n,faces=faces),p[:,0].tolist(),p[:,-1].tolist()

g=json.loads((here/'guides/sweeps.json').read_text())
for k in ('closed-rail-angular-recipe','bottom-guide-uniform-seed-recipe','tangent-loft-fits',
          'stern-corner-fit','bow-join-parent-fits','compound-deck-junction-evidence',
          'global-inner-hull-recipe','automatic-deck-recipe'):
    shutil.copyfile(rail/(k+'.json'),k+'.json')
for script in ('reconstruct-hawse','replay-closed-rail','replay-stern-corner','stern-parent-bottom',
               'bow-join-parent-surface','replay-compound-deck-junction','solve-compound-deck-junction'):
    shutil.copyfile(rail/(script+'.py'),script+'.py')
d,a,b=sweep(g['collar'])
d.update({k:v for k,v in g['collar'].items() if k!='sections'},base=a,bore=b)
save('hawse-predicted-ring',d)
d,a,b=sweep(g['gunwale'])
d.update(outerLedge=a,innerAttachment=b)
save('closed-cap-global-guide',d)
d,a,b=sweep(g['inside'])
d.update(upperAttachment=a,floorAttachment=b)
save('global-inner-hull-mesh-before-compound-feedback',d)
evaluate('replay-compound-deck-junction.py')
shutil.copyfile('global-inner-hull-mesh-compound-trial.json','global-inner-hull-mesh.json')
shutil.copyfile('global-inner-hull-mesh.json','inner-shell-predicted-cap-1.json')
evaluate('project-hawse-to-inner.py','# Validate actual cylindrical')
exec((here/'bores.py').read_text(),{})
os.replace('inner-shell-hawse-trimmed.json','global-inner-hawse-trimmed.json')
evaluate('refine-compound-inner-chart.py')
for k in ('global-inner-hull-mesh','global-inner-hawse-trimmed'):
    os.replace(k+'-refined-compound.json',k+'.json')
os.environ.update(HULL_DEFLECTION=str(g['tessellation']['sag']),HULL_ANGLE_DEGREES=str(g['tessellation']['angle']),HULL_OUTPUT='ultra')
evaluate('assemble-quality-bow-parent.py','# Whole original source')
evaluate('extract-ultra-bottom-loop.py',"json.dump(outline")
# Recover lettering straight from the measured closed stroke paths.
b=json.loads(read('bottom-ultra-relief-recipe.json'))
src=read('bottom-relief-ultra.py')
code=src[:src.index('dt=np.dtype')]+src[src.index('def inside('):src.index("Path('bottom-ultra-relief-recipe")]
code=code.replace('triangulate(loops,.3,','triangulate(loops,depth,').replace('np.full(len(q),.3)','np.full(len(q),depth)')
exec(code,dict(loops=list(map(np.array,b['loops'])),depth=b['depth']))
# Apply only the accepted three-guide field and the final local correction.
src=read('fit-bow-guide-nudges.py')
code=src[:src.index('SOURCE=')]+src[src.index('D=json.load(open'):src.index('def tree(')]
code+=src[src.index("H=json.load(open('hawse"):src.index('ids=[')].replace('amax=1.18',"amax=best['angularLimit']")
code+=src[src.index('a=np.arctan2(P0[:,1]'):]
exec(code,dict(best=g['bow']))
save('outer-guide-feedback-results',g['correction'])
sys.argv=['correction','0','hull-with-bow-guide-nudges.json','hull-with-ultra-bottom.json']
evaluate('replay-outer-feedback-trial.py')
