// The drive as bubbles inside bubbles. Scrolling dives from the whole drive down to one forgotten file.
import { seg, softer, lerp, digits, view, wake, FILES, LIVE, scene } from './stage.js';

const N = FILES.tree;
const T = { n: N.drive, kids: [
  { n: N.users, g: 212, go: 1, kids: [
    { n: N.me, g: 209, go: 1, kids: [
      { n: N.app, g: 74, kids: [8, 7, 6, 5, 5, 4, 3, 3, 2, 2] }, { n: N.big, g: 47.6, go: 1, file: 1 }, { n: N.down, g: 31, kids: [6, 5, 4, 2, 2, 1] }, { n: N.inst, g: 11.1, file: 1 }, { n: N.photos, g: 10.9, kids: [4, 3, 3, 2] },
      { n: N.rec, g: 9.4, kids: [4, 3, 2] }, { n: N.bday, g: 4.8, file: 1 }, { n: N.trip2, g: 4.6, file: 1 }, { n: N.trip1, g: 4.4, file: 1 }] },
    { n: N.pub, g: 3, kids: [2, 1] }] },
  { n: N.progs, g: 88, kids: [12, 9, 7, 5, 4, 4, 3, 2, 2, 1] }, { n: N.games, g: 64, kids: [30, 21, 9] }, { n: N.win, g: 41, kids: [14, 9, 6, 4, 3, 2] }, { n: N.projects, g: 33, kids: [8, 6, 5, 3, 3, 2] }, { n: N.data, g: 19, kids: [6, 4, 3, 2] }, { n: N.page, g: 12, file: 1 }] };

// circles around a middle: every next one takes the free place nearest to it that touches two others
function place(rs) {
  const P = [], gap = 0.012 * rs.reduce((s, r) => s + r, 0) / rs.length + 0.02;
  rs.forEach((r, i) => {
    if (!i) { P.push({ x: 0, y: 0, r }); return; }
    if (i === 1) { P.push({ x: P[0].r + r + gap, y: 0, r }); return; }
    let mx = 0, my = 0, m = 0, best = null;
    for (const q of P) { mx += q.x * q.r * q.r; my += q.y * q.r * q.r; m += q.r * q.r; }
    mx /= m; my /= m;
    for (let a = 0; a < P.length; a++) for (let c = a + 1; c < P.length; c++) {
      const A = P[a], B = P[c], ra = A.r + r + gap, rb = B.r + r + gap, dx = B.x - A.x, dy = B.y - A.y, d = Math.hypot(dx, dy);
      if (d > ra + rb) continue;
      const k = (ra * ra - rb * rb + d * d) / (2 * d), h2 = ra * ra - k * k;
      if (h2 < 0) continue;
      for (const g of [1, -1]) {
        const h = Math.sqrt(h2) * g, x = A.x + (k * dx - h * dy) / d, y = A.y + (k * dy + h * dx) / d;
        if (P.some((q) => Math.hypot(q.x - x, q.y - y) < q.r + r + gap - 1e-6)) continue;
        const cost = Math.hypot(x - mx, y - my) + r;
        if (!best || cost < best.cost) best = { x, y, r, cost };
      }
    }
    P.push(best || { x: (P[0].r + r) * 2, y: 0, r });
  });
  // smallest circle around them, found by walking towards the farthest one
  let x = 0, y = 0;
  for (let i = 0, st = 0.5; i < 400; i++, st *= 0.985) { const f = P.reduce((b, q) => (Math.hypot(q.x - x, q.y - y) + q.r > Math.hypot(b.x - x, b.y - y) + b.r ? q : b)); x += (f.x - x) * st * 0.2; y += (f.y - y) * st * 0.2; }
  const R = Math.max(...P.map((q) => Math.hypot(q.x - x, q.y - y) + q.r));
  return P.map((q) => ({ x: (q.x - x) / R, y: (q.y - y) / R, r: q.r / R }));
}
const flat = [], dive = [];
(function walk(node, x, y, r, deep) {
  const me = { n: node.n, g: node.g, x, y, r, deep, file: node.file, go: node.go, kids: !!node.kids };
  flat.push(me);
  if (!deep || node.go) dive.push(me);
  if (!node.kids) return;
  const kids = node.kids.map((k) => (typeof k === 'number' ? { g: k } : k)).sort((a, b) => b.g - a.g);
  const seats = place(kids.map((k) => Math.sqrt(k.g)));
  kids.forEach((k, i) => walk(k, x + seats[i].x * r * 0.93, y + seats[i].y * r * 0.93, seats[i].r * r * 0.93, deep + 1));
})(T, 0, 0, 1, 0);

