"""Conforming adaptive mesh regenerated from loft recipe, independently of input mesh.
Split shared edges where surface/chord discrepancy exceeds tolerance; preserve
long triangles on essentially flat spans."""
import numpy as np,sys,json,math,os,importlib
sys.path.insert(0,os.path.dirname(__file__))
gen=importlib.import_module('replay-rail-loft')
def generate(recipe,tol):
 # All profile control station boundaries, plus guide regime changes.
 xx=np.unique(np.r_[recipe['x'],[-23.3,-.25,15.]])
 xx=xx[(xx>=recipe['x'][0])&(xx<=recipe['x'][-1])]
 p=[];uv=[];lookup={}
 def eval(q):return gen.eval_profile(recipe,q[0],np.array([q[1]]))[0]
 def add(a):
  k=tuple(a)
  if k not in lookup:lookup[k]=len(p);uv.append(np.array(a));p.append(eval(a))
  return lookup[k]
 t=np.linspace(0,1,5);grid=[[add([x,u]) for u in t] for x in xx];f=[]
 for i in range(len(grid)-1):
  for j in range(len(t)-1):
   a,b=grid[i][j:j+2];c,d=grid[i+1][j:j+2];f.extend([[a,b,c],[b,d,c]])
 for _ in range(12):
  marks={};edge_error={}
  for tri in f:
   for i in range(3):
    a,b=tri[i],tri[(i+1)%3];k=tuple(sorted((a,b)))
    if k not in edge_error:
     q=(uv[a]+uv[b])*.5;d=eval(q)-(p[a]+p[b])*.5
     edge_error[k]=float(np.linalg.norm(d))
     if edge_error[k]>tol:marks[k]=add(q)
   if not any(tuple(sorted((tri[i],tri[(i+1)%3]))) in marks for i in range(3)):
    q=np.mean([uv[j] for j in tri],axis=0)
    de=np.linalg.norm(eval(q)-np.mean([p[j] for j in tri],axis=0))
    if de>tol:
     k=max([tuple(sorted((tri[i],tri[(i+1)%3]))) for i in range(3)],key=lambda k:edge_error[k]+1e-6*np.linalg.norm(p[k[0]]-p[k[1]]))
     marks[k]=add((uv[k[0]]+uv[k[1]])*.5)
  if not marks:break
  if len(p)>120000:raise ValueError('mesh budget exceeded')
  out=[]
  for a,b,c in f:
   x=marks.get(tuple(sorted((a,b))));y=marks.get(tuple(sorted((b,c))));z=marks.get(tuple(sorted((c,a))))
   k=sum(q is not None for q in (x,y,z))
   if k==0:out.append([a,b,c])
   elif k==3:out.extend([[a,x,z],[x,b,y],[z,y,c],[x,y,z]])
   elif k==1:
    if x is not None:out.extend([[a,x,c],[x,b,c]])
    elif y is not None:out.extend([[b,y,a],[y,c,a]])
    else:out.extend([[c,z,b],[z,a,b]])
   else:
    if x is None:out.extend([[c,z,y],[z,a,b],[z,b,y]])
    elif y is None:out.extend([[a,x,z],[x,b,c],[x,c,z]])
    else:out.extend([[b,y,x],[y,c,a],[y,a,x]])
  f=out
 # Merge exact symmetry seam, not unrelated nearby geometry.
 V=[];F=[];D={}
 def place(q):
  k=tuple(np.round(q,10))
  if k not in D:D[k]=len(V);V.append(q.tolist())
  return D[k]
 for sign in [1,-1]:
  remap=[place(q*np.array([1,sign,1])) for q in p]
  for tri in f:
   a=[remap[i] for i in tri]
   if len(set(a))==3:F.append(a if sign==1 else a[::-1])
 return {'position':V,'faces':F,'tol':tol}
if __name__=='__main__':
 inp,tol,out=sys.argv[sys.argv.index('--')+1:]
 r=json.load(open(inp));o=generate(r.get('guide_recipe',r),float(tol))
 open(out,'w').write(json.dumps(o,separators=(',',':')));print(len(o['position']),len(o['faces']))
