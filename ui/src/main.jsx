import './style.css';
import { render } from 'preact';
import { useEffect, useLayoutEffect, useState } from 'preact/hooks';
import { Background, BigButton, Grips, Lights, Sidebar } from './shell.jsx';
import { SmartTiles } from './smart.jsx';
import { Activity, Done, Intro, Results, Scanning, Tools, arrange, describe } from './pages.jsx';
import { AskWay, MergeBox, SortDone, SortPick, SortPlan, canMerge, mergeView, openMerge, pickFolder, putBack, runMerge, runSort, sortGroups, sortTotals, startSort } from './sort.jsx';
import { Confirm, Manager, Toggle } from './manager.jsx';
import { LensMap, LensPick } from './lens.jsx';
import { explain, windowsView } from './windows.jsx';
import { Consent, FactList, NewsPill, NewsRow, answer } from './online.jsx';
import { Glass, followLight } from './glass.jsx';
import { AskPanel, WhatIs, openAsk } from './ask.jsx';
import { Line } from './icons.jsx';
import { S, act, fail, halt, loadActivity, over, refreshInfo, resume, scan, set, smartRun, smartScan, smartStop, useStore, bump } from './flows.js';
import { call, inApp, isDemo, win } from './api.js';
import { lang, num, setLang, size, useT } from './i18n.js';
import { MAC, ORDER } from './modules.js';
import { mute, play } from './sound.js';

const MARGIN = { x: 26, top: 22, bottom: 62 };
const params = new URLSearchParams(location.search);

function useView(opaque) {
  const calc = () => {
    const w = window.innerWidth, h = window.innerHeight;
    const max = w >= screen.availWidth - 2 && h >= screen.availHeight - 60 && !params.has('window');
    const bare = opaque || max;
    const u = bare ? Math.min(w / 1200, h / 720) : Math.min(w / (1200 + 2 * MARGIN.x), h / (720 + MARGIN.top + MARGIN.bottom));
    const W = bare ? w / u : w / u - 2 * MARGIN.x;
    const H = bare ? h / u : h / u - MARGIN.top - MARGIN.bottom;
    return { u, W, H: bare ? H - 36 : H, bare };
  };
  const [v, setV] = useState(calc);
  useLayoutEffect(() => {
    const f = () => setV(calc());
    f();
    window.addEventListener('resize', f);
    return () => window.removeEventListener('resize', f);
  }, [opaque]);
  useLayoutEffect(() => { document.documentElement.style.fontSize = `${16 * v.u}px`; }, [v.u]);
  return v;
}

