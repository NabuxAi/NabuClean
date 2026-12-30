// Liquid glass. The rim of every glass piece bends what lies behind it, computed with Snell's law
// for a rounded slab, and a thin light runs along the edge. Chromium applies it as an SVG backdrop filter.
import { useLayoutEffect, useRef, useState } from 'preact/hooks';

import { MAC } from './modules.js';

const cache = new Map();
let seq = 0;

function shape(w, h, r) {
  // signed distance to the outline (positive inside) and the direction towards the inside
  r = Math.min(r, w / 2, h / 2);
  return (x, y) => {
    const px = x - w / 2, py = y - h / 2;
    const qx = Math.abs(px) - (w / 2 - r), qy = Math.abs(py) - (h / 2 - r);
    const ox = Math.max(qx, 0), oy = Math.max(qy, 0);
    const len = Math.hypot(ox, oy);
    const d = r - len - Math.min(Math.max(qx, qy), 0);
    let nx, ny;
    if (len > 1e-6) { nx = ox / len; ny = oy / len; } else if (qx > qy) { nx = 1; ny = 0; } else { nx = 0; ny = 1; }
    return [d, -nx * Math.sign(px || 1), -ny * Math.sign(py || 1)];
  };
}

function profile(bezel, thick, n) {
  // how far a vertical ray is shifted at each depth of the rim
  const N = 128, out = new Float32Array(N + 1);
  let max = 0;
  for (let i = 0; i <= N; i++) {
    const t = Math.max(0.004, i / N);
    const u = 1 - t;
    const hgt = Math.pow(1 - u ** 4, 0.25);
    const slope = (u ** 3 / Math.pow(1 - u ** 4, 0.75)) * (thick / bezel);
    const a = Math.atan(slope);
    const b = Math.asin(Math.sin(a) / n);
    out[i] = Math.tan(a - b) * (hgt * thick + thick * 0.35);
    max = Math.max(max, out[i]);
  }
  return { at: (t) => out[Math.min(N, Math.max(0, Math.round(t * N)))] / max, max };
}

function maps(w, h, r, bezel, thick, ior) {
  const key = [w, h, r, bezel, thick, ior].join();
  if (cache.has(key)) return cache.get(key);
  const S = w * h > 160000 ? 0.5 : 1;
  const W = Math.max(2, Math.round(w * S)), H = Math.max(2, Math.round(h * S));
  const cv = document.createElement('canvas');
  cv.width = W; cv.height = H;
  const cx = cv.getContext('2d');
  const im = cx.createImageData(W, H);
  const f = shape(w, h, r);
  const p = profile(bezel, thick, ior);
  for (let y = 0; y < H; y++) {
    for (let x = 0; x < W; x++) {
      const [d, nx, ny] = f((x + 0.5) / S, (y + 0.5) / S);
      const m = d <= 0 ? 0 : d >= bezel ? 0 : p.at(d / bezel);
      const i = (y * W + x) * 4;
      im.data[i] = 128 + nx * m * 127;
      im.data[i + 1] = 128 + ny * m * 127;
      im.data[i + 2] = 128;
      im.data[i + 3] = 255;
    }
  }
  cx.putImageData(im, 0, 0);
  const res = { url: cv.toDataURL(), scale: p.max * 2 };
  if (cache.size > 60) cache.delete(cache.keys().next().value);
  cache.set(key, res);
  return res;
}

