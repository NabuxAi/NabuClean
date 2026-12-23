// Window frame, side bar, title line and the round button.
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import { NavIcon, Line } from './icons.jsx';
import { Spring, FEEL } from './spring.js';
import { startBackground, cssBackground } from './bg.js';
import { useLiquid } from './glass.jsx';
import { HUE, ORDER, BOTTOM } from './modules.js';

const MANY = ORDER.length > 8;
import { useT } from './i18n.js';
import { win } from './api.js';

export function Background({ name, busy }) {
  const cv = useRef(null);
  const bg = useRef(null);
  const [flat, setFlat] = useState(false);
  useLayoutEffect(() => {
    bg.current = startBackground(cv.current);
    if (!bg.current) { setFlat(true); return undefined; }
    bg.current.now(name);
    return () => bg.current.stop();
  }, []);
  useEffect(() => { if (bg.current) bg.current.set(name, busy); }, [name, busy]);
  return (
    <div class="bg" style={flat ? { background: cssBackground(name) } : null}>
      <canvas ref={cv} class="bg-canvas" />
      <div class="bg-shade" />
    </div>
  );
}

export function Lights() {
  return (
    <div class="lights nodrag">
      <button class="lt red" aria-label="close" onClick={win.close}><Line name="close" size={8} w={3.4} /></button>
      <button class="lt yellow" aria-label="minimise" onClick={win.min}><Line name="minus" size={8} w={3.8} /></button>
      <button class="lt green" aria-label="maximise" onClick={win.max}><Line name="max" size={8} w={3.2} /></button>
    </div>
  );
}

const Item = ({ id, on, slim, go, name, badge }) => (
  <button class={`nav nodrag ${on ? 'on' : ''}`} data-nav={id} onClick={() => go(id)} title={slim ? name : ''}>
    <NavIcon name={id} active={on} />
    <span class="nav-label">{name}</span>
    {badge && <Badge b={badge} />}
  </button>
);

// The side bar. A lens of liquid glass marks the active entry, glides to the next one and stretches on its way.
export function Sidebar({ route, go, slim, badges }) {
  const t = useT();
  const box = useRef(null);
  const pill = useRef(null);
  const s = useRef(null);
  const g = useLiquid({ radius: slim ? 15 : 17, bezel: 11, thick: 13, blur: 0.15, saturate: 1.15, split: 0.12 });

  // the places are known beforehand, so the lens can leave while the bar itself is still folding
  const place = (jump) => {
    if (!pill.current || !box.current) return;
    const u = parseFloat(getComputedStyle(document.documentElement).fontSize) / 16;
    const H = box.current.clientHeight / u;
    const i = ORDER.indexOf(route), j = BOTTOM.indexOf(route);
    const [h, top, step, low] = MANY ? (slim ? [45, 64, 51, 19] : [44, 61, 48.5, 19]) : slim ? [50, 67, 62, 20.5] : [49, 67.5, 60, 20.5];
    const w = slim ? 50 : 220;
    const y = i >= 0 ? top + i * step : H - low - h - (BOTTOM.length - 1 - j) * (slim && !MANY ? 56 : step);
    const goal = { y, h, w };
    if (!s.current) {
      s.current = new Spring(goal, (x) => {
        const p = pill.current;
        if (!p) return;
        const sp = Math.min(1, Math.abs(s.current ? s.current.v.y : 0) / 1500);
        p.style.transform = `translate3d(0,${x.y / 16}rem,0) scale(${1 - sp * 0.10},${1 + sp * 0.34})`;
        p.style.width = `${x.w / 16}rem`;
        p.style.height = `${x.h / 16}rem`;
      }, FEEL.gel);
      s.current.jump(goal);
      return;
    }
    if (jump) s.current.jump(goal); else s.current.to(goal);
  };
  useLayoutEffect(() => { place(false); }, [route, slim, t]);
  useEffect(() => { const f = () => place(true); window.addEventListener('resize', f); return () => window.removeEventListener('resize', f); });

  return (
    <nav class={`side ${slim ? 'slim' : ''} ${MANY ? 'many' : ''}`} ref={box}>
      <div class="nav-pill" ref={pill}><span class="pill-back" style={g.style} ref={g.ref} />{g.svg}</div>
      <div class="nav-top">{ORDER.map((id) => <Item id={id} key={id} on={route === id} slim={slim} go={go} name={t[id].name} badge={badges[id]} />)}</div>
      <div class="nav-bottom">{BOTTOM.map((id) => <Item id={id} key={id} on={route === id} slim={slim} go={go} name={t[id].name} badge={badges[id]} />)}</div>
      <i class="side-line" />
    </nav>
  );
}

