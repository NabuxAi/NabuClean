# How close does each object come to the picture's edge during one loop? Fast geometry-only check.
import sys, os, math
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
sys.argv = ['x', sys.argv[1], 'none', '100', '1', '/tmp', '24']
src = open(os.path.join(os.path.dirname(os.path.abspath(__file__)), 'shoot.py')).read().split("os.makedirs(out")[0]
exec(src)
from bpy_extras.object_utils import world_to_camera_view as w2c
from mathutils import Vector
sc = bpy.context.scene
lo, hi = [9, 9], [-9, -9]
for f in range(24):
    pose(f / 24)
    dg = bpy.context.evaluated_depsgraph_get()
    for o in bpy.context.scene.objects:
        if o.type not in ('MESH', 'CURVE') or o.name.startswith('softbox'):
            continue
        e = o.evaluated_get(dg)
        me = e.to_mesh()
        step = max(1, len(me.vertices) // 1500)
        for v in list(me.vertices)[::step]:
            q = w2c(sc, sc.camera, e.matrix_world @ v.co)
            lo = [min(lo[0], q.x), min(lo[1], q.y)]
            hi = [max(hi[0], q.x), max(hi[1], q.y)]
        e.to_mesh_clear()
print('EXT', name, 'x %.3f..%.3f  y %.3f..%.3f' % (lo[0], hi[0], lo[1], hi[1]), flush=True)
