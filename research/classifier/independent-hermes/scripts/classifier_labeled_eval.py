import json, os, subprocess, collections

BASE = os.environ.get('DESHIMATOR_QA_ROOT', '.')
BIN = f'{BASE}/bin/propose-0817e22'
LAB = f'{BASE}/runs/classifier-0817e22/labeled'
ANALYTIC = ['plane', 'cylinder', 'cone', 'sphere', 'torus']
OTHER_LABELS = ['ambiguous', 'freeform', 'rolling_fillet', 'ruled', 'loft']
LIMITS = {'plane': 0.0007, 'cylinder': 0.0015, 'cone': 0.005, 'sphere': 0.002, 'torus': 0.002}
TIE_ORDER = ['plane', 'sphere', 'cylinder', 'cone', 'torus']


def residual_first(x, tol):
    best = min(x.values())
    if best > tol:
        return 'freeform'
    for fam in TIE_ORDER:
        if x[fam] <= best * 1.12 + 1e-8 and x[fam] <= tol:
            return fam
    return 'freeform'


def tuned(x):
    z = residual_first(x, 0.99)
    if z == 'freeform' or x[z] > LIMITS[z]:
        return 'other'
    return z


def sharedcut(x):
    z = residual_first(x, 0.002)
    return 'other' if z == 'freeform' else z


meta = json.load(open(f'{LAB}/meta.json'))
rows = []
for m in meta:
    r = subprocess.run([BIN, '-in', f"{LAB}/{m['file']}"], capture_output=True, text=True, timeout=120)
    d = json.loads(r.stdout)
    p = d['patches'][0]
    order = d['normalizedRMSOrder']
    ranked = [e for e in p['ranked'] if e['votes'] > 0]
    top = ranked[0]['family'] if ranked else 'none'
    top3 = [e['family'] for e in ranked[:3]]
    x = dict(zip(order, p['normalizedRMS']))
    truth = m['truth']
    m6 = top if top in ANALYTIC else 'other'
    r6 = tuned(x)
    s6 = sharedcut(x)
    t3ok = (truth in top3) if truth != 'other' else any(f in OTHER_LABELS for f in top3)
    rows.append(dict(file=m['file'], truth=truth, tris=m['sizes'][0], top=top, model6=m6, rms6=r6, shared6=s6,
                     prio=bool(p['prioritize']), share=ranked[0].get('share') if ranked else 0,
                     votes=ranked[0]['votes'] if ranked else 0, top3=top3, top3ok=t3ok,
                     rms=p['normalizedRMS'], rms_order=order))
json.dump(rows, open(f'{BASE}/runs/classifier-0817e22/labeled/results.json', 'w'), indent=1)

n = len(rows)
truths = [r['truth'] for r in rows]
print('patches', n, collections.Counter(truths))
for name in ('model6', 'rms6', 'shared6'):
    ok = sum(1 for r in rows if r[name] == r['truth'])
    print(f"{name:8s} 6-class acc {ok}/{n} = {ok/n:.3f}")
print('top3 (model):', sum(1 for r in rows if r['top3ok']), '/', n)
print('priority:', sum(1 for r in rows if r['prio']), 'precision:',
      sum(1 for r in rows if r['prio'] and r['model6'] == r['truth']), '/', sum(1 for r in rows if r['prio']))

print('\nper-class model6/tuned6 recall:')
for cls in ANALYTIC + ['other']:
    rs = [r for r in rows if r['truth'] == cls]
    print(f"  {cls:8s} n={len(rs):2d} model={sum(1 for r in rs if r['model6']==cls)} tuned={sum(1 for r in rs if r['rms6']==cls)} "
          f"model_top1counts={dict(collections.Counter(r['top'] for r in rs))}")

print('\nother split (mixed-region detection):')
for sub in ('crease', 'rim', 'freeform'):
    rs = [r for r in rows if r['file'].startswith(sub)]
    print(f"  {sub:8s} n={len(rs)} model_other={sum(1 for r in rs if r['model6']=='other')} "
          f"tuned_other={sum(1 for r in rs if r['rms6']=='other')} shared_other={sum(1 for r in rs if r['shared6']=='other')} "
          f"top1={dict(collections.Counter(r['top'] for r in rs))}")

print('\ndisagreements model6 vs tuned6:')
dis = [r for r in rows if r['model6'] != r['rms6']]
mw = sum(1 for r in dis if r['model6'] == r['truth'])
tw = sum(1 for r in dis if r['rms6'] == r['truth'])
print('  n', len(dis), 'model correct', mw, 'tuned correct', tw)
for r in dis:
    print(f"  {r['file']:22s} truth={r['truth']:8s} model={r['model6']:8s} tuned={r['rms6']:8s} top={r['top']} votes={r['votes']} share={r['share']}")

print('\nmisclassified by model:')
for r in rows:
    if r['model6'] != r['truth']:
        print(f"  {r['file']:22s} truth={r['truth']:8s} model={r['model6']:8s} top={r['top']} votes={r['votes']} tris={r['tris']}")

# confidence calibration
print('\ncalibration by top vote count:')
for lo, hi in ((6, 12), (12, 18), (18, 24), (24, 25)):
    rs = [r for r in rows if lo <= r['votes'] < hi]
    if rs:
        print(f"  votes {lo}-{hi-1}: n={len(rs)} acc={sum(1 for r in rs if r['model6']==r['truth'])}/{len(rs)}")
