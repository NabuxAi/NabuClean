# The ten NabuClean objects. All shapes are our own.
import math, bpy
from mathutils import Vector
from lib import *

WHITE = (0.93, 0.92, 0.98)


def emblem(tint, tint2=None, glow=0.05):
    """Satin white plastic that takes a little of the body colour towards the bottom."""
    return gradient_material('emblem', [(0.0, tint2 or tint), (0.60, tuple(.45 * t + .47 for t in tint)), (1.0, (0.93, 0.93, 0.97))],
                             axis='Y', lo=-0.8, hi=0.8, rough=0.36, coat=0.30, coat_rough=0.22, emit=glow, spec=0.4)


def body(name, dark, mid, light, rim, lo=-1.3, hi=1.3, trans=0.0, emit=0.05, axis='Z', rough=0.16, edge=0.24):
    return gradient_material(name, [(0.0, dark), (0.52, mid), (1.0, light)], axis=axis, lo=lo, hi=hi,
                             rough=rough, coat=1.0, coat_rough=0.045, trans=trans, ior=1.45, emit=emit,
                             fresnel=(rim, edge), spec=0.5)


def lights(key=(1, 1, 1), rimc=(1, 1, 1), fill=(1, 1, 1), kp=230, rp=330, fp=70, bp=190):
    softbox((-1.6, -5.2, 6.4), 6.4, 3.4, 5.2, key)                 # wide window, above
    softbox((5.0, -3.6, 2.6), 0.8, 6.0, 4.2, key, soft=2.0)                  # tall strip, right
    softbox((-5.6, -1.6, 0.6), 1.8, 6.0, 2.6, rimc)                # tall strip, left
    softbox((0.4, -3.6, -5.6), 6.5, 2.4, 3.2, fill)                # glow from below
    area((-3.0, -4.6, 5.0), 3.0, kp, key)
    area((-5.0, 2.4, 1.4), 2.2, rp, rimc, size_y=5)
    area((5.0, 2.4, 0.6), 2.2, rp, rimc, size_y=5)
    area((0, -3.0, -5.0), 4.2, bp, fill, size_y=2.0)
    area((0, -9.5, 0.2), 6.0, fp, (1, 1, 1), glossy=False)     # no mirror image of this one


def disc_cleanup():
    """A glass turbine: green lens, white fan with curved blades."""
    g = body('glass_green', (0.0, 0.055, 0.006), (0.004, 0.26, 0.022), (0.05, 0.62, 0.08), (0.42, 1.0, 0.38))
    prof = [(0, .50), (.55, .49), (.95, .44), (1.22, .34), (1.42, .19), (1.52, .03), (1.55, -.10), (1.50, -.24),
            (1.34, -.36), (1.0, -.44), (.5, -.48), (0, -.49)]
    base = lathe('base', catmull(prof, 8), g)
    ring = lathe('ring', torus_profile(1.30, 0.045), material('ring', (0.35, 1, 0.42), rough=.1, coat=1, emit=(0.25, 1, .3), emit_strength=.25))
    ring.location.y = -.335
    em = emblem((0.62, 0.95, 0.66), (0.30, 0.80, 0.42))
    dish = lathe('dish', catmull([(0, .60), (.42, .595), (.70, .56), (.80, .50), (.83, .42), (.80, .34), (.6, .30), (0, .30)], 6),
                 material('dish', (0.80, .97, .83), rough=.35, coat=.4, coat_rough=.2, emit=(.5, 1, .6), emit_strength=.06))
    blades = []
    dark = material('slot', (0.012, 0.30, 0.05), rough=.3, coat=.6)
    for k in range(6):
        a0 = 2 * math.pi * k / 6
        inner, outer = [], []
        for i in range(17):
            t = i / 16
            r = .22 + .46 * t
            a = a0 + 1.05 * t ** 1.15
            w = (.030 + .085 * math.sin(math.pi * min(1, t * 1.02)) ** .8)
            inner.append((r * math.cos(a - w / r), r * math.sin(a - w / r)))
            outer.append((r * math.cos(a + w / r), r * math.sin(a + w / r)))
        c = curve_shape(f'slot{k}', [round_poly(inner + outer[::-1], .02, 2)], depth=.05, bevel=.012, mat=dark, y=-.578)
        blades.append(c)
    hub = lathe('hub', catmull([(0, .74), (.09, .73), (.16, .69), (.185, .62), (.17, .56), (0, .55)], 6),
                material('hub', (0.95, 1, .96), rough=.22, coat=.8, emit=(.6, 1, .7), emit_strength=.08))
    fan = group('fan', [dish, hub] + blades)
    coat = coated(lathe('coat', catmull([(0, .56), (.95, .53), (1.30, .43), (1.54, .25), (1.68, .03), (1.71, -.12), (1.66, -.28), (1.48, -.42), (1.0, -.52), (0, -.56)], 8),
                 glass_shell('coat', (.80, 1, .76), rim=(.55, 1, .45), rim_strength=.75)))
    for o in (dish, hub, *blades):
        o.location.y -= .035
    return group('root', [base, ring, fan, coat]), {'spin': fan}


