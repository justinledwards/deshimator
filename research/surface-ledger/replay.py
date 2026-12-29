# Source-free deterministic playback of the v3 analytic surface recipes.
import bpy,numpy as np,math,json,sys,collections,hashlib
from mathutils import Vector
from mathutils.geometry import delaunay_2d_cdt
from mathutils.bvhtree import BVHTree
path,out=sys.argv[sys.argv.index('--')+1:]
code=open('reconstruct.py').read()
# All production functions used here require only the recorded recipe.
exec(code[code.index('def unit('):code.index('def recipe_for(')])
exec(code[code.index('def reconstruct('):code.index('def bvh(')])
d=json.load(open(path));meshes=[]
for r in d['recipes']:
 p,f=reconstruct(r)
 if r.get('flip_winding'):f=f[:,[0,2,1]]
 meshes.append(dict(id=r['id'],surface=r['surface'],position=p.tolist(),faces=f.tolist()))
text=json.dumps(meshes,separators=(',',':'));open(out,'w').write(text)
print('Source-free replay',len(meshes),'patches SHA256',hashlib.sha256(text.encode()).hexdigest(),flush=True)
