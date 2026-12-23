// Junk is drawn into the fan, and the number under it counts exactly what has gone in.
import { scene, seg, digits, RTL, view, LIVE } from './stage.js';

scene('junk', (el) => {
  const chips = [...el.querySelectorAll('.chip')], count = el.querySelector('.count'), fan = el.querySelector('.fan .art'), box = el.querySelector('.fan');
  const cv = el.querySelector('.dust'), g = cv.getContext('2d');
  const D = '۰۱۲۳۴۵۶۷۸۹٫', num = (s) => parseFloat(s.replace(/[۰-۹٫]/g, (c) => (c === '٫' ? '.' : D.indexOf(c))));
  const gb = chips.map((c) => num(c.querySelector('i').textContent));
  const n = chips.length, SPAN = 0.42;
  const start = chips.map((_, i) => 0.03 + (i / n) * 0.55);
  // they come from above and from the far side, never across the headline or the number
  const FROM = [-62, -18, -98, 14, -38, -80, 4, -122, -28, -70];
  const turn = chips.map((_, i) => ((FROM[i % FROM.length] * Math.PI) / 180) * (RTL ? 1 : 1) + (RTL ? 0 : 0));
  const dust = Array.from({ length: 150 }, (_, i) => ({ r: Math.random(), a: i * 2.399, v: 0.5 + Math.random(), s: 0.7 + Math.random() * 1.9 }));
  let R = 400, F = 200, shown = '', time = 0, cx = 0, cy = 0, W = 0, H = 0, q2 = 1;

  return {
    size(s) {
      F = box.offsetWidth / 2;
      R = view.phone ? view.w * 0.5 : Math.min(view.w * 0.3, 500);
      const a = box.getBoundingClientRect(), b = s.pin.getBoundingClientRect();
      cx = a.left - b.left + a.width / 2; cy = a.top - b.top + a.height / 2;
      q2 = Math.min(1.5, devicePixelRatio || 1);
      W = s.pin.offsetWidth; H = s.pin.offsetHeight;
      cv.width = W * q2; cv.height = H * q2;
    },
    tick({ p, a, dt }) {
      let sum = 0;
      chips.forEach((c, i) => {
        const q = seg(p, start[i], start[i] + SPAN);
        sum += gb[i] * seg(q, 0.8, 1);
        const out = Math.pow(1 - q, 1.25), th = turn[i] + 3.6 * q * q;
        const r = F * 0.12 + (R + F * 0.2) * out;
        const x = Math.cos(th) * r * (RTL ? -1 : 1), y = Math.sin(th) * r * 0.8;
        const k = 0.12 + 0.88 * Math.pow(1 - q, 0.42);
        c.style.opacity = q <= 0 ? seg(p, start[i] - 0.1, start[i]) : 1 - seg(q, 0.86, 1);
        c.style.transform = `translate3d(${x.toFixed(1)}px,${y.toFixed(1)}px,0) rotate(${((RTL ? -1 : 1) * q * q * 62).toFixed(1)}deg) scale(${k.toFixed(3)})`;
      });
      const text = digits(sum.toFixed(1));
      if (text !== shown) { count.textContent = shown = text; }
      const pull = seg(p, 0.02, 0.2) * (1 - seg(p, 0.86, 1));
      fan.style.transform = `scale(${1 + 0.05 * pull}) rotate(${(RTL ? -1 : 1) * p * 24}deg)`;

      // dust in the air stream
      time += dt * (0.25 + 1.5 * pull);
      g.setTransform(q2, 0, 0, q2, 0, 0);
      g.clearRect(0, 0, W, H);
      g.lineCap = 'round';
      const sgn = RTL ? -1 : 1;
      for (const d of dust) {
        const l = (d.r + time * 0.11 * d.v) % 1, r = F * 0.5 + (Math.max(R, F * 2.4) - F * 0.5) * Math.pow(1 - l, 1.1);
        const th = d.a + sgn * (time * 0.16 + 3.4 * l * l), len = 0.03 + 0.13 * l * (0.3 + pull);
        g.strokeStyle = `rgba(190,255,190,${(0.55 * Math.min(1, l * l * 5) * (1 - Math.pow(l, 6))).toFixed(3)})`;
        g.lineWidth = d.s;
        g.beginPath();
        g.ellipse(cx, cy, r, r * 0.78, 0, th, th + len);
        g.stroke();
      }
      return a > -0.95 && a < (el.offsetHeight / (H || 1));
    },
  };
});
void LIVE;