function canvas(el) {
  const cv = el.querySelector('.map-cv'), g = cv.getContext('2d');
  let W = 0, H = 0, q = 1;
  const font = getComputedStyle(document.body).fontFamily;
  const size = () => { q = Math.min(1.6, devicePixelRatio || 1); W = cv.clientWidth; H = cv.clientHeight; cv.width = W * q; cv.height = H * q; };

  function draw(p, time, still) {
    // the way down: a rest on every level, then the next bubble fills the view
    const steps = dive.length - 1, u = p * steps, i = Math.min(steps - 1, Math.floor(u)), k = softer(seg(u - i, 0.12, 0.9));
    const A = dive[i], B = dive[i + 1], fit = (b) => (b === dive[steps] ? b.r * 1.9 : b.r * (view.phone ? 1.12 : 1.06));
    const ra = fit(A), rb = fit(B), r = ra * Math.pow(rb / ra, k), way = ra === rb ? k : (ra - r) / (ra - rb);
    const x = lerp(A.x, B.x, way), y = lerp(A.y, B.y, way);
    const phone = view.phone, rtl = document.documentElement.dir === 'rtl';
    const S = (still ? Math.min(W, H) * 0.51 : phone ? Math.min(W * 0.52, H * 0.34) : Math.min(H * 0.46, W * 0.32)) / r;
    const ox = still || phone ? W / 2 : W * (rtl ? 0.34 : 0.66), oy = still ? H / 2 : phone ? H * 0.62 : H * 0.52;
    g.setTransform(q, 0, 0, q, 0, 0);
    g.clearRect(0, 0, W, H);
    g.textAlign = 'center';
    const last = dive[steps], found = seg(p, 0.86, 1);
    for (const b of flat) {
      const sr = b.r * S;
      if (sr < 1.4) continue;
      const wob = b.deep ? Math.min(3.5, sr * 0.018) : 0;
      const sx = ox + (b.x - x) * S + Math.sin(time * 0.6 + b.x * 40) * wob, sy = oy + (b.y - y) * S + Math.cos(time * 0.5 + b.y * 50) * wob;
      if (sx + sr < -20 || sx - sr > W + 20 || sy + sr < -20 || sy - sr > H + 20) continue;
      const show = b.deep < 2 ? 1 : seg(sr, 3, 14);
      if (!show) continue;
      const big = Math.max(W, H), fade = 1 - seg(sr, big * 0.7, big * 1.5) * 0.85;
      const hot = b === last ? found : 0;
      const gr = g.createRadialGradient(sx - sr * 0.3, sy - sr * 0.42, sr * 0.1, sx, sy, sr);
      if (b.file) {
        gr.addColorStop(0, hot ? `rgba(255,${lerp(190, 200, hot)},255,.95)` : 'rgba(214,176,255,.85)');
        gr.addColorStop(0.55, hot ? `rgba(${lerp(150, 236, hot)},${lerp(86, 58, hot)},${lerp(245, 214, hot)},.85)` : 'rgba(150,86,245,.62)');
        gr.addColorStop(1, hot ? `rgba(${lerp(86, 150, hot)},${lerp(30, 6, hot)},${lerp(190, 140, hot)},.8)` : 'rgba(86,30,190,.55)');
      } else {
        gr.addColorStop(0, `rgba(255,255,255,${0.17 * fade})`);
        gr.addColorStop(0.72, `rgba(200,160,255,${0.075 * fade})`);
        gr.addColorStop(1, `rgba(226,200,255,${0.2 * fade})`);
      }
      g.globalAlpha = show;
      if (hot) { g.save(); g.shadowColor = 'rgba(255,90,230,.9)'; g.shadowBlur = 90 * hot; }
      g.fillStyle = gr;
      g.beginPath(); g.arc(sx, sy, sr, 0, 7); g.fill();
      if (hot) g.restore();
      g.lineWidth = Math.min(1.6, 0.5 + sr * 0.01);
      g.strokeStyle = `rgba(255,255,255,${0.34 * fade})`;
      g.stroke();
      if (sr > 12 && sr < big) {                    // the light on the glass
        g.strokeStyle = `rgba(255,255,255,${0.5 * fade})`;
        g.lineWidth = Math.min(5, sr * 0.035); g.lineCap = 'round';
        g.beginPath(); g.arc(sx, sy, sr * 0.9, -2.55, -1.85); g.stroke();
      }
      if (b.n && b.deep && !(still && b.go && b.kids)) {
        // a folder shows its name until it opens
        const room = b.kids ? seg(sr, 26, 44) * (1 - seg(sr, 120, 190)) : seg(sr, 24, 40);
        if (room > 0.01) {
          const fs = Math.min(b.file ? 30 : 21, Math.max(10.5, sr * (b.n.length > 13 ? 0.15 : 0.24)));
          g.globalAlpha = show * room * (b === last ? 1 : 1 - found);
          g.fillStyle = '#fff';
          g.font = `600 ${fs}px ${font}`;
          const fits = g.measureText(b.n).width < sr * 1.86;
          g.shadowColor = 'rgba(30,0,70,.7)'; g.shadowBlur = 9;
          g.direction = 'ltr';
          if (fits) {
            g.fillText(b.n, sx, sy + (sr > 34 ? 0 : fs * 0.35));
            g.direction = rtl ? 'rtl' : 'ltr';
            if (sr > 34 && b.g) { g.font = `500 ${fs * 0.86}px ${font}`; g.fillStyle = 'rgba(255,255,255,.82)'; g.fillText(`${digits(b.g)} ${N.GB}`, sx, sy + fs * 1.35); }
          }
          g.shadowBlur = 0;
        }
      }
      g.globalAlpha = 1;
    }
  }
  return { size, draw, cv };
}

const el = document.querySelector('[data-scene="map"]');
if (el) {
  if (LIVE) {
    scene('map', () => {
      const c = canvas(el), found = el.querySelector('.found'), say = el.querySelector('.say');
      let time = 0;
      return {
        size: c.size,
        tick({ p, a, dt }) {
          time += dt;
          const end = el.offsetHeight / view.h - 1;   // the screen on which the next chapter begins to push it away
          c.draw(p, time);
          c.cv.style.opacity = seg(a, -0.5, 0) * (1 - seg(a, end, end + 0.5));
          say.style.opacity = 1 - seg(p, 0.16, 0.34) * 1;
          found.style.opacity = softer(seg(p, 0.86, 0.97));
          found.style.translate = `0 ${(1 - softer(seg(p, 0.86, 0.97))) * 40}px`;
          return a > -1 && a < el.offsetHeight / view.h;
        },
      };
    });
  } else { const c = canvas(el), f = () => { c.size(); c.draw(0, 0, true); }; addEventListener('resize', f); f(); if (document.fonts) document.fonts.ready.then(f); }
}
void wake;
