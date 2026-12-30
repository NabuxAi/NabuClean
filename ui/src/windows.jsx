// The page "Windows": nine things that only a PC with Windows needs. Its cards lie on a board of their own, and each
// one opens its list in the manager.
import { useEffect, useRef, useState } from 'preact/hooks';
import { Glyph, Line } from './icons.jsx';
import { S, act, bump, fail } from './flows.js';
import { call, job } from './api.js';
import { ago, date, dateTime, lang, num, size, T, useT } from './i18n.js';
import { play } from './sound.js';

const sum = (l, f) => l.reduce((s, x) => s + (f(x) || 0), 0);
const list = (l) => l.join(lang() === 'fa' ? '، ' : ', ');
const whole = (s) => `\u2068${s}\u2069`;   // keeps its own direction inside a sentence
const secs = (ms, w) => { const s = Math.max(1, Math.round(ms / 1000)); return s < 100 ? w.sec(num(s)) : w.min(num(Math.floor(s / 60)), num(s % 60)); };
const settle = () => (S.windows.again ||= {});   // what has to start again before a change shows

// The reasons the engine gives, in the words of the window.
const WHY = [[/administrator/, 'admin'], [/name server/, 'silent'], [/no network/, 'net'], [/uses this disk/, 'disk'], [/has it open/, 'open'], [/not get smaller/, 'small'], [/no such file/, 'gone']];
export const explain = (text, t) => { const f = WHY.find(([r]) => r.test(text || '')); return f ? t.win.err[f[1]] : null; };

// ---- what the clicks do --------------------------------------------------------------------------------
async function turn(ids, on) {
  const l = S.windows.result.switches, mine = l.filter((s) => ids.includes(s.id) && s.on !== on);
  if (!mine.length) return;
  mine.forEach((s) => { s.on = on; });   // shown at once, the answer puts it right
  bump();
  try {
    const r = await call('Switch', { ids: mine.map((s) => s.id), enabled: on });
    r.switches.forEach((n) => Object.assign(l.find((s) => s.id === n.id) || {}, n));
    mine.forEach((s) => { if (s.after && !r.refused.includes(s.id)) settle()[s.after] = true; });
    if (r.refused.length) fail(T().win.refused(list(r.refused.map((id) => T().win.s[id][0]))));
  } catch (e) { mine.forEach((s) => { s.on = !on; }); fail(e); }
  bump();
}
async function entry(m) {
  m.on = !m.on;
  bump();
  try { S.windows.result.menu = await call('Menu', { ids: [m.id], enabled: m.on }); settle().explorer = true; } catch (e) { m.on = !m.on; fail(e); }
  bump();
}
async function useNames(id) {
  S.windows.waits = id;
  bump();
  try { S.windows.result.names = await call('Names', { id }); play('on'); } catch (e) { fail(e); }
  S.windows.waits = null;
  bump();
}
async function restartExplorer() {
  S.windows.waits = 'explorer';
  bump();
  try { await job('run', 'performance', { items: ['explorer'] }); settle().explorer = false; } catch (e) { fail(e); }
  S.windows.waits = null;
  bump();
}
async function whoHolds(path) {
  S.windows.held = { path, holders: [], asking: true };
  bump();
  try { S.windows.held = await call('Holders', { path }); } catch (e) { S.windows.held = null; fail(e); }
  bump();
}
async function choose(folder) {
  const t = T();
  try { const p = await call(folder ? 'PickFolder' : 'PickFile', { title: t.win.holdHint }); if (p && p.path) await whoHolds(p.path); } catch (e) { fail(e); }
}
const open = (uri) => () => call('OpenSettings', { uri }).catch(fail);

// What was done is written into the result of the scan, so that the page goes on from there.
function written(r) {
  const x = S.windows.result, ok = new Set(r.items || []);
  if (!x) return;
  x.squeeze.forEach((s) => { if (ok.has(s.id)) s.done = true; if (ok.has(`un${s.id}`)) s.done = false; });
  x.space = x.space.filter((h) => !ok.has(h.id) || (h.id === 'sleep' && !h.again)).map((h) => (ok.has(h.id) ? { ...h, again: true, bytes: 0, size: 0 } : h));
  x.bytes = sum(x.space, (h) => h.bytes) + sum(x.squeeze, (s) => (s.done ? 0 : s.bytes));
}
const work = (ids, rows) => act('windows', { items: ids }, rows, { after: written });

