import pathlib,subprocess,json,time
from concurrent.futures import ThreadPoolExecutor,as_completed
B='./deshimator-multi';root=pathlib.Path('compact-local');root.mkdir(exist_ok=True)
cases=[('one-fine',1,.005,.25,.24,.45),('one-standard',1,.025,.25,.24,.45),('three-standard',3,.025,.25,.24,.45),('three-coarse-sections',3,.025,.5,.24,.45),('one-medium-sections',1,.025,.35,.24,.45),('one-grid30',1,.025,.25,.30,.45),('three-grid30',3,.025,.25,.30,.45)]
def run(row):
 name,k,fit,spacing,grid,support=row;p=root/name
 cmd=[B,'pack','-in','stock-hull-exterior.stl','-out',str(p),'-boundary-trim','-target','4000','-goal-units','.1','-spacing',str(spacing),'-fit-tolerance',str(fit),'-grid',str(grid),'-support',str(support),'-quantization','256','-padding','1.2','-attempts','1','-hermite','-slab','-detail','25000','-multi-angle-sweeps',str(k)]
 t=time.monotonic()
 with p.with_suffix('.log').open('w') as f:q=subprocess.run(cmd,stdout=f,stderr=subprocess.STDOUT)
 out=dict(name=name,frames=k,fit=fit,spacing=spacing,grid=grid,support=support,rc=q.returncode,seconds=time.monotonic()-t)
 path=pathlib.Path(str(p)+'-report.json')
 if path.exists():
  j=json.load(path.open());s=j['Transform']['Scale'];d=j['Detail'];out.update(geometry=j['GeometryPassed'],tri=j['Output']['Triangles'],loops=j['OutputBoundaryLoops'],euler=j['Output']['Euler'],p95=j['SourceUnitsP95'],reverse=d['ReverseArea']['P95']*s,local=d['WorstBins'][0]['Stats']['P95']*s,controls=j.get('Controls'),recipe=j.get('RecipeBytes'))
 return out
rows=[]
with ThreadPoolExecutor(max_workers=2) as ex:
 for f in as_completed([ex.submit(run,r) for r in cases]):
  r=f.result();rows.append(r);print(r,flush=True)
(root/'results.json').write_text(json.dumps(rows,indent=2))
