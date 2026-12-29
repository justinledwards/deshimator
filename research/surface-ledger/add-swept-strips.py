# Conservative candidate selection. Every proposed strip has independently
# passed reverse gate and normal test. Reject redundant overlap with prior recipes.
import json,numpy as np,sys,gzip,os
src,oldledger,oldmap,acceptedfile,validationfile,out,outputdir=sys.argv[sys.argv.index('--')+1:]
L=json.load(open(oldledger));M={int(k):v for k,v in json.load(open(oldmap)).items()};A=json.load(open(acceptedfile));V={r['id']:r for r in json.load(open(validationfile))}
dt=np.dtype([('normal','<f4',(3,)),('vert','<f4',(3,3)),('attr','<u2')])
T=np.frombuffer(open(src,'rb').read(),dtype=dt,offset=84)['vert'].astype(float);area=np.linalg.norm(np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]),axis=1)*.5
rmap={r['feature_id']:r for r in L['rows']}
selected=[];remaining=A.copy();extra=0
while remaining:
 best=None
 for a in remaining:
  ids=np.array([int(k) for k in a['coverage']]);f=np.array(list(a['coverage'].values()));old=np.array([M.get(i,0) for i in ids])
  inc=float(area[ids]@np.maximum(f-old,0));gross=float(area[ids]@f)
  # Reject candidates whose principal contribution duplicates old output.
  if inc<=0 or gross<=0 or inc/gross<.45:continue
  score=inc/max(len(a['faces']),1)
  if best is None or score>best[0]:best=(score,inc,gross,a,ids,f)
 if best is None:break
 _,inc,gross,a,ids,f=best;remaining.remove(a)
 reg=a['recipe']['Region'];row=rmap[reg]
 if row['validated']:continue
 for i,v in zip(ids,f):M[int(i)]=float(max(M.get(i,0),v))
 extra+=inc
 c=row['solved_area_mm2']+inc
 label='normal-plane-arc-'+str(a['id'])
 old_ids=row.get('partial_recipe_ids') or ([row['partial_recipe_id']] if row.get('partial_recipe_id') else [])
 row.update(solved_area_mm2=c,solved_area_pct=100*c/L['source_area_mm2'],recipe_generated=True,status='partial_validated_ruled_sweep',partial_recipe_id=label,partial_recipe_ids=old_ids+[label],partial_coverage_pct=100*c/row['source_area_mm2'])
 rev=V[a['id']]['reverse']
 r={'kind':'constant-radius-sweep','tessellation':{'relative_sagitta':.02,'maximum_angle_degrees':8},'flip_winding':rev['oriented_normal']<0,'recipe':a['recipe']}
 payload=json.dumps(r,separators=(',',':')).encode();z=gzip.compress(payload,9,mtime=0)
 L['additional_shared_recipes'].append({'id':label,'triangles':len(a['faces']),'recipe_bytes':len(z),'area':rev['area'],'reverse':rev})
 selected.append({'id':a['id'],'incremental_area_mm2':inc,'gross_area_mm2':gross,'compressed_bytes':len(z),'recipe':r, 'position':a['position'],'faces':a['faces']})
 print('selected',a['id'],'region',reg,'new area',round(inc,4),'gross',round(gross,4),'triangles',len(a['faces']),flush=True)
os.makedirs(outputdir,exist_ok=True)
json.dump(selected,open(os.path.join(outputdir,'selected-strips.json'),'w'),separators=(',',':'))
json.dump([{'id':a['id'],**a['recipe']} for a in selected],open(os.path.join(outputdir,'selected-recipes.json'),'w'),separators=(',',':'))
json.dump(L,open(out,'w'),separators=(',',':'));json.dump(M,open(out.replace('-ledger.json','-face-coverage.json'),'w'),separators=(',',':'))
print('added',extra,'selected',len(selected),'triangles',sum(len(a['faces']) for a in selected),'total coverage',sum(r['solved_area_pct'] for r in L['rows']),flush=True)