export function useLiquid({ radius = 16, bezel = 14, thick = 18, ior = 1.5, blur = 1.2, saturate = 1.25, split = 0, on = true } = {}) {
  const ref = useRef(null);
  const [f, setF] = useState(null);
  const id = useRef(`lg${++seq}`).current;
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el || !on || MAC) return undefined;   // the web view of a Mac cannot bend what lies behind, it only blurs
    let t = 0;
    const measure = () => {
      const w = Math.round(el.offsetWidth), h = Math.round(el.offsetHeight);
      if (w < 6 || h < 6) return;
      const u = parseFloat(getComputedStyle(document.documentElement).fontSize) / 16;
      const m = maps(w, h, Math.round(radius * u), Math.max(2, bezel * u), thick * u, ior);
      setF({ w, h, u, ...m });
    };
    measure();
    const ro = new ResizeObserver(() => { clearTimeout(t); t = setTimeout(measure, 60); });
    ro.observe(el);
    return () => { ro.disconnect(); clearTimeout(t); };
  }, [on, radius, bezel, thick, ior]);

  const svg = f && (
    <svg class="lg-def" width="0" height="0" aria-hidden="true">
      <filter id={id} x="0" y="0" width={f.w} height={f.h} filterUnits="userSpaceOnUse" primitiveUnits="userSpaceOnUse" color-interpolation-filters="sRGB">
        <feImage href={f.url} x="0" y="0" width={f.w} height={f.h} preserveAspectRatio="none" result="map" />
        <feGaussianBlur in="SourceGraphic" stdDeviation={blur * f.u} result="b" />
        {split ? [
          <feDisplacementMap in="b" in2="map" scale={f.scale * (1 + split)} xChannelSelector="R" yChannelSelector="G" result="dr" />,
          <feColorMatrix in="dr" values="1 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 1 0" result="r" />,
          <feDisplacementMap in="b" in2="map" scale={f.scale} xChannelSelector="R" yChannelSelector="G" result="dg" />,
          <feColorMatrix in="dg" values="0 0 0 0 0 0 1 0 0 0 0 0 0 0 0 0 0 0 1 0" result="g" />,
          <feDisplacementMap in="b" in2="map" scale={f.scale * (1 - split)} xChannelSelector="R" yChannelSelector="G" result="db" />,
          <feColorMatrix in="db" values="0 0 0 0 0 0 0 0 0 0 0 0 1 0 0 0 0 0 1 0" result="bl" />,
          <feBlend in="r" in2="g" mode="screen" result="rg" />,
          <feBlend in="rg" in2="bl" mode="screen" result="d" />,
        ] : <feDisplacementMap in="b" in2="map" scale={f.scale} xChannelSelector="R" yChannelSelector="G" result="d" />}
        <feColorMatrix in="d" type="saturate" values={saturate} />
      </filter>
    </svg>
  );
  const style = f ? { backdropFilter: `url(#${id})` } : { backdropFilter: `blur(${blur * 2}px)`, ...(MAC && { backdropFilter: `blur(${blur * 2.5}px) saturate(${saturate})`, WebkitBackdropFilter: `blur(${blur * 2.5}px) saturate(${saturate})` }) };
  return { ref, svg, style };
}

// A glass slab. The light on its rim follows the pointer.
export function Glass({ as: T = 'div', class: c = '', radius, bezel, thick, blur, split, on, children, style, innerRef, ...rest }) {
  const g = useLiquid({ radius, bezel, thick, blur, split, on });
  const set = (el) => {
    g.ref.current = el;
    if (typeof innerRef === 'function') innerRef(el); else if (innerRef) innerRef.current = el;
  };
  return (
    <T ref={set} class={`glass ${c}`} {...rest} style={style}>
      <span class="glass-back" style={g.style} />
      <span class="glass-rim" />
      {g.svg}
      {children}
    </T>
  );
}

// One listener for the whole window: tells the piece under the pointer where the light is.
export function followLight(root) {
  let el = null;
  const move = (e) => {
    const t = e.target.closest ? e.target.closest('.lit,.glass') : null;
    if (el && el !== t) el.classList.remove('hot');
    el = t;
    if (!t) return;
    const r = t.getBoundingClientRect();
    t.style.setProperty('--mx', `${e.clientX - r.left}px`);
    t.style.setProperty('--my', `${e.clientY - r.top}px`);
    t.classList.add('hot');
  };
  root.addEventListener('pointermove', move, { passive: true });
  root.addEventListener('pointerleave', () => { if (el) el.classList.remove('hot'); el = null; });
}
