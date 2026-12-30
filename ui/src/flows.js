// What happens after a click. The flows live outside the views, so a scan goes on while you look at another page.
import { useEffect, useState } from 'preact/hooks';
import { call, hear, job, wait } from './api.js';
import { MAC, ORDER, SMART } from './modules.js';
import { T } from './i18n.js';
import { itemName, itemGlyph } from './names.js';
import { phase as sound, play } from './sound.js';

const blank = () => ({ phase: 'intro', pct: 0, path: '', result: null, run: null });
export const S = { info: null, settings: {}, activity: null, error: null, news: null };
for (const id of ORDER) S[id] = blank();
Object.assign(S.smart, { active: -1, found: {}, checked: {}, jobs: {}, runInfo: {} });

const subs = new Set();
let queued = false;
export const bump = () => {
  if (queued) return;
  queued = true;
  requestAnimationFrame(() => { queued = false; subs.forEach((f) => f()); });
};
export const set = (id, patch) => {
  const was = S[id].phase;
  Object.assign(S[id], patch);
  if (patch.phase) sound(was, patch.phase, { bad: id === 'smart' ? Object.values(S.smart.runInfo).some((r) => r.bad) : !!(patch.run && patch.run.failed && patch.run.failed.length) });
  bump();
};
export function useStore() {
  const [, f] = useState(0);
  useEffect(() => { const g = () => f((n) => n + 1); subs.add(g); return () => subs.delete(g); }, []);
  return S;
}
hear('news', (n) => { S.news = n; bump(); });
export const fail = (e) => { S.error = String((e && e.message) || e); bump(); };

const token = {};
const fresh = (id) => { token[id] = (token[id] || 0) + 1; return token[id]; };
const same = (id, n) => token[id] === n;
const running = {};
export function stop(id) {
  fresh(id);
  if (running[id]) { running[id].stop(); running[id] = null; }
}
async function track(id, p) {
  running[id] = p;
  try { return await p; } finally { if (running[id] === p) running[id] = null; }
}
const atLeast = async (t0, ms) => { const d = performance.now() - t0; if (d < ms) await wait(ms - d); };

export async function refreshInfo() { S.info = await call('Info'); bump(); }
export async function loadActivity() { S.activity = await call('Activity'); bump(); }

// ---- the checkup --------------------------------------------------------------------------------------
export async function smartScan() {
  const n = fresh('smart');
  set('smart', { phase: 'leave', pct: 0, path: '', active: -1, found: {}, jobs: {}, runInfo: {} });
  await wait(880);
  if (!same('smart', n)) return;
  set('smart', { phase: 'scan' });
  await wait(250);
  for (let i = 0; i < SMART.length; i++) {
    if (!same('smart', n)) return;
    const id = SMART[i];
    const t0 = performance.now();
    set('smart', { active: i, path: '' });
    let r = null;
    try {
      r = await track('smart', job('scan', id, { quick: true, roots: S.settings.roots }, (e) => { if (same('smart', n)) set('smart', { path: e.path || S.smart.path, pct: (i + Math.min(1, e.pct || 0)) / SMART.length }); }));
    } catch (e) { fail(e); }
    if (!same('smart', n)) return;
    await atLeast(t0, 1700);
    if (!same('smart', n)) return;
    if (r) { S.smart.found[id] = r; if (S[id].phase === 'intro' || S[id].phase === 'results') set(id, { result: r, phase: 'results' }); }
    set('smart', { pct: (i + 1) / SMART.length });
    play(`step${i + 1}`);
  }
  await wait(350);
  if (!same('smart', n)) return;
  const f = S.smart.found;
  set('smart', {
    phase: 'results', active: -1, checked: {
      cleanup: !!(f.cleanup && f.cleanup.recommended), protection: !!f.protection && !MAC, performance: !!(f.performance && f.performance.recommended.length), apps: false, clutter: false,
    },
  });
}

function smartPlan(id) {
  const f = S.smart.found[id];
  const t = T();
  if (!f) return null;
  if (id === 'cleanup') {
    const list = f.groups.flatMap((g) => g.items.filter((i) => i.selected && !i.locked).map((i) => ({ id: i.id, bytes: i.bytes, name: itemName(i, t), glyph: itemGlyph(i, g.id) }))).sort((a, b) => b.bytes - a.bytes);
    return { args: { items: list.map((i) => i.id), bytes: f.recommended }, list };
  }
  if (id === 'protection') {
    if (MAC) return null;   // macOS keeps its guards fresh by itself
    const list = [{ id: 'sigs', name: t.tasks.sigs[0], glyph: 'shieldok' }];
    if (f.threats.length) list.push({ id: 'threats', name: t.cards.threats[0], glyph: 'bug' });
    return { args: { items: list.map((i) => i.id) }, list };
  }
  if (id === 'performance') {
    const can = f.tasks.filter((k) => k.recommended && !k.locked);
    return { args: { items: can.map((k) => k.id) }, list: can.map((k) => ({ id: k.id, name: t.tasks[k.id][0], glyph: itemGlyph(k, 'tasks') })) };
  }
  if (id === 'apps') return { args: { items: f.updates.map((u) => u.id) }, list: f.updates.map((u) => ({ id: u.id, name: u.name, glyph: 'app', value: u.available })) };
  const folders = f.folders || [];
  const extra = folders.flatMap((d) => d.folders.slice(1).map((x) => x.path)).concat(f.dups.flatMap((d) => d.files.slice(1).map((x) => x.path)));
  return { args: { trash: extra }, list: [{ id: 'dups', name: t.cards.dups[0], glyph: 'dup', bytes: f.dups.reduce((s, d) => s + d.size * (d.files.length - 1), 0) + folders.reduce((s, d) => s + d.bytes * (d.folders.length - 1), 0) }] };
}

