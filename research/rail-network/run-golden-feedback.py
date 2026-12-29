"""Automatic closed-loop remodel research runner with auditable promotion.
Pick hotspot using primitive ownership, fit competing parameter changes,
regenerate complete assembly, validate all source and candidate triangles,
accept only non-regressing geometry/topology, re-rank. Roll back failed trials.
This adapter currently handles the inner-shell guide; other adapters
(socket rolling junction, outside hull guides, native feature graph edits)
can be registered under the same gate. Does not yet claim a general CAD tool.
"""
import os,json,subprocess,shutil,sys,time
from pathlib import Path
root=Path.cwd();B=os.environ.get('BLENDER','/Applications/Blender.app/Contents/MacOS/Blender');PY=os.environ.get('BLENDER_PY','/Applications/Blender.app/Contents/Resources/5.3/python/bin/python3.13');maxiter=int(os.getenv('GOLDEN_ITERATIONS','2'));maxtrials=int(os.getenv('GOLDEN_TRIALS','2'))
files=['hull-with-ultra-bottom.json','global-inner-hull-mesh.json','global-inner-hawse-trimmed.json','global-hull-assembled.json','global-hull-assembly-validation.json','whole-benchy-closed-candidate.json','whole-benchy-closed-validation.json','whole-benchy-assembly-manifest.json']
dest=Path('golden-feedback-runs')/time.strftime('%Y%m%d-%H%M%S');dest.mkdir(parents=True);ledger=[]
def run(args,log,env=None):
 p=subprocess.run(args,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,env={**os.environ,**(env or {})});log.write_bytes(p.stdout)
 if p.returncode:raise RuntimeError(f'{args[-1]} failed; see log')
def blender(script,log,env=None):run([B,'-b','-t','2','--python',script],log,env)
def restore(snap):
 for f in files:shutil.copy2(snap/f,f)
def metric(d):return sum(d[k]['P95']+d[k]['P99']*.4+d[k]['areaOutside0p1']*.0008 for k in ['sourceToCandidate','candidateToSource'])
def gate(old,new,hull):
 # Scale-normalized numerical tolerance: one part per million of the
 # detected model diagonal. Whole score must improve and large-error
 # area cannot increase; do not reject nanometer-level percentile jitter.
 eps=float(json.load(open('discovered-shell-operations.json'))['sourceDiagonal'])*1e-6
 checks={'hullClosed':hull['components']==1 and hull['orientationConflicts']==0 and hull['nonNeighborOverlaps']==0 and set(hull['edgeCounts'])=={'2'},'closedEdges':set(new['edgesByIncidence'])=={'2'},'componentsNotWorse':new['connectedComponents']<=old['connectedComponents'],'overlapsNotWorse':new['nonAdjacentTriangleOverlaps']<=old['nonAdjacentTriangleOverlaps'],'wholeScoreImproved':metric(new)<metric(old)}
 for key in ['sourceToCandidate','candidateToSource']:
  a,b=old[key],new[key];checks[key+'P95']=b['P95']<=a['P95']+eps;checks[key+'P99']=b['P99']<=a['P99']+eps;checks[key+'AreaOutside']=b['areaOutside0p1']<=a['areaOutside0p1']+1e-4
 return checks