// ---- the board ------------------------------------------------------------------------------------------
export function Board({ d, t }) {
  return (
    <div class="board">
      {d.board.map((c, i) => {
        const inner = [
          c.trio ? <div class="trio" key="t"><Glyph name={c.trio[1]} tone="windows" size={36} /><Glyph name={c.trio[0]} tone="windows" size={74} /><Glyph name={c.trio[2]} tone="windows" size={36} /></div> : <Glyph name={c.glyph} tone="windows" size={34} key="g" />,
          <h3 key="h">{c.title}</h3>, c.desc && <p key="p">{c.desc}</p>,
        ];
        const look = { class: `card tile-b lit b-${c.key} ${c.bad ? 'alert' : ''}`, style: { animationDelay: `${60 + i * 45}ms`, gridArea: c.key } };
        if (c.go) return <section key={c.key} {...look}>{inner}<div class="card-foot"><button class="btn soft small nodrag" onClick={c.open}>{t.review}</button><span class="grow" /><button class="btn white small nodrag" onClick={c.go}>{c.goLabel}</button></div></section>;
        return (
          <button key={c.key} {...look} class={`${look.class} nodrag`} onClick={c.open}>
            <span class="b-text">{inner}</span>
            {c.side && <span class="b-side">{c.side}</span>}
            <span class="b-go"><Line name={t.dir === 'rtl' ? 'back' : 'next'} size={15} w={2.4} /></span>
          </button>
        );
      })}
    </div>
  );
}

