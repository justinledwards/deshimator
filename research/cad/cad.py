#!/usr/bin/env python3
"""Research CAD CLI. Recognition and source-free replay are separate processes."""
import argparse, gzip, hashlib, json, os, shutil, subprocess, sys, tempfile, time
from pathlib import Path
from turned import infer

HERE=Path(__file__).resolve().parent
ROOT=HERE.parent.parent
RAIL=HERE.parent/'rail-network'
BL=os.environ.get('BLENDER','/Applications/Blender.app/Contents/MacOS/Blender' if Path('/Applications/Blender.app').is_dir() else 'blender')
PREVIEW=Path(os.environ.get('CAD_PREVIEW','/tmp/deshimator-viewer-test/source')).resolve()
ENV=os.environ.copy()
for name,path in [('BREPJS_QUICK','/tmp/deshimator-brepjs/node_modules/brepjs/dist/quick.js'),
                  ('MANIFOLD_MODULE','/tmp/deshimator-manifold/node_modules/manifold-3d/manifold.js')]:
    if not (HERE/'node_modules').exists() and Path(path).is_file():ENV.setdefault(name,path)
def emit(file,d):
    file.write_text(json.dumps(d,indent=2,allow_nan=False)+'\n')
def read(file):return json.loads(file.read_text())
def sha(path):return hashlib.sha256(path.read_bytes()).hexdigest()

