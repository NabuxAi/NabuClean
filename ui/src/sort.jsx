// Sorting loose files into folders, and making one folder out of several.
import { useEffect, useState } from 'preact/hooks';
import { Glyph, Line, kindOf } from './icons.jsx';
import { Glass } from './glass.jsx';
import { Art } from './art.jsx';
import { S, act, bump, fail, scan } from './flows.js';
import { call } from './api.js';
import { num, size, useT } from './i18n.js';

const base = (p) => p.split(/[\\/]/).filter(Boolean).pop() || p;
// Windows shows its own folders under translated names, so they are called by those here too
const called = (p, w) => { const x = (S.places || []).find((k) => k.path === p); return x ? w.places[x.id] : base(p); };
const dir = (p) => { const i = Math.max(p.lastIndexOf('\\'), p.lastIndexOf('/')); return i > 0 ? p.slice(0, i) : p; };
const sum = (l, f) => l.reduce((s, x) => s + (f(x) || 0), 0);
const lower = (s) => s.trim().toLowerCase();

export async function setWay(way) {
  S.settings.sortWay = way;
  bump();
  try { S.settings = (await call('SaveSettings', S.settings)) || S.settings; bump(); } catch (e) { fail(e); }
}

// ---- sorting -------------------------------------------------------------------------------------------
// The question which way comes once, and before the first name of a file would leave this PC.
export function startSort(path, t) {
  if (!S.settings.sortWay) { S.sort.ask = path; bump(); return; }
  S.sort.mode = 'sort';
  scan('sort', { path, way: S.settings.sortWay, wish: S.sort.wish || '', lang: t.dir === 'rtl' ? 'fa' : 'en' }).then(() => {
    const r = S.sort.result;
    if (S.sort.phase !== 'results' || !r) return;
    // the plan is ours from here on: names can be changed and files taken out
    S.sort.plan = r.folders.map((f, i) => ({ id: `f${i}`, name: f.name || t.sort.kinds[f.kind], kind: f.kind, exists: f.exists, files: f.files }));
    S.sort.sel = new Set(r.folders.flatMap((f) => f.files.map((x) => x.path)));
    bump();
  });
}
export async function pickFolder(t) {
  try { const p = await call('PickFolder', { title: t.sort.pickTitle }); return (p && p.path) || ''; } catch (e) { fail(e); return ''; }
}

const chosen = (f) => f.files.filter((x) => S.sort.sel.has(x.path));
export function sortTotals() {
  const l = (S.sort.plan || []).map((f) => ({ f, files: chosen(f) })).filter((x) => x.files.length && x.f.name.trim());
  return { files: sum(l, (x) => x.files.length), folders: new Set(l.map((x) => lower(x.f.name))).size, list: l };
}
export function runSort() {
  const { list } = sortTotals();
  const by = new Map();                                // two folders with one name are one folder
  for (const { f, files } of list) {
    const k = lower(f.name);
    if (!by.has(k)) by.set(k, { name: f.name.trim(), files: [] });
    by.get(k).files.push(...files.map((x) => x.path));
  }
  const groups = [...by.values()];
  act('sort', { groups }, groups.map((g) => ({ id: g.name, name: g.name, glyph: 'folder', value: num(g.files.length) })), { into: S.sort.result.path, folders: groups.length });
}

// ---- merging -------------------------------------------------------------------------------------------
export function openMerge(list) {
  const l = S.sort.box || { folders: [], into: 0 };
  S.sort.box = { folders: list || l.folders, into: list ? 0 : l.into, open: true };
  bump();
}
export function runMerge(t) {
  const m = S.sort.result;
  const list = [m.sameCount > 0 && { id: 'same', name: t.sort.sameDo, glyph: 'dup', value: num(m.sameCount) }, m.moveCount > 0 && { id: 'moves', name: t.sort.movesDo, glyph: 'folder', value: num(m.moveCount) }, { id: 'empty', name: t.sort.emptyDo, glyph: 'trash', value: '' }].filter(Boolean);
  act('sort', { name: t.sort.tray }, list, { module: 'merge', into: m.into, folders: m.folders.length });
}
export function putBack(id) {
  S.sort.result = null;
  act('sort', { path: id }, [], { kind: 'back', module: 'tidy' });
}
export const canMerge = (m) => (m.sameCount > 0 || m.moveCount > 0) && !(m.need > 0 && m.room >= 0 && m.room < m.need + 5e8);