// ---- the last starts of Windows ---------------------------------------------------------------------------
// Two parts on top of each other: until the desktop was there, and until everything had started.
const steps = [5, 10, 15, 20, 30, 60, 120, 300, 600];
export function Starts({ boots, small }) {
  const t = useT(), w = t.win;
  const [table, setTable] = useState(false);
  const [at, setAt] = useState(-1);
  const l = boots.list;
  const all = l.map((b) => (b.desktop + b.quiet) / 1000);
  const most = Math.max(1, ...all);
  const step = steps.find((s) => most / s <= 3.2) || 1200;
  const top = small ? most : Math.ceil(most / step) * step;
  const slowest = all.indexOf(most), last = l.length - 1;
  const bar = (b, i) => <span class="st-bar" style={{ height: `${(all[i] / top) * 100}%` }}><i class="q" style={{ flexGrow: b.quiet }} /><i class="d" style={{ flexGrow: b.desktop }} /></span>;
  if (small) return <span class="starts small" aria-hidden="true">{l.map((b, i) => <span class="st-col" key={b.time}>{bar(b, i)}</span>)}</span>;
  const every = l.length > 8 ? 3 : l.length > 5 ? 2 : 1;
  const key = (e) => { const d = { ArrowRight: 1, ArrowLeft: -1 }[e.key]; if (!d) return; e.preventDefault(); const c = e.currentTarget.parentNode.children[at + (t.dir === 'rtl' ? -d : d)]; if (c && c.focus) c.focus(); };
  return (
    <div class="starts nodrag">
      <div class="st-head">
        <span><i class="d" />{w.desktop}</span><span><i class="q" />{w.quiet}</span>
        <span class="grow" />
        <button class="btn tiny nodrag" onClick={() => setTable(!table)}>{table ? w.asChart : w.asList}</button>
      </div>
      {table ? (
        <div class="st-table"><table>
          <thead><tr><th>{w.dateOf}</th><th>{w.desktop}</th><th>{w.quiet}</th><th>{w.whole}</th></tr></thead>
          <tbody>{[...l].reverse().map((b) => <tr key={b.time}><td>{dateTime(b.time)}</td><td>{secs(b.desktop, w)}</td><td>{secs(b.quiet, w)}</td><td>{secs(b.desktop + b.quiet, w)}</td></tr>)}</tbody>
        </table></div>
      ) : (
        <div class="st-plot">
          <div class="st-grid" aria-hidden="true">{Array.from({ length: Math.round(top / step) + 1 }, (_, i) => <i key={i} style={{ bottom: `${((i * step) / top) * 100}%` }}><b>{w.sec(num(i * step))}</b></i>)}</div>
          <div class="st-cols" onPointerLeave={() => setAt(-1)}>
            {l.map((b, i) => (
              <span class={`st-col ${at === i ? 'on' : ''}`} key={b.time} tabIndex={0} role="img" onPointerEnter={() => setAt(i)} onFocus={() => setAt(i)} onBlur={() => setAt(-1)} onKeyDown={key}
                aria-label={`${dateTime(b.time)}: ${w.whole} ${secs(b.desktop + b.quiet, w)}, ${w.desktop} ${secs(b.desktop, w)}, ${w.quiet} ${secs(b.quiet, w)}`}>
                {(i === last || i === slowest) && at < 0 && <em style={{ bottom: `${(all[i] / top) * 100}%` }}>{secs(all[i] * 1000, w)}</em>}
                {bar(b, i)}
                <small>{(last - i) % every === 0 ? new Intl.DateTimeFormat(lang() === 'fa' ? 'fa-IR' : 'en-GB', { day: 'numeric', month: 'short' }).format(b.time * 1000) : ''}</small>
                {at === i && <span class={`st-tip ${i < l.length / 2 ? '' : 'end'}`}><b>{secs(b.desktop + b.quiet, w)}</b><span>{dateTime(b.time)}</span><span><i class="d" />{w.desktop}<em>{secs(b.desktop, w)}</em></span><span><i class="q" />{w.quiet}<em>{secs(b.quiet, w)}</em></span></span>}
              </span>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

// ---- who holds this file ------------------------------------------------------------------------------------
function HoldBox() {
  const t = useT(), w = t.win, h = S.windows.held;
  const free = h && !h.asking && !h.holders.length;
  return (
    <div class={`holdbox nodrag ${h ? 'has' : ''}`}>
      <Glyph name={free ? 'shieldok' : 'held'} tone="windows" size={h ? 36 : 58} />
      <div class="grow">
        {h ? <b dir="ltr">{h.path}</b> : <p>{w.holdHint}</p>}
        {h && <p>{h.asking ? w.holdAsk : free ? w.free1 : w.programs(num(h.holders.length))}</p>}
      </div>
      <button class="btn white small nodrag" onClick={() => choose(false)}>{w.choose}</button>
      <button class="btn soft small nodrag" onClick={() => choose(true)}>{w.chooseFolder}</button>
    </div>
  );
}

const Again = ({ t }) => {
  const a = settle();
  if (a.explorer) return <span class="mg-hint"><Line name="info" size={16} />{t.win.restartFor.explorer}<button class="btn tiny nodrag" disabled={S.windows.waits === 'explorer'} onClick={restartExplorer}>{t.win.restartExplorer}</button></span>;
  return a.windows ? <span class="mg-hint"><Line name="info" size={16} />{t.win.restartFor.windows}</span> : null;
};

// ---- everything the page and its manager show -------------------------------------------------------------------
const SWITCH = {
  start_ads: 'app', silent_apps: 'store', lock_ads: 'photo', settings_ads: 'wrench', tips: 'spark', explorer_ads: 'folder', search_ads: 'images', search_web: 'search',
  ad_id: 'user', telemetry: 'logs', tailored: 'heart', typing: 'doc', activity_feed: 'clock', sharing: 'update', feedback: 'ads', languages: 'globe', launches: 'rocket', recall: 'eye', click_to_do: 'menu', copilot: 'spark', ai_apps: 'photo',
  extensions: 'doc', old_menu: 'menu', end_task: 'power', taskbar_left: 'app', widgets: 'store', this_pc: 'disk', sticky_keys: 'key', game_dvr: 'video', edge_idle: 'globe', long_paths: 'folder',
};
const GLYPH = { ads: 'ads', privacy: 'eye', ai: 'spark', driver: 'chip', linux: 'linux', docker: 'layers', sleep: 'moon', page: 'disk', restore: 'back', search: 'search', app: 'app', service: 'wrench', device: 'plug' };
const NONE = { switches: [], squeeze: [], space: [], names: { list: [] }, boots: { state: 'none', list: [], cut: [], slow: [] }, crashes: [], menu: [], devices: [], bytes: 0 };

export function windowsView(r, t, ui) {
  const w = t.win, first = !r;
  r = r || NONE;
  const admin = () => ui.ask({ title: t.adminNeed, text: w.restartAsAdmin, yes: t.adminGo }, () => call('Elevate').catch(fail));
  const elevated = S.info && S.info.elevated;
  const G = (id, glyph, o) => ({ id, title: w.g[id][0], desc: w.g[id][1], glyph, pick: false, fixed: true, act: null, ...o });

  const part = (a, b) => (b.length ? `${num(a.length)} ${t.of} ${num(b.length)}` : num(0));

  // switches
  const sw = (s) => ({ id: s.id, own: true, name: w.s[s.id] ? w.s[s.id][0] : s.id, sub: w.s[s.id] && w.s[s.id][1], glyph: SWITCH[s.id] || 'tune', toggle: s.on, lock: s.locked, locked: s.locked, flip: () => turn([s.id], !s.on), click: s.locked ? admin : () => { play(s.on ? 'off' : 'on'); turn([s.id], !s.on); } });
  const nags = r.switches.filter((s) => s.want && !s.on), can = nags.filter((s) => !s.locked);
  const quiet = () => ui.ask({ title: w.offAsk(num(can.length)), text: [can.some((s) => s.id === 'recall') && w.offRecall, w.offText].filter(Boolean).join(' '), yes: w.off }, () => turn(can.map((s) => s.id), true));
  const parts = ['ads', 'privacy', 'ai'].map((k) => [k, r.switches.filter((s) => s.group === k)]).filter((x) => x[1].length);
  const switchRows = parts.flatMap(([k, l]) => {
    const todo = l.filter((s) => s.want && !s.on && !s.locked);
    return [{ id: `h:${k}`, head: true, name: w.group[k], glyph: GLYPH[k], right: part(l.filter((s) => s.on), l), button: todo.length ? { label: w.recommended, run: () => turn(todo.map((s) => s.id), true) } : null }, ...l.map(sw)];
  });
  const comfort = r.switches.filter((s) => s.group === 'comfort');

  // programs that can be smaller
  const big = r.squeeze.filter((s) => !s.done).sort((a, b) => b.bytes - a.bytes), small = r.squeeze.filter((s) => s.done);
  const gain = sum(big, (s) => s.bytes);
  const prog = (s) => ({ id: s.id, name: s.name, icon: s.icon, glyph: s.game ? 'bolt' : 'app', path: s.path, noSize: true });
  const squeezeRows = [
    ...big.map((s) => ({ ...prog(s), bytes: s.bytes, sub: [s.game ? w.game : w.program, w.now(size(s.size)), s.open && w.open].filter(Boolean).join(' · '), right: w.smaller(size(s.bytes)), locked: s.open })),
    ...(small.length ? [{ id: 'h:small', head: true, name: w.already, glyph: 'shrink', right: num(small.length) }, ...small.map((s) => ({ ...prog(s), pick: false, sub: s.path, subLtr: true, right: s.bytes ? w.smaller(size(s.bytes)) : ' ', button: { label: w.unpack, run: () => work([`un${s.id}`], [{ id: `un${s.id}`, name: s.name, glyph: 'app' }]) } }))] : []),
  ];
  const squeeze = (l) => ui.ask({ title: w.smallAsk(num(l.length)), text: w.smallText, yes: w.makeSmall }, () => { ui.close(); work(l.map((x) => x.id), l.map((x) => ({ id: x.id, name: x.name, glyph: x.glyph, bytes: x.bytes }))); });

  // space no folder shows
  const SEE = { restore: 'nabuclean:protection', search: 'nabuclean:search' };
  const hid = (h) => {
    const k = h.kind === 'sleep' && h.again ? w.k.sleepOff : w.k[h.kind];
    const name = h.kind === 'driver' ? h.name : h.kind === 'linux' ? w.linuxOf(h.name) : h.kind === 'docker' ? 'Docker' : k[0];
    const sub = h.kind === 'driver' ? w.k.driver(h.detail) : h.kind === 'linux' || h.kind === 'docker' ? [k, w.takes(size(h.size)), h.busy && !h.bytes && w.busy].filter(Boolean).join(' · ') : h.restart ? w.k.pageLater(size(h.bytes)) : k[1];
    const does = !h.fixed && !h.again && (h.bytes > 0 || h.busy);
    return { id: h.id, raw: h, own: h.kind !== 'driver', name, sub, glyph: GLYPH[h.kind], bytes: h.fixed ? h.size : h.bytes, pick: does, locked: does && h.locked, lock: h.locked, click: h.locked ? admin : undefined, selected: does && h.want && !h.locked, path: h.kind === 'driver' || h.fixed ? null : h.path, right: h.kind === 'driver' && h.time > 0 ? date(h.time) : '', button: h.again ? { label: w.turnOn, run: h.locked ? admin : () => work(['sleep'], [{ id: 'sleep', name, glyph: 'moon' }]) } : SEE[h.kind] ? { label: w.look, run: open(SEE[h.kind]) } : null };
  };
  const spaceRows = r.space.map(hid), hiddenBytes = sum(r.space, (h) => h.bytes);
  const free = (l, b) => {
    const has = (k) => l.some((x) => k.includes(x.raw.kind));
    ui.ask({ title: b ? w.freeAsk(size(b)) : t.items(num(l.length)), text: [has(['linux', 'docker']) && w.hideDisks, has(['driver']) && w.hideDrivers, has(['sleep']) && w.hideSleep].filter(Boolean).join(' '), yes: w.free }, () => { ui.close(); work(l.map((x) => x.id), l.map((x) => ({ id: x.id, name: x.name, glyph: x.glyph, bytes: x.bytes }))); });
  };

  // starts
  const b = r.boots, seen = b.list[b.list.length - 1];
  const lost = (b.cut || []).filter((x) => !seen || x > seen.time).length;   // the newest starts, when Windows did not see their end
  const now = lost ? null : seen;
  const slow = b.slow.map((s, i) => ({ id: `b${i}`, name: s.name, sub: [s.part ? w.ofWindows : w.brake[s.kind], s.maker, w.ofStarts(num(s.count))].filter(Boolean).join(' · '), glyph: GLYPH[s.kind], icon: s.icon, path: s.path, right: w.extra(secs(s.extra, w)), button: s.kind === 'app' && !s.part ? { label: w.toStartup, run: () => ui.tool('performance', 'startup') } : null }));

  // crashes
  const broke = sum(r.crashes, (c) => c.count);
  const crashName = (c) => (c.kind === 'power' ? w[c.why] : c.kind === 'blue' ? `${w.blue}: ${c.name}` : c.name);
  const crashRows = r.crashes.map((c) => { const y = w.why[c.why] || w.why.self; return { id: c.id, own: c.kind === 'blue' || c.kind === 'power', name: crashName(c), lead: y[0], sub: typeof y[1] === 'function' ? y[1](whole(c.file)) : y[1], glyph: c.kind === 'blue' ? 'crash' : c.kind === 'power' ? 'power' : 'app', icon: c.icon, state: c.kind === 'blue' ? 'bad' : c.kind === 'power' ? 'warn' : null, right: [c.count > 1 && w.times(num(c.count)), ago(c.last)].filter(Boolean).join(' · '), path: c.path, tip: [c.code, c.file].filter(Boolean).join('  ') }; });

  // name servers
  const n = r.names, ns = (s) => (w.dns[s.id] || [s.id, '']);
  const good = (s) => s.ms > 0 && !s.bent && s.lost < 50;
  const mine = n.list.find((s) => s.now), rest = n.list.filter((s) => s !== mine).sort((x, y) => good(y) - good(x) || (x.ms || 1e9) - (y.ms || 1e9));
  const best = n.list.find((s) => s.id === n.best) || rest.find(good);
  const faster = best && best !== mine && good(best) && (!mine || !good(mine) || (mine.ms - best.ms > 8 && best.ms < mine.ms * 0.7));
  const ms = (s) => w.ms(num(Math.max(1, s.ms)));
  const longest = Math.max(1, ...n.list.filter(good).map((s) => s.ms));
  const still = !n.vpn && n.adapter;
  const nameRow = (s) => ({ id: s.id, own: true, name: ns(s)[0], sub: s === mine && s.id === 'now' ? (n.auto ? w.router : s.ips.join('  ')) : ns(s)[1], tip: s.ips.join('  '), glyph: 'dns', tag: faster && s === best ? w.best : null, meter: good(s) ? s.ms / longest : null, right: s.bent ? w.bent : s.ms > 0 ? ms(s) : w.silent, dim: !good(s),
    button: s === mine ? { label: w.used, off: true } : s !== mine && good(s) && still ? { label: w.use, off: !!S.windows.waits, run: n.locked ? admin : () => ui.ask({ title: w.dnsAsk(ns(s)[0]), text: w.dnsAskText, yes: w.use }, () => useNames(s.id)) } : null });

  // menu, devices, holders
  const on = r.menu.filter((m) => m.on);
  const menuRow = (m) => ({ id: m.id, own: !!m.known, name: m.known ? w.known[m.known] : m.name, sub: [m.known ? w.ofWindows : m.maker, w.whereIs(list(m.where.map((x) => w.where[x])))].filter(Boolean).join(' · '), glyph: 'menu', icon: m.icon, toggle: m.on, flip: () => entry(m), click: () => { play(m.on ? 'off' : 'on'); entry(m); } });
  const device = (d) => ({ id: d.id, name: d.name || w.unknown, sub: [w.problem[d.why], w.code(num(d.code))].join(' · '), glyph: 'plug', state: d.why === 'off' ? null : d.why === 'restart' ? 'warn' : 'bad', button: d.search ? { label: w.findDriver, run: open(d.search) } : { label: w.manage, run: open('nabuclean:devices') } });
  const held = S.windows.held;
  const holder = (h) => ({ id: h.id, name: h.name, sub: h.system ? w.heldSys : h.service ? w.heldService : h.path, subLtr: !h.system && !h.service, glyph: 'app', icon: h.icon, path: h.path, right: h.count > 1 ? w.processes(num(h.count)) : ' ', button: h.system ? null : { label: t.quit, run: () => ui.ask({ title: t.quitAsk(h.name), text: t.quitText, yes: t.quit }, async () => { try { await call('Quit', { id: h.id }); await new Promise((f) => setTimeout(f, 700)); await whoHolds(held.path); } catch (e) { fail(e); } }) } });

  const holders = G('holders', 'held', { right: held && held.holders.length ? num(held.holders.length) : ' ', quiet: true, top: <HoldBox />, none: ' ', rows: held ? held.holders.map(holder) : [] });
  if (first) return { groups: [holders] };
  const card = (key, group, glyph, title, desc, o) => ({ key, glyph, title, desc, open: () => ui.open(group), ...o });
  const icons = big.filter((s) => s.icon).slice(0, 4);
  return {
    head: t.windows.head(r.bytes > 1e8 ? size(r.bytes) : '', nags.length ? num(nags.length) : ''),
    cards: [],
    board: [
      card('sw', 'switches', 'ads', nags.length ? w.nuisances(num(nags.length)) : w.calm, w.nuisancesText, { trio: [nags.length ? 'ads' : 'shieldok', 'eye', 'spark'], go: nags.length ? (can.length ? quiet : admin) : null, goLabel: w.off }),
      card('sq', 'squeeze', 'shrink', big.length ? w.canShrink(size(gain)) : w.shrunk, r.later ? w.later(num(r.later)) : w.shrinkText, { side: icons.length > 1 ? <span class="b-icons">{icons.map((s) => <img key={s.id} src={s.icon} alt="" />)}</span> : <Glyph name="shrink" tone="windows" size={86} /> }),
      card('sp', 'space', 'layers', hiddenBytes ? w.hidden(size(hiddenBytes)) : w.hiddenNone, w.hiddenText),
      card('bo', 'boots', 'power', now ? w.startsIn(secs(now.desktop + now.quiet, w)) : w.startsNone, b.state === 'locked' ? w.startsLocked : b.state !== 'ok' ? w.startsEmpty : slow.length ? w.heldBy(list(b.slow.slice(0, 2).map((s) => whole(s.name)))) : lost ? w.clock(num(lost)) : w.noBrakes, { side: b.list.length > 1 && !lost ? <Starts boots={b} small /> : null }),
      card('dn', 'names', 'dns', ...(!n.adapter ? [w.noNet, w.g.names[1]] : faster ? [w.fastest(ns(best)[0]), mine && good(mine) ? w.dnsText(ms(mine), ms(best)) : w.dnsFine(ms(best))] : mine && good(mine) ? [w.fastNow, w.dnsFine(ms(mine))] : n.vpn ? [w.vpnOn, w.vpn] : [w.nobody, w.nobodyText])),
      card('cr', 'crashes', 'crash', broke ? w.crashed(num(broke)) : w.crashedNone, broke ? list([...r.crashes].sort((x, y) => y.count - x.count).slice(0, 3).map((c) => `${whole(c.kind === 'blue' ? w.blue : crashName(c))} (${w.times(num(c.count))})`)) : w.crashedText, { bad: r.crashes.some((c) => c.kind === 'blue') }),
      card('me', 'menu', 'menu', on.length ? w.entries(num(on.length)) : w.entriesNone, w.entriesText),
      card('de', 'devices', 'plug', r.devices.length ? w.broken(num(r.devices.length)) : w.brokenNone, r.devices.length ? list(r.devices.slice(0, 2).map((x) => whole(x.name || w.unknown))) : w.brokenText, { bad: r.devices.length > 0 }),
      card('ho', 'holders', 'held', w.g.holders[0], w.holdText),
    ],
    groups: [
      G('switches', 'ads', { right: part(r.switches.filter((s) => s.group !== 'comfort' && s.on), r.switches.filter((s) => s.group !== 'comfort')), rows: switchRows, foot: <Again t={t} /> }),
      G('comfort', 'tune', { right: part(comfort.filter((s) => s.on), comfort), rows: comfort.map(sw), foot: <Again t={t} /> }),
      G('squeeze', 'shrink', { note: r.later ? w.later(num(r.later)) : undefined, pick: true, bytes: gain, right: gain ? null : ' ', rows: squeezeRows, act: { label: w.makeSmall, run: squeeze } }),
      G('space', 'layers', { pick: true, bytes: hiddenBytes, right: hiddenBytes ? null : ' ', rows: spaceRows, act: { label: w.free, run: free } }),
      G('boots', 'power', { quiet: true, right: now ? secs(now.desktop + now.quiet, w) : ' ', note: lost ? w.clock(num(lost)) : undefined, top: b.list.length ? <Starts boots={b} /> : b.state === 'locked' ? <div class="holdbox"><Glyph name="shieldok" tone="windows" size={44} /><p class="grow">{w.startsLocked}</p><button class="btn white small nodrag" onClick={admin}>{t.adminGo}</button></div> : null, rows: slow.length ? [{ id: 'h:slow', head: true, name: w.brakes, glyph: 'hourglass' }, ...slow] : [], none: b.state === 'ok' ? w.noBrakes : b.state === 'locked' ? ' ' : w.startsEmpty }),
      G('crashes', 'crash', { tall: true, right: num(broke), rows: crashRows, none: w.crashedNone }),
      G('names', 'dns', { quiet: true, right: mine && good(mine) ? ms(mine) : ' ', note: n.vpn ? w.vpn : n.adapter ? w.measured(n.adapter) : w.err.net, rows: n.adapter ? [...(mine ? [mine] : []), ...rest].map(nameRow) : [], foot: n.changed && <button class="btn soft small nodrag" disabled={!!S.windows.waits} onClick={n.locked ? admin : () => useNames('back')}><Line name="restart" size={14} w={2.2} />{w.back}</button> }),
      G('menu', 'menu', { right: part(on, r.menu), rows: r.menu.map(menuRow), foot: <Again t={t} /> }),
      G('devices', 'plug', { right: num(r.devices.length), rows: r.devices.map(device), none: w.brokenNone }),
      holders,
    ],
    elevated,
  };
}
