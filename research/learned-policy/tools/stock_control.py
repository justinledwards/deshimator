"""Independent unmodified Go CLI control. Keeps only measured hashes."""
import sys,tempfile,subprocess,hashlib,json,os
from pathlib import Path
sources={r['id']:r for r in json.loads(Path('fixtures/matrix.json').read_text())}
qa=Path('scratch/qa')
baseline=[json.loads(s) for s in Path('results/external.jsonl').read_text().splitlines()]
assert len(baseline)==40
def digest(p):return hashlib.sha256(Path(p).read_bytes()).hexdigest()
controls=[]
for row in baseline:
    y=row['Outcomes'][-1]
    src=sources[row['Group']]
    path=qa/src['file']
    assert digest(path)==src['sha256']
    with tempfile.TemporaryDirectory(dir='scratch') as d:
        out=d+'/control'
        args=[sys.argv[1],'pack','-in',str(path),'-out',out,'-target',str(row['Context']['Target']),'-auto-structural','-boundary-trim','-relative-goal',str(row['Context']['Relative']),'-attempts','3','-detail','25000']
        subprocess.run(args,check=True,stdout=subprocess.DEVNULL)
        rep=json.loads(Path(out+'-report.json').read_text())
        fields=dict(Mode=rep['Mode'],Geometry=rep['GeometryPassed'],Accepted=rep['Accepted'],Output=rep['Output']['Triangles'],STLHash=digest(out+'.stl'),DSHHash=digest(out+'.dsh.gz'))
        mismatch=[k for k,v in fields.items() if y[k]!=v]
        print(row['ID'],mismatch or 'exact',flush=True)
        controls.append(dict(ID=row['ID'],mismatch=mismatch,**fields))
Path('results/stock-control.json').write_text(json.dumps(controls,indent=2)+'\n')