def shield():
    """A glass shield with a check mark."""
    g = body('glass_pink', (0.07, 0.0, 0.035), (0.42, 0.0, 0.17), (0.95, 0.04, 0.42), (1.0, 0.45, 0.85))
    right = []
    for i in range(41):                                   # top edge, centre to right shoulder
        x = 1.22 * i / 40
        right.append((x, 1.16 + .17 * math.cos(math.pi / 2 * x / 1.22) ** 2 - .10 * (x / 1.22) ** 6))
    for i in range(1, 61):                                # right side down to the point
        u = i / 60
        z = 1.06 - 2.72 * u
        v = max(0.0, (0.35 - z) / 2.01)
        right.append((1.22 * max(0.0, 1 - v ** 2.35) ** .92, z))
    pts = right[:-1] + [(0, right[-1][1])] + [(-x, z) for x, z in right[1:-1][::-1]]
    out = smooth_loop([(x, z + .12) for x, z in pts], 5)[::-1]
    b = pillow('body', out, depth=1.0, mat=g, power=2.9, back=.8, edge=.06)
    inner = [(x * .80, z * .80 + .02) for x, z in out]
    rim = curve_shape('rim', [inner, [(x * .955, z * .955 + .004) for x, z in inner]], depth=.05, bevel=.018,
                      mat=material('rimp', (1, .30, .72), rough=.12, coat=1, emit=(1, .2, .65), emit_strength=.35), y=-.505)
    em = emblem((1.0, 0.72, 0.90), (1.0, 0.45, 0.80))
    chk = curve_shape('check', [round_poly([(-.70, .02), (-.50, .22), (-.16, -.12), (.52, .60), (.74, .39), (-.155, -.53)],
                                           [.09, .09, .05, .09, .09, .10], 8)], depth=.26, bevel=.085, mat=em, y=-.58)
    coat = coated(pillow('coat', [(x * 1.105, (z - .06) * 1.095 + .06) for x, z in out], depth=1.12, mat=glass_shell('coat', (1, .80, .95), rim=(1, .50, .86), rim_strength=.75), power=2.9, back=.85, edge=.07))
    chk.location.y -= .05
    return group('root', [b, chk, rim, coat]), {}