function App() {
  const t = useT();
  useStore();
  const [route, setRoute] = useState(params.get('page') || 'smart');
  const [mgr, setMgr] = useState(null);
  const [q, setQ] = useState(null);
  const [gear, setGear] = useState(false);
  const [asking, setAsking] = useState(false);
  useEffect(() => { if (!MAC && S.settings.stats === undefined && (inApp() || params.has('consent'))) { const w = setTimeout(() => setAsking(true), 1400); return () => clearTimeout(w); } return undefined; }, []);
  const opaque = !!(S.info && S.info.transparent === false) || !!S.settings.opaque;
  const view = useView(opaque);
  const st = ORDER.includes(route) ? S[route] : null;
  useEffect(() => { if (mgr) play('panel'); }, [mgr]);
  const phase = st ? st.phase : 'plain';
  const isMod = !!st;
  const wide = phase === 'intro' || !isMod;
  const slim = !wide || !!mgr;
  const busy = phase === 'scan' || phase === 'run';

  useEffect(() => { loadActivity().catch(() => {}); }, []);
  useEffect(() => {
    const k = (e) => {
      if (e.key === 'Escape' && !q) { if (gear) setGear(false); else if (mgr) setMgr(null); }
    };
    window.addEventListener('keydown', k);
    return () => window.removeEventListener('keydown', k);
  });

  const go = (id) => { if (id !== route) play('glide'); setMgr(null); setGear(false); setRoute(id); if (id === 'activity') loadActivity().catch(() => {}); };
  const ask = (question, yes) => setQ({ ...question, run: yes });
  const uiFor = (id) => ({
    open: (g) => setMgr({ id, group: g }),
    ask,
    run: (ids, list) => { setMgr(null); act(id, { items: ids }, list); },
    clean: (items, b) => {
      const bytes = b || items.reduce((s, i) => s + i.bytes, 0);
      const bins = items.some((i) => i.id.startsWith('bin:'));
      ask({ title: t.confirmDelete(t.items(num(items.length)), size(bytes)), text: bins && items.every((i) => i.id.startsWith('bin:')) ? t.confirmBinEmpty : t.confirmText, yes: t.clean }, () => {
        setMgr(null);
        act('cleanup', { items: items.map((i) => i.id), bytes }, items.map((i) => ({ id: i.id, name: names(i, t), glyph: glyphs(i), bytes: i.bytes })));
      });
    },
    trash: (mod, rows, bytes) => ask({ title: t.confirmDelete(t.items(num(rows.length)), size(bytes)), text: t.confirmBin, yes: t.toBin }, () => { setMgr(null); act(mod, { trash: rows.map((r) => r.id), bytes }, rows.map((r) => ({ id: r.id, name: r.name, glyph: r.glyph, bytes: r.bytes }))); }),
    merge: (folders) => { setMgr(null); setRoute('sort'); play('glide'); if (S.sort.phase === 'results' || S.sort.phase === 'done') over('sort'); openMerge(folders); },
    close: () => setMgr(null),
    tool: (m, g) => openTool(m, g),
    online: (rows, bytes) => ask({ title: `${t.cloud.f[1][1]}: ${t.items(num(rows.length))} (${size(bytes)})`, text: t.cloud.f[2][1], yes: t.run }, () => { setMgr(null); act('cloud', { online: rows.map((r) => r.id), bytes }, rows.map((r) => ({ id: r.id, name: r.name, glyph: r.glyph, bytes: r.bytes }))); }),
  });

  // the side bar tells what each page is doing
  const badges = {};
  for (const id of ORDER) {
    const m = S[id];
    if (m.phase === 'scan' || m.phase === 'run' || m.phase === 'leave') badges[id] = { kind: 'pie', pct: m.pct };
    else if (m.phase === 'done') badges[id] = { kind: 'done' };
    else if (m.phase === 'results') badges[id] = { kind: id === 'protection' && m.result && m.result.warnings ? 'amber' : 'white' };
  }

  // the round button
  let big = { hidden: true, label: t.scan };
  if (isMod && !mgr) {
    const smart = route === 'smart';
    const merging = route === 'sort' && S.sort.mode === 'merge';
    if (phase === 'intro' && route === 'sort') big = { label: t.sort.choose, on: () => pickFolder(t).then((p) => p && startSort(p, t)) };
    else if (phase === 'intro') big = { label: t.scan, on: () => (smart ? smartScan() : route === 'lens' ? scan('lens', { path: firstDrive() }) : scan(route)) };
    else if (phase === 'leave' || busy) big = { label: t.stop, pct: phase === 'leave' ? 0 : st.pct, on: () => (smart ? smartStop() : halt(route)) };
    else if (phase === 'results' && smart) big = { label: t.run, off: !Object.values(S.smart.checked).some(Boolean), on: smartRun };
    if (phase === 'results' && smart && big.off) big = { hidden: true, label: t.run };
    if (phase === 'results' && route === 'sort') big = merging ? { label: t.sort.goMerge, hidden: !canMerge(st.result), on: () => runMerge(t) } : { label: t.sort.go, hidden: !sortTotals().files, on: runSort };
  }

  // one description per result, for the cards and for the manager
  const need = mgr ? mgr.id : phase === 'results' && route !== 'smart' && route !== 'lens' ? route : null;
  const sorting = need === 'sort' && S.sort.mode === 'sort';
  const info = need === 'windows' && (S.windows.result || mgr) ? windowsView(S.windows.result, t, uiFor(need)) : !need || !S[need].result ? null : sorting ? { groups: sortGroups(t), act: { label: t.sort.go, run: () => { setMgr(null); runSort(); } } } : need === 'sort' ? arrange(mergeView(t, uiFor(need))) : describe(need, S[need].result, t, uiFor(need));
  const title = mgr ? (t[mgr.id].manager || t[mgr.id].name) : t[route].name;
  const review = (id) => setMgr({ id, group: { cleanup: 'system', protection: S.smart.found.protection && S.smart.found.protection.disks.some((d) => d.state !== 'ok') ? 'health' : 'guards', performance: 'tasks', apps: S.smart.found.apps && S.smart.found.apps.updates.length ? 'updates' : 'uninstall', clutter: 'dups' }[id] });
  const openTool = (m, g) => {
    setRoute(m);
    if (g === 'holders') { setMgr({ id: m, group: g }); return; }   // needs no scan
    if (m === 'sort') { if (g) openMerge(); return; }
    if (g && S[m].result) { S[m].phase = 'results'; setMgr({ id: m, group: g }); return; }
    if (g) { scan(m).then(() => { if (S[m].phase === 'results') setMgr({ id: m, group: g }); }); return; }
  };
  const headline = route === 'smart' && !mgr && (phase === 'results' ? (Object.values(S.smart.checked).some(Boolean) ? t.smart.ready : t.smart.clear) : phase === 'done' ? (Object.values(S.smart.runInfo).some((r) => r.bad) ? t.smart.partly : t.smart.well) : null);
  const tilesIn = route === 'smart' && !mgr && (phase === 'scan' || phase === 'results' || phase === 'run' || phase === 'done');
  const hue = mgr ? mgr.id : route;

  return (
    <div class={`stage ${view.bare ? 'bare' : ''} ${slim ? 'is-slim' : ''} ${isMod ? '' : 'is-plain'}`}>
      <div class="window" style={{ '--hue': `var(--hot-${hue})` }}>
        <div class="frame">
          <Background name={hue} busy={busy} />
          <div class="drag" onDblClick={win.max} onPointerDown={(e) => { if (e.button === 0 && e.detail < 2) win.drag(); }} />
          <Sidebar route={route} go={go} slim={slim} badges={badges} />
          {!MAC && <Lights />}
          <div class={`title ${slim ? 'in' : ''}`} key={title}>{title}</div>
          <div class="tops">
            {info && !sorting && !mgr && (MAC ? ['cleanup'] : ['cleanup', 'performance', 'windows']).includes(need) && S.info && !S.info.elevated && <button class="elevate nodrag" title={t.adminWhy} onClick={() => call('Elevate').catch(fail)}><Line name="shield" size={14} />{t.adminGo}</button>}
            <NewsPill />
            <button class="elevate nodrag" onClick={openAsk}><Line name="spark" size={15} w={1.8} />{t.ask.name}</button>
          </div>
          <button class="gear nodrag" aria-label={t.settings} onClick={() => setGear(!gear)}><Line name="gear" size={17} w={1.7} /></button>
          {isMod && !mgr && (phase === 'results' || phase === 'done') && <button class="startover nodrag" onClick={() => over(route)}><Line name={route === 'smart' ? 'restart' : t.dir === 'rtl' ? 'next' : 'back'} size={15} w={2.4} />{t.startOver}</button>}

          <main>
            {isMod && !mgr && (phase === 'intro' || phase === 'leave') && <Intro id={route} out={phase === 'leave'} key={route} />}
            {route === 'lens' && phase === 'intro' && !mgr && <LensPick start={(p) => scan('lens', { path: p })} />}
            {route === 'sort' && phase === 'intro' && !mgr && <SortPick />}
            {isMod && !mgr && route !== 'smart' && busy && <Scanning id={route} st={st} acting={phase === 'run'} texts={route === 'sort' ? sortWords(st, t.sort) : null} />}
            {sorting && info && !mgr && <SortPlan open={(g) => setMgr({ id: 'sort', group: g })} />}
            {info && !sorting && !mgr && <Results id={need} d={info} big={need === 'sort'} key={need} />}
            {route === 'lens' && phase === 'results' && !mgr && <LensMap root={st.result.path} key={st.result.path} ask={ask} remove={(l, b) => act('lens', { trash: l.map((x) => x.path), bytes: b }, l.map((x) => ({ id: x.path, name: x.name, glyph: x.dir ? 'folder' : 'doc', bytes: x.bytes })))} />}
            {route === 'sort' && phase === 'done' && !mgr && <SortDone st={st} close={() => over(route)} log={() => go('activity')} />}
            {isMod && route !== 'smart' && route !== 'sort' && phase === 'done' && !mgr && <Done id={route} st={st} close={() => (route === 'windows' ? resume : over)(route)} log={() => go('activity')} />}
            {route === 'smart' && phase !== 'intro' && phase !== 'leave' && (
              <SmartTiles phase={phase} active={S.smart.active} found={S.smart.found} path={S.smart.path} view={view} jobs={S.smart.jobs} runInfo={S.smart.runInfo} show={tilesIn}
                checked={S.smart.checked} toggle={(id) => set('smart', { checked: { ...S.smart.checked, [id]: !S.smart.checked[id] } })} review={review} />
            )}
            {headline && <h2 class="headline" key={headline}>{headline}</h2>}
            {route === 'smart' && phase === 'done' && !mgr && <Glass as="button" class="btn small viewlog nodrag" radius={9} bezel={6} thick={8} onClick={() => go('activity')}>{t.viewLog}</Glass>}
            {route === 'activity' && <Activity back={(e) => ask({ title: t.sort.backAsk, text: t.sort.backText, yes: t.sort.putBack }, () => { go('sort'); if (!/scan|run|leave/.test(S.sort.phase)) putBack(e.undo); })} />}
            {route === 'tools' && <Tools open={openTool} />}
            {mgr && info && <Manager key={`${mgr.id}${mgr.group}`} id={mgr.id} title={t[mgr.id].manager} groups={info.groups} start={mgr.group} act={info.act} close={() => setMgr(null)} {...(sorting ? { picked: S.sort.sel, onPick: (s) => { S.sort.sel = s; bump(); } } : {})} />}
          </main>
          {gear && <Settings t={t} close={() => setGear(false)} />}
          {asking && S.settings.stats === undefined && <Consent />}
          {S.ask && S.ask.open && <AskPanel open={(m, g) => { setMgr(null); setGear(false); openTool(m, g); }} />}
          {S.what && <WhatIs />}
          {S.sort.ask && <AskWay close={() => { S.sort.ask = null; bump(); }} />}
          {route === 'sort' && S.sort.box && S.sort.box.open && <MergeBox close={() => { S.sort.box.open = false; bump(); }} />}
          {q && <Confirm q={q} done={(ok) => { const f = q.run; setQ(null); if (ok) f(); }} />}
          {S.error && <div class="toast" onClick={() => { S.error = null; bump(); }}><Line name="warn" size={17} /><span><b>{t.errTitle}</b><small dir="auto">{t.sort.place[(/^place:(\w+)$/.exec(S.error) || [])[1]] || explain(S.error, t) || S.error}</small></span><Line name="close" size={13} /></div>}
        </div>
        <span class="edge" />
        <BigButton label={big.label} hue={route} pct={big.pct} hidden={big.hidden} disabled={big.off} onClick={big.on} />
        {!view.bare && !MAC && <Grips />}
      </div>
    </div>
  );
}
import { itemGlyph, itemName } from './names.js';
const names = (i, t) => itemName(i, t);
const glyphs = (i) => itemGlyph(i, i.id.startsWith('bin:') ? 'bins' : i.id.startsWith('app:') ? 'apps' : 'dev');
const sortWords = (st, w) => { const how = (st.run && st.run.how) || {}; return { ...w, look: S.sort.mode === 'merge' ? w.lookMerge : w.look, act: how.kind === 'back' ? w.actBack : how.module === 'merge' ? w.actMerge : w.act }; };
const firstDrive = () => { const d = (S.info && S.info.drives) || []; return d.length ? d[0].id : MAC ? '/' : 'C:\\'; };

