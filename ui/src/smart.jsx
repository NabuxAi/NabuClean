// The checkup: five tiles that grow, shrink and hand over to each other.
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import { Spring, FEEL, lerp } from './spring.js';
import { Art } from './art.jsx';
import { Glass } from './glass.jsx';
import { Line, Glyph } from './icons.jsx';
import { HUE, SMART } from './modules.js';
import { num, size, useT, lang } from './i18n.js';

export const summary = {
  cleanup: (r) => ({ n: r.recommended, text: size(r.recommended) }),
  protection: (r) => ({ n: r.warnings, text: num(r.warnings) }),
  performance: (r) => ({ n: r.recommended.length, text: num(r.recommended.length) }),
  apps: (r) => ({ n: r.updates.length, text: num(r.updates.length), unknown: r.unknown }),
  clutter: (r) => ({ n: r.dupCount, text: num(r.dupCount) }),
};

const GAP = 16.5;
// where every tile stands, for one phase of the show
function layout(phase, active, W, H) {
  const top = phase === 'results' || phase === 'done' ? 164 : 69;
  const bottom = H - (phase === 'results' || phase === 'done' ? 79 : 69);
  const L = 114, CW = W - L - 30, CH = bottom - top - GAP;
  const rows = active < 0 ? [0.5, 0.5] : active < 3 ? [0.697, 0.303] : [0.303, 0.697];
  const r1 = active < 0 || active > 2 ? [1, 1, 1] : [0, 1, 2].map((i) => (i === active ? 2.843 : 1));
  const r2 = active < 0 || active === 1 ? [1, 1] : active === 0 ? [0.578, 0.422] : active === 2 ? [0.422, 0.578] : active === 3 ? [2, 1] : [1, 2];
  const cut = (parts, total) => {
    const s = parts.reduce((a, b) => a + b, 0);
    let x = 0;
    return parts.map((p) => { const w = (total * p) / s; const o = [x, w]; x += w + GAP; return o; });
  };
  const a = cut(r1, CW - 2 * GAP), b = cut(r2, CW - GAP);
  const h1 = CH * rows[0], h2 = CH * rows[1];
  return [...a.map(([x, w]) => ({ x: L + x, y: top, w, h: h1 })), ...b.map(([x, w]) => ({ x: L + x, y: top + h1 + GAP, w, h: h2 }))];
}

function Tile({ id, box, mode, t, found, path, items, run, checked, onCheck, onReview, rtl, ready }) {
  const el = useRef(null);
  const art = useRef(null);
  const glow = useRef(null);
  const s = useRef(null);
  const hue = HUE[id];
  // position of the object inside the tile
  const spot = {
    wait: { ax: 0.5, ox: 0, ay: 0, oy: 196, as: 250, ao: 0.5, gl: 0.12, hot: 0 },
    busy: { ax: 0.5, ox: 0, ay: 0.535, oy: 0, as: 224, ao: 1, gl: 0, hot: 1 },
    found: { ax: 1, ox: -14, ay: 0, oy: 56, as: 158, ao: 0.62, gl: 0.3, hot: 0 },
    results: { ax: 1, ox: -26, ay: 0, oy: 58, as: 172, ao: 1, gl: 0.85, hot: 0 },
    acting: { ax: 1, ox: -14, ay: 0.5, oy: 8, as: 318, ao: 1, gl: 1.15, hot: 0 },
  }[mode === 'done' ? 'results' : mode === 'queue' ? 'found' : mode];
  const goal = { ...box, ...spot };
  useLayoutEffect(() => {
    if (!s.current) {
      s.current = new Spring(goal, (v) => {
        const e = el.current;
        if (!e) return;
        const x = rtl.current ? rtl.current.W - v.x - v.w : v.x;
        e.style.transform = `translate3d(${x / 16}rem,${v.y / 16}rem,0)`;
        e.style.width = `${Math.max(0, v.w) / 16}rem`;
        e.style.height = `${Math.max(0, v.h) / 16}rem`;
        const cx = v.ax * v.w + v.ox, cy = v.ay * v.h + v.oy;
        const px = rtl.current ? v.w - cx : cx;
        if (art.current) {
          art.current.style.transform = `translate3d(${(px - 170) / 16}rem,${(cy - 170) / 16}rem,0) scale(${v.as / 306})`;
          art.current.style.opacity = v.ao;
        }
        if (glow.current) {
          glow.current.style.opacity = Math.max(0, v.gl);
          glow.current.style.setProperty('--gx', `${px / 16}rem`);
          glow.current.style.setProperty('--gy', `${cy / 16}rem`);
          glow.current.style.setProperty('--gr', `${lerp(120, 460, Math.min(1, v.as / 320)) / 16}rem`);
        }
        e.style.setProperty('--hot', Math.max(0, Math.min(1, v.hot)));
      }, FEEL.tile);
      s.current.jump(goal);
    } else if (ready.current) s.current.to(goal); else s.current.jump(goal);
  }, [mode, box.x, box.y, box.w, box.h, lang()]);

  const m = t[id];
  const sum = found ? summary[id](found) : null;
  const words = sum ? (sum.n ? m.found(sum.text) : sum.unknown ? m.unknown : m.none) : null;
  const big = mode === 'busy' || mode === 'acting';
  const lit = mode === 'results' || mode === 'done';
  return (
    <section ref={el} class={`tile lit m-${mode} ${checked === false && mode === 'results' ? 'off' : ''}`} style={{ '--hue': hue.hot }}>
      <span class="tile-hot" />
      <span class="tile-glow" ref={glow} />
      <Art name={id} play={big} innerRef={art} class="tile-art" />
      <span class="tile-rim" />
      <header class={`tile-name ${big ? 'gone' : ''}`}>
        {mode === 'results' && <button class={`box nodrag ${checked ? 'on' : ''}`} role="checkbox" aria-checked={checked} onClick={onCheck} aria-label={m.name}><Line name="check" size={12} w={3.6} /></button>}
        <span>{m.name}</span>
      </header>
      <h2 class={`tile-title ${big ? '' : 'gone'}`}>{mode === 'acting' ? m.act : m.look}</h2>
      <p class={`tile-path ${mode === 'busy' ? '' : 'gone'}`} dir="ltr">{path}</p>
      {mode === 'acting' && <Jobs items={items || []} id={id} room={4} />}
      {words && !big && (
        <div class="tile-sum">
          <b>{words[0]}</b>
          {mode === 'done' ? (run && run.skip ? <span class="dimmer">{t.notNow}</span> : <span class={`okline ${run && run.bad ? 'bad' : ''}`}>{run && run.bad ? <Line name="warn" size={18} w={2.2} /> : <Tick />}{run && run.bad ? t.errors(num(run.bad)) : m.ok}</span>)
            : <span class="dimmer">{mode === 'queue' ? t.waiting : words[1]}</span>}
        </div>
      )}
      {lit && mode === 'results' && <Glass as="button" class="btn small review nodrag" radius={9} bezel={6} thick={8} onClick={onReview}>{t.review}</Glass>}
    </section>
  );
}

