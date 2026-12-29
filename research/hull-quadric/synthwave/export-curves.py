# Explicit recipe curves only. No triangle edges masquerading as splines.
import numpy as np,json,gzip,sys,os,math,importlib
root,arcfile,out=sys.argv[sys.argv.index('--')+1:]
curves=[]
def add(a,kind):
 a=np.asarray(a)
 if len(a)>1 and np.linalg.norm(np.diff(a,axis=0),axis=1).sum()>.03:curves.append({'kind':kind,'points':a.tolist()})
# Lift exact trim curves from each analytic surface's local coordinate plane.
code=open(root+'/research/surface-ledger/reconstruct.py').read()
exec(code[code.index('def unit('):code.index('def ray_circle(')])
exec(code[code.index('def lift('):code.index('def refine(')])
d=json.load(open(root+'/research/surface-ledger/feature-surface-v3-recipes.json'))
for r in d['recipes']:
 if r['kind']=='full-revolution':
  lo,hi=r['bounds'];v=np.linspace(0,2*math.pi*r['scale'],161)
  for j in [lo,hi]:add(lift(np.stack([v,np.full(len(v),j)],1),r),'analytic')
  # Generating meridians, not tessellation edges.
  for u in np.linspace(0,2*math.pi*r['scale'],5)[:-1]:
   t=np.linspace(lo,hi,28);add(lift(np.stack([np.full(len(t),u),t],1),r),'analytic-guide')
 else:
  for loop in r['loops']:
   a=np.asarray(loop);a=np.vstack([a,a[0]])
   pts=[]
   for p,q in zip(a[:-1],a[1:]):
    n=max(1,min(100,int(np.ceil(np.linalg.norm(q-p)/.13))))
    pts.extend(p+(q-p)*np.arange(n)[:,None]/n)
   pts.append(a[-1]);add(lift(np.asarray(pts),r),'analytic')
# Cap profile splines reconstructed from their coefficients. Sample actual guide
# anchors and full station sections, do not draw triangle diagonals.
cap=json.load(gzip.open(root+'/research/feature-ruled/beny-cap-low-recipe.json.gz'))
K=np.array(cap['knots']);anchors=np.array(cap['anchors']);handles=np.array(cap['handles']);curved=cap['curvedSegments']
s=open(root+'/research/feature-ruled/mesh-cap.py').read()
exec(s[s.index('def basis('):s.index('def profile_samples(')])
xs=np.linspace(K[0],K[-1],280)
for sign in [1,-1]:
 for j in [0,1,2,3,4,5,6,7]:
  p=[]
  for x in xs:
   R=profile(x)
   q=R[j,0] if j<7 else R[-1,-1]
   p.append([x,sign*q[0],q[1]])
  add(p,'rail-guide')
 for x in np.linspace(K[0],K[-1],23):
  R=profile(x);p=[]
  for c in R:
   for t in np.linspace(0,1,14,endpoint=False):
    q=bezier(c,t);p.append([x,sign*q[0],q[1]])
  q=R[-1,-1];p.append([x,sign*q[0],q[1]])
  add(p,'rail-section')
# Hull uses regenerated guide curves and perpendicular profiles.
sys.path.insert(0,root+'/research/hull-quadric')
h=importlib.import_module('replay-rail-loft')
r=json.load(open(root+'/research/hull-quadric/adaptive/recipe-adaptive-04.json'))
xx=np.linspace(r['x'][0],r['x'][-1],260)
for sign in [1,-1]:
 for t in [0,.06,.15,.3,.5,.7,.85,.94,1]:
  p=np.concatenate([h.eval_profile(r,x,np.array([t])) for x in xx]);p[:,1]*=sign;add(p,'hull-guide')
 for x in np.unique(np.r_[r['x'],np.linspace(r['x'][0],r['x'][-1],25)]):
  p=h.eval_profile(r,x,np.linspace(0,1,64));p[:,1]*=sign;add(p,'hull-section')
# Candidate swept arc guides measured in generic detector. Keep visually
# distinct: violet is candidate transition evidence, not credited as solved.
for r in json.load(open(arcfile)):
 if len(r['Knots'])<2:continue
 ks=r['Knots'];R=r['Radius']
 for u in [0,.5,1]:
  p=[]
  for k in ks:
   a=np.array(k['Radial']);t=np.array(k['Tangent']);b=np.cross(t,a);angle=k['Angle']*u
   p.append(np.array(k['Guide'])+R*((math.cos(angle)-1)*a+math.sin(angle)*b))
  add(p,'sweep-candidate')
json.dump(curves,open(out,'w'),separators=(',',':'));print('CURVES',len(curves),flush=True)
