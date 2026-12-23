"""The sounds of NabuClean, made from scratch: struck glass, a plucked string, a soft weight and moving air.

    python3 art/sounds.py [folder]        writes ui/sound/*.ogg (needs numpy, scipy and ffmpeg)

Everything is computed here, there are no samples. The notes stay in D major without its fourth, so any two
sounds that overlap fit together. The five steps of a full scan climb that scale and the end resolves it.
"""
import os
import subprocess
import sys
import numpy as np
from scipy.signal import fftconvolve, lfilter, butter, sosfilt

R = 48000
rng = np.random.default_rng(7)
NOTE = {'C': 0, 'C#': 1, 'D': 2, 'E': 4, 'F#': 6, 'G': 7, 'A': 9, 'B': 11}


def hz(n):
    return 440.0 * 2 ** ((NOTE[n[:-1]] + 12 * (int(n[-1]) + 1) - 69) / 12)


def blank(sec):
    return np.zeros((int(sec * R), 2))


def put(mix, x, at=0.0, gain=1.0, pan=0.0):
    """Adds a mono or stereo sound at a time; pan from -1 (left) to 1 (right), equal power."""
    i = int(at * R)
    if x.ndim == 1:
        x = np.stack([x, x], 1)
    a = (pan + 1) * np.pi / 4
    x = x * np.array([np.cos(a), np.sin(a)]) * np.sqrt(2)
    n = min(len(x), len(mix) - i)
    if n > 0:
        mix[i:i + n] += x[:n] * gain


def band(x, lo=None, hi=None, order=2):
    if lo and hi:
        s = butter(order, [lo, hi], 'bandpass', fs=R, output='sos')
    elif lo:
        s = butter(order, lo, 'highpass', fs=R, output='sos')
    else:
        s = butter(order, hi, 'lowpass', fs=R, output='sos')
    return sosfilt(s, x, axis=0)


def glass(f, sec=1.6, soft=0.5, body=1.0, bend=0.0):
    """Struck glass with a felt mallet. soft 0..1 takes away the upper partials. The two ears hear slightly different glass."""
    t = np.arange(int(sec * R)) / R
    out = np.zeros((len(t), 2))
    att = int((.0035 + .006 * soft) * R)
    # ratio, level, half-life in seconds
    for ratio, level, half in ((1, 1, .150), (2.004, .30, .125), (3.01, .24, .085), (5.05, .13, .058), (6.9, .05, .035), (9.2, .025, .02)):
        g = f * ratio
        if g > 15000:
            continue
        level = level * (1 if ratio == 1 else body * (1 - .55 * soft))
        half = half * (440 / f) ** .25
        for c in range(2):
            cents = (-.9, .9)[c]
            ph = 2 * np.pi * g * 2 ** (cents / 1200) * (t + bend * (1 - np.exp(-t * 30)) / 30)
            out[:, c] += level * np.sin(ph + (0 if ratio == 1 else rng.uniform(0, 2.4))) * 2 ** (-t / half)
    out[:att] *= (np.sin(np.linspace(0, np.pi / 2, att)) ** 2)[:, None]
    felt = band(rng.standard_normal((int(.02 * R), 2)), 900, 3800) * np.exp(-np.arange(int(.02 * R)) / (.0035 * R))[:, None]
    out[:len(felt)] += felt * .05 * (1 - .5 * soft)
    return out


def string(f, sec=2.0, bright=.45):
    """A plucked string (Karplus and Strong), like a small harp."""
    n = int(sec * R)
    p = R / f
    k = int(p - .5)
    frac = p - .5 - k
    burst = band(rng.standard_normal(k + 1), None, 1200 + 5200 * bright, 1)
    burst -= burst.mean()
    exc = np.zeros(n)
    exc[:k + 1] = burst * np.hanning(k + 1) ** .3
    # y[i] = x[i] + loss * (blend of y[i-k] and y[i-k-1] and y[i-k-2])
    loss = .5 ** (1 / (f * .42))
    a = np.zeros(k + 3)
    a[0] = 1
    a[k], a[k + 1], a[k + 2] = -loss * .5 * (1 - frac), -loss * .5, -loss * .5 * frac
    y = lfilter([1], a, exc)
    y = band(y, 60)
    return y / (np.abs(y).max() + 1e-9)