def gauge():
    """A glass speed gauge with a white scale and needle."""
    g = body('glass_orange', (0.10, 0.010, 0.0), (0.62, 0.085, 0.0), (1.0, 0.30, 0.015), (1.0, 0.72, 0.30))
    out = superellipse(1.50, 1.40, 3.1, 160)
    b = pillow('body', out, depth=1.05, mat=g, power=3.0, back=.8, edge=.05)
    em = emblem((1.0, 0.86, 0.66), (1.0, 0.62, 0.30))
    parts = [b]
    a0, a1 = math.radians(218), math.radians(-38)
    n = 9
    for i in range(n):
        a = a0 + (a1 - a0) * i / (n - 1)
        big = i % 2 == 0
        r0, r1 = (.80, 1.04) if big else (.90, 1.03)
        w = .052 if big else .034
        d = Vector((math.cos(a), math.sin(a)))
        p = Vector((-d.y, d.x)) * w
        pts = [d * r0 - p, d * r1 - p, d * r1 + p, d * r0 + p]
        parts.append(curve_shape(f'tick{i}', [round_poly([(q.x, q.y - .10) for q in pts], w * .95, 6)],
                                 depth=.10, bevel=.03, mat=em, y=-.545))
    needle = curve_shape('needle', [round_poly([(-.115, -.02), (-.05, .86), (.05, .86), (.115, -.02), (.0, -.14)], [.05, .045, .045, .05, .08], 8)],
                         depth=.17, bevel=.055, mat=em, y=0)
    hub = lathe('hub', catmull([(0, .16), (.12, .155), (.21, .11), (.245, .02), (.22, -.06), (0, -.07)], 6), em)
    piv = group('pivot', [needle, hub])
    piv.location = (0, -.62, -.10)
    piv.rotation_euler = (0, math.radians(38), 0)
    parts.append(piv)
    for o in parts[1:]:
        o.location.y -= .045
    parts.append(coated(pillow('coat', [(x * 1.095, z * 1.10) for x, z in out], depth=1.15, mat=glass_shell('coat', (1, .90, .74), rim=(1, .74, .34), rim_strength=.75), power=3.0, back=.85, edge=.06)))
    return group('root', parts), {'needle': piv}


def appgrid():
    """A blue glass hexagon that carries four app tiles."""
    g = body('glass_blue', (0.0, 0.004, 0.16), (0.0, 0.055, 0.72), (0.05, 0.48, 1.0), (0.45, 0.86, 1.0))
    hexa = [(1.62 * math.sin(math.pi / 3 * k), 1.62 * math.cos(math.pi / 3 * k)) for k in range(6)]
    out = round_poly(hexa[::-1], .50, 18)
    b = pillow('body', out, depth=1.0, mat=g, power=3.2, back=.8, edge=.08)
    em = emblem((0.80, 0.92, 1.0), (0.42, 0.72, 1.0))
    parts = [b]
    s, d = .50, .335
    for i, (x, z) in enumerate([(-d, d), (-d, -d), (d, -d)]):
        parts.append(curve_shape(f'tile{i}', [rrect(s, s, .15, x, z - .02)], depth=.22, bevel=.075, mat=em, y=-.57))
    q = curve_shape('tile3', [rrect(.46, .46, .13, 0, 0)], depth=.22, bevel=.075,
                    mat=emblem((0.70, 1.0, 1.0), (0.30, 0.90, 1.0), glow=.22), y=0)
    q.rotation_euler = (math.pi / 2, math.radians(45), 0)
    q.location = (d + .02, -.60, d)
    parts.append(q)
    for o in parts[1:]:
        o.location.y -= .045
    parts.append(coated(pillow('coat', [(x * 1.095, z * 1.095) for x, z in out], depth=1.12, mat=glass_shell('coat', (.78, .93, 1), rim=(.42, .82, 1), rim_strength=.75), power=3.2, back=.85, edge=.09)))
    return group('root', parts), {'loose': q}


