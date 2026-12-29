import json, os, subprocess, time, collections

BASE = os.environ.get('DESHIMATOR_QA_ROOT', '.')
BIN = f'{BASE}/bin/propose-0817e22'
OUT = f'{BASE}/runs/classifier-0817e22'
os.makedirs(OUT, exist_ok=True)
ANALYTIC = ['plane', 'cylinder', 'cone', 'sphere', 'torus']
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


def six(fam):
    return fam if fam in ANALYTIC else 'other'


inputs = [(e['id'], os.path.join(BASE, e['file'])) for e in json.load(open(f'{BASE}/inputs/generated_manifest.json'))]
for e in json.load(open(f'{BASE}/baseline_fac8ba2/manifest.json'))['models']:
    inputs.append((e['name'], os.path.join(BASE, 'inputs', 'cc0', e['name'] + '.stl')))

rows = []
all_patches = []
for rid, path in inputs:
    t0 = time.perf_counter()
    r = subprocess.run([BIN, '-in', path], capture_output=True, text=True, timeout=600)
    dt = time.perf_counter() - t0
    d = json.load(open('/dev/stdin')) if False else json.loads(r.stdout)
    order = d['normalizedRMSOrder']
    patches = d['patches']
    tally = collections.Counter()
    model6 = collections.Counter()
    rms6 = collections.Counter()
    agree = 0
    prio = 0
    prio_analytic = 0
    fitmatch = []  # model top1 vs fittedSurface for analytic fitted surfaces
    for p in patches:
        ranked = [e for e in p['ranked'] if e['votes'] > 0]
        top = ranked[0]['family'] if ranked else 'none'
        tally[top] += 1
        x = dict(zip(order, p['normalizedRMS']))
        m6 = six(top)
        r6 = tuned(x)
        s6 = sharedcut(x)
        model6[m6] += 1
        rms6[r6] += 1
        if m6 == r6:
            agree += 1
        if p.get('prioritize'):
            prio += 1
            if p.get('fittedSurface') in ANALYTIC:
                prio_analytic += 1
        fs = p.get('fittedSurface')
        if fs in ANALYTIC:
            fitmatch.append(top == fs)
        all_patches.append(dict(model=rid, top=top, model6=m6, rms6=r6, shared6=s6, prio=p.get('prioritize'),
                                tris=p['triangles'], fitted=fs, votes=ranked[0]['votes'] if ranked else 0))
    rows.append(dict(input=rid, seconds=round(dt, 3), patches=len(patches), tris=sum(p['triangles'] for p in patches),
                     top=tally.most_common(12), model6=dict(model6), rms6=dict(rms6), agree6=agree,
                     priority=prio, priority_fitted_analytic=prio_analytic,
                     fitmatch=[sum(fitmatch), len(fitmatch)]))
    print(f"{rid:28s} {dt*1000:7.1f} ms patches={len(patches):4d} tris={rows[-1]['tris']:6d} "
          f"model6={dict(model6)} agree6={agree}/{len(patches)} prio={prio}")

json.dump(dict(rows=rows, patches=all_patches), open(f'{OUT}/holdout_proposals.json', 'w'), indent=1)

# aggregate
tot = len(all_patches)
print('\nTOTAL patches', tot, 'total seconds', round(sum(r['seconds'] for r in rows), 2))
print('top families:', collections.Counter(p['top'] for p in all_patches).most_common(12))
print('model6:', collections.Counter(p['model6'] for p in all_patches))
print('rms6(tuned):', collections.Counter(p['rms6'] for p in all_patches))
print('shared-cutoff6:', collections.Counter(p['shared6'] for p in all_patches))
print('agree6 model vs tuned:', sum(1 for p in all_patches if p['model6'] == p['rms6']), '/', tot)
print('priority total', sum(1 for p in all_patches if p['prio']),
      'of which fitted analytic', sum(1 for p in all_patches if p['prio'] and p['fitted'] in ANALYTIC))
fm = [r for r in rows if r['fitmatch'][1] > 0]
print('model top1 == fittedSurface where fitted analytic:', sum(r['fitmatch'][0] for r in fm), '/', sum(r['fitmatch'][1] for r in fm))
print('per-patch models: mean patches', round(tot / len(rows), 1), 'median ms', sorted(r['seconds'] for r in rows)[len(rows)//2]*1000)
