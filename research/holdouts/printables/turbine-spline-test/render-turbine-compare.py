import bpy, sys
from pathlib import Path
from mathutils import Vector
args=sys.argv[sys.argv.index('--')+1:]
source,candidate,out=map(Path,args)
def render(path,name):
 bpy.ops.wm.read_factory_settings(use_empty=True)
 bpy.ops.wm.stl_import(filepath=str(path.resolve()))
 obj=bpy.context.selected_objects[0]
 co=[obj.matrix_world@Vector(c) for c in obj.bound_box]
 lo=Vector(tuple(min(v[j] for v in co) for j in range(3)));hi=Vector(tuple(max(v[j] for v in co) for j in range(3)));center=(lo+hi)/2
 for p in obj.data.polygons:p.use_smooth=True
 obj.color=(.94,.60,.22,1)
 bpy.ops.object.camera_add(location=center+Vector((1.25,-1.7,1.0))*max(hi-lo)*2)
 cam=bpy.context.object;cam.rotation_euler=(center-cam.location).to_track_quat('-Z','Y').to_euler();cam.data.type='ORTHO';cam.data.clip_end=10000;cam.data.ortho_scale=max(hi-lo)*1.55
 scene=bpy.context.scene;scene.camera=cam;scene.render.engine='CYCLES';scene.cycles.device='CPU';scene.cycles.samples=12;scene.render.resolution_x=1050;scene.render.resolution_y=850;scene.render.resolution_percentage=100
 mat=bpy.data.materials.new("Warm metal");mat.diffuse_color=(.94,.60,.22,1);mat.use_nodes=True;bs=mat.node_tree.nodes.get("Principled BSDF");bs.inputs["Base Color"].default_value=(.83,.49,.12,1);bs.inputs["Roughness"].default_value=.48;bs.inputs["Metallic"].default_value=.20;obj.data.materials.append(mat)
 scene.world=bpy.data.worlds.new("Dark");scene.world.use_nodes=True;scene.world.node_tree.nodes["Background"].inputs[0].default_value=(.16,.21,.3,1);scene.world.node_tree.nodes["Background"].inputs[1].default_value=.4
 scale=max(hi-lo)
 for offset,power,size,color in [((1,-2,3),9000000,1.6,(1,.88,.72)),((-2,-.2,1),6000000,1.5,(.56,.75,1)),((0,2,2),6000000,1,(1,.9,.75))]:
  bpy.ops.object.light_add(type="AREA",location=center+Vector(offset)*scale)
  l=bpy.context.object;l.rotation_euler=(center-l.location).to_track_quat('-Z','Y').to_euler();l.data.energy=power;l.data.shape='DISK';l.data.size=size*scale;l.data.color=color
 scene.render.image_settings.file_format='PNG';scene.render.filepath=str((out/name).resolve());bpy.ops.render.render(write_still=True)

out.mkdir(exist_ok=True)
render(source,'source.png');render(candidate,'candidate.png')
