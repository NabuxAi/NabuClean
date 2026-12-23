// Five equal files slide over each other until one is left.
import { scene, seg, soft, softer, lerp, digits, RTL, view } from './stage.js';

scene('twins', (el) => {
  const cards = [...el.querySelectorAll('.copy')], count = el.querySelector('.count'), tag = el.querySelector('.copy em');
  const n = cards.length, EACH = 4.1;
  let W = 300, wide = 0.4, shown = '';
  // place of every card in the fan; card 0 is the one that stays
  const seat = [0, -1, 1, -2, 2];
  cards.forEach((c, i) => { c.style.zIndex = 20 - Math.abs(seat[i]) * 2 + (i === 0 ? 5 : 0); });
  return {
    size() {
      W = cards[0].offsetWidth;
      const d = el.querySelector('.deck').getBoundingClientRect(), mid = d.left + d.width / 2; // the outer cards stay on the page
      wide = view.phone ? 0.2 : Math.max(0.2, Math.min(0.4, (Math.min(mid, view.w - mid) - 16) / W / 2 - 0.29));
    },
    tick({ a, p }) {
      const come = softer(seg(a, -0.62, 0.05));
      let gone = 0;
      cards.forEach((c, i) => {
        const at = 0.2 + (i - 1) * 0.14, k = i ? softer(seg(p, at, at + 0.2)) : 0, s = seat[i] * (RTL ? -1 : 1);
        gone += k;
        const open = come * (1 - k);
        const x = s * W * wide * open, y = (Math.abs(s) * W * 0.07 + (1 - come) * W * (0.9 + 0.25 * i)) * (1 - k);
        const last = i === 0 ? 1 + 0.22 * soft(seg(p, 0.74, 0.95)) : lerp(1 - Math.abs(s) * 0.05, 0.96, k);
        c.style.transform = `translate3d(${x.toFixed(1)}px,${y.toFixed(1)}px,0) rotate(${(s * 7.5 * open).toFixed(2)}deg) scale(${last.toFixed(3)})`;
        c.style.opacity = i ? 1 - seg(k, 0.82, 1) : 1;
      });
      const t = digits((gone * EACH).toFixed(1));
      if (t !== shown) count.textContent = shown = t;
      const pop = soft(seg(p, 0.76, 0.9));
      tag.style.opacity = pop; tag.style.scale = 0.6 + 0.4 * pop;
      void n;
    },
  };
});
