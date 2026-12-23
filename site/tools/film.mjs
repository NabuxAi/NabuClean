// Films somebody scrolling through the page: node tools/film.mjs <out folder> <url> <width>x<height> <seconds> [part/parts] [{"scale":1,"ua":"…"}]
import { createRequire } from 'node:module';
import fs from 'node:fs';
import path from 'node:path';
import { clock } from './clock.mjs';

let pw;
try { pw = createRequire(import.meta.url)('playwright'); } catch { pw = createRequire('/opt/node22/lib/node_modules/')('playwright'); }
const [, , out, url, dim, secs, part = '0/1', extra = '{}'] = process.argv;
const [width, height] = dim.split('x').map(Number), [me, parts] = part.split('/').map(Number), opt = JSON.parse(extra);
fs.mkdirSync(out, { recursive: true });
const b = await pw.chromium.launch({ args: ['--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] });
const cx = await b.newContext({ viewport: { width, height }, deviceScaleFactor: opt.scale || 1, ...(opt.ua ? { userAgent: opt.ua, isMobile: true, hasTouch: true } : {}) });
const p = await cx.newPage();
p.on('pageerror', (e) => console.log('PAGEERROR', e.message));
await p.addInitScript(clock);
await p.goto(url, { waitUntil: 'load' });
await p.waitForTimeout(3500);

// how long the eye stays: [seconds, where]; a place is a scene and how many screens into it
const way = await p.evaluate(() => {
  document.documentElement.style.scrollBehavior = 'auto';
  const top = (n) => document.querySelector(`[data-scene="${n}"]`).getBoundingClientRect().top + scrollY, h = innerHeight, high = (n) => document.querySelector(`[data-scene="${n}"]`).offsetHeight;
  const end = (n, k = 1) => top(n) + (high(n) - h) * k;
  return [[0, 0], [1.5, 0], [4.7, 1.45 * h], [14.2, 6.55 * h], [16.4, top('junk')], [19.6, end('junk')], [21.6, top('guard') + 0.05 * h], [23.4, end('guard')], [25.0, top('speed') + 0.05 * h], [26.8, end('speed')], [28.4, top('twins')], [31.2, end('twins')], [32.8, top('map')], [37.0, end('map')],
    [38.6, top('pair')], [40.2, end('pair')], [44.2, end('promise')], [46.0, top('down')], [48.4, top('down')]];
});
const last = way[way.length - 1][0], total = +secs, FPS = 30, n = Math.round(total * FPS);
const raw = (t) => { const s = Math.min(last, Math.max(0, t * (last / total))); let i = 1; while (i < way.length - 1 && way[i][0] < s) i++; const [a, x] = way[i - 1], [c, y] = way[i]; return x + (y - x) * Math.min(1, Math.max(0, (s - a) / (c - a))); };
const at = (t) => { let s = 0; for (let i = -12; i <= 12; i++) s += raw(t + i * 0.035); return s / 25; };

const from = Math.floor((n * me) / parts), to = Math.floor((n * (me + 1)) / parts), lead = me ? 24 : 0, over = me + 1 < parts ? 10 : 0;
await p.evaluate(() => window.__film.start(20000));
if (from - lead > 0) await p.evaluate((ms) => window.__film.step(ms), ((from - lead) * 1000) / FPS);
for (let i = from - lead; i < Math.min(n, to + over); i++) {
  await p.evaluate(async ([y, ms]) => { scrollTo(0, y); dispatchEvent(new Event('scroll')); await window.__film.step(ms); }, [at(i / FPS), 1000 / FPS]);
  if (i < from) continue;
  await p.screenshot({ path: path.join(out, `${me}_${String(i).padStart(5, '0')}.jpg`), type: 'jpeg', quality: 92 });
}
await b.close();
console.log('DONE', part);
