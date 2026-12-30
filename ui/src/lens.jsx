// The disk map: folders as glass bubbles, the same content as a list beside them.
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'preact/hooks';
import { Glyph, Line, kindOf } from './icons.jsx';
import { Glass } from './glass.jsx';
import { Check } from './manager.jsx';
import { Spring, FEEL, reduced } from './spring.js';
import { S, scan, fail } from './flows.js';
import { call } from './api.js';
import { num, size, useT } from './i18n.js';
import { MAC } from './modules.js';
import { asks } from './ask.jsx';

// Packs circles tightly around the middle: every circle takes the free place touching two others that lies nearest
// to the centre. The radius follows the sixth root of the size, so small folders stay readable beside huge ones.
export function pack(sizes, W, H) {
  const max = Math.max(...sizes, 1);
  const R = sizes.map((s) => Math.max(0.3, (s / max) ** (1 / 6)));
  const gap = 0.055, P = [];
  const free = (x, y, r) => P.every((q) => Math.hypot(q.x - x, q.y - y) >= q.r + r + gap - 1e-6);
  const ax = Math.min(1.25, Math.max(0.8, W / H));
  R.forEach((r, i) => {
    if (i === 0) { P.push({ x: 0, y: 0, r }); return; }
    if (i === 1) { P.push({ x: P[0].r + r + gap, y: 0.12 * r, r }); return; }
    let mx = 0, my = 0, m = 0;
    for (const q of P) { mx += q.x * q.r * q.r; my += q.y * q.r * q.r; m += q.r * q.r; }
    mx /= m; my /= m;
    let best = null;
    for (let a = 0; a < P.length; a++) for (let c = a + 1; c < P.length; c++) {
      const A = P[a], B = P[c], ra = A.r + r + gap, rb = B.r + r + gap;
      const dx = B.x - A.x, dy = B.y - A.y, d = Math.hypot(dx, dy);
      if (d > ra + rb || d < 1e-6) continue;
      const k = (ra * ra - rb * rb + d * d) / (2 * d), h2 = ra * ra - k * k;
      if (h2 < 0) continue;
      const h = Math.sqrt(h2);
      for (const sgn of [1, -1]) {
        const x = A.x + (k * dx - sgn * h * dy) / d, y = A.y + (k * dy + sgn * h * dx) / d;
        if (!free(x, y, r)) continue;
        const cost = ((x - mx) / ax) ** 2 + (y - my) ** 2;
        if (!best || cost < best.cost) best = { x, y, r, cost };
      }
    }
    if (!best) { const t = i * 2.4; best = { x: mx + Math.cos(t) * (i + 1), y: my + Math.sin(t) * (i + 1), r }; }
    P.push(best);
  });
  let x0 = 1e9, x1 = -1e9, y0 = 1e9, y1 = -1e9;
  for (const q of P) { x0 = Math.min(x0, q.x - q.r); x1 = Math.max(x1, q.x + q.r); y0 = Math.min(y0, q.y - q.r); y1 = Math.max(y1, q.y + q.r); }
  const s = Math.min(W / (x1 - x0), H / (y1 - y0), 0.21 * Math.min(W, H));
  const ox = W / 2 - ((x0 + x1) / 2) * s, oy = H / 2 - ((y0 + y1) / 2) * s;
  return P.map((q) => ({ x: q.x * s + ox, y: q.y * s + oy, r: q.r * s }));
}

