"""Draws the icon of the program: a tile of violet glass with the little computer of the checkup on it."""
import sys
from PIL import Image, ImageDraw, ImageFilter, ImageChops
import numpy as np
src, out = sys.argv[1], sys.argv[2]
S = 1024
yy, xx = np.mgrid[0:S, 0:S] / (S - 1)
def tile(inset, n=5.0):
    x = np.abs((xx - .5) / (.5 - inset)); y = np.abs((yy - .5) / (.5 - inset))
    d = (x ** n + y ** n) ** (1 / n)
    return np.clip((1 - d) * S * .5 + .5, 0, 1)
mask = tile(.055)
top, mid, low = (np.array(c, float) for c in ((250, 96, 214), (150, 44, 226), (54, 14, 140)))
t = np.clip(yy * .8 + xx * .2, 0, 1)[..., None]
col = np.where(t < .45, top + (mid - top) * (t / .45), mid + (low - mid) * ((t - .45) / .55))
glow = np.exp(-(((xx - .5) / .34) ** 2 + ((yy - .47) / .30) ** 2))[..., None]
col = col + glow * np.array((70, 40, 60))
rim = np.clip(mask - tile(.055 + .016), 0, 1)[..., None]
col = col + rim * (np.array((255, 220, 255)) * (.62 * (1 - yy[..., None]) + .16))
gloss = np.clip(1 - ((xx - .5) / .47) ** 2 - ((yy - .02) / .40) ** 2, 0, 1)[..., None] ** .8
col = col + gloss * 46 * tile(.085)[..., None]
im = Image.fromarray(np.dstack([np.clip(col, 0, 255), mask * 255]).astype('uint8'), 'RGBA')
o = Image.open(src).convert('RGBA')
b = o.getchannel('A').getbbox(); o = o.crop(b)
w = int(S * .70); o = o.resize((w, int(o.height * w / o.width)), Image.LANCZOS)
at = ((S - o.width) // 2, int(S * .515 - o.height / 2))
sh = Image.new('RGBA', (S, S)); a = Image.new('L', (S, S)); a.paste(o.getchannel('A'), (at[0], at[1] + 30))
a = a.filter(ImageFilter.GaussianBlur(26)).point(lambda v: int(v * .5)); a = ImageChops.multiply(a, im.getchannel('A'))
sh.paste((24, 0, 70, 255), (0, 0, S, S)); sh.putalpha(a)
im.alpha_composite(sh); im.alpha_composite(o, at)
im.save(out)
