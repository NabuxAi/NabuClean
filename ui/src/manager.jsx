// The manager: groups on one side, a long list on the other, one clear action below.
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'preact/hooks';
import { Glass } from './glass.jsx';
import { Glyph, Line } from './icons.jsx';
import { digits, num, size, useT, ago } from './i18n.js';
import { call } from './api.js';
import { play } from './sound.js';
import { asks } from './ask.jsx';

export const Check = ({ on, half, locked, onClick, label }) => (
  <button class={`box nodrag ${on ? 'on' : half ? 'half' : ''} ${locked ? 'locked' : ''}`} role="checkbox" aria-checked={half ? 'mixed' : !!on} aria-label={label} disabled={locked} onClick={(e) => { e.stopPropagation(); onClick(); }}>
    <Line name={half && !on ? 'minus' : 'check'} size={12} w={3.6} />
  </button>
);
export const Toggle = ({ on, onClick, label, off }) => (
  <button class={`toggle nodrag ${on ? 'on' : ''}`} role="switch" aria-checked={!!on} aria-label={label} disabled={off} onClick={(e) => { e.stopPropagation(); play(on ? 'off' : 'on'); onClick(); }}><i /></button>
);

function useWindowed(count, rowH) {
  const box = useRef(null);
  const [r, setR] = useState([0, 40]);
  const calc = () => {
    const el = box.current;
    if (!el) return;
    const u = parseFloat(getComputedStyle(document.documentElement).fontSize) / 16;
    const h = rowH * u;
    const a = Math.max(0, Math.floor(el.scrollTop / h) - 6);
    const b = Math.min(count, Math.ceil((el.scrollTop + el.clientHeight) / h) + 6);
    setR((o) => (o[0] === a && o[1] === b ? o : [a, b]));
  };
  useLayoutEffect(calc, [count]);
  useEffect(() => { window.addEventListener('resize', calc); return () => window.removeEventListener('resize', calc); });
  return { box, from: r[0], to: Math.min(r[1], count), calc };
}

// A group may bring an action of its own (act), something above its list (top) or beside the buttons (foot), rows with two
// lines of text (tall), and a sentence for an empty list (none).
export function Manager({ id, title, groups, start, close, act, picked, onPick }) {
  const t = useT();
  const [at, setAt] = useState(start || (groups[0] && groups[0].id));
  const [q, setQ] = useState('');
  const [sort, setSort] = useState('size');
  const [own, setOwn] = useState(() => new Set(groups.flatMap((g) => g.rows.filter((r) => r.selected && !r.locked).map((r) => r.id))));
  const sel = picked || own, setSel = onPick || setOwn;
  const g = groups.find((x) => x.id === at) || groups[0];
  const rows = useMemo(() => {
    if (!g) return [];
    let l = g.rows;
    if (q) { const k = q.toLowerCase(); l = l.filter((r) => !r.head && `${r.name} ${r.sub || ''}`.toLowerCase().includes(k)); }
    if (!g.fixed) l = [...l].sort(sort === 'name' ? (a, b) => String(a.name).localeCompare(String(b.name)) : sort === 'date' ? (a, b) => (b.time || 0) - (a.time || 0) : (a, b) => (b.bytes || 0) - (a.bytes || 0));
    return l;
  }, [g, q, sort]);
  const H = g && g.tall ? 72 : 50;
  const W = useWindowed(rows.length, H);
  const reveals = g && g.rows.some((r) => r.path);
  useEffect(() => { if (W.box.current) { W.box.current.scrollTop = 0; W.calc(); } }, [at, q, sort]);
  const able = (x) => x.rows.filter((r) => r.pick !== false && !r.locked && !r.head);
  const flip = (r) => { const s = new Set(sel); if (s.has(r.id)) s.delete(r.id); else { if (g.guard && !g.guard(r, s)) return; s.add(r.id); } setSel(s); };
  // With a guard one of each set stays. The best copy comes first, so filling up starts from the last one.
  const isFull = (x, s = sel) => { const list = able(x); return list.length > 0 && list.every((r) => s.has(r.id) || (x.guard && !x.guard(r, s))); };
  const all = (x) => { const s = new Set(sel); const list = able(x); const full = isFull(x, s); if (x.guard) list.reverse(); list.forEach((r) => { if (full) s.delete(r.id); else if (!s.has(r.id) && (!x.guard || x.guard(r, s))) s.add(r.id); }); setSel(s); };
  const does = g.act !== undefined ? g.act : act;
  const chosen = (g.act !== undefined ? [g] : groups).flatMap((x) => (x.pick === false ? [] : able(x).filter((r) => sel.has(r.id))));
  const bytes = chosen.reduce((s, r) => s + (r.bytes || 0), 0);
  return (
    <div class="sheet manager">
      <div class="mg-left panel">
        <h3>{title}</h3>
        <ul>
          {groups.map((x) => {
            const list = able(x);
            const n = list.filter((r) => sel.has(r.id)).length;
            return (
              <li key={x.id} class={`lit nodrag ${x.id === g.id ? 'on' : ''}`} onClick={() => { setAt(x.id); setQ(''); }}>
                {x.pick !== false && <Check on={isFull(x) && n > 0} half={n > 0} locked={!list.length} onClick={() => all(x)} label={x.title} />}
                <Glyph name={x.glyph} tone={id} size={28} />
                <span class="grow" dir="auto">{x.title || '—'}</span>
                <span class="dimmer">{x.right != null ? x.right : size(x.bytes != null ? x.bytes : x.rows.reduce((s, r) => s + (r.head ? 0 : r.bytes || 0), 0))}</span>
              </li>
            );
          })}
        </ul>
      </div>
      <div class="mg-right panel">
        <header>
          <div class="grow">{g.rename ? <label class="mg-name nodrag"><input value={g.title} maxLength={60} dir="auto" aria-label={g.title} onInput={(e) => g.rename(e.target.value)} /><Line name="pen" size={15} /></label> : <h3>{g.title}</h3>}{g.desc && <p>{g.desc}</p>}{g.note && <p class="mg-note">{g.note}</p>}</div>
          {!g.quiet && <label class="field nodrag"><Line name="search" size={14} /><input value={q} placeholder={t.search} onInput={(e) => setQ(e.target.value)} /></label>}
          {!g.fixed && <div class="seg nodrag">{[['size', t.sortSize], ['name', t.sortName]].concat(g.dated ? [['date', t.sortDate]] : []).map(([k, l]) => <button key={k} class={sort === k ? 'on' : ''} onClick={() => setSort(k)}>{l}</button>)}</div>}
        </header>
        {g.top}
        <div class={`rows nodrag ${g.tall ? 'tall' : ''}`} ref={W.box} onScroll={W.calc}>
          {!rows.length && <p class="empty">{(!q && g.none) || t.nothing}</p>}
          <div style={{ height: `${(rows.length * H) / 16}rem` }}>
            <div style={{ transform: `translateY(${(W.from * H) / 16}rem)` }}>
              {rows.slice(W.from, W.to).map((r) => <Row key={r.id} r={r} id={id} on={sel.has(r.id)} flip={() => flip(r)} pick={g.pick !== false && r.pick !== false} gap={reveals} t={t} what={asks(id, g.id)} />)}
            </div>
          </div>
        </div>
      </div>
      <footer class="mg-foot">
        {g.foot}
        <span class="grow" />
        {does && <span class="mg-sum">{t.selected(num(chosen.length))}{bytes > 0 && <span><i />{size(bytes)}</span>}</span>}
        {does && <button class="btn hot nodrag" disabled={!chosen.length} onClick={() => does.run(chosen, bytes)}>{does.label}</button>}
      </footer>
      <button class="startover nodrag" onClick={close}><Line name={t.dir === 'rtl' ? 'next' : 'back'} size={15} w={2.6} />{t[id].name}</button>
    </div>
  );
}