export function MergeBox({ close }) {
  const t = useT();
  const w = t.sort;
  const b = S.sort.box;
  const put = (patch) => { Object.assign(b, patch); bump(); };
  const add = async () => { const p = await pickFolder(t); if (p && !b.folders.some((x) => lower(x) === lower(p))) put({ folders: [...b.folders, p] }); };
  const drop = (i) => put({ folders: b.folders.filter((_, k) => k !== i), into: b.into > i ? b.into - 1 : b.into === i ? 0 : b.into });
  const go = () => { put({ open: false }); S.sort.mode = 'merge'; scan('sort', { path: b.folders[b.into], roots: b.folders }, 'merge'); };
  useEffect(() => { const f = (e) => { if (e.key === 'Escape') { e.stopPropagation(); close(); } }; window.addEventListener('keydown', f, true); return () => window.removeEventListener('keydown', f, true); });
  return (
    <div class="veil" onClick={close}>
      <Glass class="dialog mergebox" radius={26} bezel={18} thick={24} blur={14} onClick={(e) => e.stopPropagation()}>
        <h3>{w.mergeTitle}</h3>
        <p>{w.mergeText}</p>
        <div class="mb-list" role="radiogroup" aria-label={w.into}>
          {b.folders.map((p, i) => (
            <div class={`row lit ${i === b.into ? 'sel' : ''}`} key={p} onClick={() => put({ into: i })}>
              <button class={`radio nodrag ${i === b.into ? 'on' : ''}`} role="radio" aria-checked={i === b.into} aria-label={base(p)} onClick={(e) => { e.stopPropagation(); put({ into: i }); }}><i /></button>
              <Glyph name="folder" tone="sort" size={26} />
              <span class="grow two"><b dir="auto">{base(p)}</b><small dir="ltr">{dir(p)}</small></span>
              {i === b.into && <span class="tag">{w.into}</span>}
              <button class="mini show nodrag" aria-label={t.remove} onClick={(e) => { e.stopPropagation(); drop(i); }}><Line name="close" size={13} /></button>
            </div>
          ))}
          {b.folders.length < 12 && <button class="row lit add nodrag" onClick={add}><span class="plus"><Line name="plus" size={15} w={2.4} /></span><b>{b.folders.length ? w.addAnother : w.addFirst}</b></button>}
        </div>
        <div class="dlg-btns">
          <button class="btn soft nodrag" onClick={close}>{t.cancel}</button>
          <button class="btn hot nodrag" disabled={b.folders.length < 2} onClick={go}>{w.compare}</button>
        </div>
      </Glass>
    </div>
  );
}

// ---- the question which way ------------------------------------------------------------------------------
export function AskWay({ close }) {
  const t = useT();
  const w = t.sort;
  const go = async (way) => { const p = S.sort.ask; S.sort.ask = null; await setWay(way); startSort(p, t); };
  useEffect(() => { const f = (e) => { if (e.key === 'Escape') { e.stopPropagation(); close(); } }; window.addEventListener('keydown', f, true); return () => window.removeEventListener('keydown', f, true); });
  return (
    <div class="veil" onClick={close}>
      <Glass class="dialog askway" radius={26} bezel={18} thick={24} blur={14} onClick={(e) => e.stopPropagation()}>
        <h3>{w.askTitle}</h3>
        <div class="ways">
          <button class="way lit nodrag" onClick={() => go('ai')}><Glyph name="spark" tone="sort" size={40} /><b>{w.ai}</b><p>{w.aiText}</p></button>
          <button class="way lit nodrag" onClick={() => go('kind')}><Glyph name="kinds" tone="sort" size={40} /><b>{w.kind}</b><p>{w.kindText}</p></button>
        </div>
        <p class="foot">{w.askFoot}</p>
      </Glass>
    </div>
  );
}

