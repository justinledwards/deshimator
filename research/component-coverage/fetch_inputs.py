"""Download the geometry inputs from primary CC0/CC BY sources (not committed)."""
import argparse, concurrent.futures, hashlib, json, pathlib, urllib.request

KHR=['BarramundiFish','ClearcoatWicker','IridescenceAbalone','IridescentDishWithOlives']
POLY=['brass_goblets','brass_pot_01','brass_pot_02','tea_set_01','wooden_bowl_01','ceramic_vase_01','jug_01','plastic_bottle_gallon']

def read(url):
    req=urllib.request.Request(url,headers={'User-Agent':'Deshimator geometry benchmark (noncommercial research)'})
    with urllib.request.urlopen(req,timeout=90) as response:return response.read()

def gltf(root,model):
    base=f'https://raw.githubusercontent.com/KhronosGroup/glTF-Sample-Assets/main/Models/{model}'
    (root/(model+'-README.md')).write_bytes(read(base+'/README.md'))
    (root/(model+'.glb')).write_bytes(read(base+f'/glTF-Binary/{model}.glb'))
    return model

def poly(root,model):
    dest=root/'polyhaven'/model;dest.mkdir(parents=True,exist_ok=True)
    index=json.loads(read('https://api.polyhaven.com/files/'+model))
    variants=index['gltf'];key='1k' if '1k' in variants else sorted(variants)[0]
    entry=variants[key]['gltf'];raw=read(entry['url'])
    assert hashlib.md5(raw).hexdigest()==entry['md5']
    doc=json.loads(raw);files=[]
    for name,f in entry.get('include',{}).items():
        if not name.endswith('.bin'):continue
        payload=read(f['url']);assert hashlib.md5(payload).hexdigest()==f['md5']
        path=dest/name;path.parent.mkdir(parents=True,exist_ok=True);path.write_bytes(payload);files.append(f['url'])
    for mesh in doc['meshes']:
        for primitive in mesh['primitives']:primitive.pop('material',None)
    for k in ('materials','images','textures','samplers'):doc.pop(k,None)
    (dest/(model+'.gltf')).write_text(json.dumps(doc))
    (dest/'provenance.json').write_text(json.dumps({'asset':model,'license':'CC0','files':[entry['url'],*files],'license_url':'https://polyhaven.com/license'},indent=2))
    return model

if __name__=='__main__':
    parser=argparse.ArgumentParser();parser.add_argument('out',type=pathlib.Path);args=parser.parse_args()
    args.out.mkdir(parents=True,exist_ok=True)
    with concurrent.futures.ThreadPoolExecutor(max_workers=3) as ex:
        for f in concurrent.futures.as_completed([ex.submit(gltf,args.out,m) for m in KHR]+[ex.submit(poly,args.out,m) for m in POLY]):
            print(f.result(),flush=True)
