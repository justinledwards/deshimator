import bpy, math, struct, sys
from mathutils import Vector
from pathlib import Path
root=Path('/tmp/ben-chy-30k-render')
bpy.ops.object.select_all(action='SELECT'); bpy.ops.object.delete(use_global=False)
fn,output=sys.argv[sys.argv.index('--')+1:]; raw=Path(fn).read_bytes(); n=struct.unpack_from('<I',raw,80)[0]
verts=[]; faces=[]; ids={}
for i in range(n):
    v=struct.unpack_from('<12fH',raw,84+i*50)
    f=[]
    for j in range(3):
        p=tuple(v[3+3*j:6+3*j])
        if p not in ids: ids[p]=len(verts); verts.append(p)
        f.append(ids[p])
    faces.append(tuple(f))
mesh=bpy.data.meshes.new('Audited 30,000 triangles'); mesh.from_pydata(verts,[],faces);mesh.update()
assert len(mesh.polygons)==n
obj=bpy.data.objects.new('Bench y — heap + optimal',mesh);bpy.context.collection.objects.link(obj)
lo=Vector(tuple(min(v[a] for v in verts) for a in range(3)));hi=Vector(tuple(max(v[a] for v in verts) for a in range(3))); center=(lo+hi)/2
print('bounds',lo,hi,'faces',len(mesh.polygons),flush=True)
mat=bpy.data.materials.new('Technical wireframe'); mat.use_nodes=True
nodes=mat.node_tree.nodes; links=mat.node_tree.links; nodes.clear()
out=nodes.new('ShaderNodeOutputMaterial')
geom=nodes.new('ShaderNodeNewGeometry')
dot=nodes.new('ShaderNodeVectorMath');dot.operation='DOT_PRODUCT';dot.inputs[1].default_value=(.25,-.45,.85)
links.new(geom.outputs['Normal'],dot.inputs[0])
scale=nodes.new('ShaderNodeMapRange');scale.inputs['From Min'].default_value=-1;scale.inputs['From Max'].default_value=1;scale.inputs['To Min'].default_value=0;scale.inputs['To Max'].default_value=1
links.new(dot.outputs['Value'],scale.inputs[0])
ramp=nodes.new('ShaderNodeMixRGB');ramp.blend_type='MIX';ramp.inputs[1].default_value=(.11,.22,.30,1);ramp.inputs[2].default_value=(.55,.78,.82,1);links.new(scale.outputs[0],ramp.inputs[0])
surf=nodes.new('ShaderNodeEmission');links.new(ramp.outputs[0],surf.inputs['Color'])
wire=nodes.new('ShaderNodeWireframe');wire.use_pixel_size=True;wire.inputs['Size'].default_value=1.05
edge=nodes.new('ShaderNodeEmission');edge.inputs['Color'].default_value=(.008,.015,.022,1);edge.inputs['Strength'].default_value=1
mix=nodes.new('ShaderNodeMixShader');links.new(wire.outputs['Fac'],mix.inputs[0]);links.new(surf.outputs[0],mix.inputs[1]);links.new(edge.outputs[0],mix.inputs[2]);links.new(mix.outputs[0],out.inputs[0]);obj.data.materials.append(mat)
# Smooth normals only for lighting; edges still come from original triangles.
for f in mesh.polygons: f.use_smooth=False
scene=bpy.context.scene;scene.render.engine='CYCLES';scene.cycles.samples=16; scene.cycles.use_denoising=False; scene.cycles.max_bounces=3
scene.render.threads_mode='FIXED';scene.render.threads=4
scene.render.resolution_x=1400;scene.render.resolution_y=1240;scene.render.resolution_percentage=100
scene.render.image_settings.file_format='PNG';scene.render.image_settings.color_mode='RGB'
scene.world.use_nodes=True;scene.world.node_tree.nodes['Background'].inputs[0].default_value=(.022,.029,.037,1);scene.world.node_tree.nodes['Background'].inputs[1].default_value=.65
scene.view_settings.view_transform='Standard'
def light(name, offset,power,size):
    d=bpy.data.lights.new(name,'AREA');d.energy=power;d.shape='DISK';d.size=size
    ob=bpy.data.objects.new(name,d);bpy.context.collection.objects.link(ob);ob.location=center+Vector(offset);ob.rotation_euler=(center-ob.location).to_track_quat('-Z','Y').to_euler()
light('Key',(15,-65,90),85000,65);light('Fill',(-70,30,60),60000,70);light('Rim',(70,60,30),65000,55)
camdata=bpy.data.cameras.new('Orthographic');camdata.type='ORTHO';camdata.ortho_scale=85
cam=bpy.data.objects.new('Camera',camdata);bpy.context.collection.objects.link(cam);scene.camera=cam

center=Vector((-4,0,46.8))
camdata.ortho_scale=9.0
cam.location=center+Vector((10,-16,15));cam.rotation_euler=(center-cam.location).to_track_quat('-Z','Y').to_euler()
scene.render.filepath=output
bpy.ops.render.render(write_still=True)
