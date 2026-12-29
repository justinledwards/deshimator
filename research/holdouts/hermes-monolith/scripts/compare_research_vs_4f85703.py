import json

BASE = '.'
a = json.load(open(f'{BASE}/evaluations/4f85703/summary.json'))
a = {(r['input'], r['goal']): r for r in a if r['variant'] == 'optin'}
b = json.load(open(f'{BASE}/evaluations/69fc1bb/summary.json'))
b = {(r['input'], r['goal']): r for r in b}

print('rows', len(a), len(b), 'keys equal', set(a) == set(b))
inputs = sorted({k[0] for k in a})
for g in ('g00277', 'g0003615'):
    print(f"\n===== {g} comparison (4f85703 -> 69fc1bb)")
    for inp in inputs:
        ra, rb = a[(inp, g)], b[(inp, g)]
        chg = []
        if ra.get('mode') != rb.get('mode'):
            chg.append(f"mode {ra.get('mode')}->{rb.get('mode')}")
        for k in ('geometry_passed', 'target_met', 'accepted', 'source_free'):
            if ra.get(k) != rb.get(k):
                chg.append(f"{k} {ra.get(k)}->{rb.get(k)}")
        if ra.get('output_triangles') != rb.get('output_triangles'):
            chg.append(f"tris {ra.get('output_triangles')}->{rb.get('output_triangles')}")
        da = (ra.get('dimensions') or {}).get('MaxError'); db = (rb.get('dimensions') or {}).get('MaxError')
        print(f"  {inp:28s} 4f: {ra.get('mode'):18s} g={ra.get('geometry_passed')} a={ra.get('accepted')} "
              f"t={ra.get('output_triangles')} d={da:.4f} | 69: {rb.get('mode'):18s} g={rb.get('geometry_passed')} "
              f"a={rb.get('accepted')} t={rb.get('output_triangles')} d={db:.4f} {'; '.join(chg) if chg else ''}")

print('\n== aggregate (opt-in)')
for name, data in (('4f85703', a), ('69fc1bb', b)):
    for g in ('g00277', 'g0003615'):
        rs = [v for (i, gg), v in data.items() if gg == g]
        print(f"  {name} {g}: geom={sum(1 for r in rs if r.get('geometry_passed'))}/20 "
              f"target={sum(1 for r in rs if r.get('target_met'))}/20 acc={sum(1 for r in rs if r.get('accepted'))}/20 "
              f"dims={sum(1 for r in rs if (r.get('dimensions') or {}).get('Passed'))}/20 "
              f"vol={sum(1 for r in rs if (r.get('volume') or {}).get('Passed'))}/{sum(1 for r in rs if (r.get('volume') or {}).get('Applicable'))} "
              f"wall_sum={sum(r.get('wall_s', 0) for r in rs):.1f}s "
              f"elapsed_ms_sum={sum(r.get('elapsed_ms') or 0 for r in rs):.0f}")
        modes = {}
        for r in rs:
            modes[r.get('mode')] = modes.get(r.get('mode'), 0) + 1
        print('     modes', modes)

print('\n== replay (69fc1bb)')
print('replay ok', sum(1 for r in b.values() if r.get('replay_ok')), '/', sum(1 for r in b.values() if 'replay_ok' in r))
print('\n== strict topology failures 69fc1bb')
for k, r in sorted(b.items()):
    if not r.get('strict_topology_pass'):
        print(' ', k, r['output_topology'], 'in', r['input_topology'], 'wind', r.get('output_winding_errors'), 'pinch', r.get('output_pinched_vertices'))
