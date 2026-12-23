// The first act: the camera flies from the headline into the monitor, finds the program there, and scrolling runs its film.
import { scene, view, FILES, seg, lerp, soft, softer, clamp, wake, RTL } from './stage.js';
import { Reel } from './reel.js';

const FLY = [0.03, 1.34];                        // screens of scrolling for the flight
const ROLL = 1.5;                                // the film starts here
// [screens, time in the film]: every step of the checkup gets the same way, whatever it took on the clock
const CUT = [[0, 0.1], [0.28, 0.8], [0.72, 1.93], [1.22, 3.63], [1.72, 5.33], [2.22, 7.03], [2.72, 8.73], [3.22, 10.43], [3.46, 11.1], [3.86, 12.1], [4.76, 17.9], [5.0, 18.9], [5.1, 19.67]];
const SUBS = [0, 0.62, 1.2, 1.7, 2.2, 2.7, 3.24, 3.86, 4.82, 5.3];
const AURA = ['#ff4fe0', '#46e07a', '#ff43b8', '#ff9a3a', '#4da0ff', '#3fe0b4', '#c55bff', '#c55bff', '#ff4fe0'];

const timeAt = (s) => {
  for (let i = 1; i < CUT.length; i++) if (s <= CUT[i][0]) return lerp(CUT[i - 1][1], CUT[i][1], seg(s, CUT[i - 1][0], CUT[i][0]));
  return CUT[CUT.length - 1][1];
};

