# Shared building blocks for the NabuClean artwork (Blender 5, Cycles on the CPU).
import bpy, math, sys, os
from mathutils import Vector, Euler, Matrix


def reset(size=640, samples=48, transparent=True):
    bpy.ops.wm.read_factory_settings(use_empty=True)
    s = bpy.context.scene
    s.render.engine = 'CYCLES'
    s.cycles.device = 'CPU'
    s.cycles.samples = samples
    s.cycles.use_adaptive_sampling = True
    s.cycles.adaptive_threshold = 0.03
    s.cycles.use_denoising = True
    s.cycles.denoiser = 'OPENIMAGEDENOISE'
    s.cycles.max_bounces = 10
    s.cycles.transmission_bounces = 8
    s.cycles.glossy_bounces = 5
    s.cycles.diffuse_bounces = 3
    s.cycles.caustics_reflective = False
    s.cycles.caustics_refractive = False
    s.render.film_transparent = transparent
    s.cycles.film_transparent_glass = True
    s.cycles.film_transparent_roughness = 0.2
    s.render.resolution_x = s.render.resolution_y = size
    s.render.resolution_percentage = 100
    s.render.image_settings.file_format = 'PNG'
    s.render.image_settings.color_mode = 'RGBA'
    s.render.use_persistent_data = True
    s.view_settings.view_transform = 'Khronos PBR Neutral'
    s.view_settings.look = 'None'
    s.view_settings.exposure = 0.0
    return s


def world(color=(0.02, 0.02, 0.03), strength=1.0, top=None, bottom=None):
    w = bpy.data.worlds.new('w')
    bpy.context.scene.world = w
    w.use_nodes = True
    nt = w.node_tree
    bg = nt.nodes.get('Background') or nt.nodes.new('ShaderNodeBackground')
    out = nt.nodes.get('World Output') or nt.nodes.new('ShaderNodeOutputWorld')
    nt.links.new(bg.outputs[0], out.inputs[0])
    bg.inputs[1].default_value = strength
    if top is None:
        bg.inputs[0].default_value = (*color, 1)
        return w
    tc = nt.nodes.new('ShaderNodeTexCoord')
    sep = nt.nodes.new('ShaderNodeSeparateXYZ')
    ramp = nt.nodes.new('ShaderNodeValToRGB')
    mr = nt.nodes.new('ShaderNodeMapRange')
    mr.inputs[1].default_value = -1
    mr.inputs[2].default_value = 1
    nt.links.new(tc.outputs['Generated'], sep.inputs[0])
    nt.links.new(sep.outputs[2], mr.inputs[0])
    nt.links.new(mr.outputs[0], ramp.inputs[0])
    ramp.color_ramp.elements[0].color = (*bottom, 1)
    ramp.color_ramp.elements[1].color = (*top, 1)
    nt.links.new(ramp.outputs[0], bg.inputs[0])
    return w


def camera(dist=9.0, lens=85, target=(0, 0, 0), elev=0.0):
    cam = bpy.data.cameras.new('cam')
    cam.lens = lens
    ob = bpy.data.objects.new('cam', cam)
    bpy.context.collection.objects.link(ob)
    y = -dist * math.cos(math.radians(elev))
    z = dist * math.sin(math.radians(elev))
    ob.location = (target[0], y + target[1], z + target[2])
    look_at(ob, target)
    bpy.context.scene.camera = ob
    return ob


def look_at(ob, target):
    d = Vector(target) - ob.location
    ob.rotation_euler = d.to_track_quat('-Z', 'Y').to_euler()


def area(loc, size=4, power=400, color=(1, 1, 1), target=(0, 0, 0), size_y=None, cam_visible=False, glossy=True):
    l = bpy.data.lights.new('area', 'AREA')
    l.energy = power
    l.color = color
    l.size = size
    if size_y:
        l.shape = 'RECTANGLE'
        l.size_y = size_y
    ob = bpy.data.objects.new('area', l)
    ob.location = loc
    bpy.context.collection.objects.link(ob)
    look_at(ob, target)
    ob.visible_camera = cam_visible
    ob.visible_glossy = glossy
    return ob


