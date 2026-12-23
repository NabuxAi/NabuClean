// The clock of the page. Scrolling stays with the browser; scenes only hear how far they are, softened a little so that
// a mouse wheel with coarse steps still gives an even picture.
export const root = document.documentElement;
export const LIVE = root.classList.contains('live');
export const RTL = root.dir === 'rtl';
export const FILES = JSON.parse(document.getElementById('files').textContent);

export const clamp = (x, a = 0, b = 1) => Math.min(b, Math.max(a, x));
export const seg = (x, a, b) => clamp((x - a) / (b - a));
export const lerp = (a, b, k) => a + (b - a) * k;
export const soft = (t) => t * t * (3 - 2 * t);
export const softer = (t) => t * t * t * (t * (6 * t - 15) + 10);

const D = '۰۱۲۳۴۵۶۷۸۹';
export const digits = (s) => (root.lang === 'fa' ? String(s).replace(/\d/g, (d) => D[d]).replace('.', '٫') : String(s));

const scenes = [];
let y = scrollY, last = 0, raf = 0;
export const view = { w: innerWidth, h: innerHeight, phone: false };

export function scene(name, make) {
  const el = document.querySelector(`[data-scene="${name}"]`);
  if (!el || !LIVE) return;
  scenes.push({ el, pin: el.querySelector('.pin'), near: false, ...make(el) });
}

function measure() {
  view.w = root.clientWidth;
  view.h = innerHeight;
  view.phone = matchMedia('(max-width: 820px), (max-aspect-ratio: 1/1)').matches;
  for (const s of scenes) {
    s.top = s.el.getBoundingClientRect().top + scrollY;
    s.high = s.el.offsetHeight;
    s.pinned = s.pin ? s.pin.offsetHeight : view.h;
    if (s.size) s.size(s);
  }
  wake();
}

function tick(now) {
  raf = 0;
  const dt = Math.min(0.06, (now - last) / 1000 || 0.016);
  last = now;
  const goal = scrollY;
  y += (goal - y) * (1 - Math.exp(-dt * 12));
  if (Math.abs(goal - y) < 0.4 || Math.abs(goal - y) > view.h * 3) y = goal;
  let more = y !== goal;
  for (const s of scenes) {
    const a = y - s.top;
    const near = a > -s.pinned * 1.15 && a < s.high + view.h * 0.15;
    if (near || s.near) {
      // a: screens scrolled since the scene reached the top; p: 0 to 1 while it is held; q: 0 to 1 from entering to leaving
      const again = s.tick({ a: a / s.pinned, p: clamp(a / Math.max(1, s.high - s.pinned)), q: clamp((a + view.h) / (s.high + view.h)), now, dt });
      if (near && again) more = true;
    }
    s.near = near;
  }
  if (more) wake();
}
export function wake() { if (!raf) { raf = requestAnimationFrame(tick); } }

export function start() {
  if (!LIVE) return;
  measure();
  addEventListener('scroll', wake, { passive: true });
  let t = 0;
  const again = () => { clearTimeout(t); t = setTimeout(measure, 80); };
  addEventListener('resize', again);
  addEventListener('load', again);
  if (document.fonts) document.fonts.ready.then(again);
  new ResizeObserver(again).observe(document.body);
  document.addEventListener('visibilitychange', () => { last = performance.now(); wake(); });
}
