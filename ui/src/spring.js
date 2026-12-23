// A small spring engine: every moving thing in the window runs through one ticker.
const live = new Set();
let raf = 0;
let last = 0;
const still = typeof matchMedia !== 'undefined' && matchMedia('(prefers-reduced-motion: reduce)').matches;

function tick(now) {
  const dt = Math.min(0.05, (now - last) / 1000 || 0.016);
  last = now;
  for (const s of [...live]) if (s.step(dt)) live.delete(s);
  raf = live.size ? requestAnimationFrame(tick) : 0;
}
function wake(s) {
  live.add(s);
  if (!raf) {
    last = performance.now();
    raf = requestAnimationFrame(tick);
  }
}

export const FEEL = {
  tile: { k: 330, c: 34 },          // half the way in a tenth of a second, at rest after a third
  soft: { k: 90, c: 19 },
  quick: { k: 320, c: 30 },
  gel: { k: 260, c: 20 },
  ring: { k: 210, c: 27 },
};

export class Spring {
  // values: { name: number }, paint: (values) => void
  constructor(values, paint, feel = FEEL.tile) {
    this.x = { ...values };
    this.v = {};
    this.t = { ...values };
    for (const k in values) this.v[k] = 0;
    this.paint = paint;
    this.feel = feel;
    this.rest = null;
  }

  to(target, feel) {
    if (feel) this.feel = feel;
    for (const k in target) {
      if (!(k in this.x)) { this.x[k] = target[k]; this.v[k] = 0; }
      this.t[k] = target[k];
    }
    if (still) return this.jump(target);
    wake(this);
    return this;
  }

  jump(target) {
    for (const k in target) { this.x[k] = target[k]; this.t[k] = target[k]; this.v[k] = 0; }
    this.paint(this.x);
    return this;
  }

  step(dt) {
    const { k, c } = this.feel;
    const n = Math.max(1, Math.ceil(dt / 0.004));
    const h = dt / n;
    let moving = false;
    for (const key in this.x) {
      let x = this.x[key];
      let v = this.v[key];
      const t = this.t[key];
      for (let i = 0; i < n; i++) {
        v += (k * (t - x) - c * v) * h;
        x += v * h;
      }
      const eps = Math.max(0.0008, Math.abs(t) * 0.00005);
      if (Math.abs(v) < eps * 12 && Math.abs(t - x) < eps) { x = t; v = 0; } else moving = true;
      this.x[key] = x;
      this.v[key] = v;
    }
    this.paint(this.x);
    if (!moving && this.rest) { const f = this.rest; this.rest = null; f(); }
    return !moving;
  }

  stop() { live.delete(this); }
}

export const lerp = (a, b, t) => a + (b - a) * t;
export const clamp = (v, a = 0, b = 1) => Math.min(b, Math.max(a, v));
export const reduced = still;
