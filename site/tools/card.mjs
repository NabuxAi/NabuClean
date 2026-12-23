// The picture that chat programs show beside a link: node tools/card.mjs
import { createRequire } from 'node:module';
import fs from 'node:fs';
import path from 'node:path';
import { LANGS } from '../page/text.mjs';
let pw;
try { pw = createRequire(import.meta.url)('playwright'); } catch { pw = createRequire('/opt/node22/lib/node_modules/')('playwright'); }
const root = path.join(path.dirname(new URL(import.meta.url).pathname), '..');
const uri = (f, type) => `data:${type};base64,${fs.readFileSync(path.join(root, f)).toString('base64')}`;
const b = await pw.chromium.launch();
for (const [l, t] of Object.entries(LANGS)) {
  const p = await b.newPage({ viewport: { width: 1200, height: 630 } });
  const fa = l === 'fa';
  await p.setContent(`<html dir="${t.dir}"><style>
  @font-face{font-family:F;src:url(${uri(`fonts/${fa ? 'vazirmatn-arabic' : 'inter-latin'}.woff2`, 'font/woff2')});font-weight:100 900}
  *{margin:0;box-sizing:border-box}body{width:1200px;height:630px;overflow:hidden;color:#fff;font-family:F;background:radial-gradient(60% 90% at 20% 0,#6b0b98,transparent),radial-gradient(60% 90% at 90% 90%,#100043,transparent),linear-gradient(120deg,#52007b,#1c0040)}
  img.o{position:absolute;width:660px;top:-14px;inset-inline-end:-6px}div{position:absolute;inset-inline-start:70px;top:50%;transform:translateY(-50%);width:600px}
  p{display:flex;align-items:center;gap:16px;font-size:30px;font-weight:600;margin-bottom:38px}p img{width:52px}h1{font-weight:${fa ? 360 : 300};font-size:${fa ? 74 : 84}px;line-height:${fa ? 1.36 : 1.05};letter-spacing:${fa ? 0 : '-.036em'}}small{display:block;margin-top:34px;font-size:25px;opacity:.8}</style>
  <img class="o" src="${uri('media/hero.webp', 'image/webp')}"><div><p><img src="${uri('media/icon.png', 'image/png')}">${t.brand}</p><h1>${t.hero.h.join('<br>')}</h1><small>${t.hero.facts[0]}  ·  ${t.hero.facts[1]}</small></div></html>`);
  await p.waitForTimeout(500);
  await p.screenshot({ path: path.join(root, `media/card-${l}.jpg`), type: 'jpeg', quality: 86 });
}
await b.close();
