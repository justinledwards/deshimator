import numpy as np,json,gzip,sys,math,os,hashlib
recipe,out=sys.argv[sys.argv.index('--')+1:]
d=json.load(gzip.open(recipe));K=np.array(d['knots']);anchors=np.array(d['anchors']);handles=np.array(d['handles']);curved=d['curvedSegments']
s=open('../feature-ruled/mesh-cap.py').read()
# Only coefficients and meshing tolerances, never source geometry.
exec(s[s.index('def basis('):s.index('# Evaluate actual tessellated')])
r={'position':v.tolist(),'faces':f.tolist(),'bands':bands,'xnodes':xnodes,'ts':ts}
json.dump(r,open(out,'w'),separators=(',',':'))
print('replayed',len(v),'vertices',len(f),'triangles',flush=True)
