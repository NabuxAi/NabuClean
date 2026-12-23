// Windows talks and talks, until somebody turns it off. The number under it counts who is still talking.
import { scene, seg, soft, softer, clamp, digits, RTL, view } from './stage.js';

const pop = (t) => (t <= 0 ? 0 : t >= 1 ? 1 : 1 + 2.4 * Math.pow(t - 1, 3) + 1.4 * Math.pow(t - 1, 2)); // a little too far, and back
// where they push themselves in, seen from the middle of the picture: 1 is as far as the room goes
const SEAT = [[-0.55, -0.72], [0.62, -0.95], [0.86, -0.36], [-0.9, -0.2], [0.78, 0.3], [-0.72, 0.4], [0.42, 0.84], [-0.36, 1]];

// Everybody makes noise, but nobody sits on somebody else: they are pushed apart until each can be read.
const apart = (at, half, room) => {
  for (let round = 0; round < 240; round++) {
    let moved = false;
    for (let i = 0; i < at.length; i++) {
      for (let j = i + 1; j < at.length; j++) {
        const dx = at[j][0] - at[i][0], dy = at[j][1] - at[i][1];
        const x = half[i][0] + half[j][0] + 12 - Math.abs(dx), y = half[i][1] + half[j][1] + 9 - Math.abs(dy);
        if (x <= 0.5 || y <= 0.5) continue;
        moved = true;
        const wide = 2 * (half[i][0] + half[j][0]) + 12 <= room[1] - room[0]; // two of them fit side by side
        const k = wide && x < y ? 0 : 1, by = ((k ? y : x) / 2) * ((k ? dy : dx) < 0 ? -1 : 1);
        at[i][k] -= by;
        at[j][k] += by;
      }
    }
    at.forEach((a, i) => {
      a[0] = clamp(a[0], room[0] + half[i][0], room[1] - half[i][0]);
      a[1] = clamp(a[1], room[2] + half[i][1], room[3] - half[i][1]);
    });
    if (!moved) break;
  }
};

scene('hush', (el) => {
  const q = (s) => el.querySelector(s), count = q('.count'), art = q('.art'), box = q('.noise'), all = [...el.querySelectorAll('.nag')];
  let nags = all, at = [], shown = '';
  return {
    size() {
      const pin = q('.pin').getBoundingClientRect(), b = box.getBoundingClientRect(), x = b.left + b.width / 2, y = b.top + b.height / 2;
      const top = (view.phone ? q('.say').getBoundingClientRect().bottom + 14 : pin.top + 92) - y, end = q('.big').getBoundingClientRect().top - 12 - y;
      const left = (RTL || view.phone ? 12 : b.left - 34) - x, right = (RTL && !view.phone ? b.right + 34 : view.w - 12) - x;
      // on a small screen only as many come as there is room for
      const wide = Math.max(...all.map((n) => n.offsetWidth)) * 1.7 < right - left ? 2 : 1;
      let free = (end - top) * wide;
      nags = all.filter((n, i) => (free -= n.offsetHeight + 9) > 0 || i < 2);
      all.forEach((n) => (n.style.visibility = nags.includes(n) ? '' : 'hidden'));
      at = nags.map((n, i) => [(SEAT[i][0] * (RTL ? -1 : 1) * b.width) / (view.phone ? 2.8 : 2.2), top + ((SEAT[i][1] + 1) / 2) * (end - top)]);
      apart(at, nags.map((n) => [n.offsetWidth / 2, n.offsetHeight / 2]), [left, right, top, end]);
    },
    tick({ p, now }) {
      let loud = 0;
      nags.forEach((n, i) => {
        const come = pop(seg(p, 0.02 + i * 0.045, 0.09 + i * 0.045)), off = 0.5 + i * 0.046, go = softer(seg(p, off + 0.012, off + 0.09));
        const on = come > 0.3 && p < off;
        loud += on;
        n.classList.toggle('on', p < off);
        const beg = on ? Math.sin(now / 90 + i * 2) * Math.pow(Math.max(0, Math.sin(now / 1300 + i * 1.7)), 14) * 2.2 : 0; // now and then one of them shakes
        n.style.opacity = Math.min(1, come * 1.6) * (1 - go);
        n.style.transform = `translate3d(${at[i][0].toFixed(1)}px,${(at[i][1] + 26 * go).toFixed(1)}px,0) scale(${((0.72 + 0.28 * come) * (1 - 0.14 * go)).toFixed(3)}) rotate(${beg.toFixed(2)}deg)`;
      });
      const calm = soft(seg(p, 0.82, 0.97)), press = seg(p, 0.02, 0.4) * (1 - calm);
      art.style.transform = `scale(${(1 - 0.12 * press + 0.1 * calm).toFixed(3)})`;
      art.style.opacity = (1 - 0.35 * press).toFixed(3);
      const t = digits(loud);
      if (t !== shown) count.textContent = shown = t;
      return loud > 0;
    },
  };
});