for it in range(maxiter):
 step=dest/f'pass-{it+1}';step.mkdir();snap=step/'baseline';snap.mkdir()
 for f in files:shutil.copy2(f,snap/f)
 old=json.load(open(snap/'whole-benchy-closed-validation.json'))
 blender('rank-geometry-residuals.py',step/'rank.log');shutil.copy2('automatic-residual-hotspots.json',step/'hotspots.json')
 # Select only an adapter whose geometry owns the hotspot. This keeps the
 # method from falsely treating an unsupported topology change as a nudge.
 top=json.load(open('automatic-residual-hotspots.json'))['clusters']
 op=json.load(open('discovered-shell-operations.json'));owned=set(op['shellCandidates'][0]['inner']);owned.update(q['blend']for q in op['deckCandidates']if q.get('blend')is not None);owned.update(json.load(open('rear-deck-analytic-recipe.json')).get('supportRegionIds',[]))
 outer_owned={op['shellCandidates'][0]['outer']}
 if not top:
  ledger.append({'pass':it+1,'status':'no residual hotspots'});break
 if sum(a for k,a in top[0]['regionArea']if k in owned)>.5*top[0]['area']:
  name='inner';mesh='global-inner-hull-mesh.json';envkey='INNER_INPUT'
 elif sum(a for k,a in top[0]['regionArea']if k in outer_owned)>.5*top[0]['area']:
  name='outer';mesh='hull-with-ultra-bottom.json';envkey='OUTER_INPUT'
 else:
  ledger.append({'pass':it+1,'status':'next hotspot needs another registered adapter','hotspot':top[0]});break
 fitfile=name+'-guide-feedback-results.json'
 blender('feedback-fit-'+name+'-guide.py',step/'fit.log',{envkey:str(snap/mesh)});shutil.copy2(fitfile,step/'fit.json');r=json.load(open(fitfile));choices=sorted([(i,q)for i,q in enumerate(r['trials'])if q['locallyAccepted']],key=lambda t:t[1]['score'])
 accepted=False
 for i,trial in choices[:maxtrials]:
  restore(snap);out=step/f'trial-{i}';out.mkdir()
  run([PY,'replay-'+name+'-feedback-trial.py',str(i),str(snap/mesh),mesh],out/'replay.log')
  try:
   blender('trim-inner-hawse.py',out/'trim.log',{'INNER_HULL_FILE':'global-inner-hull-mesh.json','HAWSE_OUT':'global-inner-hawse-passages.json','TRIMMED_INNER_OUT':'global-inner-hawse-trimmed.json'})
   blender('assemble-hull-shared-boundaries.py',out/'hull.log')
   hull=json.load(open('global-hull-assembly-validation.json'))
   if hull['components']!=1 or hull['nonNeighborOverlaps'] or hull['orientationConflicts'] or set(hull['edgeCounts'])!={'2'}:raise RuntimeError('hull topology gate rejected')
   run(['node','assemble-whole-benchy.mjs'],out/'assemble.log')
   blender('validate-whole-closed-benchy.py',out/'validate.log')
   new=json.load(open('whole-benchy-closed-validation.json'));checks=gate(old,new,hull);shutil.copy2('whole-benchy-closed-validation.json',out/'validation.json');decision={'pass':it+1,'adapter':name,'trial':i,'checks':checks,'oldScore':metric(old),'newScore':metric(new),'accepted':all(checks.values()),'forward':new['sourceToCandidate'],'reverse':new['candidateToSource'],'localFit':trial['metrics']}
   ledger.append(decision);print(json.dumps({k:v for k,v in decision.items() if k not in ['forward','reverse','localFit']}),flush=True)
   if decision['accepted']:
    accepted=True;shutil.copy2(mesh,out/('accepted-'+name+'-mesh.json'));break
  except Exception as e:ledger.append({'pass':it+1,'trial':i,'accepted':False,'reason':str(e)});print('REJECT',i,e,flush=True)
  finally:
   if not accepted:restore(snap)
  (dest/'ledger.json').write_text(json.dumps(ledger,indent=2))
 if not accepted:
  restore(snap);ledger.append({'pass':it+1,'status':'no globally non-regressing local adjustment accepted'});break
 (dest/'ledger.json').write_text(json.dumps(ledger,indent=2))
(dest/'ledger.json').write_text(json.dumps(ledger,indent=2));Path('golden-feedback-latest.json').write_text(json.dumps({'run':str(dest),'ledger':ledger},indent=2));print('feedback finished',str(dest),flush=True)
