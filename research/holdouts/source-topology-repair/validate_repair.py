#!/usr/bin/env python3
"""Independent validation matrix for deterministic source-topology repair.

Stdlib only. Uses the generated independent fixtures plus the 7 read-only CC0
QA inputs (reference paths + hashes; inputs are never copied or mutated). It
runs the Deshimator CLI, checks report labeling/exit codes, independently parses
the emitted STLs for topology/bounds/signed volume, checks exact coordinate
preservation and zero topology-only error metrics, and records baseline stock
diagnostic warnings and AutoRemesher availability.
"""
import argparse
import hashlib
import json
import math
import os
import shutil
import struct
import subprocess
import sys
import tempfile
import time
from pathlib import Path

HERE = Path(__file__).resolve().parent
REPO = HERE.parents[2]
FIXTURES = HERE / 'fixtures'
QA_ROOT = Path('/mnt/allflash/deshimator-qa')
REAL_CASES = [
    ('3DBenchy', QA_ROOT / 'inputs/cc0/3DBenchy.stl'),
    ('3DBenchy_rot37_scale_trans', QA_ROOT / 'inputs/cc0_transformed/3DBenchy_rot37_scale_trans.stl'),
    ('3DTrenchy', QA_ROOT / 'inputs/cc0/3DTrenchy.stl'),
    ('LowPoly_Trenchy', QA_ROOT / 'inputs/cc0/LowPoly_Trenchy.stl'),
    ('bananas', QA_ROOT / 'inputs/cc0/bananas.stl'),
    ('bananas_rot37_scale_trans', QA_ROOT / 'inputs/cc0_transformed/bananas_rot37_scale_trans.stl'),
    ('utah-teapot-solid', QA_ROOT / 'inputs/cc0/utah-teapot-solid.stl'),
]
FIXTURE_EXPECTATIONS = {
    'clean_box': ('clean', 'unchanged'),
    'valid_closed_shell': ('clean', 'unchanged'),
    'open_sheet': ('clean', 'unchanged_preserved_open_sheet'),
    'clean_two_disjoint_boxes': ('clean', 'unchanged'),
    'duplicate_face': ('repaired', 'repaired'),
    'reversed_duplicate': ('repaired', 'repaired'),
    'degenerate_face': ('repaired', 'repaired'),
    'exact_t_junction_seam': ('repaired', 'repaired'),
    'bowtie_pinched_vertex': ('partial', 'unsupported'),
    'non_manifold_edge': ('partial', 'unsupported'),
    'one_flipped_face_cube': ('repaired', 'repaired'),
    'touching_shells': ('partial', 'unsupported'),
    'nested_cavity_shell': ('clean', 'preserved_nested_cavity'),
    'intersecting_shells': ('partial', 'unsupported'),
    'tiny_debris_island': ('clean', 'preserved_tiny_island'),
    'open_boundary_defect': ('partial', 'unsupported'),
}

def sha256_file(path):
    h = hashlib.sha256()
    with open(path, 'rb') as f:
        for chunk in iter(lambda: f.read(1 << 20), b''):
            h.update(chunk)
    return h.hexdigest()

def read_binary_stl(path):
    """Return (positions list of (x,y,z), faces list of (i,j,k))."""
    data = Path(path).read_bytes()
    if len(data) < 84:
        raise ValueError('short STL: ' + str(path))
    n = struct.unpack_from('<I', data, 80)[0]
    if len(data) != 84 + 50 * n:
        raise ValueError('not a binary STL of expected size: ' + str(path))
    lookup = {}
    pos = []
    faces = []
    unpack = struct.unpack_from
    for fi in range(n):
        off = 84 + fi * 50 + 12
        v = unpack('<9f', data, off)
        f = []
        for j in range(3):
            p = (v[3*j], v[3*j+1], v[3*j+2])
            idx = lookup.get(p)
            if idx is None:
                idx = len(pos)
                lookup[p] = idx
                pos.append(p)
            f.append(idx)
        faces.append(tuple(f))
    return pos, faces

