"""Prepare the pinned independent QA inputs in an isolated, disposable directory."""
import os,sys,json,subprocess,hashlib,urllib.parse,pathlib,shutil
from pathlib import Path
root=Path(sys.argv[1]).resolve()
def check(p,h):
    return p.exists() and hashlib.sha256(p.read_bytes()).hexdigest()==h
entries=[]
cc0=root/'inputs/cc0'
cc0.mkdir(exist_ok=True,parents=True)
for e in json.load(open('fixtures/cc0.json'))['models']:
    name=e['name']
    file=cc0/(name+'.stl')
    h=e['source_sha256']
    if not check(file,h):
        if name=='3DBenchy' and check(Path('/tmp/benchy-test/3DBenchy.stl'),h):
            shutil.copyfile('/tmp/benchy-test/3DBenchy.stl',file)
        else:
            repo=e['source_repo'].removeprefix('https://github.com/')
            subpath=e['source_path'].split('/',2)[2]
            url='https://raw.githubusercontent.com/'+repo+'/'+e['source_repo_commit']+'/'+urllib.parse.quote(subpath)
            subprocess.run(['curl','--silent','--show-error','--fail','--location','--retry','2','--max-time','55',url,'-o',str(file)],check=True)
    if not check(file,h):raise ValueError(name+' source SHA mismatch')
    print(name,'verified',flush=True)
    entries.append(dict(id=name,file=str(file.relative_to(root)),sha256=h,triangles=e['source_triangles']))
subprocess.run([sys.executable,'fixtures/gen_inputs.py'],check=True,env=dict(os.environ,DESHIMATOR_QA_ROOT=str(root)))
for e in json.load(open('fixtures/generated.json')):
    p=root/e['file']
    if not check(p,e['sha256']):
        print(e['id'],hashlib.sha256(p.read_bytes()).hexdigest(),e['sha256'])
        raise ValueError('generated SHA mismatch')
    entries.append({k:e[k] for k in ['id','file','sha256','triangles']})
(root/'matrix.json').write_text(json.dumps(entries,indent=2)+'\n')
print('Verified',len(entries),'matrix inputs')
