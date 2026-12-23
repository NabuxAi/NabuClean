// Films the window of the program for the website, picture by picture, on a clock of its own: nothing is ever dropped.
//   node record.mjs <out folder> <page url> <plan.json> [first/parts]
// plan: { size: [w, h], alpha: true, loops: "folder with name_000.png", steps: [[seconds, "click:.x" or js]], at: [seconds of every picture] }
import { createRequire } from 'node:module';
import fs from 'node:fs';
import path from 'node:path';
import { clock } from './clock.mjs';

let pw;
try { pw = createRequire(import.meta.url)('playwright'); } catch { pw = createRequire('/opt/node22/lib/node_modules/')('playwright'); }
const [, , out, url, planFile] = process.argv;
const plan = JSON.parse(fs.readFileSync(planFile, 'utf8'));
fs.mkdirSync(out, { recursive: true });
const b = await pw.chromium.launch({ args: ['--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] });
const cx = await b.newContext({ viewport: { width: plan.size[0], height: plan.size[1] }, deviceScaleFactor: plan.scale || 1 });
const p = await cx.newPage();
p.on('pageerror', (e) => console.log('PAGEERROR', e.message));
if (plan.loops) await p.route('**/loops/*.png', (r) => r.fulfill({ path: path.join(plan.loops, path.basename(new URL(r.request().url()).pathname)) }));
await p.addInitScript(clock);
await p.goto(url);
await p.addStyleTag({ content: `.art video{display:none!important}.art img{opacity:1!important}${plan.css || ''}` });
await p.waitForTimeout(1200);
await p.evaluate(() => window.__film.start());
const todo = [...(plan.steps || [])], FPS = 30;
let k = 0;
const lim = (name, q) => Promise.race([q, new Promise((_, bad) => { setTimeout(() => bad(new Error(`stuck in ${name} at ${k}`)), 15000); })]);
for (let i = 0; k < plan.at.length; i++) {
  const now = i / FPS;
  while (todo.length && todo[0][0] <= now + 1e-6) {
    const [, js] = todo.shift();
    await p.evaluate((s) => { if (s.startsWith('click:')) document.querySelector(s.slice(6)).click(); else (0, eval)(s); }, js);
  }
  await lim('step', p.evaluate((ms) => window.__film.step(ms), 1000 / FPS));
  if (plan.at[k] > now + 1e-6) continue;
  await lim('objects', p.evaluate(() => window.__film.objects()));
  const file = path.join(out, `${String(k).padStart(4, '0')}`);
  await lim('picture', p.screenshot(plan.alpha ? { path: `${file}.png`, omitBackground: true } : { path: `${file}.jpg`, type: 'jpeg', quality: 95 }));
  while (k < plan.at.length && plan.at[k] <= now + 1e-6) k++;
}
await b.close();
console.log('DONE', out, k);