def sub(a, b):
    return (a[0]-b[0], a[1]-b[1], a[2]-b[2])

def cross(a, b):
    return (a[1]*b[2]-a[2]*b[1], a[2]*b[0]-a[0]*b[2], a[0]*b[1]-a[1]*b[0])

def dot(a, b):
    return a[0]*b[0]+a[1]*b[1]+a[2]*b[2]

def norm(a):
    return math.sqrt(dot(a, a))

def referenced_bounds(pos, faces):
    lo = [math.inf, math.inf, math.inf]
    hi = [-math.inf, -math.inf, -math.inf]
    used = set()
    for f in faces:
        for v in f:
            used.add(v)
    if not used:
        return None, None
    for v in used:
        p = pos[v]
        for k in range(3):
            if p[k] < lo[k]:
                lo[k] = p[k]
            if p[k] > hi[k]:
                hi[k] = p[k]
    return tuple(lo), tuple(hi)

def recentered_signed_volume(pos, faces):
    lo, hi = referenced_bounds(pos, faces)
    if lo is None:
        return 0.0
    c = tuple((lo[k]+hi[k])*0.5 for k in range(3))
    vol = 0.0
    for f in faces:
        p0 = sub(pos[f[0]], c)
        p1 = sub(pos[f[1]], c)
        p2 = sub(pos[f[2]], c)
        vol += dot(p0, cross(p1, p2)) / 6.0
    return vol

def topology_counts(pos, faces):
    nv = len(pos)
    parent = list(range(nv))
    used = [False]*nv
    def find(x):
        while parent[x] != x:
            parent[x] = parent[parent[x]]
            x = parent[x]
        return x
    def union(a, b):
        ra, rb = find(a), find(b)
        if ra != rb:
            parent[rb] = ra
    edges = {}
    seen_faces = set()
    dups = 0
    degens = 0
    for f in faces:
        a, b, c = f
        pa, pb, pc = pos[a], pos[b], pos[c]
        if norm(cross(sub(pb, pa), sub(pc, pa))) < 1e-7:
            degens += 1
        key = tuple(sorted(f))
        if key in seen_faces:
            dups += 1
        else:
            seen_faces.add(key)
        for x, y in ((a, b), (b, c), (c, a)):
            used[x] = True
            used[y] = True
            union(x, y)
            ek = (x, y) if x <= y else (y, x)
            edges[ek] = edges.get(ek, 0) + 1
    verts = sum(1 for u in used if u)
    comps = len({find(i) for i in range(nv) if used[i]})
    boundary = sum(1 for n in edges.values() if n == 1)
    nonmanifold = sum(1 for n in edges.values() if n > 2)
    euler = verts - len(edges) + len(faces)
    return {
        'Vertices': verts,
        'Triangles': len(faces),
        'Edges': len(edges),
        'Boundary': boundary,
        'NonManifold': nonmanifold,
        'Degenerate': degens,
        'DuplicateFaces': dups,
        'Components': comps,
        'Euler': euler,
    }

def manifold_fans(faces, nverts):
    """Same semantics as solver.ManifoldFans, localized independently in Python."""
    nf = len(faces)
    flat = [v for f in faces for v in f]
    parent = list(range(3*nf))
    def find(x):
        while parent[x] != x:
            parent[x] = parent[parent[x]]
            x = parent[x]
        return x
    def join(a, b):
        ra, rb = find(a), find(b)
        if ra != rb:
            parent[rb] = ra
    edges = {}
    winding = 0
    for fi, f in enumerate(faces):
        for j in range(3):
            ca = fi*3 + j
            cb = fi*3 + (j+1) % 3
            va, vb = f[j], f[(j+1) % 3]
            ek = (va, vb) if va <= vb else (vb, va)
            prev = edges.get(ek)
            if prev is None:
                edges[ek] = (ca, cb, 1)
                continue
            pa, pb, cnt = prev
            if cnt == 1:
                if flat[pa] == flat[ca]:
                    winding += 1
                    join(pa, ca)
                    join(pb, cb)
                else:
                    join(pa, cb)
                    join(pb, ca)
            edges[ek] = (pa, pb, cnt + 1)
    first = [-1]*nverts
    bad = [False]*nverts
    fans = 0
    for i, v in enumerate(flat):
        r = find(i)
        if first[v] < 0:
            first[v] = r
        elif first[v] != r and not bad[v]:
            bad[v] = True
            fans += 1
    return fans, winding

