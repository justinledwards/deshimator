"""Blender background-mode conversion; geometry and original world transforms only."""
import bpy,struct,sys
from pathlib import Path
root=Path(sys.argv[sys.argv.index('--')+1]).resolve()
for p in sorted(list(root.glob('*.glb'))+list((root/'polyhaven').glob('*/*.gltf'))):
    bpy.ops.wm.read_factory_settings(use_empty=True)
    bpy.ops.import_scene.gltf(filepath=str(p))
    tris=[]
    for o in bpy.context.scene.objects:
        if o.type!='MESH':continue
        m=o.data;m.calc_loop_triangles()
        for t in m.loop_triangles:
            pts=[o.matrix_world@m.vertices[i].co for i in t.vertices]
            tris.append(tuple(float(x) for q in pts for x in q))
    header=b'glTF asset for local research' if p.suffix=='.glb' else b'Poly Haven CC0 geometry, local evaluation'
    with (root/(p.stem+'.stl')).open('wb') as f:
        f.write(header.ljust(80,b'\0'));f.write(struct.pack('<I',len(tris)))
        for tri in tris:f.write(struct.pack('<12fH',0,0,0,*tri,0))
    print(p.stem,len(tris),flush=True)
