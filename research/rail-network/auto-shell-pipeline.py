"""One-command discovery -> fitted deck parameters -> native CAD replay.
Inputs: any triangulated binary STL and an aligned meshfeatures report.
This is the self-contained shell/deck discovery module, not yet a complete
solid reverse-engineering pipeline. The upstream meshfeatures report may
be generated separately by the existing classifier. Failed hypotheses stay
visible; no source-region constants in this path."""
import argparse,json,os,subprocess,time
from pathlib import Path
p=argparse.ArgumentParser()
p.add_argument('stl');p.add_argument('report');p.add_argument('output')
p.add_argument('--blender',default=os.environ.get('BLENDER','blender'))
p.add_argument('--node',default='node')
p.add_argument('--brepjs-quick',default=os.environ.get('BREPJS_QUICK'))
a=p.parse_args()
root=Path(__file__).resolve().parent;stl=Path(a.stl).resolve();report=Path(a.report).resolve();out=Path(a.output).resolve();out.mkdir(parents=True,exist_ok=True)
env=os.environ.copy()
if a.brepjs_quick:env['BREPJS_QUICK']=str(Path(a.brepjs_quick).resolve())
steps=[];manifest={'source':stl.name,'report':report.name,'steps':steps,'status':'running'}
def save(): (out/'manifest.json').write_text(json.dumps(manifest,indent=2))
def run(name,cmd,artifact):
 t=time.monotonic();log=out/(name+'.log')
 with log.open('w') as f:
  r=subprocess.run(cmd,stdout=f,stderr=subprocess.STDOUT,cwd=root,env=env)
 valid=r.returncode==0 and artifact.is_file()
 steps.append({'name':name,'seconds':time.monotonic()-t,'ok':valid,'artifact':artifact.name,'log':log.name})
 save()
 if not valid:raise RuntimeError(f'{name} failed; see {log.name}')
try:
 disc=out/'discovery.json';deck=out/'deck-recipe.json';native=out/'native-deck'
 run('discover',[a.blender,'-b','--factory-startup','--python-exit-code','1','--python',str(root/'discover-shell-operations.py'),'--',str(stl),str(report),str(disc)],disc)
 D=json.loads(disc.read_text())
 if not D['shellCandidates'] or not D['deckCandidates'] or D['deckCandidates'][0]['linkedArea']<=0:raise RuntimeError('No supported shell/deck chain; retain candidate report')
 manifest['discovery']={'thickness':D['shellCandidates'][0]['thickness'],'innerSupports':len(D['shellCandidates'][0]['inner']),'throughWallBores':len(D.get('wallBoreCandidates',[]))}
 run('fit-deck',[a.blender,'-b','--factory-startup','--python-exit-code','1','--python',str(root/'solve-discovered-deck.py'),'--',str(stl),str(report),str(disc),str(deck)],deck)
 run('native-deck',[a.node,str(root/'brepjs-auto-deck.mjs'),str(deck),str(native)],native.with_suffix('.step'))
 manifest['status']='deck_support_replayed'
 manifest['remaining']='Full cavity/hull joining and cut operations are not yet automated.'
except Exception as e:
 manifest['status']='incomplete';manifest['reason']=str(e);save();raise
finally:save()
print(json.dumps(manifest,indent=2))