scene('act', (el) => {
  const $ = (q) => el.querySelector(q);
  const shot = $('.shot-cv'), star = $('.star'), hero = $('.hero'), win = $('.win'), cv = $('.win-cv'), glow = $('.glow'), dim = $('.dim'), cue = $('.cue'), reelBar = $('.reel'), note = $('.note');
  const subs = [...el.querySelectorAll('.subs li')], bars = [...el.querySelectorAll('.reel b')];
  const gs = shot.getContext('2d'), gw = cv.getContext('2d');
  const small = view.phone || matchMedia('(max-width: 820px), (max-aspect-ratio: 1/1)').matches || (navigator.connection && (navigator.connection.saveData || /2g|3g/.test(navigator.connection.effectiveType || '')));
  const wide = !matchMedia('(max-width: 820px), (max-aspect-ratio: 1/1)').matches;
  let state = null, on = -1, seenShot = -1, seenFilm = -1, G = {}, px = 0, py = 0, tx = 0, ty = 0;
  const again = () => { if (state) paint(state); };
  const flight = new Reel(small ? FILES.flightS : FILES.flight, () => { seenShot = -2; again(); });
  const film = new Reel(wide ? FILES.film : FILES.filmS, () => { seenFilm = -2; again(); });

  // first the picture everybody sees, then the flight, then the film
  const go = () => flight.load().then(() => film.load());
  if (document.readyState === 'complete') setTimeout(go, 200); else addEventListener('load', () => setTimeout(go, 200));
  addEventListener('pointermove', (e) => { if (e.pointerType === 'mouse' && state && state.a < 0.1) { tx = e.clientX / view.w - 0.5; ty = e.clientY / view.h - 0.5; wake(); } }, { passive: true });

  function draw(reel, g, canvas, i, was) {
    const f = reel.show(i);
    if (!f || f.k === was) return f ? f.k : was;
    if (canvas.width !== reel.w || canvas.height !== reel.h) { canvas.width = reel.w; canvas.height = reel.h; }
    g.clearRect(0, 0, reel.w, reel.h);
    g.drawImage(f.bitmap, 0, 0);
    return f.k;
  }

  function paint(s) {
    const { a } = s;
    const t = seg(a, FLY[0], FLY[1]);
    // headline
    const off = seg(a, 0.02, 0.34);
    hero.style.opacity = 1 - soft(off);
    hero.style.transform = `translate3d(0,${-off * 0.16 * view.h}px,0)`;
    hero.style.visibility = off >= 1 ? 'hidden' : 'visible';
    cue.style.opacity = 1 - seg(a, 0, 0.1);

    // where the picture of the monitor is and how large
    const k = softer(seg(t, 0, 0.5)), mid = softer(seg(t, 0, 0.4));
    const H = lerp(G.H0, G.H1, k), cx = lerp(G.x0, G.x1, mid), cy = lerp(G.y0, G.y1, mid);
    const has = flight.n && !flight.dead;
    const n = has ? flight.n - 1 : 63, path = (has && flight.path) || null;
    const f = t * n, i0 = Math.floor(f), P = (j) => (path ? lerp(path[i0][j], path[Math.min(n, i0 + 1)][j], f - i0) : [0, 0, 0.6 * (1 + 2.2 * softer(t))][j]);
    const X = cx + P(0) * H, Y = cy + P(1) * H, wide1 = (path ? path[n][2] : 1.94) * G.H1, w = P(2) * H;
    const out = 1 - seg(a, 1.2, 1.5);
    const fly = has && t > 0 && flight.open.size;
    star.style.opacity = fly ? 0 : 1 - seg(a, 0.7, 1.05);
    star.style.visibility = a > 1.1 ? 'hidden' : 'visible';
    const calm = 1 - seg(t, 0, 0.06);
    star.style.transform = `perspective(1400px) translate3d(${cx - G.x0 + px * 16 * calm}px,${cy - G.y0 + py * 12 * calm}px,0) rotateY(${px * 9 * calm}deg) rotateX(${-py * 7 * calm}deg) scale(${(H / G.H0) * (fly ? 1 : w / H / 0.6069)})`;
    shot.style.opacity = fly ? out : 0;
    if (fly && out > 0) {
      seenShot = draw(flight, gs, shot, f, seenShot);
      const q = H / flight.h;
      shot.style.setProperty('--m', `${(12 * (1 - seg(k, 0.3, 0.9))).toFixed(1)}%`);
      shot.style.transform = `translate3d(${cx - 0.8 * H}px,${cy - 0.5 * H}px,0) scale(${q})`;
    }

    // the window stands on the screen of the monitor and grows with it
    const m = clamp(w / wide1, 0.05, 1), up = soft(seg(t, 0.46, 0.66));
    const s2 = a - ROLL, away = seg(a, 6.62, 7.0);
    // while the film runs the window floats a little, as if somebody held the camera
    const hold = view.phone ? 0 : seg(s2, 0, 0.7) * (1 - 0.7 * away);
    const drift = hold ? `perspective(1900px) rotateY(${(Math.sin(s2 * 1.3) * 3.4 * hold).toFixed(2)}deg) rotateX(${((1.7 + Math.cos(s2 * 0.95) * 1.5) * hold).toFixed(2)}deg) ` : '';
    win.style.opacity = up;
    win.style.transform = `translate3d(${X - G.x1 + (G.wx - G.x1) * m}px,${Y - G.y1 + (G.wy - G.y1) * m - (G.wy - G.y1)}px,0) ${drift}scale(${m * (1 - 0.06 * away)})`;
    win.style.filter = up > 0 && up < 1 ? `brightness(${lerp(1.9, 1, up)}) blur(${lerp(6, 0, up)}px)` : '';
    const T = timeAt(clamp(s2, 0, 5.1));
    if (film.n && !film.dead && up > 0) {
      let lo = 0, hi = film.at.length - 1;
      while (lo < hi) { const mid = (lo + hi + 1) >> 1; if (film.at[mid] <= T + 1e-4) lo = mid; else hi = mid - 1; }
      seenFilm = draw(film, gw, cv, lo, seenFilm);
      if (seenFilm >= 0) win.classList.add('ready');
    }

    // subtitles
    let c = -1;
    if (a > 1.32 && a < 6.8) { c = 0; while (c < SUBS.length - 2 && s2 >= SUBS[c + 1]) c++; }
    if (c !== on) {
      subs.forEach((li, j) => { li.classList.toggle('on', j === c); li.classList.toggle('gone', j < c || (c < 0 && a > 3)); });
      if (c >= 0) glow.style.setProperty('--aura', AURA[c]);
      on = c;
    }
    const sh = seg(a, 1.3, 1.5) * (1 - seg(a, 6.66, 6.9));
    reelBar.style.opacity = note.style.opacity = sh;
    glow.style.opacity = 0.5 * seg(a, 1.2, 1.6);
    dim.style.opacity = seg(a, 1.2, 1.7) * (1 - 0.6 * seg(a, 6.6, 7.3));
    if (sh > 0) bars.forEach((b, j) => { b.style.transform = `scaleX(${seg(s2, SUBS[j], Math.min(5.1, SUBS[j + 1]))})`; });
  }

  return {
    size(s) {
      star.style.transform = win.style.transform = '';
      const box = (e) => { let x = 0, yy = 0, n = e; while (n && n !== s.pin) { x += n.offsetLeft; yy += n.offsetTop; n = n.offsetParent; } return [x, yy, e.offsetWidth, e.offsetHeight]; };
      const a = box(star), b = box(win), pin = s.pin.offsetHeight;
      G = { H0: a[3], x0: a[0] + a[2] / 2, y0: a[1] + a[3] / 2, H1: Math.max(pin, view.w / 1.6) * 1.02, x1: view.w / 2, y1: pin / 2, wx: view.w / 2, wy: b[1] + b[3] / 2 };
      seenShot = seenFilm = -2;
    },
    tick(s) {
      state = s;
      const f = 1 - Math.exp(-s.dt * 5);
      px += (tx - px) * f; py += (ty - py) * f;
      paint(s);
      return s.a < 0.1 && Math.abs(tx - px) + Math.abs(ty - py) > 0.002;
    },
  };
});
void RTL;