def weight(f0=150, f1=56, sec=.32, fall=.035, hold=.075):
    """The soft weight under a sound: a falling low tone, felt more than heard."""
    t = np.arange(int(sec * R)) / R
    f = f1 + (f0 - f1) * np.exp(-t / fall)
    x = np.sin(2 * np.pi * np.cumsum(f) / R) * np.exp(-t / hold)
    x[:int(.004 * R)] *= np.linspace(0, 1, int(.004 * R))
    return np.tanh(x * 1.25) / np.tanh(1.25)


def air(sec, f0, f1, peak=.5, q=1.1):
    """Moving air: noise through a filter that travels from f0 to f1, wide in the stereo field."""
    n = int(sec * R)
    pos = np.linspace(0, 1, n)
    f = f0 * (f1 / f0) ** (pos ** .8)
    env = np.where(pos < peak, np.sin(pos / peak * np.pi / 2) ** 2, np.cos((pos - peak) / (1 - peak) * np.pi / 2) ** 2)
    out = np.zeros((n, 2))
    for c in range(2):
        x = rng.standard_normal(n)
        lo = bp = 0.0
        y = np.empty(n)
        g = 2 * np.sin(np.pi * np.minimum(f, R / 6.5) / R)
        d = 1 / q
        for i in range(n):                                     # state variable filter, its frequency changes every sample
            lo += g[i] * bp
            hi = x[i] - lo - d * bp
            bp += g[i] * hi
            y[i] = bp
        out[:, c] = y
    out *= env[:, None]
    return out / (np.abs(out).max() + 1e-9)


def pad(notes, sec, cut=900, attack=.8, release=1.0):
    """Warm air column: many slightly detuned tones, only their lowest partials."""
    t = np.arange(int(sec * R)) / R
    out = np.zeros((len(t), 2))
    for n in notes:
        f = hz(n)
        for v in range(5):
            d = 2 ** (rng.uniform(-6, 6) / 1200)
            ph = rng.uniform(0, 2 * np.pi, 4)
            x = sum(np.sin(2 * np.pi * f * d * k * t + ph[k - 1]) / k ** 2.1 for k in range(1, 5) if f * k < 6000)
            a = (rng.uniform(-.8, .8) + 1) * np.pi / 4
            out[:, 0] += x * np.cos(a)
            out[:, 1] += x * np.sin(a)
    out = band(out, None, cut)
    env = np.ones(len(t))
    a, r = int(attack * R), int(release * R)
    env[:a] = np.sin(np.linspace(0, np.pi / 2, a)) ** 2
    env[-r:] *= np.cos(np.linspace(0, np.pi / 2, r)) ** 2
    return out * env[:, None] / (np.abs(out).max() + 1e-9)


def sparkle(sec, count, start=0.0, notes=('D6', 'E6', 'F#6', 'A6', 'B6', 'D7', 'E7'), fade=2.2):
    mix = blank(sec)
    for _ in range(count):
        u = rng.random() ** 1.6
        at = start + u * (sec - start - .5)
        x = glass(hz(notes[rng.integers(len(notes))]), .5, .2)
        put(mix, x, at, .5 * np.exp(-fade * u) * rng.uniform(.4, 1), rng.uniform(-.9, .9))
    return mix


