// The chapters that simply pass by: rows that tick, switches that go off, bars that grow, words that light up.
import { scene, seg, clamp, softer, RTL, view } from './stage.js';

scene('guard', (el) => {
  const rows = [...el.querySelectorAll('.rows li')];
  let tops = [];
  return {
    size() { tops = rows.map((r) => { let y = 0, n = r; while (n && n !== el) { y += n.offsetTop; n = n.offsetParent; } return y; }); },
    tick({ a }) { const line = a * view.h + view.h * 0.76; rows.forEach((r, i) => r.classList.toggle('on', tops[i] < line)); },
  };
});

scene('speed', (el) => {
  const rows = [...el.querySelectorAll('.apps li')];
  let tops = [];
  return {
    size() { tops = rows.map((r) => { let y = 0, n = r; while (n && n !== el) { y += n.offsetTop; n = n.offsetParent; } return y; }); },
    tick({ a }) { const line = a * view.h + view.h * 0.52; rows.forEach((r, i) => r.classList.toggle('quit', r.dataset.keep === '0' && tops[i] < line)); },
  };
});

scene('pair', (el) => {
  const bars = [...el.querySelectorAll('.weigh li')], files = [...el.querySelectorAll('.fchip')], cloud = el.querySelector('.rise .art');
  return {
    tick({ q }) {
      bars.forEach((b, i) => b.style.setProperty('--k', softer(seg(q, 0.3 + i * 0.03, 0.56 + i * 0.03)).toFixed(3)));
      const W = el.querySelector('.rise').offsetWidth;
      files.forEach((f, i) => {
        const k = softer(seg(q, 0.42 + i * 0.05, 0.62 + i * 0.05)), cx = W / 2 - (f.offsetLeft + f.offsetWidth / 2);
        f.style.transform = `translate3d(${(cx * k).toFixed(1)}px,${(-170 * k + 26 * (1 - seg(q, 0.2, 0.4))).toFixed(1)}px,0) scale(${(1 - 0.72 * k).toFixed(3)})`;
        f.style.opacity = seg(q, 0.2, 0.32) * (1 - seg(k, 0.72, 1));
      });
      cloud.style.transform = `translate3d(0,${(30 * (1 - softer(seg(q, 0.2, 0.55)))).toFixed(1)}px,0)`;
    },
  };
});

scene('promise', (el) => {
  const words = [...el.querySelectorAll('li span')];
  let pos = [];
  return {
    size() { const t = el.getBoundingClientRect().top; pos = words.map((w) => { const r = w.getBoundingClientRect(), x = r.left / view.w; return r.top - t + r.height * 1.7 * (RTL ? 1 - x : x); }); },
    tick({ a }) { const line = a * view.h + view.h * 0.74; words.forEach((w, i) => { const o = clamp((line - pos[i]) / (view.h * 0.12)).toFixed(2); if (w.dataset.o !== o) { w.dataset.o = o; w.style.setProperty('--o', o); } }); },
  };
});
