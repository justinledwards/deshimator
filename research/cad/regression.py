#!/usr/bin/env python3
"""Repeatable whole-CAD regression gate; no model-specific solver flags.

The reference meshes are externally supplied; tests fail when a required input
is missing. Expected limitations are asserted, not silently waived.
"""
import argparse,hashlib,json,os,subprocess,sys
from pathlib import Path
HERE=Path(__file__).resolve().parent
def read(p):return json.loads(p.read_text())
def digest(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def run(args,expected):
 p=subprocess.run([sys.executable,HERE/'cad.py',*args])
 assert p.returncode==expected,(args,p.returncode,expected)
def check_trenchy(out,replay):
 report=read(out/'assembly.json')
 assert report['componentCount']==4 and report['acceptedComponents']>=2,report
 assert report['acceptedSurfaceFraction']>=.24245
 assert not report['wholeAssemblyCertified'] or report['acceptedComponents']==4
 for item in report['components']:
  if not item['accepted']:assert item['reason'] and 'stl' not in item
 assert (out/'preview-mixed.stl').is_file()
 rr=read(replay/'assembly.json');assert rr['acceptedComponents']==report['acceptedComponents'] and rr['componentCount']==4
 assert not (replay/'preview-mixed.stl').exists()
 for item in report['components']:
  if item['sourceTriangles']!=39840:continue
  assert item['accepted'],'previously solved axle lost'
  assert item['recipeSchema']=='measured.cad.radial-pocket.1'
  q=read(out/item['report']);assert q['scope']=='radial-pocket'
  assert q['radialRecognition']['repeatCounts']==[5,5]
  assert q['stepReadback']=={'valid':True,'solids':1}
  qa=read((out/item['report']).parent/'topology.json')
  assert qa['outputSelf']['selfValid'] and qa['comparison']['geometryPassReferenceComparison']
  assert qa['comparison']['goalSourceUnits']<=.0501
  for k in ('sourceToOutput','outputToSource'):
   assert qa['comparison']['errors'][k]['p95']<.025
   assert qa['comparison']['errors'][k]['max']<.05
  target=next(x for x in rr['components'] if x['id']==item['id'])
  assert target['accepted']
  assert digest(out/item['stl'])==digest(replay/target['stl']),'replay mesh changed'
 return report['acceptedComponents']
def check_benchy(out):
 q=read(out/'run.json')
 assert q['status']=='partial-support' and q['topologyValid']
 assert not q.get('parentJoinError'),q.get('parentJoinError')
 assert len(q['transitionLoop'])==2 and all(x['selected']=='noBlend' for x in q['transitionLoop'])
 assert all(x['selectedTestForward']<.0021 and x['selectedTestReverse']<.0021 for x in q['transitionLoop'])
 assert q['candidateAssembly']['sourceCoverage']>=.671
 assert not q['assemblyLedger']['acceptance']['wholeModelAccepted']
 assert not q['assemblyLedger']['acceptance']['candidateAssemblyAccepted']
 return q['candidateAssembly']['sourceCoverage']
def check_spacer(out):
 q=read(out/'run.json')
 assert q['status']=='geometry-verified' and q['scope']=='turned' and q['topologyValid']
 assert q['stepReadback']=={'valid':True,'solids':1}
 assert read(out/'topology.json')['comparison']['geometryPassReferenceComparison']
 return q['triangles']
def main():
 p=argparse.ArgumentParser(description=__doc__)
 p.add_argument('--benchy',type=Path,required=True);p.add_argument('--trenchy',type=Path,required=True)
 p.add_argument('--spacer',type=Path,required=True);p.add_argument('--out',type=Path,required=True)
 p.add_argument('--existing',action='store_true',help='check existing output tree instead of regenerating')
 p.add_argument('--guided',action='store_true',help='also assert the frozen guided checkpoint replays byte-identically')
 a=p.parse_args()
 for x in (a.benchy,a.trenchy,a.spacer):
  if not x.is_file():raise FileNotFoundError(x)
 root=a.out.resolve()
 if not a.existing:
  root.mkdir(parents=True,exist_ok=False)
  run(['discover',a.trenchy.resolve(),root/'trenchy'],2)
  run(['replay',root/'trenchy/recipe.json',root/'trenchy-replay'],2)
  run(['discover',a.benchy.resolve(),root/'benchy'],2)
  run(['discover',a.spacer.resolve(),root/'spacer'],0)
  if a.guided:run(['guided',root/'guided'],0)
 for name,source in [('trenchy',a.trenchy),('benchy',a.benchy),('spacer',a.spacer)]:
  assert read(root/name/'run.json')['inputSHA256']==digest(source),f'{name}: source mismatch'
 result={'trenchyAccepted':check_trenchy(root/'trenchy',root/'trenchy-replay'),
         'benchyCandidateCoverage':check_benchy(root/'benchy'),'spacerTriangles':check_spacer(root/'spacer')}
 if a.guided:
  q=read(root/'guided/run.json');assert q['status']=='replayed' and q['topologyValid']
  h=digest(root/'guided/model.stl')
  assert h=='b561e5e8d9086e9b0cf1652eb99684abca1ff862d56a1ef92fe033ff5a8b1854', 'frozen guided checkpoint changed; intentional improvements require requalification'
  result['guidedFrozenSHA256']=h
 print(json.dumps(result,indent=2))
 (root/'regression-result.json').write_text(json.dumps(result,indent=2)+'\n')
if __name__=='__main__':main()