def room_ir(sec=1.9, bright=5200):
    n = int(sec * R)
    t = np.arange(n) / R
    ir = np.zeros((n, 2))
    for c in range(2):
        low = band(rng.standard_normal(n), 170, 900) * 10 ** (-3 * t / 1.55)
        mid = band(rng.standard_normal(n), 900, 2600) * 10 ** (-3 * t / 1.25)
        top = band(rng.standard_normal(n), 2600, bright) * 10 ** (-3 * t / .62)
        x = low * .8 + mid + top * .75
        x[:int(.011 * R)] = 0
        k = int(.05 * R)
        x[:k] *= np.linspace(.25, 1, k)                       # the room answers softly, not with a slap
        for _ in range(7):
            x[int(rng.uniform(.012, .046) * R)] += rng.uniform(-3, 3)
        ir[:, c] = x
    return ir / np.sqrt((ir ** 2).sum(0).mean())


ROOM = room_ir()


def finish(mix, wet=.2, level=-10.0, tail=True):
    """Room, gentle limit, a clean end, and the wanted peak level in dBFS."""
    if wet:
        rev = np.stack([fftconvolve(mix[:, c], ROOM[:, c])[:len(mix)] for c in range(2)], 1)
        mix = mix + rev * wet
    mix = band(mix, 32)
    mix = mix / (np.abs(mix).max() + 1e-9)
    mix = np.tanh(mix * 1.1) / np.tanh(1.1)
    if tail:
        k = int(min(.35, len(mix) / R / 3) * R)
        mix[-k:] *= np.cos(np.linspace(0, np.pi / 2, k))[:, None] ** 2
    return mix * 10 ** (level / 20)


# ---- the sounds ---------------------------------------------------------------------------------------
def start():
    m = blank(2.1)
    put(m, weight(165, 60, .4, .04, .085), 0, .85)
    put(m, air(.72, 420, 3600, .62), .02, .17)
    put(m, glass(hz('D4'), 1.4, .7), .012, .42)
    put(m, glass(hz('A4'), 1.6, .5), .10, .62, -.22)
    put(m, glass(hz('E5'), 1.7, .4), .205, .55, .25)
    return finish(m, .085, -9.5)


def step(n):
    m = blank(1.35)
    put(m, weight(130, 72, .2, .025, .05), 0, .30)
    put(m, glass(hz(n), 1.3, .45), 0, .85, .08)
    put(m, glass(hz(n) * 2, .8, .75), .045, .13, -.3)
    return finish(m, .075, -14.5)


def found():
    m = blank(2.9)
    put(m, weight(140, 58, .35, .035, .08), 0, .55)
    put(m, string(hz('D3'), 2.2, .3), 0, .30)
    for i, (n, g, p) in enumerate((('D4', .42, -.1), ('A4', .5, -.3), ('D5', .6, .1), ('F#5', .6, .3), ('A5', .5, -.15))):
        put(m, glass(hz(n), 1.9, .42), .012 + i * .062, g, p)
    put(m, glass(hz('E6'), 1.3, .55), .43, .17, .35)
    put(m, sparkle(2.4, 11, .35), 0, .16)
    return finish(m, .115, -9.0)


def run():
    m = blank(1.9)
    put(m, weight(190, 52, .5, .05, .11), 0, 1.0)
    put(m, air(.85, 3400, 380, .22), 0, .24)
    put(m, glass(hz('A4'), 1.2, .6), .015, .42, -.2)
    put(m, glass(hz('D4'), 1.5, .65), .095, .55, .15)
    return finish(m, .08, -9.5)


def item():
    m = blank(.5)
    put(m, glass(hz('F#6'), .35, .75, bend=-.05), 0, .6, .1)
    put(m, air(.16, 2600, 900, .2), 0, .16)
    return finish(m, .05, -25)


