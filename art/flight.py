# The opening shot of the website: the camera flies out of the hero picture into the screen of the monitor.
#   python flight.py <outdir> <frames> <samples> [part/parts] [height]
# The first picture is exactly the first one of `shoot.py smart loop`, so the page can swap one for the other.
import sys, os, math, json
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from lib import *
import objects as O
from bpy_extras.object_utils import world_to_camera_view

out, frames, samples = sys.argv[1], int(sys.argv[2]), int(sys.argv[3])
part, parts = (int(v) for v in sys.argv[4].split('/')) if len(sys.argv) > 4 else (0, 1)
high = int(sys.argv[5]) if len(sys.argv) > 5 else 800
s = reset(high, samples)
s.render.resolution_x, s.render.resolution_y = round(high * 1.6), high
s.render.threads_mode = 'FIXED'
s.render.threads = int(os.environ.get('NC_THREADS', '4'))
make, light, dist = O.SCENES['smart']
world(top=tuple(.10 + .16 * c for c in light['rimc']), bottom=tuple(.012 + .05 * c for c in light['fill']), strength=.9)
O.lights(**light)
for ob in bpy.data.objects:                    # seen straight on, the glass would show the front light as a square
    if ob.type == 'LIGHT' and ob.location.y < -9:
        ob.visible_glossy = ob.visible_transmission = False
root, mv = make()
cam = camera(dist, 85, elev=7)
cam.data.sensor_fit = 'VERTICAL'
cam.data.sensor_height = 36                     # same height of view as the square hero picture
cam.data.clip_start = .01
home = {k: (Vector(mv[k].location), mv[k].rotation_euler.copy()) for k in ('s1', 's2', 's3', 'orb')}
eye0 = Vector(cam.location)


def soft(t, a=0.0, b=1.0):
    t = max(0.0, min(1.0, (t - a) / (b - a)))
    return t * t * t * (t * (6 * t - 15) + 10)


def mix(a, b, k):
    return a + (b - a) * k


def pose(t):
    turn = soft(t, 0, .46)
    root.rotation_euler = (math.radians(mix(-4 + 3 * math.sin(1.1), 0, turn)), 0, math.radians(mix(-15, 0, turn)))
    # camera: the size on the picture grows evenly, that is what the eye reads as a constant speed
    go = soft(t, .06, 1.0) * .82 + max(0, min(1, (t - .06) / .94)) * .18
    lens = mix(85, 45, soft(t, .30, 1))
    far = (eye0 - Vector((0, 0, 0))).length
    size = (85 / far) * ((45 / 2.0) / (85 / far)) ** go
    d = lens / size
    face = Vector((0, mix(0, -.33, go), mix(0, .42, soft(t, 0, .7))))
    up = math.radians(mix(7, 0, soft(t, 0, .8)))
    cam.location = face + Vector((0, -d * math.cos(up), d * math.sin(up)))
    cam.data.lens = lens
    look_at(cam, face)
    # the three sparkles leave the screen and pass the camera
    for k, a, b, to, spin in (('s1', .05, .56, (-2.7, -8.8, 1.15), 150), ('s2', .02, .50, (3.1, -8.2, 2.3), -200), ('s3', .09, .54, (2.4, -8.4, -1.9), 230)):
        h, r = home[k]
        e = soft(t, a, b) * .55 + (max(0, min(1, (t - a) / (b - a))) ** 2) * .45
        mv[k].location = h.lerp(Vector(to), e)
        mv[k].rotation_euler = (r.x + math.radians(38 * e), r.y + math.radians(spin * e), r.z + math.radians(26 * e))
        q = 1 + (.10 * math.sin({'s1': 0, 's2': 2.1, 's3': 4.0}[k]) * (1 - e))
        mv[k].scale = (q, q, 1)
        mv[k].hide_render = t > b + .04
    # the ring opens and the camera goes through it
    w = soft(t, .04, .62)
    h, r = home['orb']
    mv['orb'].scale = (1 + 3.6 * w,) * 3
    mv['orb'].rotation_euler = (r.x + math.radians(26 * w), r.y + math.radians(7 * w), r.z + math.radians(60 * w))
    mv['orb'].hide_render = mv['ball'].hide_render = t > .70
    a = math.radians(-62) + 2.1 * w
    mv['ball'].location = (2.06 * math.cos(a), 1.0 * math.sin(a), 0)
    mv['ball'].scale = (1 / (1 + 2.4 * w),) * 3


def screen_on_picture():
    """Where the screen of the monitor is on the picture, in heights of the picture: centre x, centre y, width."""
    bpy.context.view_layer.update()
    m = root.matrix_world
    pts = [world_to_camera_view(s, cam, m @ Vector(p)) for p in ((-1.55, -.33, .42), (1.55, -.33, .42), (0, -.33, .42 + .94), (0, -.33, .42 - .94))]
    return [round((pts[0].x + pts[1].x) / 2 * 1.6 - .8, 4), round(.5 - (pts[2].y + pts[3].y) / 2, 4), round((pts[1].x - pts[0].x) * 1.6, 4)]


os.makedirs(out, exist_ok=True)
if part == 0:
    path = []
    for f in range(frames):
        pose(f / (frames - 1))
        path.append(screen_on_picture())
    json.dump(path, open(f'{out}/path.json', 'w'))
for f in range(part, frames, parts):
    p = f'{out}/f_{f:03d}.png'
    if os.path.exists(p) and os.path.getsize(p) > 1000:
        continue
    pose(f / (frames - 1))
    render(p)
    print('RENDERED', f, flush=True)
