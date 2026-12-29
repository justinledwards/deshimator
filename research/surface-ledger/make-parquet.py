import json,os,sys,pathlib
runs=[('detection-baseline','feature-surface-v1-ledger.json'),('analytic-trimmed-patches-v1','feature-surface-v1-ledger.json'),('periodic-trim-v2','feature-surface-v2-ledger.json'),('union-boundary-v3','feature-surface-v3-ledger.json'),('gunwale-sweep-v4','feature-surface-v4-ledger.json'),('mirrored-hull-loft-v5','feature-surface-v5-ledger.json'),('normal-plane-rounds-v6','feature-surface-v6-ledger.json'),('mirrored-inner-wall-v7','feature-surface-v7-ledger.json')]
rows=[];shared=[]
for step,(run,file) in enumerate(runs):
 d=json.load(open(file))
 for r in d['rows']:
  a={**r,'run_number':step,'run_id':run,'source_sha256':d['source_hash'],'source_total_area_mm2':d['source_area_mm2'],'valid_source_triangles':d['source_faces'],'distance_tolerance_mm':.1,'p95_gate_mm':.05,'normal_angle_gate_degrees':10.}
  if step==0:
   a.update(recipe_generated=False,validated=False,solved_area_mm2=0.,solved_area_pct=0.,status='detected_only' if a['detected_analytic'] else 'unresolved_freeform')
   for k in ['recipe_bytes','triangles_out','forward_p95_mm','reverse_p95_mm','forward_coverage_100_pct','reverse_coverage_100_pct','forward_coverage_050_pct','reverse_coverage_050_pct','forward_normal_10_pct','reverse_normal_10_pct','area_ratio']:a[k]=None
  partial=a['status']=='partial_validated_ruled_sweep'
  a['partial_validated']=partial
  a['detected_source_area_mm2']=a['source_area_mm2'] if a['detected_analytic'] else (a['solved_area_mm2'] if partial else 0.)
  a['generated_source_area_mm2']=a['solved_area_mm2'] if partial else (a['source_area_mm2'] if a['recipe_generated'] else 0.)
  a['recipe_kind']=('shared-mirrored-loft' if 'hull-rail-loft-shared' in (a.get('partial_recipe_ids') or []) else 'shared-ruled-sweep') if partial else ('analytic-patch' if a['recipe_generated'] else None)
  rows.append(a)
 for r in d.get('additional_shared_recipes',[]):
  if step:
   shared.append(dict(run_number=step,run_id=run,recipe_id=r['id'],triangles=r['triangles'],recipe_bytes=r['recipe_bytes'],reconstructed_area_mm2=r['area'],reverse_p95_mm=r['reverse']['p95'],reverse_coverage_100_pct=r['reverse']['coverage_100']*100,reverse_normal_10_pct=r['reverse']['normal_10']*100))
with open('ledger-rows.jsonl','w') as f:
 for r in rows:f.write(json.dumps(r,separators=(',',':'))+'\n')
with open('shared-rows.jsonl','w') as f:
 for r in shared:f.write(json.dumps(r,separators=(',',':'))+'\n')