// little sign at the corner of a side bar icon: pie while busy, dot when there is something to see, tick when done
function Badge({ b }) {
  if (b.kind === 'pie') {
    const a = Math.max(0.02, Math.min(0.999, b.pct || 0)) * 2 * Math.PI;
    const x = 6 + 5 * Math.sin(a), y = 6 - 5 * Math.cos(a);
    return <svg class="nav-badge pie" viewBox="0 0 12 12"><circle cx="6" cy="6" r="6" fill="#fff" opacity=".28" /><path d={`M6 6V1A5 5 0 ${a > Math.PI ? 1 : 0} 1 ${x} ${y}z`} fill="#fff" /></svg>;
  }
  if (b.kind === 'done') return <span class="nav-badge tick"><Line name="check" size={13} w={3.6} /></span>;
  return <span class={`nav-badge dot ${b.kind}`} />;
}

// The ring grows with the work: a thin line at first, a thick band at the end, and then it sinks into the button.
const RIM = 46.6;
export function BigButton({ label, hue, pct, onClick, hidden, disabled }) {
  const h = HUE[hue] || HUE.smart;
  const ring = useRef(null);
  const s = useRef(null);
  const busy = pct != null;
  const g = useLiquid({ radius: 48, bezel: 17, thick: 20, blur: 0.6, saturate: 1.3, split: 0.10, on: !hidden });
  const words = useRef([label]);
  if (words.current[words.current.length - 1] !== label) words.current = [words.current[words.current.length - 1], label];
  useEffect(() => {
    if (!s.current) s.current = new Spring({ p: 0, w: 0 }, (v) => {
      const c = ring.current;
      if (!c) return;
      const w = Math.max(0, v.w), r = RIM + w / 2, C = 2 * Math.PI * r;
      c.setAttribute('r', r);
      c.style.strokeWidth = w;
      c.style.strokeDasharray = v.p > 0.995 ? 'none' : `${Math.max(0.001, v.p) * C} ${C}`;
      c.parentNode.style.opacity = Math.min(1, w / 1.5);
    }, FEEL.soft);
    const now = s.current;
    if (busy) { if (now.t.w === 0) now.jump({ p: 0 }); now.to({ p: Math.max(0.012, pct), w: 4.6 + 6 * Math.min(1, pct) }, FEEL.soft); }
    else if (now.t.w !== 0) now.to(now.t.p > 0.8 ? { p: 1, w: 0 } : { w: 0 }, FEEL.ring);
  }, [pct, busy]);
  return (
    <div class={`big ${hidden ? 'gone' : ''} ${busy ? 'busy' : ''}`} style={{ '--b1': h.btn[0], '--b2': h.btn[1], '--a1': h.aura[0], '--a2': h.aura[1], '--a3': h.aura[2], '--a4': h.aura[3], '--a5': h.aura[4] }}>
      <div class="big-aura"><i /><i /><i /></div>
      <button class="big-btn nodrag" onClick={onClick} disabled={disabled || hidden}>
        <span class="big-lens" ref={g.ref} style={g.style} />
        {g.svg}
        <span class="big-fill" />
        <span class="big-shine" />
        {words.current.map((w, i) => <span key={w} class={`big-text ${w === label ? (i ? 'in' : '') : 'out'}`} aria-hidden={w === label ? undefined : 'true'}>{w}</span>)}
      </button>
      <svg class="big-ring" viewBox="0 0 120 120" aria-hidden="true"><circle ref={ring} cx="60" cy="60" r={RIM} transform="rotate(-90 60 60)" /></svg>
    </div>
  );
}

export function Grips() {
  const E = ['n', 's', 'e', 'w', 'ne', 'nw', 'se', 'sw'];
  return <div class="grips">{E.map((e) => <i key={e} class={`grip g-${e}`} onPointerDown={(ev) => { if (ev.button === 0) win.resize(e); }} />)}</div>;
}