def done():
    m = blank(3.9)
    put(m, weight(150, 55, .5, .045, .12), 0, .75)
    put(m, air(1.0, 500, 4200, .7), 0, .10)
    put(m, pad(('D3', 'A3', 'F#4'), 3.2, 1000, .22, 2.2), 0, .15)
    for i, (n, g) in enumerate((('D3', .36), ('A3', .30), ('F#4', .26))):
        put(m, string(hz(n), 2.8, .35), i * .03, g, (-.3, .25, 0)[i])
    for i, (n, g, p) in enumerate((('A4', .46, -.3), ('D5', .56, .2), ('F#5', .6, -.1), ('A5', .55, .3), ('D6', .5, 0))):
        put(m, glass(hz(n), 2.2, .36), .10 + i * .078, g, p)
    put(m, glass(hz('E6'), 1.8, .5), .72, .20, -.35)
    put(m, glass(hz('A6'), 1.5, .5), .90, .11, .4)
    put(m, sparkle(3.2, 20, .5), 0, .19)
    return finish(m, .13, -8.0)


def stop():
    m = blank(.95)
    put(m, glass(hz('E5'), .7, .6), 0, .6, .15)
    put(m, glass(hz('B4'), .8, .65), .085, .6, -.15)
    put(m, weight(120, 62, .2, .03, .05), .085, .35)
    return finish(m, .055, -16)


def warn():
    m = blank(1.3)
    put(m, weight(120, 70, .25, .03, .06), 0, .5)
    put(m, glass(hz('F#4'), .9, .85), 0, .7)
    put(m, glass(hz('E4'), 1.1, .85), .15, .75)
    put(m, string(hz('B2'), 1.1, .2), .15, .25)
    return finish(m, .07, -13)


def switch(up):
    m = blank(.4)
    a, b = ('B5', 'E6') if up else ('E6', 'B5')
    put(m, glass(hz(a), .22, .7), 0, .5)
    put(m, glass(hz(b), .3, .7), .042, .6)
    return finish(m, .06, -25)


def tap():
    t = np.arange(int(.09 * R)) / R
    x = np.sin(2 * np.pi * 1450 * t) * np.exp(-t / .006) * .5 + np.sin(2 * np.pi * 620 * t) * np.exp(-t / .012) * .7
    x[:48] *= np.linspace(0, 1, 48)
    x[:240] += band(rng.standard_normal(240), 2500, 7000) * np.exp(-np.arange(240) / 40) * .12
    m = blank(.25)
    put(m, x)
    return finish(m, .05, -26)


def glide():
    """The marker of the side bar moves on."""
    t = np.arange(int(.13 * R)) / R
    f = 330 + 260 * (1 - np.exp(-t / .03))
    x = np.sin(2 * np.pi * np.cumsum(f) / R) * np.sin(np.pi * np.minimum(1, t / .13)) ** 1.4
    m = blank(.32)
    put(m, x, 0, .7)
    put(m, air(.12, 900, 2000, .4), 0, .10)
    return finish(m, .07, -28)


def panel():
    m = blank(.55)
    put(m, air(.24, 500, 2400, .45), 0, .32)
    put(m, glass(hz('A5'), .4, .85), .03, .30)
    put(m, weight(180, 95, .14, .03, .04), 0, .4)
    return finish(m, .09, -25)


def bin_():
    m = blank(.8)
    for at, f, g in ((0, 2300, .5), (.045, 1500, .4), (.10, 2900, .3), (.15, 1900, .2)):
        n = int(.05 * R)
        put(m, band(rng.standard_normal(n), f * .6, f * 1.6) * np.exp(-np.arange(n) / (.010 * R)), at, g, rng.uniform(-.4, .4))
    put(m, weight(170, 70, .25, .03, .06), .13, .8)
    return finish(m, .10, -17)


def welcome():
    m = blank(6.4)
    put(m, pad(('D3', 'A3', 'E4', 'F#4'), 6.0, 1300, 1.3, 2.6), 0, .30)
    put(m, air(2.4, 350, 3800, .75), 0, .07)
    for i, n in enumerate(('D3', 'A3', 'D4', 'E4', 'A4', 'D5')):
        put(m, string(hz(n), 3.0, .4), .55 + i * .19, .34, (-.4, .35, -.2, .2, -.1, .3)[i])
    put(m, weight(140, 50, .7, .06, .17), 1.98, .85)
    for i, (n, g) in enumerate((('A4', .5), ('D5', .55), ('F#5', .6), ('A5', .5), ('D6', .42))):
        put(m, glass(hz(n), 2.6, .4), 2.0 + i * .07, g, (-.3, .25, 0, .35, -.2)[i])
    put(m, sparkle(6.0, 26, 2.3), 0, .20)
    return finish(m, .16, -9.0)


