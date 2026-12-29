"""Publish only aggregate metrics from the owner's private benchmark rows."""
import json,sys,statistics as st,collections
rows=[json.loads(x) for x in open(sys.argv[1])]
assert len(rows)==len({x['case'] for x in rows})==106
def pairs(which):
    result=[]
    for r in rows:
        q=r.get(which)
        m={c['Name']:c for c in r.get('comparison',[])}
        if 'desh.stl' in m and f'auto-{q}.obj' in m: result.append((r,m['desh.stl'],m[f'auto-{q}.obj']))
    return result
def bad_topo(r):
    return (r['Output']['NonManifold']>0 or r['Output']['Degenerate']>0 or r['Output']['DuplicateFaces']>0 or r['Pinches']>0 or r['Winding']>0 or r['Crossings']>0 or r['OutputBadBoundary']>0 or r['OutputLoops']!=1 or r['Output']['Components']!=1)
def group(p):
    o={'paired':len(p)}
    for k in ['Forward','Reverse','HighCurvature','Local','Bounds']:
        d=[x[1][k] for x in p];a=[x[2][k] for x in p]
        o[k]={'auto_mean':st.mean(a),'desh_mean':st.mean(d),'auto_median':st.median(a),'desh_median':st.median(d),'desh_better_count':sum(x<y for x,y in zip(d,a))}
    for name,j in [('desh',1),('auto',2)]:
        v=[x[j] for x in p]
        o[name]={'mean_triangles':st.mean(x['Output']['Triangles'] for x in v),'local_bounds_pass':sum(x['Local']<=.5 and x['Bounds']<=.5 for x in v),'numeric_pass':sum(all(x[k]<=.5 for k in ['Forward','Reverse','HighCurvature','Local','Bounds']) for x in v),'raw_reference_geometry_pass':sum(x['GeometryPass'] for x in v),'invalid_output_topology':sum(bad_topo(x) for x in v)}
    o['desh_native_strict']=sum(x[0].get('desh_report',{}).get('Accepted',False) for x in p)
    o['mean_input_triangles']=st.mean(x[0]['source_triangles'] for x in p)
    return o
p=pairs('auto_selected_q')
result={'attempted':len(rows),'failures':{k:sum(bool(r.get(k)) for r in rows) for k in ['crop_failure','pipeline_failure','desh_failure']},'desh_native':{k:sum(r.get('desh_report',{}).get(k,False) for r in rows) for k in ['GeometryPassed','TargetMet','Reduced','Accepted','SourceFree']},'desh_exact_replay':sum(r.get('desh_exact_replay',False) for r in rows),'auto_candidates':sum(len(r.get('auto_candidates',[])) for r in rows),'auto_successful_candidates':sum(c.get('code')==0 and c.get('triangles',0)>0 for r in rows for c in r.get('auto_candidates',[])),'full_pairs':group(p),'within_175_triangles':group([x for x in p if abs(x[1]['Output']['Triangles']-x[2]['Output']['Triangles'])<=175]),'auto_under_cap_pairs':group(pairs('auto_under_q'))}
result['desh_geometry_only']=sum(r['desh_report']['GeometryPassed'] and not r['desh_report']['TargetMet'] for r in rows)
result['desh_median_budget_overshoot']=st.median(r['desh_report']['Output']['Triangles']-3500 for r in rows if not r['desh_report']['TargetMet'])
result['desh_max_triangles']=max(r['desh_report']['Output']['Triangles'] for r in rows)
result['desh_dimensions_pass']=sum(r['desh_report']['Dimensions']['Passed'] for r in rows)
result['timing_wall_seconds_medians']={'desh_pack':st.median(x[0]['desh_wall_s'] for x in p),'auto_selected':st.median(next(c['seconds'] for c in x[0]['auto_candidates'] if c['q']==x[0]['auto_selected_q']) for x in p),'auto_all_count_calibration':st.median(sum(c['seconds'] for c in r['auto_candidates']) for r in rows)}
print(json.dumps(result,indent=2))
