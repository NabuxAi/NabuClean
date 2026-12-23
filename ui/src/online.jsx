// The few things that have to do with our server: the question whether the program may tell what kind of PC this is,
// the list of exactly what that is, and the sign that a new version has arrived.
import { useEffect, useState } from 'preact/hooks';
import { Glass } from './glass.jsx';
import { Line } from './icons.jsx';
import { S, bump, fail } from './flows.js';
import { call } from './api.js';
import { digits, lang, useT } from './i18n.js';
import { play } from './sound.js';

export async function answer(yes) {
  S.settings.stats = yes;
  bump();
  try { S.settings = (await call('SaveSettings', S.settings)) || S.settings; bump(); } catch (e) { fail(e); }
}

const size = (t, gb) => (gb >= 1000 ? `${digits((gb / 1000).toFixed(1).replace(/\.0$/, ''))} ${t.u[1]}` : `${digits(gb)} ${t.u[0]}`);
const land = (r) => { try { return new Intl.DisplayNames([lang()], { type: 'region' }).of(r); } catch { return r; } };

// Every value the program would send, nothing left out. It comes from the same function that sends it.
export function FactList() {
  const t = useT().online;
  const [f, setF] = useState(null);
  useEffect(() => { call('Facts').then(setF).catch(fail); }, []);
  if (!f) return <p class="facts-wait">{t.oneMoment}</p>;
  const rows = [
    ['windows', `${f.windows} (${f.build})`, 1], ['cpu', f.cpu, 1], ['cores', digits(`${f.cores} / ${f.threads}`), 1], ['memory', size(t, f.memory)],
    ['graphics', f.graphics.join(', '), 1], ['drives', f.drives.map((d) => `${{ nvme: 'NVMe', ssd: 'SSD', hdd: 'HDD', usb: 'USB' }[d.kind] || ''} \u2068${size(t, d.size)}\u2069`).join(lang() === 'fa' ? '، ' : ', ')],
    ['screen', digits(`${f.screen.replace('x', ' × ')}`), 1], ['scale', digits(`${f.scale}%`)], ['kind', f.laptop ? t.laptop : t.desktop], ['region', f.region ? land(f.region) : ''],
    ['version', digits(f.version)], ['lang', f.lang === 'fa' ? 'فارسی' : 'English'], ['id', t.random],
  ].filter((r) => r[1]);
  return <dl class="facts">{rows.map(([k, v, ltr]) => <div key={k}><dt>{t.f[k]}</dt><dd><bdi dir={ltr ? 'ltr' : document.documentElement.dir}>{v}</bdi></dd></div>)}</dl>;
}

export function Consent() {
  const t = useT().online;
  const [all, setAll] = useState(false);
  useEffect(() => { play('panel'); }, []);
  return (
    <div class="veil">
      <Glass class="dialog consent" radius={26} bezel={18} thick={24} blur={14} role="dialog" aria-modal="true" aria-labelledby="consent-title">
        <h3 id="consent-title">{t.title}</h3>
        <p>{t.text}</p>
        {all ? <FactList /> : <button class="link nodrag" onClick={() => setAll(true)}>{t.exactly}</button>}
        <p class="foot">{t.foot}</p>
        <div class="dlg-btns even">
          <button class="btn soft nodrag" onClick={() => answer(false)}>{t.no}</button>
          <button class="btn soft nodrag" onClick={() => answer(true)}>{t.yes}</button>
        </div>
      </Glass>
    </div>
  );
}

const install = () => call('Install').catch(fail);

// A small button beside the settings: the new version is here and waits for a restart.
export function NewsPill() {
  const t = useT().online;
  const n = S.news;
  if (!n || n.state !== 'ready') return null;
  return <button class="fresh nodrag" title={(n.notes && (n.notes[lang()] || n.notes.en)) || ''} onClick={install}><Line name="restart" size={13} w={2.6} /><span>{t.ready(digits(n.version))}</span></button>;
}

// The line about versions in the settings.
export function NewsRow() {
  const t = useT().online;
  const n = S.news || { state: '' };
  const text = { '': '', asking: t.asking, current: t.current, loading: t.loading(digits(n.version || ''), digits(Math.round((n.pct || 0) * 100))), ready: t.ready(digits(n.version || '')), failed: t.failed }[n.state];
  return (
    <div class="set-row news"><span>NabuClean {digits((S.info && S.info.version) || '')}{text && <small>{text}</small>}</span>
      {n.state === 'ready' ? <button class="btn tiny nodrag" onClick={install}>{t.restart}</button> : <button class="btn tiny nodrag" disabled={n.state === 'asking' || n.state === 'loading'} onClick={() => call('LookForUpdate').catch(fail)}>{t.look}</button>}
    </div>
  );
}