def bed():
    """The quiet ground while a scan is running: 12 seconds that repeat without a seam, one extra second on both sides."""
    sec = 12.0
    n = int(sec * R)
    t = np.arange(n) / R
    out = np.zeros((n, 2))
    for name, g in (('D3', 1), ('A3', .8), ('E4', .42), ('F#4', .3)):
        f = round(hz(name) * sec) / sec                       # a whole number of waves per round
        for k, lev in ((1, 1), (2, .22), (3, .07)):
            for c in range(2):
                for d in (-1, 0, 1):
                    slow = 1 + .35 * np.sin(2 * np.pi * t * (1 + (c + d) % 2) / sec + rng.uniform(0, 6.28))
                    out[:, c] += g * lev * slow * np.sin(2 * np.pi * (f * k + d * 3 / sec) * t + rng.uniform(0, 6.28)) / 3
    out *= .16 / np.abs(out).max()
    ring = np.zeros((n * 2, 2))
    spots = np.sort(rng.uniform(0, sec, 9))
    for i, at in enumerate(spots):
        x = glass(hz(('A5', 'D6', 'E6', 'F#6', 'B5', 'A6', 'E5', 'D6', 'B5')[i]), 1.4, .8)
        put(ring, x, at, .055 * rng.uniform(.6, 1), rng.uniform(-.8, .8))
    wet = np.stack([fftconvolve(ring[:, c], ROOM[:, c])[:n * 2] for c in range(2)], 1) * .35
    ring = ring + wet
    out += ring[:n] + ring[n:]
    out *= 10 ** (-24 / 20) / np.abs(out).max()
    return np.concatenate([out[-R:], out, out[:R]])


ALL = {
    'start': start, 'found': found, 'run': run, 'item': item, 'done': done, 'stop': stop, 'warn': warn,
    'on': lambda: switch(True), 'off': lambda: switch(False), 'tap': tap, 'glide': glide, 'panel': panel, 'bin': bin_,
    'welcome': welcome, 'bed': bed,
    **{f'step{i + 1}': (lambda n=n: step(n)) for i, n in enumerate(('D5', 'E5', 'F#5', 'A5', 'B5'))},
}

if __name__ == '__main__':
    here = os.path.dirname(os.path.abspath(__file__))
    out = sys.argv[1] if len(sys.argv) > 1 else os.path.join(here, '..', 'ui', 'sound')
    only = sys.argv[2:] or list(ALL)
    os.makedirs(out, exist_ok=True)
    total = 0
    for name in only:
        rng = np.random.default_rng(sum(map(ord, name)))
        x = np.clip(ALL[name](), -1, 1)
        path = os.path.join(out, name + '.ogg')
        rate = '56k' if name == 'bed' else '80k'
        pcm = (x * 32767).astype('<i2').tobytes()
        subprocess.run(['ffmpeg', '-v', 'error', '-y', '-f', 's16le', '-ar', str(R), '-ac', '2', '-i', '-', '-c:a', 'libopus', '-b:a', rate, '-map_metadata', '-1', '-fflags', '+bitexact', '-flags:a', '+bitexact', path], input=pcm, check=True)
        total += os.path.getsize(path)
        print(f'{name:8} {len(x) / R:5.2f} s  {os.path.getsize(path) / 1000:6.1f} kB  peak {20 * np.log10(np.abs(x).max()):6.1f} dB')
    print(f'together {total / 1000:.0f} kB')
