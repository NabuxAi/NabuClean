// Pictures of the page at chosen places: node tools/look.mjs <out-prefix> <url> <width>x<height> <places>   (place: screens from the top, or #id+screens)
import { createRequire } from 'node:module';
let pw;
try { pw = createRequire(import.meta.url)('playwright'); } catch { pw = createRequire('/opt/node22/lib/node_modules/')('playwright'); }
const [, , out, url, dim, places, extra = '{}'] = process.argv;
const [width, height] = dim.split('x').map(Number), opt = JSON.parse(extra);
const b = await pw.chromium.launch({ args: ['--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] });
const cx = await b.newContext({ viewport: { width, height }, deviceScaleFactor: opt.scale || 1, reducedMotion: opt.calm ? 'reduce' : 'no-preference', javaScriptEnabled: !opt.nojs, ...(opt.ua ? { userAgent: opt.ua, isMobile: true, hasTouch: true } : {}) });
const p = await cx.newPage();
p.on('pageerror', (e) => console.log('PAGEERROR', e.message, (e.stack || '').split('\n')[1]));
p.on('console', (m) => { if (m.type() === 'error') console.log('CONSOLE', m.text().slice(0, 200)); });
p.on('requestfailed', (r) => { if (!/ERR_ABORTED/.test(r.failure().errorText)) console.log('FAILED', r.url(), r.failure().errorText); });
await p.goto(url, { waitUntil: 'load' });
await p.waitForTimeout(opt.wait || 1800);
let i = 0;
for (const at of places.split(',')) {
  const y = await p.evaluate(([s, h]) => { const m = /^#([\w-]+)\+?(-?[\d.]*)$/.exec(s); if (m) { const e = document.getElementById(m[1]) || document.querySelector(`[data-scene="${m[1]}"]`); return e.getBoundingClientRect().top + scrollY + (+m[2] || 0) * h; } return +s * h; }, [at, height]);
  await p.evaluate((v) => { document.documentElement.style.scrollBehavior = 'auto'; scrollTo(0, v); }, y);
  await p.waitForTimeout(opt.settle || 1100);
  await p.screenshot({ path: `${out}_${String(i++).padStart(2, '0')}.jpg`, type: 'jpeg', quality: 88, timeout: 60000 });
}
console.log('height', await p.evaluate(() => [document.body.scrollHeight, document.documentElement.scrollWidth, innerWidth]));
await b.close();