def folder():
    """A teal glass folder with papers inside."""
    back_m = body('glass_teal_back', (0.0, 0.06, 0.05), (0.0, 0.22, 0.17), (0.02, 0.50, 0.38), (0.35, 1.0, 0.82))
    front_m = body('glass_teal', (0.0, 0.085, 0.07), (0.0, 0.33, 0.25), (0.06, 0.80, 0.60), (0.50, 1.0, 0.86))
    back = [(-1.45, -1.02), (1.45, -1.02), (1.45, .92), (.02, .92), (-.22, 1.22), (-1.45, 1.22)]
    b = curve_shape('back', [round_poly(back, [.24, .24, .24, .16, .16, .24], 14)], depth=.34, bevel=.13, mat=back_m, y=.22, bevel_res=10)
    paper = material('paper', (0.94, 1.0, 0.98), rough=.45, coat=.2, emit=(.7, 1, .92), emit_strength=.10)
    paper2 = material('paper2', (0.74, 0.97, 0.90), rough=.45, coat=.2, emit=(.5, 1, .85), emit_strength=.08)
    p1 = curve_shape('p1', [rrect(2.15, 1.7, .13, 0, 0)], depth=.06, bevel=.022, mat=paper2)
    p1.rotation_euler = (math.pi / 2, math.radians(-7), 0)
    p1.location = (.20, .04, .30)
    p2 = curve_shape('p2', [rrect(2.15, 1.7, .13, 0, 0)], depth=.06, bevel=.022, mat=paper)
    p2.rotation_euler = (math.pi / 2, math.radians(4), 0)
    p2.location = (-.08, -.06, .16)
    fp = round_poly([(-1.52, -1.04), (1.52, -1.04), (1.60, .52), (-1.60, .52)], [.30, .30, .24, .24], 18)
    f = pillow('front', smooth_loop(fp, 2, 240)[::-1], depth=.62, mat=front_m, power=4.6, back=.7, edge=.05)
    f.location = (0, -.32, .02)
    f.rotation_euler = (-math.radians(9), 0, 0)
    line = curve_shape('line', [rrect(.62, .11, .05, 0, 0)], depth=.05, bevel=.018,
                       mat=emblem((0.8, 1, .95), (.6, 1, .9), glow=.2))
    line.location = (.92, -.715, -.62)
    line.rotation_euler = (math.pi / 2 - math.radians(9), 0, 0)
    cp = smooth_loop([(x * 1.055, (z + .26) * 1.09 - .26) for x, z in fp], 2, 240)[::-1]
    coat = coated(pillow('coat', cp, depth=.80, mat=glass_shell('coat', (.80, 1, .93), rim=(.45, 1, .82), rim_strength=.75), power=4.6, back=.7, edge=.05))
    coat.location = (0, -.32, .02)
    coat.rotation_euler = (-math.radians(9), 0, 0)
    line.location.y -= .06
    return group('root', [b, p1, p2, f, line, coat]), {'p1': p1, 'p2': p2}


def lens():
    """A violet magnifier that looks at a small planet system of bubbles."""
    ring_m = body('glass_violet', (0.035, 0.0, 0.16), (0.17, 0.015, 0.62), (0.45, 0.16, 1.0), (0.80, 0.62, 1.0))
    ring = lathe('ring', torus_profile(1.12, .235, squash=1.25), ring_m)
    inner = lathe('inner', torus_profile(.895, .045), material('inner', (.86, .78, 1), rough=.15, coat=1, emit=(.7, .5, 1), emit_strength=.5))
    inner.location.y = -.17
    glass = lathe('glass', catmull([(0, .10), (.5, .075), (.86, .0), (.86, -.10), (0, -.12)], 6),
                  gradient_material('lens', [(0, (.05, .0, .22)), (1, (.30, .08, .80))], axis='Z', lo=-.9, hi=.9, rough=.08, coat=1, emit=.16, spec=.6))
    glass.location.y = .10
    handle = tube('handle', [(.86, .02, -.86), (1.10, .02, -1.10), (1.40, .02, -1.40), (1.72, .02, -1.72)], .24, ring_m)
    cap = tube('cap', [(.93, .0, -.93), (1.02, .0, -1.02), (1.06, .0, -1.06), (1.12, .0, -1.12)], .285,
               emblem((0.92, 0.86, 1.0), (.75, .55, 1)))
    b1 = sphere('b1', .37, (-.20, -.26, .14), body('b1m', (.35, .0, .32), (.85, .05, .72), (1, .45, .95), (1, .8, 1), lo=-.37, hi=.37, emit=.14))
    b2 = sphere('b2', .215, (.40, -.24, -.20), body('b2m', (.02, .10, .55), (.10, .42, 1), (.55, .85, 1), (.8, 1, 1), lo=-.22, hi=.22, emit=.14))
    b3 = sphere('b3', .125, (.26, -.22, .44), body('b3m', (.5, .4, .7), (.85, .8, 1), (1, 1, 1), (1, 1, 1), lo=-.13, hi=.13, emit=.12))
    b4 = sphere('b4', .095, (-.36, -.22, -.44), body('b4m', (.5, .2, .0), (1, .6, .1), (1, .85, .5), (1, 1, .8), lo=-.1, hi=.1, emit=.14))
    dome = coated(lathe('dome', catmull([(0, .52), (.30, .49), (.58, .38), (.78, .22), (.90, .02), (.86, -.02), (0, -.02)], 8), glass_shell('dome', (.93, .90, 1), rim=(.75, .55, 1), rim_strength=.7, ior=1.12)))
    coat = coated(lathe('coat', torus_profile(1.12, .30, squash=1.25), glass_shell('coat', (.90, .82, 1), rim=(.72, .50, 1), rim_strength=.7)))
    root = group('root', [ring, inner, glass, handle, cap, b1, b2, b3, b4, dome, coat])
    root.location = (-.22, 0, .22)
    return group('root2', [root]), {'b1': b1, 'b2': b2, 'b3': b3, 'b4': b4}