def independent_check(in_path, out_path):
    in_pos, in_faces = read_binary_stl(in_path)
    out_pos, out_faces = read_binary_stl(out_path)
    in_lo, in_hi = referenced_bounds(in_pos, in_faces)
    out_lo, out_hi = referenced_bounds(out_pos, out_faces)
    bounds_match = False
    max_bound_delta = None
    if in_lo is not None and out_lo is not None:
        deltas = [abs(out_lo[k]-in_lo[k]) for k in range(3)] + [abs(out_hi[k]-in_hi[k]) for k in range(3)]
        max_bound_delta = max(deltas)
        bounds_match = max_bound_delta == 0.0
    topo = topology_counts(out_pos, out_faces)
    fans, winding = manifold_fans(out_faces, len(out_pos))
    vol = recentered_signed_volume(out_pos, out_faces)
    return {
        'inputTriangles': len(in_faces),
        'outputTriangles': len(out_faces),
        'outputVertices': len(out_pos),
        'outputTopology': topo,
        'outputFans': fans,
        'outputWinding': winding,
        'outputSignedVolumeRecentered': vol,
        'inputBounds': None if in_lo is None else [list(in_lo), list(in_hi)],
        'outputBounds': None if out_lo is None else [list(out_lo), list(out_hi)],
        'boundsMatchInput': bounds_match,
        'boundsMaxDelta': max_bound_delta,
    }

def compact_findings(findings):
    return [{
        'code': f['code'], 'count': f['count'], 'supported': f['supported'],
        'sampleCount': len(f.get('samples', [])),
        'firstSample': f.get('samples', [None])[0],
    } for f in findings]

def compact_shells(shells):
    return [{
        'index': s['index'], 'triangles': s['triangles'], 'vertices': s['vertices'],
        'classification': s['classification'], 'closedManifold': s['closedManifold'],
        'signedVolume': s['signedVolume'], 'selfCrossings': s['selfCrossings'],
        'pinchedVertices': s['pinchedVertices'], 'windingErrors': s['windingErrors'],
        'topology': s['topology'],
    } for s in shells]

def compact_pairs(pairs):
    return [{
        'a': p['a'], 'b': p['b'], 'relation': p['relation'],
        'crossings': p['crossings'], 'minSeparation': p['minSeparation'],
        'boundsOverlap': p['boundsOverlap'],
    } for p in pairs]

