"""Top-quartile matched local proposal audit, excluding rejected moves from continuous means."""
import json,pathlib,statistics
p=pathlib.Path('results')
run=[json.loads(line) for line in (p/'local.jsonl').read_text().splitlines()]
assert len(run)==32 and len({r["ID"] for r in run})==32
assert all(r["QEM"]["Requested"]==r["Learned"]["Requested"] for r in run)
summary={k:sum(r[k] for r in run) for k in ['Seen','Sampled','Rounds']}
for method in ['QEM','Learned']:
    vals=[r[method] for r in run]
    raw={k:sum(y[k] for y in vals) for k in vals[0]}
    summary[method]={k:v if k in ('Requested','Illegal','Legal') else v/raw['Legal'] for k,v in raw.items()}
    summary[method]['rejectRate']=raw['Illegal']/raw['Requested']
    for key in ['F','R','Signed']:
        summary[method]['delta'+key]=summary[method]['After'+key]-summary[method]['Before'+key]
def outcome(r,m):
    x=r[m]
    return x['Increase']/x['Legal']
summary['improvedMeshes']=sum(outcome(r,'Learned')<outcome(r,'QEM') for r in run)
summary['worseMeshes']=sum(outcome(r,'Learned')>outcome(r,'QEM') for r in run)
summary['relativeChange']=summary['Learned']['Increase']/summary['QEM']['Increase']-1
(p/'local-metrics.json').write_text(json.dumps(summary,indent=2)+'\n')
print(json.dumps(summary,indent=2))
