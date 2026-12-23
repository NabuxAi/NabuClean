// One door to the engine: inside the app it is the Go program, in a browser the test server or a demo.
import { demo } from './demo.js';

const params = new URLSearchParams(location.search);
export const isDemo = params.has('demo');
const native = () => window.go && window.go.main && window.go.main.App;
export const inApp = () => !!native();
const listeners = new Set();
const emit = (e) => listeners.forEach((f) => f(e));

let ready;
function connect() {
  if (ready) return ready;
  if (isDemo) { demo.emit = emit; ready = Promise.resolve(); return ready; }
  if (native()) {
    window.runtime.EventsOn('nc', emit);
    // The frame around the window is empty glass: only our own handles may resize it, not its outermost edge.
    try { Object.defineProperty(window.wails.flags, 'enableResize', { get: () => false, set: () => {}, configurable: true }); } catch { /* older runtime */ }
    ready = Promise.resolve();
    return ready;
  }
  ready = new Promise((ok) => {
    const es = new EventSource('events');
    es.onopen = () => ok();
    es.onerror = () => ok();
    es.onmessage = (m) => emit(JSON.parse(m.data));
  });
  return ready;
}

export async function call(method, args = {}) {
  await connect();
  if (isDemo) return demo.call(method, args);
  const text = native()
    ? await native().Call(method, JSON.stringify(args))
    : await fetch(`api/${method}`, { method: 'POST', body: JSON.stringify(args) }).then(async (r) => { const t = await r.text(); if (!r.ok) throw new Error(t); return t; });
  return text ? JSON.parse(text) : null;
}

// Things the engine says by itself, without a job behind them.
export const hear = (type, f) => { listeners.add((e) => { if (e.type === type) f(e.result); }); };

let n = 0;
// Starts a long job. progress(e) gets every step; the promise resolves with the result, or null when stopped.
export function job(kind, module, args, progress) {
  const id = `j${Date.now().toString(36)}${++n}`;
  let stopped = false, gentle = false;
  let end;
  const p = new Promise((ok, bad) => {
    end = ok;
    const f = (e) => {
      if (e.job !== id) return;
      if (e.type === 'progress') { if (!stopped && progress) progress(e); return; }
      listeners.delete(f);
      if (e.type === 'error') bad(new Error(e.error)); else ok(stopped ? null : !e.stopped ? e.result : gentle ? { ...(e.result || {}), stopped: true } : null);
    };
    listeners.add(f);
    call('Start', { job: id, kind, module, args: args || {} }).catch((e) => { listeners.delete(f); bad(e); });
  });
  // gently: the promise waits for what the job has done until it really ends
  p.stop = (gently) => {
    if (stopped || gentle) return;
    if (gently) gentle = true; else stopped = true;
    call('Stop', { job: id }).catch(() => {});
    if (stopped) end(null);
  };
  return p;
}

export const win = {
  min: () => window.runtime && window.runtime.WindowMinimise(),
  max: () => call('WindowMax').catch(() => {}),
  close: () => (window.runtime ? window.runtime.Quit() : undefined),
  drag: () => window.WailsInvoke && window.WailsInvoke('drag'),
  resize: (edge) => window.WailsInvoke && window.WailsInvoke(`resize:${edge}-resize`),
};
export const wait = (ms) => new Promise((r) => setTimeout(r, ms));