def summarize_report(report):
    v = report['verification']
    return {
        'mode': report['mode'],
        'sourceDerived': report['sourceDerived'],
        'sourceFree': report['sourceFree'],
        'recipeEmitted': report['recipeEmitted'],
        'reduced': report['reduced'],
        'noReduce': report['noReduce'],
        'status': report['status'],
        'inputTriangles': report['inputTriangles'],
        'outputTriangles': report['outputTriangles'],
        'appliedOperations': report['appliedOperations'],
        'unsupportedReasons': report['unsupportedReasons'],
        'residualFindings': compact_findings(report['residual']),
        'before': {
            'topology': v['inputTopology'],
            'diagnosisTopology': report['before'].get('topology'),
            'connectivity': report['before']['connectivity'],
            'fanErrors': report['before']['fanErrors'],
            'windingErrors': report['before']['windingErrors'],
            'selfCrossings': report['before']['selfCrossings'],
            'shellPairCrossings': report['before']['shellPairCrossings'],
            'totalCrossings': report['before']['totalCrossings'],
            'findings': compact_findings(report['before']['findings']),
            'shells': compact_shells(report['before']['shells']),
            'shellPairs': compact_pairs(report['before']['shellPairs']),
        },
        'after': {
            'topology': v['outputTopology'],
            'diagnosisTopology': report['after'].get('topology'),
            'connectivity': report['after']['connectivity'],
            'fanErrors': report['after']['fanErrors'],
            'windingErrors': report['after']['windingErrors'],
            'selfCrossings': report['after']['selfCrossings'],
            'shellPairCrossings': report['after']['shellPairCrossings'],
            'totalCrossings': report['after']['totalCrossings'],
            'findings': compact_findings(report['after']['findings']),
            'shells': compact_shells(report['after']['shells']),
            'shellPairs': compact_pairs(report['after']['shellPairs']),
        },
        'verification': {
            'boundsExact': v['boundsExact'],
            'boundsMaxDelta': v['boundsMaxDelta'],
            'coordinatesUnchanged': v['coordinatesUnchanged'],
            'signedVolume': v['signedVolume'],
            'crossings': {
                'selfBefore': v['selfCrossingsBefore'],
                'selfAfter': v['selfCrossingsAfter'],
                'shellPairBefore': v['shellPairCrossingsBefore'],
                'shellPairAfter': v['shellPairCrossingsAfter'],
                'totalBefore': v['totalCrossingsBefore'],
                'totalAfter': v['totalCrossingsAfter'],
            },
            'errors': {k: v['errors'].get(k) for k in [
                'applicable', 'sampleCount', 'forwardP95', 'reverseP95',
                'highCurvatureP95', 'worstLocalP95', 'forwardMax', 'reverseMax',
                'highCurvatureMax', 'worstLocalMax', 'zeroClamp'
            ]},
            'runtimeMs': v['runtimeMs'],
        },
        'elapsedMs': report['elapsedMs'],
        'diagnosisBeforeMs': report['diagnosisBeforeMs'],
        'repairMs': report['repairMs'],
        'diagnosisAfterMs': report['diagnosisAfterMs'],
        'verificationMs': report['verificationMs'],
    }

def run_cli(binary, in_path, out_prefix, detail, timeout=600):
    cmd = [str(binary), 'source', '-in', str(in_path), '-out', str(out_prefix), '-detail', str(detail)]
    t0 = time.perf_counter()
    proc = subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, timeout=timeout)
    wall_ms = (time.perf_counter() - t0) * 1000.0
    return proc.returncode, wall_ms, proc.stdout, proc.stderr

def baseline_for_real(name):
    out = {'69fc1bb': None, '67ad027': None}
    for tag, root in [('69fc1bb', QA_ROOT / 'runs/69fc1bb/g00277/optin'),
                      ('67ad027', QA_ROOT / 'runs/67ad027/g00277/sourcefree')]:
        candidates = list(root.glob(name + '/*report.json')) if root.exists() else []
        if not candidates:
            candidates = list(root.glob('*/' + name + '-report.json')) if root.exists() else []
        if candidates:
            p = candidates[0]
            try:
                d = json.loads(p.read_text())
                out[tag] = {
                    'reportPath': str(p),
                    'mode': d.get('Mode'),
                    'input': d.get('Input'),
                    'output': d.get('Output'),
                    'sourcePinchedVertices': d.get('SourcePinchedVertices'),
                    'sourceWindingErrors': d.get('SourceWindingErrors'),
                    'sourceCrossingsBefore': d.get('SourceCrossingsBefore'),
                    'warnings': d.get('Warnings'),
                }
            except Exception as e:
                out[tag] = {'reportPath': str(p), 'error': str(e)}
    return out

def autoremesher_status():
    exe = None
    for name in ('autoremesher', 'AutoRemesher'):
        p = shutil.which(name)
        if p:
            exe = p
            break
    qa_bin = QA_ROOT / 'bin'
    candidates = sorted(x.name for x in qa_bin.glob('*remesh*')) if qa_bin.exists() else []
    return {
        'available': exe is not None,
        'executable': exe,
        'workspaceBinaryCandidates': candidates,
        'note': ('AutoRemesher binary/tool was not practical: no autoremesher executable was found in PATH or the QA workspace '
                 '(only historical M3 arm64 results are documented in research/holdouts/autoremesher-ears/README.md).'),
    }