function Bubble({ b, spot, sel, hover, setHover, open, toggle, i, other }) {
  const el = useRef(null);
  const s = useRef(null);
  useLayoutEffect(() => {
    if (!s.current) {
      s.current = new Spring({ x: spot.x, y: spot.y, r: spot.r, g: 0 }, (v) => {
        const e = el.current;
        if (!e) return;
        const g = Math.max(0.001, v.g);
        e.style.transform = `translate3d(${(v.x - v.r) / 16}rem,${(v.y - v.r) / 16}rem,0) scale(${g})`;
        e.style.width = e.style.height = `${(v.r * 2) / 16}rem`;
        e.style.setProperty('--r', `${v.r / 16}rem`);
      }, FEEL.gel);
      s.current.jump({ x: spot.x, y: spot.y, r: spot.r, g: reduced ? 1 : 0 });
      const id = setTimeout(() => s.current.to({ g: 1 }), 30 + i * 28);
      return () => clearTimeout(id);
    }
    s.current.to({ x: spot.x, y: spot.y, r: spot.r, g: 1 });
    return undefined;
  }, [spot.x, spot.y, spot.r]);
  const big = spot.r > 58, mid = spot.r > 30;
  return (
    <button ref={el} class={`bubble nodrag ${sel ? 'sel' : ''} ${hover ? 'hover' : ''} ${other ? 'other' : ''}`} style={{ animationDelay: `${-(i * 1.37) % 9}s` }}
      onPointerEnter={() => setHover(b.path)} onPointerLeave={() => setHover(null)} onClick={() => (b.dir && !other ? open(b.path) : other ? undefined : toggle(b))} title={b.name}>
      <span class="bub-in">
        {mid && <Glyph name={other ? 'app' : b.dir ? 'folder' : kindOf(b.name)} tone="lens" size={Math.min(56, spot.r * 0.62)} />}
        {mid && <b dir="auto" style={{ fontSize: `${Math.max(10.5, Math.min(15, spot.r * 0.17)) / 16}rem` }}>{b.name}</b>}
        {big && <small>{size(b.bytes)}</small>}
      </span>
    </button>
  );
}

export function LensPick({ start }) {
  const t = useT();
  const d = (S.info && S.info.drives) || [];
  return (
    <div class="drives nodrag">
      {d.slice(0, 8).map((x, i) => {
        const p = x.total ? 1 - x.free / x.total : 0;
        return (
          <button key={x.id} class={`drive lit ${p > 0.92 ? 'full' : ''}`} style={{ animationDelay: `${i * 40}ms` }} onClick={() => start(x.id)}>
            <Glyph name="disk" tone="lens" size={30} />
            <span class="grow two"><b>{x.label || x.letter} {x.label ? <i dir="ltr">{x.letter}</i> : null}</b><span class="meter"><i style={{ width: `${p * 100}%` }} /></span><small>{t.free(size(x.free))}</small></span>
          </button>
        );
      })}
    </div>
  );
}

