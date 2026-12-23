// Loose files find their folders.
import { scene, seg, soft, softer, lerp, digits, RTL, view } from './stage.js';

// the mess: place in the upper part of the desk and how crooked each one lies
const LIE = [[0.16, 0.08, -9], [0.64, 0.03, 6], [0.92, 0.2, 13], [0.36, 0.25, -4], [0.07, 0.38, 11], [0.74, 0.36, -12], [0.47, 0.49, 5], [0.93, 0.55, -8], [0.2, 0.6, 8], [0.66, 0.68, -6], [0.06, 0.8, -11], [0.42, 0.8, 9], [0.86, 0.86, 7], [0.24, 0.99, -5]];

scene('heap', (el) => {
  const desk = el.querySelector('.desk'), row = el.querySelector('.bins'), slips = [...el.querySelectorAll('.slip')], bins = [...el.querySelectorAll('.bins li')], undo = el.querySelector('.undo');
  const to = slips.map((s) => +s.parentNode.dataset.to), n = slips.length;
  const has = bins.map((b) => b.querySelector('.has')), said = bins.map(() => '');
  let from = [], mouth = [], lift = 0;
  return {
    size() {
      row.style.transform = '';
      const d = desk.getBoundingClientRect(), top = d.height * (view.phone ? 0.62 : 0.6);
      lift = (d.height - row.offsetHeight) * (view.phone ? 0.36 : 0.46);
      from = slips.map((s, i) => {
        const [x, y] = LIE[i % LIE.length], w = s.offsetWidth / 2 / d.width;
        return [(lerp(w, 1 - w, RTL ? 1 - x : x) - 0.5) * d.width, y * top];
      });
      mouth = bins.map((b) => { const f = b.querySelector('.folder').getBoundingClientRect(); return [f.left + f.width / 2 - d.left - d.width / 2, f.top - d.top + f.height * 0.34]; });
    },
    tick({ a, p }) {
      const open = bins.map(() => 0), full = bins.map(() => 0);
      slips.forEach((s, i) => {
        const fall = softer(seg(a, -0.75 + (i % 5) * 0.07, -0.2 + (i % 5) * 0.07)), at = 0.14 + ((i * 5) % n) * 0.04, k = softer(seg(p, at, at + 0.17));
        const [x0, y0] = from[i], [x1, y1] = mouth[to[i]], bend = Math.min(y0, y1) - 70, r = 1 - k;
        const x = r * r * x0 + 2 * r * k * lerp(x0, x1, 0.55) + k * k * x1, y = r * r * y0 + 2 * r * k * bend + k * k * y1;
        s.style.transform = `translate3d(${x.toFixed(1)}px,${(y - (1 - fall) * (320 + 60 * (i % 4))).toFixed(1)}px,0) rotate(${(LIE[i % LIE.length][2] * r * (RTL ? -1 : 1)).toFixed(1)}deg) scale(${(1 - 0.66 * k).toFixed(3)})`;
        s.style.opacity = (seg(fall, 0.05, 0.4) * (1 - seg(k, 0.86, 1))).toFixed(3);
        open[to[i]] = Math.max(open[to[i]], Math.sin(Math.PI * seg(k, 0.35, 1)));
        full[to[i]] += k > 0.9;
      });
      bins.forEach((b, i) => {
        b.style.setProperty('--o', open[i].toFixed(3));
        const t = digits(full[i]);
        if (said[i] !== t) { has[i].textContent = said[i] = t; b.classList.toggle('some', full[i] > 0); }
      });
      // when the last one is in, the folders step forward
      const e = soft(seg(p, 0.84, 0.98));
      row.style.transform = e ? `translateY(${(-lift * e).toFixed(1)}px) scale(${(1 + (view.phone ? 0.02 : 0.1) * e).toFixed(3)})` : '';
      undo.style.setProperty('--u', soft(seg(p, 0.88, 0.98)).toFixed(3));
    },
  };
});