def cloud():
    """A sky-blue glass cloud with an arrow that brings files home."""
    g = body('glass_sky', (0.0, 0.055, 0.36), (0.015, 0.30, 0.90), (0.32, 0.78, 1.0), (0.75, 0.96, 1.0), lo=-1.0, hi=1.2)
    blobs = [((-.86, 0, -.22), .66), ((-.10, 0, .32), .95), ((.84, 0, -.02), .76)] + [((-1.05 + .19 * i, 0, -.40), .56) for i in range(12)]
    objs = []
    for i, (p, r) in enumerate(blobs):
        s = sphere(f'c{i}', r, p, None, seg=48)
        s.scale = (1, .74, 1)
        objs.append(s)
    bpy.context.view_layer.update()
    ctx = bpy.context
    for o in ctx.view_layer.objects:
        o.select_set(False)
    for o in objs:
        o.select_set(True)
    ctx.view_layer.objects.active = objs[0]
    bpy.ops.object.join()
    c = objs[0]
    m = c.modifiers.new('r', 'REMESH')
    m.mode = 'VOXEL'
    m.voxel_size = .035
    sm = c.modifiers.new('s', 'SMOOTH')
    sm.iterations = 22
    sm.factor = .55
    c = to_mesh(c)
    c.data.materials.clear()
    c.data.materials.append(g)
    smooth(c)
    em = emblem((0.82, 0.95, 1.0), (.55, .85, 1))
    arrow = curve_shape('arrow', [round_poly([(-.115, .52), (.115, .52), (.115, -.02), (.40, -.02), (0, -.50), (-.40, -.02), (-.115, -.02)],
                                             [.09, .09, .05, .10, .10, .10, .05], 8)], depth=.22, bevel=.075, mat=em, y=-.80)
    arrow.location.z = -.05
    c2 = bpy.data.objects.new('coat', c.data.copy())
    bpy.context.collection.objects.link(c2)
    c2.data.materials.clear()
    c2.data.materials.append(glass_shell('coat', (.84, .96, 1), rim=(.60, .92, 1), rim_strength=.75))
    c2.matrix_world = c.matrix_world.copy()
    moved = [v.co + v.normal * .075 for v in c2.data.vertices]
    for v, co in zip(c2.data.vertices, moved):
        v.co = co
    c2.data.update()
    coated(c2)
    arrow.location.y -= .06
    root = group('root', [c, c2, arrow])
    return root, {'arrow': arrow}


