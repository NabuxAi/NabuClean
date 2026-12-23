# python shoot.py <name> <still|loop> <size> <samples> <outdir> [frames] [part/parts]
import sys, os, math, time
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from lib import *
import objects as O

name, mode, size, samples, out = sys.argv[1], sys.argv[2], int(sys.argv[3]), int(sys.argv[4]), sys.argv[5]
frames = int(sys.argv[6]) if len(sys.argv) > 6 else 48
part, parts = (int(v) for v in sys.argv[7].split('/')) if len(sys.argv) > 7 else (0, 1)
s = reset(size, samples)
s.render.threads_mode = 'FIXED'
s.render.threads = int(os.environ.get('NC_THREADS', '4'))
make, light, dist = O.SCENES[name]
tint = light['fill']
world(top=tuple(.10 + .16 * c for c in light['rimc']), bottom=tuple(.012 + .05 * c for c in tint), strength=.9)
O.lights(**light)
root, mv = make()
camera(dist, 85, elev=7)
base = root.rotation_euler.copy()


def pose(t):
    """t runs 0..1 and every movement closes after one round."""
    w = 2 * math.pi * t
    root.rotation_euler = (base.x + math.radians(-6 + 5.5 * math.sin(w + 1.1)), base.y + math.radians(1.6 * math.sin(w * 1 + .4)),
                           base.z + math.radians(-13 + 17 * math.sin(w)))
    if 'spin' in mv:
        mv['spin'].rotation_euler.y = w            # one full turn of the fan
    if 'needle' in mv:
        mv['needle'].rotation_euler.y = math.radians(34 + 26 * math.sin(w - .5) + 5 * math.sin(3 * w))
    if 'loose' in mv:
        mv['loose'].rotation_euler = (math.pi / 2, math.radians(45 + 10 * math.sin(w + .8)), 0)
        mv['loose'].location.y = -.685 - .07 * math.sin(w)
    if 'p1' in mv:
        mv['p1'].location.z = .30 + .07 * math.sin(w + 1.2)
        mv['p2'].location.z = .16 + .06 * math.sin(w)
    if 'b1' in mv:
        for i, k in enumerate(('b1', 'b2', 'b3', 'b4')):
            o = mv[k]
            if 'home' not in o:
                o['home'] = list(o.location)
            h = o['home']
            r = .05 + .02 * i
            o.location = (h[0] + r * math.cos(w + i * 1.7), h[1], h[2] + r * math.sin(w + i * 1.7))
    if 'arrow' in mv:
        mv['arrow'].location.z = -.05 + .09 * math.sin(w)
    if 'gear' in mv:
        mv['gear'].rotation_euler.y = w / 4            # two teeth further, then it looks the same again
    if 'spark' in mv:
        for k, ph in (('s1', 0), ('s2', 2.1), ('s3', 4.0)):
            q = 1 + .16 * math.sin(w * 2 + ph)
            mv[k].scale = (q, q, 1)
            mv[k].rotation_euler = (math.pi / 2, math.radians(10 * math.sin(w + ph)), 0)
    if 'orb' in mv:
        a = math.radians(-62) + w
        mv['ball'].location = (2.06 * math.cos(a), 1.0 * math.sin(a), 0)
        root.rotation_euler = (base.x + math.radians(-4 + 3 * math.sin(w + 1.1)), base.y, base.z + math.radians(-15 + 11 * math.sin(w)))
        for k, ph in (('s1', 0), ('s2', 2.1), ('s3', 4.0)):
            q = 1 + .10 * math.sin(w * 2 + ph)
            mv[k].scale = (q, q, 1)


os.makedirs(out, exist_ok=True)
if mode == 'still':
    pose(0.0)
    t = time.time()
    render(f'{out}/{name}.png')
    print('RENDERED', name, round(time.time() - t, 1), 's', flush=True)
else:
    for f in range(part, frames, parts):
        p = f'{out}/{name}_{f:03d}.png'
        if os.path.exists(p) and os.path.getsize(p) > 1000:
            continue
        pose(f / frames)
        t = time.time()
        render(p)
        print('RENDERED', name, f, round(time.time() - t, 1), 's', flush=True)
