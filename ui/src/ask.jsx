// The assistant: "What is this?" beside an item, and a talk about the computer. It gives advice and opens pages; it
// never removes anything. The first question waits until the user has allowed it.
import { useEffect, useRef, useState } from 'preact/hooks';
import { Glass } from './glass.jsx';
import { Glyph, Line } from './icons.jsx';
import { S, bump, fail } from './flows.js';
import { call } from './api.js';
import { itemName } from './names.js';
import { lang, size, useT } from './i18n.js';
import { TOOLS, toolName } from './pages.jsx';
import { play } from './sound.js';

const base = (p) => p.split(/[\\/]/).filter(Boolean).pop() || p;
const reason = (e, t) => t.ask.err[(/ask:(\w+)/.exec(String((e && e.message) || e)) || [])[1]] || t.ask.err.offline;

async function allow() {
  S.settings.ask = true;
  bump();
  try { S.settings = (await call('SaveSettings', S.settings)) || S.settings; bump(); } catch (e) { fail(e); }
}

function useEscape(close) {
  useEffect(() => {
    const f = (e) => { if (e.key === 'Escape') { e.stopPropagation(); close(); } };
    window.addEventListener('keydown', f, true);
    return () => window.removeEventListener('keydown', f, true);
  }, []);
}

const Permission = ({ t, close }) => (
  <>
    <h3>{t.ask.allowTitle}</h3>
    <p>{t.ask.allow}</p><p>{t.ask.allowWhat}</p><p>{t.ask.allowNot}</p>
    <div class="dlg-btns">
      <button class="btn soft nodrag" onClick={close}>{t.cancel}</button>
      <button class="btn soft nodrag" onClick={allow}>{t.ask.yes}</button>
    </div>
  </>
);

// ---- what is this? ---------------------------------------------------------------------------------------
// Only lists of things that can go or be switched off: there the answer helps with a decision.
const LISTS = { cleanup: null, lens: null, performance: ['startup', 'processes'], apps: ['uninstall'], clutter: ['large', 'downloads'] };
const known = new Map();   // the same item is asked about once
export function asks(id, group) {
  if (!(id in LISTS) || (LISTS[id] && !LISTS[id].includes(group))) return null;
  return (r) => { S.what = { kind: group || id, name: r.name, about: r.sub || '', path: r.path || '', bytes: r.bytes || 0, glyph: r.glyph || (r.dir ? 'folder' : 'doc'), icon: r.icon, tone: id }; bump(); };
}

export function WhatIs() {
  const t = useT();
  const x = S.what;
  const key = `${lang()}|${x.kind}|${x.path}|${x.name}`;
  const [a, setA] = useState(known.get(key) || null);
  const [bad, setBad] = useState('');
  const close = () => { S.what = null; bump(); };
  const load = () => {
    setBad('');
    call('Explain', { lang: lang(), kind: x.kind, name: x.name, about: x.about, path: x.path, bytes: x.bytes })
      .then((r) => { known.set(key, r); setA(r); }).catch((e) => setBad(reason(e, t)));
  };
  useEscape(close);
  useEffect(() => { play('panel'); }, []);
  useEffect(() => { if (S.settings.ask && !a) load(); }, [S.settings.ask]);
  const words = x.kind === 'startup' || x.kind === 'processes' ? t.ask.off : t.ask.safe;
  return (
    <div class="veil" onClick={close}>
      <Glass class="dialog whatis" radius={26} bezel={18} thick={24} blur={14} role="dialog" aria-modal="true" aria-label={t.ask.what} onClick={(e) => e.stopPropagation()}>
        {!S.settings.ask ? <Permission t={t} close={close} /> : <>
          <div class="wi-head">
            {x.icon ? <img class="row-icon" src={x.icon} alt="" /> : <Glyph name={x.glyph} tone={x.tone} size={38} />}
            <span class="two grow"><b dir="auto">{x.name}</b><small>{x.bytes > 0 ? size(x.bytes) : t.ask.what}</small></span>
            {a && <em class={`verdict ${a.safe}`}><Line name={{ yes: 'check', care: 'warn', no: 'close' }[a.safe]} size={13} w={2.8} />{words[a.safe]}</em>}
          </div>
          <div aria-live="polite" class="wi-text">
            {!a && !bad && <p class="thinking">{t.ask.wait}</p>}
            {bad && <p>{bad}</p>}
            {a && <><p dir="auto">{a.what}</p>{a.why && <p dir="auto">{a.why}</p>}{a.instead && <p dir="auto"><b>{t.ask.instead}</b> {a.instead}</p>}</>}
          </div>
          <div class="dlg-btns wi-foot"><small>{t.ask.foot}</small><span class="grow" />
            {bad && <button class="btn soft nodrag" onClick={load}>{t.ask.again}</button>}
            <button class="btn soft nodrag" onClick={close}>{t.ask.close}</button></div>
        </>}
      </Glass>
    </div>
  );
}

// ---- a talk about the computer -------------------------------------------------------------------------------
export function openAsk() {
  S.ask = { talk: [], ...S.ask, open: true };
  bump();
}