def monitor():
    """The checkup: a magenta screen with a sparkle and an orbit ring."""
    shell = body('shell', (0.30, 0.0, 0.17), (0.92, 0.01, 0.50), (1.0, 0.36, 0.72), (1.0, 0.72, 0.95), lo=-1.1, hi=1.1, emit=.08)
    out = superellipse(1.72, 1.10, 6.0, 200)
    b = pillow('shell', out, depth=.46, mat=shell, power=4.2, back=1.0, edge=.05)
    screen = gradient_material('screen', [(0, (0.20, 0.0, 0.22)), (.45, (0.80, 0.0, 0.48)), (1, (1.0, 0.50, 0.80))], axis='Y', lo=-1.0, hi=1.0,
                               rough=.07, coat=1, coat_rough=.015, emit=.16, spec=.7)
    sc = curve_shape('screen', [superellipse(1.55, .94, 6.5, 200)], depth=.10, bevel=.035, mat=screen, y=-.262, bevel_res=8)
    metal = gradient_material('stand', [(0, (.50, .42, .86)), (.6, (.80, .76, .98)), (1, (.95, .93, 1))], axis='Z', lo=-1.95, hi=-1.0, rough=.22, coat=.8, emit=.07)
    neck = pillow('neck', [(x, z - 1.42) for x, z in round_poly([(-.44, -.46), (.44, -.46), (.36, .50), (-.36, .50)], .05, 6)], depth=.26, mat=metal, power=6, back=1)
    neck.location.y = .16
    foot = lathe('foot', catmull([(0, .06), (.55, .055), (.80, .03), (.86, -.02), (.82, -.06), (0, -.07)], 6), metal, axis='Z')
    foot.scale = (1, .62, 1)
    foot.location = (0, .12, -1.90)
    em = emblem((1.0, 0.80, 0.95), (1.0, 0.62, 0.90), glow=.20)

    def star(r, k=.30, n=22):
        pts = []
        for q in range(4):
            a, b2 = math.pi / 2 * q, math.pi / 2 * (q + 1)
            p0, p1 = Vector((math.cos(a), math.sin(a))) * r, Vector((math.cos(b2), math.sin(b2))) * r
            c = (Vector((math.cos(a), math.sin(a))) + Vector((math.cos(b2), math.sin(b2)))) * r * k * .5
            for i in range(n):
                t = i / n
                v = p0 * (1 - t) ** 2 + c * 2 * t * (1 - t) + p1 * t ** 2
                pts.append((v.x, v.y))
        return pts
    s1 = curve_shape('star', [star(.66)], depth=.20, bevel=.045, mat=em, y=0)
    s1.location = (-.10, -.44, .02)
    s2 = curve_shape('star2', [star(.27)], depth=.14, bevel=.028, mat=em, y=0)
    s2.location = (.66, -.44, .42)
    s3 = curve_shape('star3', [star(.18)], depth=.12, bevel=.020, mat=em, y=0)
    s3.location = (.52, -.42, -.44)
    pts = [(2.06 * math.cos(t), 1.0 * math.sin(t), 0) for t in [2 * math.pi * i / 40 for i in range(40)]]
    orb = tube('orbit', pts, .050, gradient_material('orbit', [(0, (.62, .40, 1)), (.5, (.95, .90, 1)), (1, (1, .60, .92))], axis='X', lo=-2, hi=2, rough=.14, coat=1, emit=.12), cyclic=True)
    orb.rotation_euler = (math.radians(12), math.radians(-13), 0)
    orb.location = (0, 0, -.12)
    ball = sphere('ball', .165, (0, 0, 0), body('ballm', (.35, .30, .75), (.80, .76, 1), (1, 1, 1), (1, 1, 1), lo=-.17, hi=.17, emit=.10))
    a = math.radians(-62)
    ball.parent = orb
    ball.location = (2.06 * math.cos(a), 1.0 * math.sin(a), 0)
    coat = coated(pillow('coat', superellipse(1.80, 1.18, 6.0, 200), depth=.74, mat=glass_shell('coat', (1, .84, .97), rim=(1, .55, .92), rim_strength=.7), power=4.2, back=.9, edge=.05))
    for o in (s1, s2, s3):
        o.location.y -= .06
    root = group('root', [b, sc, neck, foot, s1, s2, s3, orb, coat])
    root.location.z = .42
    return group('root2', [root]), {'orb': orb, 'ball': ball, 's1': s1, 's2': s2, 's3': s3}