// The wish in the user's own words. It goes along with the names, so it is only there for sorting with AI.
function Wish({ label, go, goLabel }) {
  const t = useT();
  const [v, setV] = useState(S.sort.wish || '');
  return (
    <form class="wish nodrag" onSubmit={(e) => { e.preventDefault(); if (go) go(); }}>
      <Line name="spark" size={16} w={1.8} />
      <input value={v} maxLength={300} dir={v ? 'auto' : undefined} placeholder={t.sort.wishHint} aria-label={label} onInput={(e) => { setV(e.target.value); S.sort.wish = e.target.value; }} />
      {go && <button class="btn tiny">{goLabel}</button>}
    </form>
  );
}

// ---- under the introduction --------------------------------------------------------------------------------
export function SortPick() {
  const t = useT();
  const w = t.sort;
  const [places, setPlaces] = useState(S.places || []);
  useEffect(() => { call('Places').then((l) => { S.places = l || []; setPlaces(S.places); }).catch(() => {}); }, []);
  const way = S.settings.sortWay;
  const other = async () => { const p = await pickFolder(t); if (p) startSort(p, t); };
  return (
    <div class="sortpick">
      <div class="sortway nodrag">
        <div class="seg">{[['ai', w.ai], ['kind', w.kind]].map(([k, l]) => <button key={k} class={way === k ? 'on' : ''} aria-pressed={way === k} onClick={() => setWay(k)}>{l}</button>)}</div>
        {way !== 'kind' && <Wish label={w.wish} />}
        <small>{way === 'kind' ? w.kindShort : w.aiShort}</small>
      </div>
      <div class="drives small nodrag">
        {places.map((x, i) => (
          <button key={x.id} class="drive lit" style={{ animationDelay: `${i * 40}ms` }} onClick={() => startSort(x.path, t)}>
            <Glyph name={{ downloads: 'update', desktop: 'app', documents: 'doc' }[x.id]} tone="sort" size={30} />
            <span class="grow two"><b>{w.places[x.id]}</b><small>{w.loose(num(x.files))}</small></span>
          </button>
        ))}
        <button class="drive lit" style={{ animationDelay: `${places.length * 40}ms` }} onClick={other}><Glyph name="folder" tone="sort" size={30} /><span class="grow two"><b>{w.other}</b><small>{w.otherText}</small></span></button>
        <i class="drives-line" />
        <button class="drive lit" style={{ animationDelay: `${(places.length + 1) * 40}ms` }} onClick={() => openMerge()}><Glyph name="dup" tone="sort" size={30} /><span class="grow two"><b>{w.merge}</b><small>{w.mergeShort}</small></span></button>
      </div>
    </div>
  );
}