def _set(b, names, value):
    for n in names:
        if n in b.inputs:
            b.inputs[n].default_value = value
            return


def material(name, color, rough=0.2, metal=0.0, trans=0.0, ior=1.45, coat=0.0, coat_rough=0.03,
             emit=None, emit_strength=0.0, sss=0.0, sss_color=None, sheen=0.0, alpha=1.0, spec=0.5):
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    b = m.node_tree.nodes.get('Principled BSDF')
    if b is None:
        b = m.node_tree.nodes.new('ShaderNodeBsdfPrincipled')
        out = m.node_tree.nodes.new('ShaderNodeOutputMaterial')
        m.node_tree.links.new(b.outputs[0], out.inputs[0])
    _set(b, ['Base Color'], (*color, 1))
    _set(b, ['Roughness'], rough)
    _set(b, ['Metallic'], metal)
    _set(b, ['Transmission Weight', 'Transmission'], trans)
    _set(b, ['IOR'], ior)
    _set(b, ['Coat Weight', 'Clearcoat'], coat)
    _set(b, ['Coat Roughness', 'Clearcoat Roughness'], coat_rough)
    _set(b, ['Specular IOR Level', 'Specular'], spec)
    _set(b, ['Alpha'], alpha)
    if emit:
        _set(b, ['Emission Color', 'Emission'], (*emit, 1))
        _set(b, ['Emission Strength'], emit_strength)
    if sss:
        _set(b, ['Subsurface Weight', 'Subsurface'], sss)
        _set(b, ['Subsurface Radius'], sss_color or (1, 1, 1))
        _set(b, ['Subsurface Scale'], 0.25)
    if sheen:
        _set(b, ['Sheen Weight', 'Sheen'], sheen)
    return m


def gradient_material(name, stops, axis='Z', lo=-1.2, hi=1.2, space='Object', emit=0.0, fresnel=None, **kw):
    """Principled material whose colour runs along one axis. stops = [(pos, rgb), ...]"""
    m = material(name, stops[0][1], **kw)
    nt = m.node_tree
    b = next(n for n in nt.nodes if n.type == 'BSDF_PRINCIPLED')
    tc = nt.nodes.new('ShaderNodeTexCoord')
    sep = nt.nodes.new('ShaderNodeSeparateXYZ')
    mr = nt.nodes.new('ShaderNodeMapRange')
    mr.inputs[1].default_value = lo
    mr.inputs[2].default_value = hi
    ramp = nt.nodes.new('ShaderNodeValToRGB')
    ramp.color_ramp.interpolation = 'EASE'
    els = ramp.color_ramp.elements
    while len(els) < len(stops):
        els.new(0.5)
    for e, (p, c) in zip(els, sorted(stops)):
        e.position = p
        e.color = (*c, 1)
    nt.links.new(tc.outputs[space], sep.inputs[0])
    nt.links.new(sep.outputs['XYZ'.index(axis)], mr.inputs[0])
    nt.links.new(mr.outputs[0], ramp.inputs[0])
    col = ramp.outputs[0]
    if fresnel:
        lw = nt.nodes.new('ShaderNodeLayerWeight')
        lw.inputs[0].default_value = fresnel[1]
        mix = nt.nodes.new('ShaderNodeMix')
        mix.data_type = 'RGBA'
        nt.links.new(lw.outputs['Facing'], mix.inputs[0])
        nt.links.new(col, mix.inputs[6])
        mix.inputs[7].default_value = (*fresnel[0], 1)
        col = mix.outputs[2]
    nt.links.new(col, b.inputs['Base Color'])
    if emit:
        key = 'Emission Color' if 'Emission Color' in b.inputs else 'Emission'
        nt.links.new(col, b.inputs[key])
        b.inputs['Emission Strength'].default_value = emit
    return m