// What the scans have found, in a few numbers. Names of the user's own files are not among them.
const gb = (n) => Math.round((n || 0) / 1e7) / 100;
const sum = (l, f) => (l || []).reduce((s, x) => s + (f(x) || 0), 0);
export function facts(t) {
  const of = (id) => (S[id] && S[id].result) || S.smart.found[id];
  const info = S.info || {};
  const f = { system: info.os, drives: (info.drives || []).map((d) => ({ name: d.label || d.letter, total: gb(d.total), free: gb(d.free), kind: d.kind })) };
  const c = of('cleanup'), p = of('protection'), q = of('performance'), a = of('apps'), k = of('clutter'), o = of('cloud');
  if (c && c.groups) f.cleanup = { total: gb(c.bytes), groups: c.groups.map((g) => ({ name: t.cards[g.id][0], size: gb(sum(g.items, (i) => i.bytes)), biggest: [...g.items].sort((x, y) => y.bytes - x.bytes).slice(0, 6).map((i) => ({ name: itemName(i, t), size: gb(i.bytes) })) })) };
  if (p && p.checks) f.protection = { checks: p.checks.map((x) => ({ name: (t.checks[x.id] || [x.id])[0], state: x.state })), drives: (p.disks || []).map((d) => ({ kind: d.kind, state: d.state })), threats: (p.threats || []).length };
  if (q && q.startup) f.performance = { startsByItself: q.startup.filter((s) => s.enabled).slice(0, 30).map((s) => s.name), runningNow: [...(q.processes || [])].sort((x, y) => y.bytes - x.bytes).slice(0, 10).map((x) => ({ name: x.name, memory: gb(x.bytes) })) };
  if (a && a.apps) f.apps = { count: a.apps.length, updates: (a.updates || []).slice(0, 20).map((u) => u.name), biggest: [...a.apps].sort((x, y) => (y.bytes || 0) - (x.bytes || 0)).slice(0, 15).map((x) => ({ name: x.name, size: gb(x.bytes) })) };
  if (k && k.dups) f.extraFiles = { duplicateFiles: k.dupCount, duplicatesSize: gb(sum(k.dups, (d) => d.size * (d.files.length - 1))), largeFiles: (k.large || []).length, largeFilesSize: gb(sum(k.large, (x) => x.bytes)), oldDownloads: (k.downloads || []).length, oldDownloadsSize: gb(sum(k.downloads, (x) => x.bytes)) };
  if (o && o.bytes) f.cloudFilesStoredHere = gb(o.bytes);
  return f;
}
const pages = [['smart', null, 'spark'], ...TOOLS];
const idOf = ([m, g]) => (g ? `${m}:${g}` : m);

export function AskPanel({ open }) {
  const t = useT();
  const a = S.ask;
  const [v, setV] = useState('');
  const log = useRef(null), field = useRef(null);
  const close = () => { a.open = false; bump(); };
  useEscape(close);
  useEffect(() => { play('panel'); }, []);
  useEffect(() => { if (field.current) field.current.focus(); }, [S.settings.ask]);
  useEffect(() => { if (log.current) log.current.scrollTop = log.current.scrollHeight; });
  const last = a.talk[a.talk.length - 1];
  const waiting = !!last && !last.a && !last.bad;
  const send = async (question) => {
    const q = question.trim();
    if (!q || waiting) return;
    const before = a.talk.filter((x) => x.a).slice(-6).map((x) => ({ q: x.q, a: x.a }));
    const turn = { q };
    a.talk.push(turn);
    setV('');
    bump();
    try {
      const r = await call('Ask', { lang: lang(), question: q, before, facts: facts(t), tools: pages.map((x) => ({ id: idOf(x), name: toolName(x, t) })) });
      Object.assign(turn, { a: r.answer, open: r.open || [] });
    } catch (e) { turn.bad = reason(e, t); }
    bump();
  };
  const scanned = Object.keys(S.smart.found).length > 0 || ['cleanup', 'protection', 'performance', 'apps', 'clutter'].some((id) => S[id].result);
  return (
    <div class="veil" onClick={close}>
      <Glass class="dialog asker" radius={26} bezel={18} thick={24} blur={14} role="dialog" aria-modal="true" aria-label={t.ask.name} onClick={(e) => e.stopPropagation()}>
        {!S.settings.ask ? <Permission t={t} close={close} /> : <>
          <div class="as-head"><h3>{a.talk.length ? t.ask.name : t.ask.title}</h3>{a.talk.length > 0 && !waiting && <button class="btn tiny nodrag" onClick={() => { a.talk = []; bump(); }}>{t.ask.clear}</button>}<button class="mini show nodrag" aria-label={t.ask.close} onClick={close}><Line name="close" size={14} /></button></div>
          <div class="as-log nodrag" ref={log} role="log" aria-live="polite">
            {!a.talk.length && <div class="as-first">{t.ask.first.map((q) => <button key={q} class="lit" onClick={() => send(q)}>{q}</button>)}</div>}
            {!a.talk.length && !scanned && <p class="as-note">{t.ask.unseen}</p>}
            {a.talk.map((x, i) => (
              <div key={i} class="as-turn">
                <p class="as-q" dir="auto">{x.q}</p>
                {x.a ? x.a.split('\n').map((l, k) => <p key={k} dir="auto">{l}</p>) : <p class={x.bad ? '' : 'thinking'}>{x.bad || t.ask.wait}</p>}
                {x.open && x.open.length > 0 && <div class="as-open">{x.open.map((id) => { const p = pages.find((y) => idOf(y) === id); return p && <button key={id} class="btn tiny" title={t.ask.open} onClick={() => { close(); open(p[0], p[1]); }}><Glyph name={p[2]} tone={p[0]} size={16} />{toolName(p, t)}</button>; })}</div>}
              </div>
            ))}
          </div>
          <form class="wish nodrag" onSubmit={(e) => { e.preventDefault(); send(v); }}>
            <Line name="spark" size={16} w={1.8} />
            <input ref={field} value={v} maxLength={600} dir={v ? 'auto' : undefined} placeholder={t.ask.hint} aria-label={t.ask.hint} onInput={(e) => setV(e.target.value)} />
            <button class="btn tiny" disabled={!v.trim() || waiting}>{t.ask.send}</button>
          </form>
          <small class="as-foot">{t.ask.foot}</small>
        </>}
      </Glass>
    </div>
  );
}
