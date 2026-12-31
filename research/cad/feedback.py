#!/usr/bin/env python3
"""Bounded replay/measure/rollback pilot. No automatic recipe substitution."""
import argparse,json,sys,subprocess,shutil
from pathlib import Path

def read(path):return json.loads(path.read_text())

def trial(root,recipe,src,regions,goal,clearance,key):
    d=root/key
    d.mkdir()
    g=dict(recipe,clearance=clearance)
    r=d/'controls.json'
    r.write_text(json.dumps(g,indent=2))
    cli=[sys.executable,str(Path(__file__).with_name('cad.py'))]
    commands=[['guided',d/'replay','--recipe',r],
              ['audit',src,d/'replay/model.stl',d/'check','--goal',str(goal)]]
    if regions:commands[1].extend(['--regions',regions])
    row=dict(path=key,clearance=clearance,accepted=False)
    for args in commands:
        with (d/(args[0]+'.log')).open('wb') as log:
            proc=subprocess.run(cli+args,stdout=log,stderr=log,timeout=390)
        if proc.returncode:
            return dict(row,reason='replay or export QA failed at '+str(args[0]))
    audit=read(d/'check/topology.json')
    a=read(d/'check/area.json')
    topo=audit['outputSelf']['topology']
    comp=audit['comparison']
    mid=read(d/'replay/run.json')
    sides=[a[k]for k in ('forward','reverse')]
    # The raw reference is defective. Its signed volume is diagnostic.
    valid=(audit['outputSelf']['selfValid'] and topo['components']==1 and
           mid['stepReadback']==dict(valid=True,solids=1) and
           comp['axisPass'] and comp['volume']['equivalentDisplacementWithinGoal']
           and all(s['p95']<=goal/10 and s['coverage']>=.999 for s in sides))
    return dict(row,topology=topo['eulerTotal'],valid=valid,forward=sides[0],reverse=sides[1],
                peaks=a['clusters'][:4],outside=sum(s['area']*(1-s['coverage'])for s in sides),
                objective=sum(s['p95']+.4*s['p99'] for s in sides),sha=mid['stlSHA256'])

def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('source',type=Path)
    p.add_argument('out',type=Path)
    p.add_argument('--regions',type=Path)
    p.add_argument('--goal',type=float,default=.1)
    a=p.parse_args()
    a.out.mkdir(parents=True)
    r=read(Path(__file__).resolve().parent.parent/'rail-network/native-construction-recipe.json')
    rows=[];best=None
    # The support plane can absorb a coincident cavity floor in a Boolean.
    # If the ranked signed residual overlaps its footprint, try separating
    # the two by one kernel fitting tolerance. No movement of unrelated faces.
    def save():
        (a.out/'trials.json').write_text(json.dumps(dict(selected=best and best['path'],trials=rows),indent=2))
    for c,k in [(0.,'coincident'),(5e-6,'separated')]:
        if c and rows and rows[-1].get('peaks'):
            floor=next(f['parameters']['BaseCorners'] for f in r['features'].values() if f['kind']=='stepped_cavity')
            def nearby(q):
                return all(q['lo'][i]<max(t[i] for t in floor)+a.goal and q['hi'][i]>min(t[i] for t in floor)-a.goal for i in range(3))
            if not any(map(nearby,rows[-1]['peaks'])):break
        x=trial(a.out,r,a.source,a.regions,a.goal,c,k)
        rows.append(x)
        if x.get('valid') and (not best or x['topology']==best['topology'] and
            x['objective']<best['objective'] and x['outside']<=best['outside'] and
            all(x[t]['p95']<=best[t]['p95'] and x[t]['p99']<=best[t]['p99'] and
                x[t]['coverage']>=best[t]['coverage'] for t in ['forward','reverse'])):
            x.update(accepted=True);best=x
        else:x.setdefault('reason','rejected by joint geometry, tail or topology gate')
        save()
        print(k,x.get('objective'),x['accepted'],flush=True)
    if not best:raise SystemExit('No acceptable candidate. See trials.json.')
    for name in ['recipe.json','model.stl','support.step']:
        shutil.copyfile(a.out/best['path']/'replay'/name,a.out/name)
if __name__=='__main__':main()
