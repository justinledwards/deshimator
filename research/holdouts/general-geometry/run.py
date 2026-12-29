import json,pathlib,subprocess,sys,hashlib,os,tempfile,time
BASE=pathlib.Path(__file__).resolve().parent
AUTO=pathlib.Path(os.environ.get('AUTOREMESHER',str(BASE/'autoremesher'))).resolve()
DESH=pathlib.Path(os.environ.get('DESHIMATOR',str(BASE/'desh'))).resolve(); QA=pathlib.Path(os.environ.get('QA_EVAL',str(BASE/'qa'))).resolve()
def run(args,timeout=240):
 t=time.monotonic()
 try:
  p=subprocess.run([str(x) for x in args],stdout=subprocess.PIPE,stderr=subprocess.STDOUT,text=True,timeout=timeout)
  return p.returncode,time.monotonic()-t,p.stdout
 except Exception as e:return -1,time.monotonic()-t,str(e)
def sha(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def work(x,d):
 src=pathlib.Path(os.environ.get('QA_INPUT_ROOT',str(BASE)))/x['file']; row={'id':x['id'],'sha256':sha(src),'runs':{}}
 assert row['sha256']==x['sha256']
 obj=d/'input.obj';code,ts,log=run([QA,'convert',src,obj]);assert code==0,log
 n=int(log.strip());row['source_triangles']=n
 outputs=[]
 q=max(100,min(50000,round(n/2)))
 code,ts,log=run([AUTO,'--input',obj,'--output',d/'auto.obj','--report',d/'auto.txt','--target-quads',q,'--edge-scaling',1,'--sharp-edge',90,'--smooth-normal',0,'--adaptivity',1,'--anisotropy',1])
 row['runs']['auto']={'exit':code,'wall_s':ts,'target_quads':q,'report':(d/'auto.txt').read_text() if (d/'auto.txt').exists() else '', 'log_tail':log[-700:]}
 if code==0 and (d/'auto.obj').exists(): outputs.append(d/'auto.obj')
 for name,opts in [('field-default',[]),('field-fine',['-grid','.65','-spacing','.9','-support','1.5','-fit-tolerance','.045','-quantization','512','-slab']),('source-surface',['-source-detail'])]:
  prefix=d/name
  code,ts,log=run([DESH,'pack','-in',src,'-out',prefix,'-target',1000000,'-attempts',1,'-clean-source','-boundary-trim','-relative-goal','.00277','-detail',25000,*opts])
  entry={'exit':code,'wall_s':ts,'log_tail':log[-700:]};row['runs'][name]=entry
  report=d/(name+'-report.json');stl=d/(name+'.stl');recipe=d/(name+'.dsh.gz')
  if report.exists() and stl.exists():
   r=json.loads(report.read_text())
   fields=['Mode','Input','Output','GeometryPassed','TargetMet','Reduced','Accepted','SourceFree','SourceUnitGoal','Dimensions','Volume','Validation','Warnings','SourceUnitsP95','WorstLocalP95','RecipeBytes','SourceInputCrossings','SourcePinchedVertices','SourceWindingErrors','OutputPinchedVertices','OutputWindingErrors','MeasurementTopology']
   entry['report']={k:r.get(k) for k in fields}
   outputs.append(stl)
   if recipe.exists():
    ec,et,elog=run([DESH,'unpack','-in',recipe,'-out',d/'replay.stl']);entry['exact_replay']=ec==0 and sha(stl)==sha(d/'replay.stl')
   print(x['id'],name,r.get('GeometryPassed'),r.get('Output',{}).get('Triangles'),flush=True)
 if outputs:
  code,ts,log=run([QA,'compare',src,*outputs],360)
  row['evaluation_exit']=code;row['evaluation_wall_s']=ts;row['comparison']=[]
  for l in log.splitlines():
   try:
    r=json.loads(l);r['Name']=pathlib.Path(r['Name']).name;row['comparison'].append(r)
   except:pass
  if code:row['evaluation_log']=log[-700:]
 return row
items=json.loads((BASE/'matrix.json').read_text())
p=pathlib.Path(os.environ.get('QA_OUTPUT','./replay-results.jsonl')).resolve();done=set()
if p.exists():
 for l in p.read_text().splitlines():
  try:done.add(json.loads(l)['id'])
  except:pass
# small cases first, include independent commonplace fixtures before largest.
items=sorted(items,key=lambda x:((pathlib.Path(os.environ.get('QA_INPUT_ROOT',str(BASE)))/x['file']).stat().st_size,x['id']))
with p.open('a',buffering=1) as out:
 for x in items:
  if x['id'] in done:continue
  with tempfile.TemporaryDirectory(prefix='desh-general-') as t:
   try:row=work(x,pathlib.Path(t))
   except Exception as e:row={'id':x['id'],'pipeline_failure':repr(e)}
   out.write(json.dumps(row)+'\n');out.flush();os.fsync(out.fileno())
   print('COMPLETE',x['id'],flush=True)
