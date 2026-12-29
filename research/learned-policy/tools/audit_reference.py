import json,pathlib
from pathlib import Path
reference=json.loads(Path('fixtures/reference.json').read_text())
rows=[json.loads(x) for x in Path('results/external.jsonl').read_text().splitlines()]
assert len(reference)==len(rows)==40
matrix={r['id']:r['sha256'] for r in json.loads(Path('fixtures/matrix.json').read_text())}
matches={}
for key in ['input_sha256','target','mode','geometrypassed','accepted','output_triangles','stl_sha256','dsh_sha256']:
    misses=[]
    for r in rows:
        stock=r['Outcomes'][-1]
        assert stock['Action']==-1
        ref=next(e for e in reference if e['input']==r['Group'] and e['goal_rel']==r['Context']['Relative'])
        val=dict(input_sha256=matrix[r['Group']],target=r['Context']['Target'],mode=stock['Mode'],geometrypassed=stock['Geometry'],accepted=stock['Accepted'],output_triangles=stock['Output'],stl_sha256=stock['STLHash'],dsh_sha256=stock['DSHHash'])[key]
        if val!=ref[key]:misses.append([r['ID'],val,ref[key]])
    matches[key]={'equal':40-len(misses),'mismatches':misses}
    print(key,40-len(misses))
Path('results/reference-audit.json').write_text(json.dumps(matches,indent=2)+'\n')