// ---- the suggestion ------------------------------------------------------------------------------------------
const MOST = 11;
export function SortPlan({ open }) {
  const t = useT();
  const w = t.sort;
  const r = S.sort.result;
  const plan = S.sort.plan || [];
  const { files, folders } = sortTotals();
  const flip = (f) => { const s = new Set(S.sort.sel); const full = chosen(f).length > 0; f.files.forEach((x) => (full ? s.delete(x.path) : s.add(x.path))); S.sort.sel = s; bump(); };
  const shown = plan.length > MOST + 1 ? plan.slice(0, MOST) : plan;
  return (
    <div class="results sorting">
      <div class="res-head">
        <h2>{plan.length ? w.head(num(files), num(folders), called(r.path, w)) : w.headNone(called(r.path, w))}</h2>
        {r.note && <p class="res-note"><Line name="info" size={14} />{w.notes[r.note]}</p>}
        <div class="sort-acts">{plan.length > 0 && <Glass as="button" class="btn nodrag" radius={10} bezel={7} thick={9} onClick={() => open(plan[0].id)}>{w.all}</Glass>}
        {r.way === 'ai' && <Wish label={w.wish} go={() => startSort(r.path, t)} goLabel={w.again} />}</div>
      </div>
      <div class="bins">
        {shown.map((f, i) => {
          const c = chosen(f);
          return (
            <div class={`bin lit ${c.length ? '' : 'off'}`} key={f.id} style={{ animationDelay: `${60 + i * 34}ms` }} onClick={() => open(f.id)}>
              <button class={`box nodrag ${c.length === f.files.length ? 'on' : c.length ? 'half' : ''}`} role="checkbox" aria-checked={c.length === f.files.length ? true : c.length ? 'mixed' : false} aria-label={f.name} onClick={(e) => { e.stopPropagation(); flip(f); }}><Line name={c.length && c.length < f.files.length ? 'minus' : 'check'} size={12} w={3.6} /></button>
              <Glyph name={KIND[f.kind] || 'folder'} tone="sort" size={36} />
              <button class="bin-open nodrag" aria-label={`${t.review}: ${f.name}`}><b dir="auto">{f.name}</b><small>{w.count(num(c.length || f.files.length))} · {size(sum(c.length ? c : f.files, (x) => x.bytes))}{f.exists ? ` · ${w.exists}` : ''}</small></button>
              <p dir="auto">{f.files.slice(0, 3).map((x) => base(x.path)).join(t.dir === 'rtl' ? '، ' : ', ')}</p>
            </div>
          );
        })}
        {plan.length > shown.length && <div class="bin more lit" onClick={() => open(plan[MOST].id)}><Glyph name="folder" tone="sort" size={36} /><button class="bin-open nodrag"><b>{w.more(num(plan.length - MOST))}</b><small>{w.count(num(sum(plan.slice(MOST), (f) => f.files.length)))}</small></button></div>}
        {r.rest.length > 0 && <div class="bin rest lit" onClick={() => open('rest')}><Glyph name="doc" tone="sort" size={36} /><button class="bin-open nodrag"><b>{w.rest}</b><small>{w.count(num(r.rest.length))}</small></button><p>{w.restText}</p></div>}
      </div>
    </div>
  );
}
const KIND = { pictures: 'photo', videos: 'video', music: 'music', documents: 'doc', tables: 'logs', slides: 'images', books: 'logs', archives: 'archive', programs: 'app', design: 'shader', fonts: 'doc', code: 'code', mail: 'doc', torrents: 'update' };

const row = (x) => ({ id: x.path, name: base(x.path), glyph: kindOf(x.path), bytes: x.bytes, time: x.mtime, path: x.path });
export function sortGroups(t) {
  const w = t.sort;
  const r = S.sort.result;
  return (S.sort.plan || []).map((f) => ({ id: f.id, title: f.name, desc: f.exists ? w.existsText : w.renameText, glyph: KIND[f.kind] || 'folder', dated: true, right: num(chosen(f).length), rename: (v) => { f.name = v; f.exists = false; bump(); }, rows: f.files.map(row) }))
    .concat(r.rest.length ? [{ id: 'rest', title: w.rest, desc: w.restText, glyph: 'doc', pick: false, dated: true, right: num(r.rest.length), rows: r.rest.map(row) }] : []);
}

