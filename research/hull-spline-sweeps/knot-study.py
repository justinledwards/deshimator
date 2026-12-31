import pathlib,subprocess,json,time
from concurrent.futures import ThreadPoolExecutor,as_completed
B='./deshimator-multi';root=pathlib.Path('knot-study');root.mkdir(exist_ok=True)
cases=[('fit-base',.025,.5,.30,.9),('fit-tight',.0125,.5,.30,.9),('fit-min',.005,.5,.30,.9),('grid-fine',.025,.5,.24,.9),('sections-dense',.025,.25,.30,.9),('knots-grid',.005,.5,.24,.9),('dense-all',.005,.25,.24,.9),('support-local',.005,.25,.24,.45),('support-wide',.005,.25,.24,1.4)]
def run(row):
 name,fit,spacing,grid,support=row;p=root/name
 cmd=[B,'pack','-in','stock-hull-exterior.stl','-out',str(p),'-boundary-trim','-target','4000','-goal-units','.1','-spacing',str(spacing),'-fit-tolerance',str(fit),'-grid',str(grid),'-support',str(support),'-quantization','256','-padding','1.2','-attempts','1','-hermite','-slab','-detail','25000','-multi-angle-sweeps','3']
 t=time.monotonic()
 with p.with_suffix('.log').open('w') as f:q=subprocess.run(cmd,stdout=f,stderr=subprocess.STDOUT)
 out=dict(name=name,fit=fit,spacing=spacing,grid=grid,support=support,rc=q.returncode,seconds=time.monotonic()-t)
 path=pathlib.Path(str(p)+'-report.json')
 if path.exists():
  j=json.load(path.open());s=j['Transform']['Scale'];d=j['Detail'];out.update(geometry=j['GeometryPassed'],tri=j['Output']['Triangles'],loops=j['OutputBoundaryLoops'],euler=j['Output']['Euler'],p95=j['SourceUnitsP95'],reverse=d['ReverseArea']['P95']*s,local=d['WorstBins'][0]['Stats']['P95']*s,curves=j.get('Curves'),controls=j.get('Controls'),recipe=j.get('RecipeBytes'),crossings=j['Validation']['Crossings'])
 return out
rows=[]
with ThreadPoolExecutor(max_workers=2) as ex:
 for f in as_completed([ex.submit(run,r) for r in cases]):
  r=f.result();rows.append(r);print(r,flush=True)
(root/'results.json').write_text(json.dumps(rows,indent=2))