def window():
    """A cyan glass window of a program, with a gear that keeps it running."""
    g = body('glass_cyan', (0.0, 0.035, 0.085), (0.0, 0.22, 0.38), (0.01, 0.66, 0.84), (0.50, 0.97, 1.0))
    out = superellipse(1.66, 1.32, 5.0, 180)
    b = pillow('body', out, depth=.94, mat=g, power=3.5, back=.8, edge=.07)
    em = emblem((0.80, 0.98, 1.0), (0.42, 0.90, 1.0))
    soft = gradient_material('soft', [(0, (.02, .42, .60)), (1, (.30, .84, .98))], axis='X', lo=-.6, hi=.6, rough=.3, coat=.5, emit=.10)
    bar = curve_shape('bar', [rrect(2.46, .36, .16, 0, .74)], depth=.16, bevel=.06, mat=em, y=-.555)
    parts = [b, bar]
    for i, c in enumerate(((1.0, .22, .20), (1.0, .66, .05), (.10, .78, .30))):
        d = lathe(f'dot{i}', catmull([(0, .05), (.05, .046), (.078, .02), (.082, -.02), (0, -.03)], 6), material(f'dotm{i}', c, rough=.2, coat=.8, emit=c, emit_strength=.18))
        d.location = (-1.02 + .235 * i, -.66, .74)
        parts.append(d)
    for i, (w, z) in enumerate(((1.10, .27), (.82, .00), (.96, -.27))):
        parts.append(curve_shape(f'line{i}', [rrect(w, .135, .066, -1.16 + w / 2, z - .03)], depth=.10, bevel=.04, mat=soft, y=-.56))
    teeth, pts = 8, []
    for i in range(teeth):
        a = 2 * math.pi * i / teeth
        for da, r in ((-.30, .515), (-.185, .70), (.185, .70), (.30, .515)):
            q = a + da * 2 * math.pi / teeth
            pts.append((r * math.sin(q), r * math.cos(q)))
    ring = [(.215 * math.cos(2 * math.pi * k / 48), .215 * math.sin(2 * math.pi * k / 48)) for k in range(48)]
    wheel = curve_shape('gear', [round_poly(pts[::-1], .06, 6), ring], depth=.30, bevel=.085, mat=em, y=0)
    piv = group('pivot', [wheel])
    piv.location = (.60, -.70, -.40)
    for o in parts[1:]:
        o.location.y -= .045
    parts.append(piv)
    parts.append(coated(pillow('coat', [(x * 1.09, z * 1.105) for x, z in out], depth=1.08, mat=glass_shell('coat', (.78, .97, 1), rim=(.42, .95, 1), rim_strength=.75), power=3.5, back=.85, edge=.08)))
    return group('root', parts), {'gear': piv}


def wand():
    """A golden glass star on a satin wand, with sparks around it."""
    g = body('glass_gold', (0.20, 0.055, 0.0), (0.86, 0.33, 0.0), (1.0, 0.72, 0.05), (1.0, 0.93, 0.50))
    pts = []
    for i in range(10):
        a = math.pi / 2 - math.pi * i / 5 + math.radians(9)
        r = 1.42 if i % 2 == 0 else .84
        pts.append((r * math.cos(a), r * math.sin(a)))
    out = smooth_loop(round_poly(pts, [.30 if i % 2 == 0 else .34 for i in range(10)], 10), 3, 260)[::-1]
    b = pillow('body', out, depth=1.10, mat=g, power=2.5, back=.8, edge=.05)
    em = emblem((1.0, 0.95, 0.78), (1.0, 0.80, 0.42))

    def spark(r, k=.30, n=22):
        o = []
        for q in range(4):
            a, c2 = math.pi / 2 * q, math.pi / 2 * (q + 1)
            p0, p1 = Vector((math.cos(a), math.sin(a))) * r, Vector((math.cos(c2), math.sin(c2))) * r
            c = (Vector((math.cos(a), math.sin(a))) + Vector((math.cos(c2), math.sin(c2)))) * r * k * .5
            for i in range(n):
                t = i / n
                v = p0 * (1 - t) ** 2 + c * 2 * t * (1 - t) + p1 * t ** 2
                o.append((v.x, v.y))
        return o
    mid = curve_shape('mid', [spark(.60, .34)], depth=.22, bevel=.055, mat=em, y=-.66)
    stick_m = gradient_material('stick', [(0, (.62, .50, .92)), (.5, (.90, .87, 1)), (1, (1, .98, 1))], axis='Z', lo=-2.6, hi=-.6, rough=.24, coat=.8, emit=.08)
    stick = tube('stick', [(.70, .12, -.86), (.98, .12, -1.22), (1.30, .12, -1.62), (1.66, .12, -2.07)], .165, stick_m)
    cap = tube('cap', [(1.50, .12, -1.87), (1.58, .12, -1.97), (1.66, .12, -2.07), (1.75, .12, -2.18)], .200, g)
    neck = tube('neck', [(.72, .12, -.89), (.80, .12, -.99), (.86, .12, -1.07), (.92, .12, -1.14)], .215, g)
    s1 = curve_shape('star', [spark(.34)], depth=.16, bevel=.030, mat=em, y=0)
    s1.location = (1.62, -.30, .92)
    s2 = curve_shape('star2', [spark(.21)], depth=.13, bevel=.020, mat=em, y=0)
    s2.location = (-1.52, -.34, -.94)
    s3 = curve_shape('star3', [spark(.15)], depth=.11, bevel=.015, mat=em, y=0)
    s3.location = (-1.46, -.10, 1.24)
    coat = coated(pillow('coat', [(x * 1.10, z * 1.10) for x, z in out], depth=1.24, mat=glass_shell('coat', (1, .95, .74), rim=(1, .84, .38), rim_strength=.75), power=2.5, back=.85, edge=.06))
    mid.location.y -= .05
    root = group('root', [b, mid, stick, cap, neck, s1, s2, s3, coat])
    root.location = (-.16, 0, .40)
    return group('root2', [root]), {'spark': root, 's1': s1, 's2': s2, 's3': s3}


