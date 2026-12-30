import numpy as np,math,json,subprocess,pathlib,time
from scipy.spatial.transform import Rotation
from concurrent.futures import ThreadPoolExecutor,as_completed
B=str(pathlib.Path.home()/'git/deshimator-v036/releases/v0.3.6/deshimator-v0.3.6-darwin-arm64/deshimator')
root=pathlib.Path('angle-sweep');root.mkdir(exist_ok=True)
frames=[(0.,0.,0.)]
for i in range(19):
 z=(i+.5)/19;phi=i*math.pi*(3-math.sqrt(5));n=np.array([math.sqrt(1-z*z)*math.cos(phi),math.sqrt(1-z*z)*math.sin(phi),z]);u=np.array([1.,0.,0.]);u-=n*np.dot(n,u);u/=np.linalg.norm(u);v=np.cross(n,u)
 frames.append(tuple(Rotation.from_matrix(np.stack([u,v,n],axis=1)).as_euler('xyz',degrees=True)))
def run(pair):
 i,a=pair;name=root/f'frame-{i:02d}';cmd=[B,'pack','-in','stock-hull-exterior.stl','-out',str(name),'-boundary-trim','-target','4000','-goal-units','.1','-spacing','.5','-fit-tolerance','.025','-grid','.3','-support','.9','-quantization','256','-padding','1.2','-attempts','1','-hermite','-slab','-detail','25000']
 for k,d in zip(('x','y','z'),a):cmd+=['-angle-'+k,format(d,'.12g')]
 t=time.monotonic()
 with name.with_suffix('.log').open('w') as f:proc=subprocess.run(cmd,stdout=f,stderr=subprocess.STDOUT)
 p=pathlib.Path(str(name)+'-report.json')
 if not p.exists():return dict(i=i,angles=a,rc=proc.returncode,elapsed=time.monotonic()-t)
 j=json.load(p.open());s=j['Transform']['Scale'];d=j['Detail']
 return dict(i=i,angles=a,rc=proc.returncode,elapsed=time.monotonic()-t,tri=j['Output']['Triangles'],p95=j['SourceUnitsP95'],reverse=d['ReverseArea']['P95']*s,local=d['WorstBins'][0]['Stats']['P95']*s,high=d['HighCurvature']['P95']*s,dimensions=j['Dimensions']['MaxError'],loops=j['OutputBoundaryLoops'],euler=j['Output']['Euler'],crossings=j['Validation']['Crossings'],geometry=j['GeometryPassed'],target=j['TargetMet'],recipe=j['RecipeBytes'])
rows=[]
with ThreadPoolExecutor(max_workers=3) as ex:
 for f in as_completed([ex.submit(run,p) for p in enumerate(frames)]):
  r=f.result();rows.append(r);print(r,flush=True)
(root/'results.json').write_text(json.dumps(sorted(rows,key=lambda r:r['i']),indent=2))