export async function smartRun() {
  const n = fresh('smart');
  const go = SMART.filter((id) => S.smart.checked[id]);
  const info = {};
  SMART.forEach((id) => { if (!S.smart.checked[id]) info[id] = { skip: true }; });
  set('smart', { phase: 'run', pct: 0, runInfo: info, jobs: {} });
  let k = 0;
  for (const id of go) {
    if (!same('smart', n)) return;
    const plan = smartPlan(id);
    const t0 = performance.now();
    const items = plan ? plan.list.map((i) => ({ ...i, state: 'wait' })) : [];
    set('smart', { active: SMART.indexOf(id), jobs: { ...S.smart.jobs, [id]: items } });
    let r = null;
    if (plan && (plan.args.items || plan.args.trash || []).length) {
      try {
        r = await track('smart', job('run', id, plan.args, (e) => {
          if (!same('smart', n)) return;
          mark(items, e);
          set('smart', { pct: (k + Math.min(1, e.pct || 0)) / go.length, jobs: { ...S.smart.jobs, [id]: [...items] } });
        }));
      } catch (e) { fail(e); }
    }
    if (!same('smart', n)) return;
    items.forEach((i) => { if (i.state !== 'bad') i.state = 'done'; });
    set('smart', { jobs: { ...S.smart.jobs, [id]: [...items] } });
    await atLeast(t0, 1900);
    k++;
    S.smart.runInfo[id] = { done: true, bytes: r ? r.bytes : 0, bad: r && r.failed ? r.failed.length : 0 };
    S[id].phase = 'intro';
    S[id].result = null;
    set('smart', { pct: k / go.length });
  }
  await wait(500);
  if (!same('smart', n)) return;
  set('smart', { phase: 'done', active: -1 });
  loadActivity().catch(() => {});
  refreshInfo().catch(() => {});
}
export function mark(items, e) {
  for (const i of items) {
    if (e.finished && e.finished.includes(i.id)) { if (i.state === 'busy' || i.state === 'wait') play('item', { gap: 380, rate: 1 + (items.indexOf(i) % 4) * 0.06 }); i.state = i.state === 'bad' ? 'bad' : 'done'; }
    if (e.failed && e.failed.includes(i.id)) i.state = 'bad';
    if (i.id === e.item) { i.state = 'busy'; i.pct = e.itemPct || 0; }
  }
}
export function smartStop() {
  const p = S.smart.phase;
  stop('smart');
  set('smart', { phase: p === 'run' ? 'results' : 'intro', active: -1, pct: 0, path: '', found: p === 'run' ? S.smart.found : {} });
}

// ---- one module --------------------------------------------------------------------------------------
export async function scan(id, args, module = id) {
  const n = fresh(id);
  set(id, { phase: 'leave', pct: 0, path: '', result: null, run: null });
  await wait(700);
  if (!same(id, n)) return;
  set(id, { phase: 'scan' });
  const t0 = performance.now();
  try {
    const r = await track(id, job('scan', module, { roots: S.settings.roots, ...args }, (e) => { if (same(id, n)) set(id, { path: e.path || S[id].path, pct: Math.min(1, e.pct || 0), bytes: e.bytes || 0 }); }));
    if (!same(id, n)) return;
    if (!r) { set(id, { phase: 'intro' }); return; }
    await atLeast(t0, 1500);
    if (!same(id, n)) return;
    set(id, { phase: 'results', result: r });
  } catch (e) { if (same(id, n)) set(id, { phase: 'intro' }); fail(e); }
}

// how: another kind of job or another module than the page itself, what its end panel has to know, and what happens to the
// result of the scan afterwards
export async function act(id, args, list, how = {}) {
  const n = fresh(id);
  const items = (list || []).map((i) => ({ ...i, state: 'wait' }));
  set(id, { phase: 'run', pct: 0, path: '', run: { items: [...items], how } });
  const t0 = performance.now();
  try {
    const r = await track(id, job(how.kind || 'run', how.module || id, args, (e) => { if (!same(id, n)) return; mark(items, e); set(id, { pct: Math.min(1, e.pct || 0), path: e.path || '', run: { items: [...items], how } }); }));
    if (!same(id, n)) return;
    await atLeast(t0, 1500);
    if (how.after && r) how.after(r);
    set(id, { phase: 'done', run: { ...(r || { bytes: 0, count: 0 }), how, stopped: !r || !!r.stopped } });
  } catch (e) { if (same(id, n)) set(id, { phase: id === 'sort' ? 'intro' : 'results' }); fail(e); }
  loadActivity().catch(() => {});
  refreshInfo().catch(() => {});
}
export function halt(id) {
  const p = S[id].phase;
  // moving ends after the file at hand, so that what has been done can be shown and put back
  if (p === 'run' && id === 'sort' && running[id]) { running[id].stop(true); return; }
  stop(id);
  set(id, { phase: p === 'run' && S[id].result ? 'results' : 'intro', pct: 0, path: '' });
}
// after a part of what the scan found has been done, the page goes on with the rest
export function resume(id) {
  if (!S[id].result) { over(id); return; }
  set(id, { phase: 'results', pct: 0, path: '', run: null });
}
export function over(id) {
  stop(id);
  set(id, { phase: 'intro', pct: 0, path: '', result: null, run: null });
}
