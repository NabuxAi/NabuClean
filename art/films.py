"""Turns the rendered pictures of one object into its film with a see-through background, and frame 0 into the still."""
import sys, subprocess, numpy as np
from PIL import Image
from scipy.ndimage import gaussian_filter
src, out, name = sys.argv[1:4]
crf = sys.argv[4] if len(sys.argv) > 4 else '26'
N = 120
def load(i):
    a = np.asarray(Image.open(f'{src}/{name}_{i:03d}.png').convert('RGBA')).astype(np.float32)
    al = a[..., 3:] / 255
    # colour of the edge flows into the empty part, so that no dark seam appears when the film is packed
    col, w = a[..., :3] * al, al.copy()
    acc, wac = col.copy(), w.copy()
    for s in (2, 6, 18, 60):
        c = np.dstack([gaussian_filter(col[..., k], s) for k in range(3)]); g = gaussian_filter(w[..., 0], s)[..., None]
        acc += c * 1e-3 ** (s / 60 + .5); wac += g * 1e-3 ** (s / 60 + .5)
    rgb = np.where(al > .995, a[..., :3], acc / np.maximum(wac, 1e-7))
    rgb = np.where(al > .02, a[..., :3], rgb)
    return np.dstack([np.clip(rgb, 0, 255), a[..., 3]]).round().astype(np.uint8)
first = load(0)
H, W = first.shape[:2]
Image.fromarray(first, 'RGBA').save(f'{out}/{name}.webp', quality=92, alpha_quality=100, method=6)
p = subprocess.Popen(['ffmpeg', '-y', '-loglevel', 'error', '-f', 'rawvideo', '-pix_fmt', 'rgba', '-s', f'{W}x{H}', '-r', '24', '-i', '-',
                      '-vf', 'scale=in_range=pc:out_range=tv:out_color_matrix=bt709:flags=accurate_rnd+full_chroma_int,format=yuva420p',
                      '-colorspace', 'bt709', '-color_primaries', 'bt709', '-color_trc', 'bt709', '-color_range', 'tv',
                      '-c:v', 'libvpx-vp9', '-crf', crf, '-b:v', '0', '-deadline', 'good', '-cpu-used', '2', '-row-mt', '1', '-threads', '2', '-g', '120', '-auto-alt-ref', '0', '-an', f'{out}/{name}.webm'], stdin=subprocess.PIPE)
for i in range(N): p.stdin.write((first if i == 0 else load(i)).tobytes())
p.stdin.close(); print(name, p.wait())