export const Tick = () => <svg class="tick" viewBox="0 0 16 16"><circle cx="8" cy="8" r="8" fill="#63e87c" /><path d="M4.600 8.300l2.300 2.300 4.500-4.900" fill="none" stroke="#123d1b" stroke-width="1.800" stroke-linecap="round" stroke-linejoin="round" /></svg>;
export function Status({ s, pct = 0 }) {
  if (s === 'done') return <Line name="check" size={20} w={3.1} class="st" />;
  if (s === 'busy') {
    const a = Math.max(0.03, Math.min(0.999, pct)) * 2 * Math.PI;
    return <svg class="st" viewBox="0 0 20 20"><circle cx="10" cy="10" r="10" fill="#fff" opacity=".3" /><path d={`M10 10V.4A9.600 9.600 0 ${a > Math.PI ? 1 : 0} 1 ${10 + 9.6 * Math.sin(a)} ${10 - 9.6 * Math.cos(a)}z`} fill="#fff" opacity=".95" /></svg>;
  }
  if (s === 'bad') return <Line name="warn" size={20} w={2.2} class="st" />;
  return <svg class="st" viewBox="0 0 20 20"><circle cx="10" cy="10" r="6" fill="#fff" opacity=".34" /></svg>;
}

// The list of a busy tile: it scrolls along with the work, sizes count up while an entry is on its way.
export function Jobs({ items, id, room }) {
  const at = items.findIndex((i) => i.state === 'busy');
  const last = at < 0 ? (items.length && items.every((i) => i.state !== 'wait') ? items.length - 1 : 0) : at;
  const from = Math.max(0, Math.min(items.length - room, last - room + 2));
  const val = (i) => (i.bytes == null ? i.value || '' : size(i.state === 'wait' ? 0 : i.state === 'busy' ? i.bytes * (i.pct || 0) : i.bytes));
  return (
    <div class="jobs">
      <ul style={{ translate: `0 ${(-from * 64.5) / 16}rem` }}>
        {items.map((i, k) => (k < from - 3 || k > from + room + 3 ? <li key={i.id} /> : (
          <li key={i.id}><Glyph name={i.glyph} tone={id} size={36} /><b>{i.name}</b><span class="num">{val(i)}</span><Status s={i.state} pct={i.pct} /></li>
        )))}
      </ul>
    </div>
  );
}

export function SmartTiles({ phase, active, found, path, view, jobs, checked, toggle, review, runInfo, show }) {
  const t = useT();
  const rtl = useRef(null);
  const ready = useRef(false);
  rtl.current = t.dir === 'rtl' ? { W: view.W } : null;
  const boxes = layout(phase, active, view.W, view.H);
  useEffect(() => { ready.current = true; const id = setTimeout(() => {}, 0); return () => clearTimeout(id); }, []);
  const modeOf = (i) => {
    const id = SMART[i];
    if (phase === 'scan') return i === active ? 'busy' : found[id] ? 'found' : 'wait';
    if (phase === 'results') return 'results';
    if (phase === 'run') return i === active ? 'acting' : runInfo[id] && (runInfo[id].done || runInfo[id].skip) ? 'done' : 'queue';
    return 'done';
  };
  return (
    <div class={`tiles ${show ? 'in' : ''}`}>
      {SMART.map((id, i) => (
        <Tile key={id} id={id} box={boxes[i]} mode={modeOf(i)} t={t} found={found[id]} path={i === active ? path : ''} items={jobs[id]} run={runInfo[id]}
          checked={checked[id]} onCheck={() => toggle(id)} onReview={() => review(id)} rtl={rtl} ready={ready} />
      ))}
    </div>
  );
}