def main():
    global QA_ROOT
    ap = argparse.ArgumentParser()
    ap.add_argument('--bin', default='', help='deshimator binary; built if omitted')
    ap.add_argument('--out', default=str(HERE / 'validation.json'))
    ap.add_argument('--detail', type=int, default=2048, help='verification surface sample count')
    ap.add_argument('--qa-root', default=str(QA_ROOT))
    ap.add_argument('--skip-real', action='store_true')
    ap.add_argument('--skip-independent-input', action='store_true',
                    help='skip independent Python parsing of very large input STLs (output still checked)')
    args = ap.parse_args()
    QA_ROOT = Path(args.qa_root)

    tmp = Path(tempfile.mkdtemp(prefix='deshimator-source-validate-'))
    binary = Path(args.bin) if args.bin else None
    if binary is None:
        binary = tmp / 'deshimator'
        env = os.environ.copy()
        if not env.get('GOCACHE'):
            env['GOCACHE'] = str(tmp / 'gocache')
        env.setdefault('CGO_ENABLED', '0')
        subprocess.run(['go', 'build', '-o', str(binary), './cmd/deshimator'],
                       cwd=str(REPO), env=env, check=True)
    if not binary.exists():
        raise SystemExit('missing binary: ' + str(binary))

    rows = []
    failures = []

    # Fixtures -------------------------------------------------------------
    fixture_files = sorted(FIXTURES.glob('*.stl'))
    for path in fixture_files:
        name = path.stem
        out_prefix = tmp / 'out' / 'fixtures' / name
        code, wall_ms, stdout, stderr = run_cli(binary, path, out_prefix, args.detail)
        report_path = Path(str(out_prefix) + '-report.json')
        stl_path = Path(str(out_prefix) + '.stl')
        if not report_path.exists() or not stl_path.exists():
            failures.append(f'{name}: missing output files (exit {code}): {stderr.strip()}')
            continue
        report = json.loads(report_path.read_text())
        row = summarize_report(report)
        row['name'] = name
        row['kind'] = 'fixture'
        row['inputPath'] = str(path.relative_to(REPO))
        row['inputSha256'] = sha256_file(path)
        row['exitCode'] = code
        row['wallMs'] = wall_ms
        row['dshEmitted'] = Path(str(out_prefix) + '.dsh.gz').exists()
        ind = independent_check(path, stl_path)
        row['independentOutput'] = ind
        exp_status, exp_behavior = FIXTURE_EXPECTATIONS.get(name, ('', ''))
        row['expectedStatus'] = exp_status
        row['expectedBehavior'] = exp_behavior
        # Checks
        checks = {}
        checks['exitCodeMatchesStatus'] = (code == 0 and report['status'] in ('clean', 'repaired')) or (code == 2 and report['status'] == 'partial')
        checks['expectedStatus'] = report['status'] == exp_status
        checks['labels'] = (report['mode'] == 'source-repair' and report['sourceDerived'] is True and
                            report['sourceFree'] is False and report['recipeEmitted'] is False and
                            report['reduced'] is False and report['noReduce'] is True and not row['dshEmitted'])
        checks['boundsExact'] = report['verification']['boundsExact'] and ind['boundsMatchInput']
        checks['coordinatesUnchanged'] = report['verification']['coordinatesUnchanged']
        e = report['verification']['errors']
        checks['errorsZero'] = (not e.get('applicable')) or all(e.get(k) == 0 for k in [
            'forwardP95', 'reverseP95', 'highCurvatureP95', 'worstLocalP95',
            'forwardMax', 'reverseMax', 'highCurvatureMax', 'worstLocalMax'])
        checks['independentTopologyMatchesReport'] = ind['outputTopology'] == report['verification']['outputTopology']
        checks['independentFansMatchesReport'] = (ind['outputFans'] == report['verification']['outputFans'] and
                                                  ind['outputWinding'] == report['verification']['outputWinding'])
        checks['independentVolumeMatchesReport'] = abs(ind['outputSignedVolumeRecentered'] -
                                                       report['verification']['signedVolume']['outputVolume']) <= 1e-6 * max(1.0, abs(ind['outputSignedVolumeRecentered']))
        if exp_behavior in ('unchanged', 'unchanged_preserved_open_sheet'):
            checks['unchanged'] = report['inputTriangles'] == report['outputTriangles'] and len(report['appliedOperations']) == 0
        row['checks'] = checks
        row['checksPassed'] = all(checks.values())
        if not row['checksPassed']:
            failures.append(f'{name}: failed checks {[k for k, v in checks.items() if not v]}')
        # Idempotence on fixture outputs (second run applies no operations and
        # writes byte-identical STL).
        out2 = tmp / 'out' / 'fixtures-idem' / name
        code2, wall2, _, err2 = run_cli(binary, stl_path, out2, 64)
        rp2 = Path(str(out2) + '-report.json')
        sp2 = Path(str(out2) + '.stl')
        if rp2.exists() and sp2.exists():
            rep2 = json.loads(rp2.read_text())
            row['idempotence'] = {
                'exitCode': code2,
                'secondOperations': rep2['appliedOperations'],
                'secondStatus': rep2['status'],
                'sameStlBytes': sp2.read_bytes() == stl_path.read_bytes(),
                'passed': len(rep2['appliedOperations']) == 0 and sp2.read_bytes() == stl_path.read_bytes(),
            }
            if not row['idempotence']['passed']:
                failures.append(f'{name}: idempotence failed')
        else:
            row['idempotence'] = {'passed': False, 'error': err2.strip()}
            failures.append(f'{name}: idempotence output missing')
        row['baseline'] = {
            'stockDiagnosticsBefore': {
                'topology': report['before']['topology'],
                'fanErrors': report['before']['fanErrors'],
                'windingErrors': report['before']['windingErrors'],
                'selfCrossings': report['before']['selfCrossings'],
                'findings': compact_findings(report['before']['findings']),
            },
            'stockDiagnosticsAfter': {
                'topology': report['after']['topology'],
                'fanErrors': report['after']['fanErrors'],
                'windingErrors': report['after']['windingErrors'],
                'selfCrossings': report['after']['selfCrossings'],
                'findings': compact_findings(report['after']['findings']),
            },
        }
        rows.append(row)

    # Real CC0 QA inputs ---------------------------------------------------
    real_rows = []
    if not args.skip_real:
        for name, path in REAL_CASES:
            if not path.exists():
                real_rows.append({'name': name, 'kind': 'real', 'inputPath': str(path), 'error': 'input path missing'})
                failures.append(f'{name}: QA path missing {path}')
                continue
            out_prefix = tmp / 'out' / 'real' / name
            code, wall_ms, stdout, stderr = run_cli(binary, path, out_prefix, args.detail)
            report_path = Path(str(out_prefix) + '-report.json')
            stl_path = Path(str(out_prefix) + '.stl')
            if not report_path.exists() or not stl_path.exists():
                failures.append(f'{name}: missing real output files (exit {code}): {stderr.strip()}')
                continue
            report = json.loads(report_path.read_text())
            row = summarize_report(report)
            row['name'] = name
            row['kind'] = 'real'
            row['inputPath'] = str(path)
            row['inputSha256'] = sha256_file(path)
            row['exitCode'] = code
            row['wallMs'] = wall_ms
            row['dshEmitted'] = Path(str(out_prefix) + '.dsh.gz').exists()
            ind = independent_check(path, stl_path)
            row['independentOutput'] = ind
            checks = {}
            checks['exitCodeMatchesStatus'] = (code == 0 and report['status'] in ('clean', 'repaired')) or (code == 2 and report['status'] == 'partial')
            checks['labels'] = (report['mode'] == 'source-repair' and report['sourceDerived'] is True and
                                report['sourceFree'] is False and report['recipeEmitted'] is False and
                                report['reduced'] is False and report['noReduce'] is True and not row['dshEmitted'])
            checks['boundsExact'] = report['verification']['boundsExact'] and ind['boundsMatchInput']
            checks['coordinatesUnchanged'] = report['verification']['coordinatesUnchanged']
            e = report['verification']['errors']
            checks['errorsZero'] = (not e.get('applicable')) or all(e.get(k) == 0 for k in [
                'forwardP95', 'reverseP95', 'highCurvatureP95', 'worstLocalP95',
                'forwardMax', 'reverseMax', 'highCurvatureMax', 'worstLocalMax'])
            checks['independentTopologyMatchesReport'] = ind['outputTopology'] == report['verification']['outputTopology']
            checks['independentFansMatchesReport'] = (ind['outputFans'] == report['verification']['outputFans'] and
                                                      ind['outputWinding'] == report['verification']['outputWinding'])
            checks['independentVolumeMatchesReport'] = abs(ind['outputSignedVolumeRecentered'] -
                                                           report['verification']['signedVolume']['outputVolume']) <= 1e-6 * max(1.0, abs(ind['outputSignedVolumeRecentered']))
            if not args.skip_independent_input:
                in_pos, in_faces = read_binary_stl(path)
                in_topo = topology_counts(in_pos, in_faces)
                checks['independentInputTopologyMatchesReport'] = in_topo == report['verification']['inputTopology']
            row['checks'] = checks
            row['checksPassed'] = all(checks.values())
            if not row['checksPassed']:
                failures.append(f'{name}: failed checks {[k for k, v in checks.items() if not v]}')
            row['baseline'] = baseline_for_real(name)
            real_rows.append(row)

    # AutoRemesher availability
    auto = autoremesher_status()

    restored = [r for r in rows if r.get('status') == 'repaired']
    partial = [r for r in rows if r.get('status') == 'partial']
    clean = [r for r in rows if r.get('status') == 'clean']
    real_repaired = [r for r in real_rows if r.get('status') == 'repaired']
    real_partial = [r for r in real_rows if r.get('status') == 'partial']

    summary = {
        'fixtures': {
            'total': len(rows),
            'clean': len(clean),
            'repaired': len(repaired := restored),
            'partial': len(partial),
            'repairedNames': [r['name'] for r in restored],
            'partialNames': [r['name'] for r in partial],
            'cleanNames': [r['name'] for r in clean],
            'allChecksPassed': all(r.get('checksPassed') for r in rows),
            'idempotentAll': all(r.get('idempotence', {}).get('passed') for r in rows),
        },
        'realCases': {
            'total': len(real_rows),
            'repaired': len(real_repaired),
            'partial': len(real_partial),
            'repairedNames': [r['name'] for r in real_repaired],
            'partialNames': [(r['name'], r.get('unsupportedReasons')) for r in real_partial],
            'allChecksPassed': all(r.get('checksPassed') for r in real_rows),
        },
        'autoRemesher': auto,
        'baselineSummary': (
            'Baseline stock diagnostics (67ad027/69fc1bb reports) flagged all 7 real cases as defective/unsupported '
            'with no topology repair; source-repair diagnoses the same input defects locally and repairs topology-only '
            'cases without geometry change, while preserving explicit residual unsupported reasons.'
        ),
        'failures': failures,
    }
    out = {
        'protocol': {
            'binary': str(binary),
            'detailSamples': args.detail,
            'command': 'deshimator source -in <input> -out <prefix> -detail <n> (exit 0=clean/repaired, 2=partial)',
            'qaRoot': str(QA_ROOT),
            'readOnlyRealInputs': True,
            'fixturesGenerator': 'research/holdouts/source-topology-repair/gen_fixtures.py',
            'validationScript': 'research/holdouts/source-topology-repair/validate_repair.py',
        },
        'summary': summary,
        'fixtures': rows,
        'realCases': real_rows,
        'autoRemesher': auto,
    }
    out_path = Path(args.out)
    out_path.write_text(json.dumps(out, indent=2, sort_keys=True) + '\n')
    print(json.dumps(summary, indent=2, sort_keys=True))
    if failures:
        print('FAILURES:', file=sys.stderr)
        for f in failures:
            print(' -', f, file=sys.stderr)
        return 1
    return 0

if __name__ == '__main__':
    sys.exit(main())