class Run:
    def __init__(self,dst):
        self.dst=dst.resolve()
        self.dst.mkdir(parents=True,exist_ok=False)
        self.steps=[]
        self.log=dict(status='running',steps=self.steps)
        self.save()

    def save(self):emit(self.dst/'run.json',self.log)

    def call(self,name,args,cwd=None,stdout=None,timeout=210):
        start=time.monotonic()
        log=self.dst/(name+'.log')
        with log.open('wb') as fp:
            proc=subprocess.run(args,cwd=cwd or self.dst,env=ENV,timeout=timeout,
                                stdout=stdout or fp,stderr=fp)
        seconds=round(time.monotonic()-start,3)
        print(name,seconds,'s',proc.returncode,flush=True)
        self.steps.append(dict(name=name,seconds=seconds,exitCode=proc.returncode))
        self.save()
        if proc.returncode:raise RuntimeError(f'{name} failed, see {log}')

    def blender(self,name,scripts,params=(),cwd=None):
        cmd=[BL,'-b','--factory-startup','-t','2','--python-exit-code','1']
        for path in scripts:cmd.extend(['--python',path])
        if params:cmd+=['--',*params]
        self.call(name,cmd,cwd=cwd)

    def qa(self,path,reference=None):
        exe=self.tmp/'qa'
        if not exe.is_file():
            self.call('build-qa',['go','build','-o',exe,'./research/holdouts/source-detail-bench/qa'],ROOT)
        args=['-ref',reference,'-out',path,'-relative-goal','.00015334'] if reference else ['-self',path]
        with (self.dst/'topology.json').open('wb') as out:
            self.call('qa',[exe,*args],stdout=out)
        doc=read(self.dst/'topology.json')
        t=doc['outputSelf']
        self.log.update(triangles=t['mesh']['triangles'],stlSHA256=sha(path),components=t['topology']['components'],
                        euler=t['topology']['eulerTotal'],topologyValid=t['selfValid'])
        self.save()
        return t['selfValid'] and t['topology']['components']==1

    def measure(self,reference,output,report=None,goal=None):
        opts=[reference,output,self.dst,report or '-']
        if goal is not None:opts.append(str(goal))
        self.blender('area',[HERE/'measure.py'],opts)
        d=read(self.dst/'area.json')
        self.log.update(area={k:d[k] for k in ('goal','forward','reverse','percent') if k in d})
        self.save()
        return d

    def recognize(self,src):
        out=self.dst
        with src.open('rb') as f:
            f.seek(80)
            if src.stat().st_size!=84+50*int.from_bytes(f.read(4),'little'):
                raise ValueError('a binary STL is required')
        self.log.update(inputSHA256=sha(src),origin='measured')
        d=HERE.parent/'meshfeatures'
        self.call('build-features',['go','build','-o',self.tmp/'features','./cmd/meshfeatures'],d)
        self.call('build-ops',['go','build','-o',self.tmp/'discover','./cmd/operationdiscover'],ROOT)
        self.call('build-probe',['go','build','-o',self.tmp/'probe',HERE/'probe.go'],PREVIEW)
        region=out/'regions.json.gz'
        self.call('regions',[self.tmp/'features','-in',src,'-out',region])
        self.call('discover',[self.tmp/'discover',src,region,out/'operations.json'])
        with (out/'primitives.json').open('wb') as fp:
            self.call('primitive-proposals',[self.tmp/'probe',src],stdout=fp)
        ops=read(out/'operations.json')
        with gzip.open(region) as f:regions=json.load(f)['regions']
        simple=infer(regions,read(out/'primitives.json'),ops['Diagonal'])
        if simple:
            emit(out/'recipe.json',simple)
            return
        self.blender('shell',[RAIL/'discover-shell-operations.py'],[src,region,out/'shell.json'])
        proposal=read(out/'shell.json')
        if not proposal['deckCandidates'] or not proposal['shellCandidates']:
            raise ValueError('no supported shell and deck chain')
        self.blender('project-parents',[RAIL/'solve-discovered-deck.py'],[src,region,out/'shell.json',out/'deck.json'])
        if ops.get('Reliefs'):
            # Run the old contour fitter on this run's report in an empty directory.
            shutil.copyfile(out/'operations.json',self.tmp/'auto-projected-operations-relief.json')
            self.call('fit-relief',[sys.executable,RAIL/'fit-relief-profiles.py'],cwd=self.tmp)
            shutil.copyfile(self.tmp/'relief-construction-profiles.json',out/'relief-construction-profiles.json')
        self.call('graph',[sys.executable,HERE/'graph.py'])
        self.call('build-parents',['go','build','-o',self.tmp/'parents','./research/cad/parents'],ROOT)
        self.call('merge-parents',[self.tmp/'parents',src])
        self.blender('virtual-trims',[HERE/'shellstudy.py'],[src])

    def native(self,recipe,work,name='kernel'):
        file=work/'native-construction-recipe.json'
        emit(file,recipe)
        self.call(name,['node',HERE/'kernel.mjs',file,work/'native','--step'],work)
        manifest=read(work/'native/manifest.json')
        if manifest['deferred'] or any(not s['ok'] for s in manifest['steps']):raise ValueError('unfinished native operations')
        key=recipe['outputs'][0]
        self.log['nodes']=len(recipe['nodes'])
        shutil.copyfile(work/'native/manifest.json',self.dst/'kernel.json')
        step=self.dst/('model.step' if recipe['schema']=='measured.cad.turned.1' else 'support.step')
        shutil.copyfile(work/'native'/(key+'.step'),step)
        self.call(name+'-readback',['node',HERE/'step-check.mjs',step])
        self.log['stepReadback']=json.loads((self.dst/(name+'-readback.log')).read_text().splitlines()[-1])
        return work/'native'/(key+'.json')

    def replay(self,guided=False):
        recipe=read(self.dst/'recipe.json')
        if not guided and recipe['schema'] not in ('measured.cad.turned.1','measured.cad.support.1'):
            raise ValueError('unknown recipe schema')
        partial=not guided and recipe['schema']=='measured.cad.support.1'
        self.log['scope']='guided-mixed' if guided else ('partial-support' if partial else 'turned')
        native=self.native(recipe,self.tmp)
        if guided:
            shutil.copyfile(native,self.tmp/'support.json')
            self.blender('sweeps-and-trims',[HERE/(key+'.py') for key in ['guided','deck','contacts','relief']],cwd=self.tmp)
            native=self.tmp/'joined.json'
        elif partial and recipe.get('shellStudy'):
            self.call('nurbs',['node',HERE/'patches.mjs',self.dst/'recipe.json',self.dst/'faces'])
            self.log['faces']=read(self.dst/'faces/faces.json')
        self.generated=native
        dest=self.dst/('support.stl' if partial else 'model.stl')
        self.call('serialize',['node',HERE/'serialize.mjs',native,dest,str(recipe['sourceDiagonal']*3e-6)])
        return dest

    def execute(self,args):
        out=self.dst
        t=time.monotonic()
        with tempfile.TemporaryDirectory(prefix='cad-',dir=out) as folder:
            self.tmp=Path(folder)
            if args.action=='audit':
                src=args.source.resolve();result=args.model.resolve()
                self.log['inputSHA256']=sha(src)
                top=self.qa(result,src)
                data=self.measure(src,result,args.regions.resolve() if args.regions else None,args.goal)
                self.log.update(status='audit-only',writtenManifold=top,comparisonPassed=read(out/'topology.json')['comparison']['geometryPassReferenceComparison'])
            else:
                guided=args.action=='guided'
                if guided:
                    shutil.copyfile(args.recipe or RAIL/'native-construction-recipe.json',out/'recipe.json')
                    self.log.update(origin='guided',guideHash=sha(HERE/'guides/sweeps.json'))
                elif args.action=='discover':self.recognize(args.source.resolve())
                else:
                    shutil.copyfile(args.recipe,out/'recipe.json')
                    self.log.update(origin='replay')
                dest=self.replay(guided)
                partial=self.log['scope']=='partial-support'
                ref=args.source.resolve() if args.action=='discover' else None
                ok=self.qa(dest,ref)
                if partial and not ok:
                    # A single deterministic retry. Preserve the rejected bytes
                    # and recompute the exact audit, also during recipe replay.
                    dest.rename(out/'rejected-support.stl')
                    (out/'topology.json').rename(out/'rejected-topology.json')
                    tol=read(out/'recipe.json')['sourceDiagonal']*1.4e-5
                    self.call('retessellate',['node',HERE/'serialize.mjs',self.generated,dest,str(tol)])
                    ok=self.qa(dest,ref)
                if partial:
                    self.log['firstMissing']='shared trim between extended outer parents and the inner wall / cap network'
                    self.log['unresolved']=read(out/'recipe.json')['unresolved']
                if ref:
                    area=self.measure(ref,dest,out/'regions.json.gz')
                    if partial:
                        self.blender('step-to-claims',[HERE/'patchcheck.py'],[ref])
                        self.log['patches']=read(out/'patch-check.json')
                    elif not read(out/'topology.json')['comparison']['geometryPassReferenceComparison'] or any(
                        area[k]['p95']>area['fine'] or area[k]['coverage']<.999 for k in ['forward','reverse']):ok=False
                self.log['status']='rejected' if not ok else ('partial-support' if partial else ('geometry-verified' if ref else 'replayed'))
        self.log['seconds']=round(time.monotonic()-t,3)
        self.save()
        print(self.log['status'],out)
        return {'partial-support':2,'rejected':1}.get(self.log['status'],0)

def main():
    parser=argparse.ArgumentParser(description=__doc__)
    sub=parser.add_subparsers(dest='action',required=True)
    for k in ('guided','discover','replay','audit'):
        p=sub.add_parser(k)
        if k=='guided':p.add_argument('--recipe',type=Path)
        if k=='replay':p.add_argument('recipe',type=Path)
        if k in ('discover','audit'):p.add_argument('source',type=Path)
        if k=='audit':
            p.add_argument('model',type=Path)
            p.add_argument('--regions',type=Path)
            p.add_argument('--goal',type=float)
        p.add_argument('out',type=Path)
    args=parser.parse_args()
    job=Run(args.out)
    try:return job.execute(args)
    except Exception as exc:
        job.log.update(status='failed',reason=str(exc));job.save()
        print(exc,file=sys.stderr)
        return 1
if __name__=='__main__':sys.exit(main())