def smooth(ob, angle=60):
    for p in ob.data.polygons:
        p.use_smooth = True
    return ob


def apply_mods(ob):
    dg = bpy.context.evaluated_depsgraph_get()
    me = bpy.data.meshes.new_from_object(ob.evaluated_get(dg))
    old = ob.data
    ob.modifiers.clear()
    ob.data = me
    return ob


def mesh_object(name, verts, faces, mat=None):
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], faces)
    me.update()
    ob = bpy.data.objects.new(name, me)
    bpy.context.collection.objects.link(ob)
    if mat:
        me.materials.append(mat)
    return ob


def lathe(name, profile, mat=None, seg=160, axis='Y'):
    """Revolve [(radius, height), ...] around the axis that points to the camera."""
    verts, faces = [], []
    n = len(profile)
    for i in range(seg):
        a = 2 * math.pi * i / seg
        for r, h in profile:
            x, z = r * math.cos(a), r * math.sin(a)
            verts.append((x, -h, z) if axis == 'Y' else (x, z, h))
    for i in range(seg):
        j = (i + 1) % seg
        for k in range(n - 1):
            faces.append((i * n + k, i * n + k + 1, j * n + k + 1, j * n + k))
    ob = mesh_object(name, verts, faces, mat)
    clean(ob)
    return smooth(ob)


def clean(ob, dist=1e-5):
    import bmesh
    bm = bmesh.new()
    bm.from_mesh(ob.data)
    bmesh.ops.remove_doubles(bm, verts=bm.verts, dist=dist)
    bmesh.ops.recalc_face_normals(bm, faces=bm.faces)
    bm.to_mesh(ob.data)
    bm.free()


def curve_shape(name, loops, depth=0.2, bevel=0.06, mat=None, res=8, y=0.0, scale=1.0, bevel_res=6):
    """Filled 2D outline(s) in the XZ plane, extruded towards the camera with a round bevel."""
    cu = bpy.data.curves.new(name, 'CURVE')
    cu.dimensions = '2D'
    cu.fill_mode = 'BOTH'
    cu.extrude = max(0.0, depth / 2 - bevel)
    cu.bevel_depth = bevel
    cu.bevel_resolution = bevel_res
    cu.resolution_u = res
    for pts in loops:
        sp = cu.splines.new('POLY')
        sp.points.add(len(pts) - 1)
        for p, (x, z) in zip(sp.points, pts):
            p.co = (x * scale, z * scale, 0, 1)
        sp.use_cyclic_u = True
    ob = bpy.data.objects.new(name, cu)
    bpy.context.collection.objects.link(ob)
    ob.rotation_euler = (math.pi / 2, 0, 0)
    ob.location = (0, y, 0)
    if mat:
        cu.materials.append(mat)
    return ob


def round_poly(pts, r, n=10):
    """Round the corners of a polygon. r is a number or one radius per corner."""
    out = []
    m = len(pts)
    for i in range(m):
        p0, p1, p2 = Vector(pts[i - 1]), Vector(pts[i]), Vector(pts[(i + 1) % m])
        rr = r[i] if isinstance(r, (list, tuple)) else r
        a, b = (p0 - p1), (p2 - p1)
        la, lb = a.length, b.length
        a.normalize(); b.normalize()
        ang = math.acos(max(-1, min(1, a.dot(b))))
        d = min(rr / math.tan(ang / 2), la * .499, lb * .499)
        s, e = p1 + a * d, p1 + b * d
        for k in range(n + 1):
            t = k / n
            q = s * (1 - t) ** 2 + p1 * 2 * t * (1 - t) + e * t ** 2
            out.append((q.x, q.y))
    return out


def rrect(w, h, r, cx=0, cz=0, n=12):
    pts = [(-w / 2, -h / 2), (w / 2, -h / 2), (w / 2, h / 2), (-w / 2, h / 2)]
    return [(x + cx, z + cz) for x, z in round_poly(pts, r, n)]