def coated(ob):
    ob.visible_shadow = False
    ob.visible_diffuse = False
    return ob


def catmull(pts, n=6):
    out = []
    P = [pts[0]] + list(pts) + [pts[-1]]
    for i in range(1, len(P) - 2):
        p0, p1, p2, p3 = P[i - 1], P[i], P[i + 1], P[i + 2]
        for k in range(n):
            t = k / n
            out.append(tuple(.5 * ((2 * p1[d]) + (-p0[d] + p2[d]) * t + (2 * p0[d] - 5 * p1[d] + 4 * p2[d] - p3[d]) * t * t
                                   + (-p0[d] + 3 * p1[d] - 3 * p2[d] + p3[d]) * t ** 3) for d in (0, 1)))
    out.append(pts[-1])
    return [(max(0, a), b) for a, b in out]


def smooth_loop(pts, rounds=4, n=220):
    # even spacing first, then a few rounds of neighbour averaging: soft corners, same shape
    P = [Vector(p) for p in pts]
    seg = [(P[(i + 1) % len(P)] - P[i]).length for i in range(len(P))]
    total = sum(seg)
    out, i, acc = [], 0, 0.0
    for k in range(n):
        d = total * k / n
        while acc + seg[i] < d:
            acc += seg[i]
            i += 1
        t = (d - acc) / max(seg[i], 1e-9)
        out.append(P[i].lerp(P[(i + 1) % len(P)], t))
    for _ in range(rounds):
        out = [(out[k - 1] + out[k] * 2 + out[(k + 1) % n]) / 4 for k in range(n)]
    return [(p.x, p.y) for p in out]


def torus_profile(R, r, squash=1.0, n=40):
    return [(R + r * math.cos(2 * math.pi * k / n), r * squash * math.sin(2 * math.pi * k / n)) for k in range(n + 1)]


SCENES = {
    'cleanup': (disc_cleanup, dict(key=(1, 1, .97), rimc=(.55, 1, .55), fill=(.25, 1, .35)), 9.0),
    'protection': (shield, dict(key=(1, .97, 1), rimc=(1, .55, .95), fill=(1, .15, .7)), 8.9),
    'performance': (gauge, dict(key=(1, .98, .94), rimc=(1, .75, .4), fill=(1, .45, .1)), 8.9),
    'apps': (appgrid, dict(key=(.97, 1, 1), rimc=(.45, .85, 1), fill=(.1, .35, 1)), 9.2),
    'clutter': (folder, dict(key=(1, 1, 1), rimc=(.5, 1, .85), fill=(.15, 1, .75)), 9.4),
    'lens': (lens, dict(key=(1, .98, 1), rimc=(.8, .6, 1), fill=(.5, .2, 1)), 10.6),
    'cloud': (cloud, dict(key=(1, 1, 1), rimc=(.6, .9, 1), fill=(.2, .55, 1)), 9.0),
    'windows': (window, dict(key=(.97, 1, 1), rimc=(.45, .95, 1), fill=(.05, .70, 1)), 9.5),
    'sort': (wand, dict(key=(1, .99, .94), rimc=(1, .86, .42), fill=(1, .62, .08)), 11.2),
    'smart': (monitor, dict(key=(1, .97, 1), rimc=(1, .6, .95), fill=(.75, .3, 1)), 12.0),
}