function Settings({ t, close }) {
  const s = S.settings;
  const [legal, setLegal] = useState(null);
  const [facts, setFacts] = useState(false);
  const save = async (patch) => { Object.assign(S.settings, patch); bump(); try { S.settings = (await call('SaveSettings', S.settings)) || S.settings; bump(); } catch (e) { fail(e); } };
  const pick = async (key) => { try { const p = await call('PickFolder', { title: t.addFolder }); if (p && p.path) save({ [key]: [...new Set([...(s[key] || []), p.path])] }); } catch (e) { fail(e); } };
  const Folders = ({ k, label, add }) => (
    <div class="set-block"><b>{label}</b>
      {(s[k] || []).map((p) => <div class="set-path" key={p}><span dir="ltr">{p}</span><button class="mini nodrag" onClick={() => save({ [k]: s[k].filter((x) => x !== p) })}><Line name="close" size={12} /></button></div>)}
      <button class="btn tiny nodrag" onClick={() => pick(k)}>{add}</button>
    </div>
  );
  return (
    <div class="veil clear" onClick={close}>
      <Glass class="settings" radius={22} bezel={16} thick={20} blur={10} onClick={(e) => e.stopPropagation()}>
        <div class="set-scroll">
        <h3>{t.settings}</h3>
        <div class="set-row"><span>{t.language}</span><div class="seg">{[['en', 'English'], ['fa', 'فارسی']].map(([k, l]) => <button key={k} class={lang() === k ? 'on' : ''} onClick={() => { setLang(k); save({ lang: k }); }}>{l}</button>)}</div></div>
        <div class="set-row"><span>{t.sounds}</span><Toggle on={!s.mute} label={t.sounds} onClick={() => { const on = !!s.mute; mute(!on); if (on) play('on'); save({ mute: !on }); }} /></div>
        {!MAC && <>
        <div class="set-row"><span>{t.opaque}</span><Toggle on={!!s.opaque} label={t.opaque} onClick={() => save({ opaque: !s.opaque })} /></div>
        <div class="set-row"><span>{t.online.auto}</span><Toggle on={!s.noUpdate} label={t.online.auto} onClick={() => save({ noUpdate: !s.noUpdate })} /></div>
        <div class="set-row"><span>{t.online.tell} <button class="link nodrag" onClick={() => setFacts(!facts)}>{t.online.what}</button></span><Toggle on={!!s.stats} label={t.online.tell} onClick={() => answer(!s.stats)} /></div>
        {facts && <FactList />}
        </>}
        <div class="set-row"><span>{t.ask.setting}<small>{t.ask.settingText}</small></span><Toggle on={!!s.ask} label={t.ask.setting} onClick={() => save({ ask: !s.ask })} /></div>
        <Folders k="roots" label={t.roots} add={t.addRoot} />
        <Folders k="exclude" label={t.exclude} add={t.addFolder} />
        {!MAC && <NewsRow />}
        <p class="set-about">{t.aboutText} <button class="link nodrag" onClick={() => fetch('licenses.txt').then((r) => r.text()).then(setLegal).catch(fail)}>{t.licences}</button></p>
        </div>
        {legal && <div class="legal nodrag" dir="ltr"><button class="mini nodrag" aria-label={t.done} onClick={() => setLegal(null)}><Line name="close" size={13} /></button><pre>{legal}</pre></div>}
      </Glass>
    </div>
  );
}

async function boot() {
  if (MAC) document.documentElement.classList.add('mac');
  try { S.settings = (await call('Settings')) || {}; } catch (e) { S.settings = {}; }
  try { S.info = await call('Info'); } catch (e) { S.error = String(e.message || e); }
  try { S.news = await call('News'); } catch { /* only the sign of a new version */ }
  mute(S.settings.mute);
  setLang(params.get('lang') || S.settings.lang || (S.info && S.info.lang) || 'en');
  if (isDemo && params.has('opaque')) S.info.transparent = false;
  render(<App />, document.getElementById('root'));
  followLight(document.getElementById('root'));
  requestAnimationFrame(() => document.body.classList.add('ready'));
  if (inApp()) call('Ready').catch(() => {});
}
window.addEventListener('contextmenu', (e) => { if (inApp()) e.preventDefault(); });
window.addEventListener('dragover', (e) => e.preventDefault());
window.addEventListener('drop', (e) => e.preventDefault());
window.nc = { S, call, setLang };
boot();
