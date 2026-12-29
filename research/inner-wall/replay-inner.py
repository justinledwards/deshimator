import numpy as np,json,sys,math,collections
from mathutils import Vector
from mathutils.geometry import delaunay_2d_cdt
inp,out=sys.argv[sys.argv.index('--')+1:]
code=open('../surface-ledger/reconstruct.py').read()
exec(code[code.index('def in_loops('):code.index('def lift(')])
code=open('reconstruct-inner.py').read()
exec(code[code.index('def interp('):code.index('P,F=generate(R)')])
r=json.load(open(inp));P,F=generate(r)
text=json.dumps({'position':P.tolist(),'faces':F.tolist()},separators=(',',':'));open(out,'w').write(text)
