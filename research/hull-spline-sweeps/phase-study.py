import pathlib,subprocess,json,time
from concurrent.futures import ThreadPoolExecutor,as_completed
B='./deshimator-phase';root=pathlib.Path('phase-study');root.mkdir(exist_ok=True)
cases=[('legacy',.25,-1,-1,15,1,40),('p125',.25,.125,-1,15,1,40),('p375',.25,.375,-1,15,1,40),('p625',.25,.625,-1,15,1,40),('p875',.25,.875,-1,15,1,40),('short-stagger',.25,.375,-1,7.5,.5,40),('long-stagger',.25,.375,-1,30,.5,80),('complement-a',.5,.125,.625,15,1,40),('complement-b',.5,.375,.875,15,.5,40)]
def run(row):
 name,spacing,ph,ph2,arc,arcph,mx=row;p=root/name
 cmd=[B,'pack','-in','stock-hull-exterior.stl','-out',str(p),'-boundary-trim','-target','4000','-goal-units','.1','-spacing',str(spacing),'-fit-tolerance','.005','-grid','.24','-support','.45','-quantization','256','-padding','1.2','-attempts','1','-hermite','-slab','-detail','25000','-measure-phase',str(ph),'-measure-phase2',str(ph2),'-measure-arc-length',str(arc),'-measure-arc-phase',str(arcph),'-measure-max-controls',str(mx)]
 t=time.monotonic()
 with p.with_suffix('.log').open('w') as f:q=subprocess.run(cmd,stdout=f,stderr=subprocess.STDOUT)
 out=dict(name=name,spacing=spacing,phase=ph,phase2=ph2,arc=arc,arcPhase=arcph,maxControls=mx,rc=q.returncode,seconds=time.monotonic()-t)
 path=pathlib.Path(str(p)+'-report.json')
 if path.exists():
  j=json.load(path.open());s=j['Transform']['Scale'];d=j['Detail'];out.update(geometry=j['GeometryPassed'],tri=j['Output']['Triangles'],loops=j['OutputBoundaryLoops'],euler=j['Output']['Euler'],p95=j['SourceUnitsP95'],reverse=d['ReverseArea']['P95']*s,local=d['WorstBins'][0]['Stats']['P95']*s,controls=j.get('Controls'),recipe=j.get('RecipeBytes'),worstBins=d['WorstBins'][:8])
 return out
rows=[]
with ThreadPoolExecutor(max_workers=2) as ex:
 for f in as_completed([ex.submit(run,r) for r in cases]):
  r=f.result();rows.append(r);print({k:v for k,v in r.items() if k!='worstBins'},flush=True)
(root/'results.json').write_text(json.dumps(rows,indent=2))
