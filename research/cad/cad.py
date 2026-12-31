#!/usr/bin/env python3
"""Research CAD CLI. Recognition and source-free replay are separate processes."""
import argparse, gzip, hashlib, json, os, shutil, subprocess, sys, tempfile, time
from pathlib import Path
from types import SimpleNamespace
import struct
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
    def __init__(self,dst,leaf=False):
        self.leaf=leaf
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

    def qa(self,path,reference=None,relative_goal=.00015334):
        exe=self.tmp/'qa'
        if not exe.is_file():
            self.call('build-qa',['go','build','-o',exe,'./research/holdouts/source-detail-bench/qa'],ROOT)
        args=['-ref',reference,'-out',path,'-relative-goal',str(relative_goal)] if reference else ['-self',path]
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
        # Family recognition is independent of the shell/deck route. Only
        # substantial full-sweep analytic evidence can trigger the radial probe.
        radial_regions=[r for r in regions if r['surface'] in ('cone','cylinder')
                        and r.get('model',{}).get('sweepDegrees',0)>350]
        if len(radial_regions)>=2 and sum(r['area'] for r in radial_regions)>=.10*sum(r['area'] for r in regions):
            radial=out/'radial'
            try:
                self.blender('radial-probe',[HERE/'radial-pattern/polar_detect.py'],[src,region,radial])
                self.blender('radial-sketch',[HERE/'radial-pattern/recipe.py'],[radial])
                recipe=read(radial/'recipe.json')
                if recipe['schema']!='measured.cad.radial-pocket.1':raise ValueError('wrong radial recipe')
                recipe['sourceDiagonal']=ops['Diagonal']
                emit(out/'recipe.json',recipe)
                self.log['radialRecognition']={'repeatCounts':[p['repeat'] for p in recipe['pockets']],
                                               'pocketDepths':[p['depth'] for p in recipe['pockets']]}
                self.save()
                return
            except Exception as exc:
                self.log['radialDeclined']=str(exc)
                self.save()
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
        # Optional native extended-parent trim/join evidence.  It consumes
        # only this run's refined supports and automatic missing ownership;
        # no source labels, guide curves or stored output are read.
        if os.environ.get('CAD_PARENT_JOIN','1')!='0':
            try:
                self.call('parent-trims',[sys.executable,HERE/'parenttrim.py','--run',str(out),
                                          '--source',str(src),'--out',str(out/'parent-trim-study.json')])
                trims=read(out/'parent-trim-study.json')
                self.log['parentTrims']=[dict(parents=p['parents'],selected=p['selectedBranch'],
                                             provisional=p['selectionIsProvisional'],
                                             marginP95=p['branchMarginP95']) for p in trims['pairs']]
                self.call('parent-join',['node',HERE/'joinparents.mjs',str(out),
                                         str(out/'parent-trim-study.json'),str(out/'parent-join')])
                self.log['parentJoin']=read(out/'parent-join'/'parent-join.json')
                if os.environ.get('CAD_TRANSITION_LOOP','1')!='0':
                    self.call('transition-loop',[sys.executable,HERE/'blendedge.py','--run',str(out),
                                                  '--source',str(src),'--out',str(out/'blend-study.json')])
                    blend=read(out/'blend-study.json')
                    self.log['transitionLoop']=[dict(
                        parents=p.get('parents'), selected=(p.get('selected') or {}).get('model'),
                        selectedTestForward=((p.get('selected') or {}).get('metrics') or {}).get('forward',{}).get('p95'),
                        selectedTestReverse=((p.get('selected') or {}).get('metrics') or {}).get('reverse',{}).get('p95'),
                        noBlendTestForward=p.get('noBlend',{}).get('test',{}).get('forward',{}).get('p95'),
                        noBlendTestReverse=p.get('noBlend',{}).get('test',{}).get('reverse',{}).get('p95'),
                    ) for p in blend.get('pairs',[]) if p.get('status')=='resolved']
            except Exception as exc:
                self.log['parentJoinError']=str(exc)
                self.save()

    def candidate_assembly(self,out,dest,source):
        """Serialize the most complete support+band candidate; never certify it."""
        band_stl=out/'parent-join'/'parent-join.stl'
        band_step=out/'parent-join'/'parent-join.step'
        support_step=out/'support.step'
        if not (band_stl.is_file() and band_step.is_file() and support_step.is_file()):
            return
        try:
            if band_stl.is_file():
                with (out/'parent-join'/'qa-joined-full.json').open('wb') as fp:
                    self.call('band-qa',[self.tmp/'qa','-ref',str(source),'-out',str(band_stl),
                                         '-relative-goal','.00015334'],stdout=fp)
            self.call('candidate-assembly',['node',HERE/'assemble-candidate.mjs',
                                             str(support_step),str(band_step),str(dest),str(band_stl),
                                             str(out/'candidate-assembly')],cwd=out)
            candidate=out/'candidate-assembly'/'candidate-assembly.stl'
            with (out/'candidate-assembly-qa.json').open('wb') as fp:
                self.call('candidate-qa',[self.tmp/'qa','-ref',str(source),'-out',str(candidate),
                                          '-relative-goal','.00015334'],stdout=fp)
            qa=read(out/'candidate-assembly-qa.json')
            summ=read(out/'candidate-assembly'/'candidate-assembly.json')
            measure_dir=out/'candidate-assembly'/'measure'
            self.blender('candidate-area',[HERE/'measure.py'],
                         [str(source),str(candidate),str(measure_dir),'-'])
            measure=read(measure_dir/'area.json')
            self.log['candidateAssembly']=dict(
                status='not-certified', native=summ,
                topology={k:qa['outputSelf']['topology'][k] for k in
                          ('triangles','vertices','components','boundaryEdges','nonManifoldEdges',
                           'degenerateFaces','duplicateFaces','eulerTotal')},
                crossingsAndContacts={k:qa['outputSelf']['crossingsAndContacts'][k] for k in
                                      ('properCrossings','illegalContactPairs')},
                sourceToOutput=(qa.get('comparison') or {}).get('errors',{}).get('sourceToOutput'),
                outputToSource=(qa.get('comparison') or {}).get('errors',{}).get('outputToSource'),
                sourceCoverage=(measure.get('forward') or {}).get('coverage'),
                reverseCoverage=(measure.get('reverse') or {}).get('coverage'),
                sourceToCandidateP95=(measure.get('forward') or {}).get('p95'),
                candidateToSourceP95=(measure.get('reverse') or {}).get('p95'),
                qaPath='candidate-assembly-qa.json',
                stlPath='candidate-assembly/candidate-assembly.stl',
                stepPath='candidate-assembly/candidate-assembly.step',
            )
        except Exception as exc:
            self.log['candidateAssemblyError']=str(exc)
            self.save()

    def assembly_ledger(self,out):
        try:
            self.call('assembly-ledger',[sys.executable,HERE/'assembly_ledger.py',
                                          '--run',str(out),'--out',str(out/'assembly-ledger.json')])
            led=read(out/'assembly-ledger.json')
            self.log['assemblyLedger']=dict(
                path='assembly-ledger.json',
                knownGeometry=[x.get('id') for x in led.get('knownGeometry',[])],
                unresolvedRegions=[x.get('id') for x in led.get('unresolvedRegions',[])],
                acceptance=led.get('acceptance'),
                bestCandidate=(led.get('bestCandidate') or {}).get('status'),
            )
        except Exception as exc:
            self.log['assemblyLedgerError']=str(exc)
            self.save()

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
        if not guided and recipe['schema']=='measured.cad.radial-pocket.1':
            self.log['scope']='radial-pocket'
            self.call('radial-native',['node',HERE/'radial-pattern/replay.mjs',self.dst/'recipe.json',self.tmp])
            step=self.dst/'model.step'
            shutil.copyfile(self.tmp/'patterned.step',step)
            self.call('kernel-readback',['node',HERE/'step-check.mjs',step])
            self.log['stepReadback']=json.loads((self.dst/'kernel-readback.log').read_text().splitlines()[-1])
            if not self.log['stepReadback'].get('valid') or self.log['stepReadback'].get('solids')!=1:
                raise ValueError('radial STEP readback invalid')
            dest=self.dst/'model.stl'
            self.call('serialize',['node',HERE/'serialize.mjs',self.tmp/'patterned.json',dest,str(recipe['featureScale']*.00005)])
            return dest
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

    def child(self,args,path):
        job=Run(path,leaf=True)
        try:job.execute(args)
        except Exception as exc:
            job.log.update(status='failed',reason=str(exc))
            job.save()
        return job.log

    def component_discover(self,src):
        out=self.dst
        splitter=self.tmp/'components'
        self.call('build-components',['go','build','-o',splitter,'./research/cad/components'],ROOT)
        sources=out/'source-components'
        with (out/'components.json').open('wb') as fp:
            self.call('components',[splitter,src,sources],stdout=fp)
        items=read(out/'components.json')
        # Zero-area debris does not change the single-object routing; keep the
        # original byte stream for existing repair/recognition behavior.
        if sum(p['area']>0 for p in items)<=1:
            if sources.exists():shutil.rmtree(sources)
            return False
        if len(items)>64:raise ValueError('too many exact-edge components; preflight manifest retained')
        self.log.update(origin='measured',inputSHA256=sha(src),scope='component-assembly')
        self.finish_assembly(items,sources)
        return True

    def finish_assembly(self,items,sources=None,replay=False):
        out=self.dst
        children=out/'parts';children.mkdir()
        rows=[];recipes=[]
        for i,item in enumerate(items):
            part=children/f'part-{i:04d}'
            row={'id':f'part-{i:04d}','sourceTriangles':item.get('triangles',item.get('sourceTriangles')),
                 'sourceArea':item.get('area',item.get('sourceArea'))}
            if replay and item.get('recipe') is None:
                row.update(status='unresolved',accepted=False,reason=item.get('reason','no accepted CAD recipe'),sourceSHA256=item.get('sourceSHA256'))
                rows.append(row);recipes.append({**row,'recipe':None});continue
            if replay:
                recipe_path=self.tmp/f'part-{i:04d}.json'
                emit(recipe_path,item['recipe'])
                log=self.child(SimpleNamespace(action='replay',recipe=recipe_path),part)
            elif item['area']<=0:
                log={'status':'failed','reason':'zero-area component'}
            else:
                log=self.child(SimpleNamespace(action='discover',source=sources/item['file']),part)
            row.update(status=log.get('status'),scope=log.get('scope'),
                       reason=log.get('reason'),sourceSHA256=log.get('inputSHA256'))
            accepted=(log.get('status')==('replayed' if replay else 'geometry-verified')
                      and (part/'model.stl').is_file() and (part/'model.step').is_file())
            row['accepted']=accepted
            if (part/'run.json').is_file():row['report']=str((part/'run.json').relative_to(out))
            if accepted:
                row['stl']=str((part/'model.stl').relative_to(out));row['step']=str((part/'model.step').relative_to(out))
                r=read(part/'recipe.json');row['recipeSchema']=r['schema']
                recipes.append({**row,'recipe':r})
            else:
                # Keep partial/rejected artifacts in the child report, never
                # silently turn them into accepted native solids.
                row['reason']=row['reason'] or 'not a certified complete component'
                recipes.append({**row,'recipe':None})
            rows.append(row)
        total=sum(x['sourceArea'] for x in rows)
        accepted=[x for x in rows if x.get('accepted')]
        summary={'schema':'measured.cad.assembly-report.1','components':rows,
                 'componentCount':len(rows),'acceptedComponents':len(accepted),
                 'acceptedSurfaceFraction':sum(x['sourceArea'] for x in accepted)/total if total else 0,
                 'wholeAssemblyCertified':False,
                 'note':'Parts independently certified; no cross-part clearance/overlap certification. Unresolved components remain explicit.'}
        emit(out/'assembly.json',summary)
        emit(out/'recipe.json',{'schema':'measured.cad.assembly.1','components':recipes,
                               'note':'Only accepted component recipes replay. No source mesh triangles embedded.'})
        if not replay and accepted:
            # Inspection-only composite: exact original poses, source for missing
            # components. Never confuse the preview with certified CAD output.
            buffers=[]
            for i,row in enumerate(rows):
                path=out/row['stl'] if row.get('accepted') else sources/items[i]['file']
                data=path.read_bytes();buffers.append(data[84:])
            header=b'Inspection preview only: accepted CAD plus unresolved source'.ljust(80,b'\0')
            (out/'preview-mixed.stl').write_bytes(header+struct.pack('<I',sum(len(x)//50 for x in buffers))+b''.join(buffers))
        self.log.update(scope='component-assembly',status='partial-assembly' if accepted else 'unresolved-assembly',
                        assembly=summary,origin='replay' if replay else 'measured')
        self.save()

    def execute(self,args):
        out=self.dst
        t=time.monotonic()
        with tempfile.TemporaryDirectory(prefix='cad-',dir=out) as folder:
            self.tmp=Path(folder)
            if not self.leaf and args.action=='discover' and self.component_discover(args.source.resolve()):
                self.log['seconds']=round(time.monotonic()-t,3);self.save()
                print(self.log['status'],out)
                return 2 if self.log['status']=='partial-assembly' else 1
            if not self.leaf and args.action=='replay':
                root_recipe=read(args.recipe)
                if root_recipe.get('schema')=='measured.cad.assembly.1':
                    self.finish_assembly(root_recipe['components'],replay=True)
                    self.log['seconds']=round(time.monotonic()-t,3);self.save()
                    print(self.log['status'],out)
                    return 2 if self.log['status']=='partial-assembly' else 1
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
                radial=self.log['scope']=='radial-pocket'
                relative_goal=read(out/'recipe.json').get('relativeGoal',.00015334) if radial else .00015334
                ok=self.qa(dest,ref,relative_goal)
                if radial and ref:
                    ok=ok and read(out/'topology.json')['comparison']['geometryPassReferenceComparison']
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
                    area=self.measure(ref,dest,out/'regions.json.gz',read(out/'topology.json')['comparison']['goalSourceUnits'] if radial else None)
                    if partial:
                        self.blender('step-to-claims',[HERE/'patchcheck.py'],[ref])
                        self.log['patches']=read(out/'patch-check.json')
                    elif not radial and (not read(out/'topology.json')['comparison']['geometryPassReferenceComparison'] or any(
                        area[k]['p95']>area['fine'] or area[k]['coverage']<.999 for k in ['forward','reverse'])):ok=False
                self.log['status']='rejected' if not ok else ('partial-support' if partial else ('geometry-verified' if ref else 'replayed'))
                if ref and (out/'parent-join'/'parent-join.stl').is_file():
                    self.candidate_assembly(out,dest,ref)
                    self.assembly_ledger(out)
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