function Row({ r, id, on, flip, pick, gap, t, what }) {
  if (r.head) return <div class="row head"><Glyph name={r.glyph || 'dup'} tone={id} size={22} /><b class="grow" dir="auto">{r.name}</b><span class="dimmer">{r.right}</span>{r.button && <button class="btn tiny nodrag" onClick={r.button.run}>{r.button.label}</button>}</div>;
  const click = r.click || (pick && !r.locked ? flip : undefined);
  return (
    <div class={`row lit ${on ? 'sel' : ''} ${r.locked ? 'locked' : ''} ${r.indent ? 'indent' : ''} ${r.dim ? 'dim' : ''}`} title={r.tip || undefined} onClick={click}>
      {pick && <Check on={on} locked={r.locked} onClick={flip} label={r.name} />}
      {r.icon ? <img class="row-icon" src={r.icon} alt="" /> : <Glyph name={r.glyph || 'doc'} tone={id} size={26} />}
      <span class="grow two"><b dir={r.own ? undefined : 'auto'}>{r.name}{r.tag && <em class="tag">{r.tag}</em>}</b>{r.sub && <small dir={r.subLtr ? 'ltr' : undefined}>{r.lead && <strong>{r.lead} </strong>}{r.sub}</small>}</span>
      {r.state && <span class={`state ${r.state}`}><Line name={r.state === 'ok' ? 'check' : 'warn'} size={14} w={2.6} /></span>}
      {r.lock && <span class="lock" title={t.adminNeed}><Line name="shield" size={15} /></span>}
      {r.meter != null && <span class="meter" aria-hidden="true"><i style={{ width: `${Math.max(3, r.meter * 100)}%` }} /></span>}
      {r.right && <span class="dimmer num">{r.right}</span>}
      {r.time > 0 && !r.right && <span class="dimmer num">{ago(r.time)}</span>}
      {r.bytes > 0 && !r.noSize && <span class="num">{size(r.bytes)}</span>}
      {r.toggle != null && <Toggle on={r.toggle} onClick={r.flip} label={r.name} off={r.locked} />}
      {what && <button class="mini nodrag" title={t.ask.what} aria-label={`${t.ask.what} ${r.name}`} onClick={(e) => { e.stopPropagation(); what(r); }}><Line name="help" size={16} w={1.8} /></button>}
      {!r.path && gap && <span class="mini" />}
      {r.path && <button class="mini nodrag" title={t.reveal} onClick={(e) => { e.stopPropagation(); call('Reveal', { path: r.path }); }}><Line name="open" size={15} /></button>}
      {r.button && <button class="btn tiny nodrag" disabled={r.button.off} onClick={(e) => { e.stopPropagation(); r.button.run(); }}>{r.button.label}</button>}
    </div>
  );
}

export function Confirm({ q, done }) {
  const t = useT();
  useEffect(() => { play('panel'); }, []);
  useEffect(() => { const f = (e) => { if (e.key === 'Escape') done(false); if (e.key === 'Enter') done(true); }; window.addEventListener('keydown', f); return () => window.removeEventListener('keydown', f); });
  return (
    <div class="veil" onClick={() => done(false)}>
      <Glass class="dialog" radius={26} bezel={18} thick={24} blur={14} onClick={(e) => e.stopPropagation()}>
        <h3>{q.title}</h3>
        <p>{q.text}</p>
        <div class="dlg-btns">
          <button class="btn soft nodrag" onClick={() => done(false)}>{t.cancel}</button>
          <button class="btn hot nodrag" onClick={() => done(true)}>{q.yes}</button>
        </div>
      </Glass>
    </div>
  );
}
export { digits };