const what = asks('lens');
export function LensMap({ root, ask, remove }) {
  const t = useT();
  const [path, setPath] = useState(root);
  const [node, setNode] = useState(null);
  const [hist, setHist] = useState([[root], 0]);
  const [sel, setSel] = useState(new Map());
  const [hover, setHover] = useState(null);
  const [box, setBox] = useState([620, 500]);
  const field = useRef(null);
  const list = useRef(null);
  const drive = ((S.info && S.info.drives) || []).filter((d) => path.toLowerCase().startsWith(d.id.toLowerCase())).sort((a, b) => b.id.length - a.id.length)[0];

  useEffect(() => {
    let live = true;
    call('LensOpen', { path }).then((n) => { if (live) { setNode(n); if (list.current) list.current.scrollTop = 0; } }).catch(fail);
    return () => { live = false; };
  }, [path]);
  useLayoutEffect(() => {
    const f = () => { const u = parseFloat(getComputedStyle(document.documentElement).fontSize) / 16; if (field.current) setBox([field.current.clientWidth / u, field.current.clientHeight / u]); };
    f();
    window.addEventListener('resize', f);
    return () => window.removeEventListener('resize', f);
  }, []);
  const go = (p) => { const [h, i] = hist; const n = [...h.slice(0, i + 1), p]; setHist([n, n.length - 1]); setPath(p); setHover(null); };
  const step = (d) => { const [h, i] = hist; const j = i + d; if (j < 0 || j >= h.length) return; setHist([h, j]); setPath(h[j]); };
  const toggle = (b) => { const m = new Map(sel); if (m.has(b.path)) m.delete(b.path); else if (!b.protected) m.set(b.path, b); setSel(m); };

  const items = (node && node.items) || [];
  const { shown, rest } = useMemo(() => {
    const tot = items.reduce((s, x) => s + x.bytes, 0) || 1;
    const a = items.filter((x, i) => i < 15 && x.bytes / tot > 0.0008);
    return { shown: a, rest: items.slice(a.length) };
  }, [node]);
  const bubbles = rest.length ? [...shown, { name: t.otherItems, path: '*', bytes: rest.reduce((s, x) => s + x.bytes, 0), other: true }] : shown;
  const spots = useMemo(() => (bubbles.length ? pack(bubbles.map((b) => b.bytes), box[0] - 20, box[1] - 10) : []), [node, box[0], box[1]]);
  // every step of the way with the folder it leads to
  const crumbs = MAC ? [[(drive && drive.label) || root, root], ...path.slice(root.length).split('/').filter(Boolean).map((c, i, l) => [c, `${root === '/' ? '' : root}/${l.slice(0, i + 1).join('/')}`])]
    : path.split('\\').filter(Boolean).map((c, i, l) => [c, l.slice(0, i + 1).join('\\') + (i === 0 ? '\\' : '')]);
  const chosen = [...sel.values()];
  const bytes = chosen.reduce((s, x) => s + x.bytes, 0);
  const used = drive ? 1 - drive.free / drive.total : 0;
  const share = drive ? Math.min(used, bytes / drive.total) : 0;
  return (
    <div class="lens rise">
      <aside>
        <div class="panel lens-drive"><div class="lr"><b>{drive ? `${drive.label || t.drives} (${drive.letter})` : path}</b>{drive && <small>{t.used(size(drive.total - drive.free), size(drive.total))}</small>}</div><span class="meter"><i style={{ width: `${(used - share) * 100}%` }} /><i class="pink" style={{ width: `${share * 100}%` }} /></span></div>
        <div class="panel lens-list">
          <div class="lens-head"><Glyph name="folder" tone="lens" size={38} /><span class="two grow"><b dir="auto">{crumbs.length ? crumbs[crumbs.length - 1][0] : path}</b><small>{node ? `${size(node.bytes)}  |  ${t.items(num(node.count))}` : t.loading}</small></span></div>
          <div class="rows nodrag" ref={list}>
            {items.slice(0, 400).map((x) => (
              <div key={x.path} class={`row lit slimrow ${sel.has(x.path) ? 'sel' : ''} ${hover === x.path ? 'hover' : ''}`} onPointerEnter={() => setHover(x.path)} onPointerLeave={() => setHover(null)} onClick={() => (x.dir ? go(x.path) : toggle(x))}>
                <Check on={sel.has(x.path)} locked={x.protected} onClick={() => toggle(x)} label={x.name} />
                <Glyph name={x.dir ? 'folder' : kindOf(x.name)} tone="lens" size={24} />
                <b class="grow" dir="auto">{x.name}</b>
                <button class="mini nodrag" title={t.ask.what} aria-label={`${t.ask.what} ${x.name}`} onClick={(e) => { e.stopPropagation(); what(x); }}><Line name="help" size={16} w={1.8} /></button>
                <span class="dimmer num">{x.denied ? t.noAccess : size(x.bytes)}</span>
              </div>
            ))}
            {node && !items.length && <p class="empty">{t.nothing}</p>}
          </div>
        </div>
      </aside>
      <div class="lens-main">
        <div class="crumbs nodrag" dir="ltr">
          <button class="sq" disabled={hist[1] === 0} onClick={() => step(-1)}><Line name="back" size={14} w={2.6} /></button>
          <button class="sq" disabled={hist[1] >= hist[0].length - 1} onClick={() => step(1)}><Line name="next" size={14} w={2.6} /></button>
          {crumbs.map(([c, p], i) => <button key={i} class="crumb" onClick={() => { if (p !== path) go(p); }}><Glyph name={i ? 'folder' : 'disk'} tone="lens" size={15} />{c}{i < crumbs.length - 1 && <i>›</i>}</button>)}
        </div>
        <div class="field-b" ref={field}>
          {bubbles.map((b, i) => <Bubble key={`${path}|${b.path}`} b={b} i={i} spot={spots[i]} other={b.other} sel={sel.has(b.path)} hover={hover === b.path} setHover={setHover} open={go} toggle={toggle} />)}
        </div>
        <div class={`lens-foot ${chosen.length ? 'in' : ''}`}>
          <span class="mg-sum">{t.selected(num(chosen.length))}<span><i />{size(bytes)}</span></span>
          <button class="btn hot nodrag" disabled={!chosen.length} onClick={() => ask({ title: t.confirmDelete(t.items(num(chosen.length)), size(bytes)), text: t.confirmBin, yes: t.toBin, list: chosen }, () => remove(chosen, bytes))}>{t.reviewRemove}</button>
        </div>
      </div>
    </div>
  );
}
export { Glass, scan };