def superellipse(a, b, p=4.0, n=128):
    out = []
    for i in range(n):
        t = 2 * math.pi * i / n
        c, s = math.cos(t), math.sin(t)
        out.append((a * math.copysign(abs(c) ** (2 / p), c), b * math.copysign(abs(s) ** (2 / p), s)))
    return out


def pillow(name, outline, depth=0.9, mat=None, rings=28, power=2.4, back=0.75, y=0.0, edge=0.0):
    """A soft cushion: the outline shrinks to its centre while the surface bulges out."""
    n = len(outline)
    cx = sum(p[0] for p in outline) / n
    cz = sum(p[1] for p in outline) / n
    verts, faces = [], []

    def ring(side):
        start = len(verts)
        for k in range(rings + 1):
            t = k / rings * math.pi / 2
            s = math.cos(t) ** (2 / power)
            h = math.sin(t) ** (2 / power)
            d = (depth / 2) * (1 if side < 0 else back) * h + edge
            for (x, z) in outline:
                verts.append((cx + (x - cx) * s, y + side * d, cz + (z - cz) * s))
        return start
    f = ring(-1)
    b = ring(1)
    for base, flip in ((f, False), (b, True)):
        for k in range(rings):
            for i in range(n):
                j = (i + 1) % n
                q = (base + k * n + i, base + k * n + j, base + (k + 1) * n + j, base + (k + 1) * n + i)
                faces.append(q if not flip else q[::-1])
    if edge:
        for i in range(n):
            j = (i + 1) % n
            faces.append((f + i, b + i, b + j, f + j))
    ob = mesh_object(name, verts, faces, mat)
    clean(ob, 1e-4)
    return smooth(ob)


def sphere(name, r=0.2, loc=(0, 0, 0), mat=None, seg=64):
    prof = [(r * math.sin(math.pi * k / 40), r * math.cos(math.pi * k / 40)) for k in range(41)]
    ob = lathe(name, prof, mat, seg=seg)
    ob.location = loc
    return ob


def tube(name, pts, r=0.08, mat=None, cyclic=False, taper=None):
    cu = bpy.data.curves.new(name, 'CURVE')
    cu.dimensions = '3D'
    cu.bevel_depth = r
    cu.bevel_resolution = 10
    cu.use_fill_caps = True
    sp = cu.splines.new('NURBS' if len(pts) > 3 else 'POLY')
    sp.points.add(len(pts) - 1)
    for i, (p, q) in enumerate(zip(sp.points, pts)):
        p.co = (*q, 1)
        if taper:
            p.radius = taper[i]
    if sp.type == 'NURBS':
        sp.order_u = 4
        sp.use_endpoint_u = not cyclic
        cu.resolution_u = 24
    sp.use_cyclic_u = cyclic
    ob = bpy.data.objects.new(name, cu)
    bpy.context.collection.objects.link(ob)
    if mat:
        cu.materials.append(mat)
    return ob


def group(name, objs):
    e = bpy.data.objects.new(name, None)
    bpy.context.collection.objects.link(e)
    for o in objs:
        o.parent = e
    return e


def bevel_mod(ob, width=0.04, segments=5):
    m = ob.modifiers.new('bevel', 'BEVEL')
    m.width = width
    m.segments = segments
    m.limit_method = 'ANGLE'
    return ob


def to_mesh(ob):
    dg = bpy.context.evaluated_depsgraph_get()
    ev = ob.evaluated_get(dg)
    me = bpy.data.meshes.new_from_object(ev)
    n = bpy.data.objects.new(ob.name + '_m', me)
    n.matrix_world = ob.matrix_world.copy()
    bpy.context.collection.objects.link(n)
    bpy.data.objects.remove(ob)
    return n


def render(path):
    bpy.context.scene.render.filepath = path
    bpy.ops.render.render(write_still=True)


