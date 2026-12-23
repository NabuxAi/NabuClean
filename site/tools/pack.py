# Packs single pictures into the .reel files of the website (see page/js/reel.js).
#   python3 pack.py window <frames folder> <plan.json> <lang>     python3 pack.py flight <frames folder>     python3 pack.py hero <frames folder>
import sys, os, io, json, glob, struct, subprocess
from concurrent.futures import ProcessPoolExecutor
from PIL import Image

HERE = os.path.dirname(os.path.abspath(__file__))
MEDIA = os.path.join(HERE, '..', 'media')
SPEED = int(os.environ.get('PACK_SPEED', '6'))


def avif(job):
    path, box, size, q = job
    im = Image.open(path).convert('RGBA')
    if box:
        im = im.crop(box)
    if size and im.size != size:
        im = im.resize(size, Image.LANCZOS)
    b = io.BytesIO()
    im.save(b, 'AVIF', quality=q, speed=SPEED, subsampling='4:2:0', max_threads=1)
    return b.getvalue()


def order(n):
    seen, out = set(), []
    for step in (16, 8, 4, 2, 1):
        for i in list(range(0, n, step)) + [n - 1]:
            if i not in seen:
                seen.add(i); out.append(i)
    return out


def reel(name, jobs, extra):
    with ProcessPoolExecutor(4) as pool:
        data = list(pool.map(avif, jobs, chunksize=4))
    w, h = Image.open(io.BytesIO(data[0])).size
    o = order(len(data))
    head = json.dumps(dict(n=len(data), w=w, h=h, type='image/avif', order=o, size=[len(data[i]) for i in o], **extra), separators=(',', ':')).encode()
    with open(os.path.join(MEDIA, name), 'wb') as f:
        f.write(struct.pack('<I', len(head)) + head)
        for i in o:
            f.write(data[i])
    print(name, len(data), 'pictures', f'{w}x{h}', round(os.path.getsize(os.path.join(MEDIA, name)) / 1e6, 2), 'MB', flush=True)


def mix(a, b, k):
    return a + (b - a) * k


def camera(t):
    """Phones see a part of the window; the view follows what is going on. Middle of the view, 0..1 of the width."""
    keys = [(0, .555), (1.5, .555), (2.0, .37), (3.5, .37), (4.0, .565), (5.2, .565), (5.7, .71), (6.9, .71), (7.4, .395), (8.6, .395), (9.1, .71), (10.3, .71), (10.9, .5), (12.1, .5), (12.6, .40), (13.8, .40), (14.3, .57), (15.7, .57), (16.2, .69), (17.9, .69), (18.5, .5), (30, .5)]
    for (a, x), (b, y) in zip(keys, keys[1:]):
        if t <= b:
            k = max(0, (t - a) / (b - a))
            return mix(x, y, k * k * (3 - 2 * k))
    return .5


kind, src = sys.argv[1], sys.argv[2]
os.makedirs(MEDIA, exist_ok=True)
if kind == 'window':
    plan, lang = json.load(open(sys.argv[3])), sys.argv[4]
    f = sorted(glob.glob(f'{src}/*.png'))
    at = plan['at'][:len(f)]
    assert len(f) == len(plan['at']), (len(f), len(plan['at']))
    reel(f'window-{lang}.reel', [(p, None, None, 50) for p in f], dict(at=at))
    W, H = Image.open(f[0]).size
    top, high = 20, H - 20
    wide = high * .86
    keep = [i for i in range(len(f)) if i % 2 == 0 or i == len(f) - 1]
    jobs = []
    for i in keep:
        x = min(W - 26 - wide, max(26, camera(at[i]) * W - wide / 2))
        jobs.append((f[i], (round(x), top, round(x + wide), H), (620, 721), 46))
    reel(f'window-s-{lang}.reel', jobs, dict(at=[at[i] for i in keep]))
    still = min(range(len(at)), key=lambda i: abs(at[i] - 11.9))
    Image.open(f[still]).convert('RGBA').save(os.path.join(MEDIA, f'window-{lang}.webp'), quality=84, method=6)
elif kind == 'flight':
    f, path = sorted(glob.glob(f'{src}/f_*.png')), json.load(open(f'{src}/path.json'))
    n = len(f)
    reel('flight.reel', [(p, None, None, 52) for p in f], dict(path=path))
    m = 40 if n > 40 else n
    pick = [round(i * (n - 1) / (m - 1)) for i in range(m)]
    reel('flight-s.reel', [(f[i], None, (832, 520), 48) for i in pick], dict(path=[path[i] for i in pick]))
elif kind == 'hero':
    f = sorted(glob.glob(f'{src}/smart_*.png'))
    a = Image.open(f[0]).convert('RGBA')
    a.save(os.path.join(MEDIA, 'hero.webp'), quality=86, method=6)
    a.resize((560, 560), Image.LANCZOS).save(os.path.join(MEDIA, 'hero-s.webp'), quality=84, method=6)
    if len(f) >= 120:
        subprocess.run(['ffmpeg', '-hide_banner', '-loglevel', 'error', '-y', '-framerate', '24', '-i', f'{src}/smart_%03d.png', '-c:v', 'libvpx-vp9', '-pix_fmt', 'yuva420p', '-crf', '33', '-b:v', '0', '-auto-alt-ref', '0', '-row-mt', '1', '-deadline', 'good', '-cpu-used', '2', '-an', os.path.join(MEDIA, 'hero.webm')], check=True)
    print('hero', {n: os.path.getsize(os.path.join(MEDIA, n)) for n in os.listdir(MEDIA) if n.startswith('hero')})
