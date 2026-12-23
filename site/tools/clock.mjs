// A clock of its own for a page: time stands still until the next step, so no picture is ever dropped while filming.
export const clock = () => {
  const real = { now: performance.now.bind(performance), raf: requestAnimationFrame.bind(window) };
  let t = 0, id = 1, on = false, zero = 0;
  const base = Date.now(), raf = new Map(), tm = new Map(), seen = new WeakMap(), D = Date.now;
  const rst = window.setTimeout.bind(window), rct = window.clearTimeout.bind(window);
  performance.now = () => (on ? t : real.now());
  Date.now = () => (on ? base + t : D());
  window.requestAnimationFrame = (f) => { if (!on) return real.raf(f); raf.set(++id, f); return id; };
  window.cancelAnimationFrame = (i) => raf.delete(i);
  window.setTimeout = (f, ms = 0, ...a) => { if (!on) return rst(f, ms, ...a); tm.set(++id, { at: t + (+ms || 0), f: () => f(...a) }); return id; };
  window.clearTimeout = (i) => { if (!tm.delete(i)) rct(i); };
  const breath = () => new Promise((r) => rst(r, 0));
  window.__film = {
    start(at) { t = zero = at || real.now(); on = true; },
    async step(ms) {
      const end = t + ms;
      for (let guard = 0; guard < 300; guard++) {
        let k = null, best = end;
        for (const [i, x] of tm) if (x.at <= best) { best = x.at; k = i; }
        if (k == null) break;
        const x = tm.get(k); tm.delete(k); t = Math.max(t, x.at);
        try { x.f(); } catch (e) { console.error(e); }
        await breath();
      }
      t = end;
      const now = [...raf.values()]; raf.clear();
      for (const f of now) { try { f(t); } catch (e) { console.error(e); } }
      await breath(); await breath();
      for (const a of document.getAnimations()) {
        if (!seen.has(a)) { seen.set(a, t); try { a.pause(); } catch { /* gone */ } }
        try { const c = t - seen.get(a); const e = a.effect && a.effect.getComputedTiming(); if (e && isFinite(e.endTime) && c >= e.endTime) a.finish(); else a.currentTime = c; } catch { /* gone */ }
      }
    },
    // the 3D objects come from their single pictures, so that they turn evenly
    async objects() {
      const i = String(Math.floor(((t - zero) / 1000) * 24) % 120).padStart(3, '0');
      await Promise.all([...document.querySelectorAll('.art')].map(async (a) => {
        const img = a.querySelector('img'); if (!img) return;
        const name = (img.dataset.name ||= (img.getAttribute('src').match(/(\w+)\.webp/) || [])[1]);
        const moving = !!a.querySelector('video');
        const want = moving ? `loops/${name}_${i}.png` : `loops/${name}_${img.dataset.i || '000'}.png`;
        if (moving) img.dataset.i = i;
        if (img.getAttribute('src') !== want) { img.src = want; await img.decode().catch(() => {}); }
      }));
    },
  };
};