def softbox(loc, w, h, strength=6.0, color=(1, 1, 1), target=(0, 0, 0), soft=3.0):
    """A light panel whose edges fade out, so reflections look like brushed light and not like stickers."""
    me = bpy.data.meshes.new('softbox')
    me.from_pydata([(-.5, -.5, 0), (.5, -.5, 0), (.5, .5, 0), (-.5, .5, 0)], [], [(0, 1, 2, 3)])
    uv = me.uv_layers.new(name='uv')
    for l, c in zip(uv.data, [(-1, -1), (1, -1), (1, 1), (-1, 1)]):
        l.uv = c
    ob = bpy.data.objects.new('softbox', me)
    bpy.context.collection.objects.link(ob)
    ob.scale = (w, h, 1)
    ob.location = loc
    look_at(ob, target)
    m = bpy.data.materials.new('softbox')
    m.use_nodes = True
    nt = m.node_tree
    nt.nodes.clear()
    out = nt.nodes.new('ShaderNodeOutputMaterial')
    em = nt.nodes.new('ShaderNodeEmission')
    em.inputs[0].default_value = (*color, 1)
    uvn = nt.nodes.new('ShaderNodeUVMap')
    uvn.uv_map = 'uv'
    sep = nt.nodes.new('ShaderNodeSeparateXYZ')
    nt.links.new(uvn.outputs[0], sep.inputs[0])

    def math_node(op, a, b=None):
        n = nt.nodes.new('ShaderNodeMath')
        n.operation = op
        for i, v in enumerate((a, b)):
            if v is None:
                continue
            if isinstance(v, (int, float)):
                n.inputs[i].default_value = v
            else:
                nt.links.new(v, n.inputs[i])
        return n.outputs[0]
    fx = math_node('SUBTRACT', 1.0, math_node('POWER', math_node('ABSOLUTE', sep.outputs[0]), soft))
    fy = math_node('SUBTRACT', 1.0, math_node('POWER', math_node('ABSOLUTE', sep.outputs[1]), soft))
    f = math_node('MULTIPLY', math_node('MAXIMUM', math_node('MULTIPLY', fx, fy), 0.0), strength)
    nt.links.new(f, em.inputs[1])
    nt.links.new(em.outputs[0], out.inputs[0])
    me.materials.append(m)
    ob.visible_camera = False
    ob.visible_shadow = False
    return ob


def glass_shell(name, tint, rough=0.03, ior=1.22, rim=(1, 1, 1), rim_strength=0.6, rim_width=0.18):
    """Clear tinted glass with a bright fresnel edge."""
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    nt = m.node_tree
    nt.nodes.clear()
    out = nt.nodes.new('ShaderNodeOutputMaterial')
    b = nt.nodes.new('ShaderNodeBsdfPrincipled')
    _set(b, ['Base Color'], (*tint, 1))
    _set(b, ['Transmission Weight', 'Transmission'], 1.0)
    _set(b, ['Roughness'], rough)
    _set(b, ['IOR'], ior)
    _set(b, ['Coat Weight', 'Clearcoat'], 1.0)
    _set(b, ['Coat Roughness', 'Clearcoat Roughness'], 0.05)
    lw = nt.nodes.new('ShaderNodeLayerWeight')
    lw.inputs[0].default_value = rim_width
    pw = nt.nodes.new('ShaderNodeMath')
    pw.operation = 'POWER'
    pw.inputs[1].default_value = 1.8
    nt.links.new(lw.outputs['Facing'], pw.inputs[0])
    mu = nt.nodes.new('ShaderNodeMath')
    mu.operation = 'MULTIPLY'
    mu.inputs[1].default_value = rim_strength
    nt.links.new(pw.outputs[0], mu.inputs[0])
    _set(b, ['Emission Color', 'Emission'], (*rim, 1))
    nt.links.new(mu.outputs[0], b.inputs['Emission Strength'])
    nt.links.new(b.outputs[0], out.inputs[0])
    return m