// ---- what a merge would do --------------------------------------------------------------------------------------
export function mergeView(t, ui) {
  const w = t.sort;
  const m = S.sort.result;
  const to = base(m.into);
  // a path begins with the name of its folder here, unless two of the folders have the same name
  const alone = new Set(m.folders.map((f) => lower(base(f.path)))).size === m.folders.length;
  const brief = (p) => { const r = alone && m.folders.find((f) => p.startsWith(f.path) && /[\\/]/.test(p[f.path.length] || '')); return r ? base(r.path) + p.slice(r.path.length) : p; };
  const line = (x) => ({ id: x.path, name: base(x.path), sub: `${brief(x.path)}  →  ${brief(x.to)}`, subLtr: true, glyph: x.files > 0 ? 'folder' : kindOf(x.path), bytes: x.bytes, time: x.mtime, right: x.files > 0 ? w.count(num(x.files)) : ' ', path: x.path });
  const empty = !m.sameCount && !m.moveCount;
  const short = !canMerge(m) && !empty;
  return {
    head: empty ? w.mergeNone : w.mergeHead(num(m.folders.length), to), cards: [
      { key: 'moves', shape: 'tall', trio: ['folder', 'archive', 'photo'], title: w.moves(num(m.moveCount)), desc: w.movesText(to), note: short ? w.noRoom(size(m.need), size(m.room)) : m.moveBytes > 0 ? size(m.moveBytes) : '', bad: short, review: m.moves.length ? () => ui.open('moves') : null, reviewLabel: t.review },
      { key: 'same', shape: 'wide', glyph: 'dup', title: m.sameCount ? w.same(num(m.sameCount)) : w.sameNone, desc: w.sameText, note: m.sameBytes > 0 ? w.frees(size(m.sameBytes)) : '', review: m.same.length ? () => ui.open('same') : null, reviewLabel: t.review },
      { key: 'both', shape: 'wide', glyph: 'doc', title: m.bothCount ? w.both(num(m.bothCount)) : w.bothNone, desc: w.bothText, note: m.left > 0 ? w.left(num(m.left)) : '', review: m.both.length ? () => ui.open('both') : null, reviewLabel: t.review },
    ],
    groups: [
      { id: 'moves', title: w.movesName, desc: w.movesText(to), glyph: 'folder', pick: false, right: num(m.moveCount), dated: true, rows: m.moves.map(line) },
      { id: 'same', title: w.sameName, desc: w.sameText, glyph: 'dup', pick: false, right: num(m.sameCount), dated: true, rows: m.same.map(line) },
      { id: 'both', title: w.bothName, desc: w.bothText, glyph: 'doc', pick: false, right: num(m.bothCount), dated: true, rows: m.both.map(line) },
    ],
  };
}

// ---- the end, with the way back -----------------------------------------------------------------------------------
export function SortDone({ st, close, log }) {
  const t = useT();
  const w = t.sort;
  const r = st.run || {}, how = r.how || {};
  const merged = how.module === 'merge', back = how.kind === 'back';
  const bad = (r.failed || []).length;
  const title = back ? (bad || r.stopped ? w.backPartly : w.backDone) : r.stopped ? w.stopped : bad ? t.smart.partly : merged ? w.mergeDone : w.done;
  const n = num(r.count || 0);
  const row_ = back ? w.backRow(n) : r.stopped ? w.stoppedRow(n) : merged ? w.mergeRow(n, base(how.into || '')) : w.doneRow(n, num((r.items || []).length || how.folders || 0));
  return (
    <div class="finish">
      <Glass class="panel-big" radius={26} bezel={20} thick={26} blur={8}>
        <span class="panel-glow" />
        <div class="fin-text">
          <h2>{title}</h2>
          <div class="fin-row"><Glyph name={back ? 'back' : merged ? 'dup' : 'folder'} tone="sort" size={46} /><div><b>{row_[0]}</b><span>{row_[1]}</span></div></div>
          {merged && r.bytes > 0 && <p class="fin-note">{w.freed(size(r.bytes))}</p>}
          {(r.skipped > 0 || bad > 0) && <p class="fin-note">{[r.skipped > 0 && t.skipped(num(r.skipped)), bad > 0 && t.errors(num(bad))].filter(Boolean).join(' · ')}</p>}
        </div>
        <div class="fin-foot">
          <button class="link nodrag" onClick={log}>{t.viewLog}</button>
          {how.into && <button class="link nodrag" onClick={() => call('Reveal', { path: how.into }).catch(fail)}>{w.show}</button>}
          <span class="grow" />
          {r.undo && <button class="btn soft nodrag" onClick={() => putBack(r.undo)}>{w.putBack}</button>}
          <button class="btn white nodrag" onClick={close}>{t.done}</button>
        </div>
      </Glass>
      <div class="panel-art"><Art name="sort" play /></div>
    </div>
  );
}
