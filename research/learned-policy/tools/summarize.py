"""Summarize measured 36ebe97 outcomes. Never trains or runs the policy."""
import collections, csv, json, math, pathlib, statistics, sys
root=pathlib.Path('results')
def read(label):
    return [json.loads(x) for x in (root/(label+'.jsonl')).read_text().splitlines()]
def pct(a):return sum(a)
def mean(a):return statistics.mean(a) if a else None
def median(a):return statistics.median(a) if a else None
def strict(y):
    return bool(y and y["Safe"] and y["Accepted"] and y["TargetMet"] and y["Reduced"] and y["Exact"])
def worst(y):
    return max(y[k] for k in ('Local','F','R','High','Vol','Bounds'))
def fmt(x,n=3):
    return '—' if x is None else str(round(x,n))
def csvfile(path, data):
    if data:
        with (root/path).open('w') as f:
            w=csv.DictWriter(f,fieldnames=list(data[0]));w.writeheader();w.writerows(data)
def summarize(label):
    rows=read(label)
    result={}
    variants=['ranking']
    if label in ['test','external']:variants+=['capped']
    assert len(rows)==dict(train=40,validation=12,test=32,external=40)[label]
    assert len(set(r["ID"] for r in rows))==len(rows)
    allout=[o for r in rows for o in r["Outcomes"]]
    failed=[(r["ID"],o["Action"],o["Error"]) for r in rows for o in r["Outcomes"] if not o["Exact"]]
    result.update(rows=len(rows),trials=len(allout),exact=sum(x["Exact"] for x in allout),errors=failed)
    lines=['# '+label.title()+' outcomes','',f'{len(rows)} cases, {len(allout)} measured attempts, {result["exact"]} exact DSH replays.','','Each error is in multiples of the declared surface tolerance. F and R are area P95, H is high-curvature P95, and L is worst local P95. B is maximum bounds or span error. V is volume-equivalent displacement for applicable cases only. The peak is the largest of these ratios on a case. Times sum the selected builds, diagnostics and replays. The oracle has hindsight access to all tested actions.','']
    for name in variants:
        scored=read(label+'-'+name)
        assert [r["ID"] for r in rows]==[a["ID"] for a in scored]
        table={}
        pairs={}
        keys=['stock3','probe','rule','source','unsigned','learned','oracle','fixed-edge','fixed-move','fixed-joint','fixed-fine','fixed-guides','fixed-budget']
        if label!='external' and name=='ranking': keys+=['qem','direct-probe','direct-edge','direct-move','direct-joint','direct-fine','direct-guides','direct-budget']
        lines+=['## '+('Equal candidate slots' if name=='ranking' else 'Retrospective elapsed-time limit'),'','| Policy | Strict | Geometry | Topology | Budget | Bounds | V pass / applicable | Replay | Late | Mean F | Mean R | Mean H | Mean L | Mean B | Mean V | Median peak | Wall s |','|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|']
        for k in keys:
            if k not in scored[0]['Runs']:continue
            queries=[z["Runs"][k] for z in scored]
            vals=[r["Outcomes"][q['Kept']] if q["Kept"]>=0 else None for r,q in zip(rows,queries)]
            pairs[k]=vals
            ok=[v for v in vals if v and v["Output"]>0]
            agg={key:sum(v[key] for v in ok) for key in ['Geometry','Accepted','Safe','Reduced','TargetMet','TopologyOK','Exact','DimensionsPassed','VolumeApplicable','VolumePassed','Seen','Checked','Collapsed','Output','Controls','Recipe']}
            agg.update(strict=sum(strict(v) for v in vals),n=len(vals),measured=len(ok),late=sum(q['Late'] for q in queries),wallSeconds=sum(q['WallMS'] for q in queries)/1000,attempts=sum(q['Attempts'] for q in queries),medianMS=median([q['WallMS'] for q in queries]),actions=dict(collections.Counter(q['Action'] for q in queries)),returned=dict(collections.Counter(q['Kept'] for q in queries)),medianPeak=median([worst(v) for v in ok]),meanPeak=mean([worst(v) for v in ok]))
            agg['mean']={key:mean([v[key] for v in ok if v['VolumeApplicable'] or key not in ('Vol','VolPct')]) for key in ['F','R','High','Local','Bounds','Vol','VolPct','MaxF','MaxR','SignMean','Sign05','Sign95','Controls','Recipe','BuildMS','ReplayMS','DiagnosticsMS']}
            agg['byGoal']={}
            for goal in sorted(set(r['Context']['Relative'] for r in rows)):
                part=[v for v,r in zip(vals,rows) if r['Context']['Relative']==goal]
                agg['byGoal'][goal]=dict(n=len(part),strict=sum(strict(v) for v in part),geometry=sum(bool(v and v['Geometry']) for v in part))
            table[k]=agg
            entry=[k,agg['strict'],agg['Geometry'],agg['TopologyOK'],agg['TargetMet'],agg['DimensionsPassed'],str(agg['VolumePassed'])+'/'+str(agg['VolumeApplicable']),agg['Exact'],agg['late']]+[fmt(agg['mean'][t]) for t in ['F','R','High','Local','Bounds','Vol']]+[fmt(agg['medianPeak']),fmt(agg['wallSeconds'])]
            lines+=['| '+' | '.join(map(str,entry))+' |']
        result[name]=table
        lines+=['','All rows count late or missing outputs as failures. Error averages use available measurements only. A direct row is a single specified build. A fixed row uses that retry behind the common initial build. The stock three-attempt reference has a separate search budget.','']
        contrasts={}
        def compare(a,b):
            if a not in pairs or b not in pairs:return
            wins=[];losses=[];peak=[];valid=[]
            for r,x,y in zip(rows,pairs[a],pairs[b]):
                if strict(x) and not strict(y):wins.append(r['ID'])
                if strict(y) and not strict(x):losses.append(r['ID'])
                if x and y and x['Output'] and y['Output']:
                    peak.append(worst(x)-worst(y))
                    if strict(x) and strict(y):valid.append(worst(x)-worst(y))
            contrasts[a+' vs '+b]=dict(wins=wins,losses=losses,peakBetter=sum(v<-1e-10 for v in peak),peakWorse=sum(v>1e-10 for v in peak),peakMeanChange=mean(peak),bothStrict=len(valid),bothStrictPeakMeanChange=mean(valid))
        for b in ('rule','stock3','probe','source','unsigned','fixed-fine','fixed-guides','oracle'):compare('learned',b)
        compare('direct-edge','qem');compare('direct-joint','direct-move');compare('direct-move','qem')
        result[name+'Pairs']=contrasts
        if name=='ranking':
            cases=[]
            for i,(r,z) in enumerate(zip(rows,scored)):
                c=dict(case=r['ID'],target=r['Context']['Target'],relative=r['Context']['Relative'],proposal=z['Runs']['learned']['Action'],selected=z['Runs']['learned']['Kept'])
                for k in ['stock3','probe','rule','source','unsigned','learned','oracle','qem','direct-edge','direct-move','direct-joint']:
                    if k not in pairs:continue
                    v=pairs[k][i]
                    c[k]='strict' if strict(v) else 'geometry' if v and v['Geometry'] else 'failed'
                    c[k+'_peak']=fmt(worst(v),6) if v and v['Output'] else None
                    c[k+'_triangles']=v['Output'] if v else None
                cases.append(c)
            csvfile(label+'-cases.csv',cases)
    (root/(label+'-metrics.json')).write_text(json.dumps(result,indent=2)+'\n')
    (root/(label+'.md')).write_text('\n'.join(lines)+'\n')
    print(label,result['trials'],result['exact'])
    for k in ['stock3','probe','rule','learned','oracle','qem','direct-edge','direct-move','direct-joint']:
        v=result['ranking'].get(k)
        if v:print(k,v['strict'],v['Geometry'],fmt(v['medianPeak']),fmt(v['wallSeconds']))
for label in sys.argv[1:]:
    summarize(label)
