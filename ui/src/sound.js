// The sounds of the window: small files from art/sounds.py. They are loaded early and played from memory.
// Browsers stay silent until the first click, so the first sound is the one of that click.
const NAMES = ['start', 'step1', 'step2', 'step3', 'step4', 'step5', 'found', 'run', 'item', 'done', 'stop', 'warn', 'on', 'off', 'tap', 'glide', 'panel', 'bin', 'welcome', 'bed'];
const off = new URLSearchParams(location.search).has('mute');
const files = {}, tones = {}, last = {};
let ctx = null, out = null, muted = off, bed = null, sleep = 0;

const file = (n) => (files[n] ||= fetch(`sound/${n}.ogg`).then((r) => { if (!r.ok) throw new Error(n); return r.arrayBuffer(); }));
const tone = (n) => (tones[n] ||= file(n).then((b) => ctx.decodeAudioData(b)).catch(() => null));

function wake() {
  if (muted) return false;
  if (!ctx) {
    const A = window.AudioContext;
    if (!A) return false;
    ctx = new A({ latencyHint: 'interactive' });
    out = ctx.createGain();
    out.gain.value = 0.85;
    out.connect(ctx.destination);
    NAMES.forEach(tone);
  }
  if (ctx.state === 'suspended') ctx.resume().catch(() => {});
  clearTimeout(sleep);
  sleep = setTimeout(() => { if (ctx && !bed) ctx.suspend().catch(() => {}); }, 9000);   // a silent player costs power too
  return true;
}
window.addEventListener('pointerdown', wake, true);
window.addEventListener('keydown', wake, true);
if (!off) setTimeout(() => NAMES.forEach((n) => file(n).catch(() => {})), 700);

export function mute(v) {
  muted = off || !!v;
  if (muted) ground(false, 0.1);
}

// play one sound; gap keeps a fast row of them apart
export function play(name, { gain = 1, rate = 1, gap = 0 } = {}) {
  const now = performance.now();
  if (gap && now - (last[name] || -1e9) < gap) return;
  last[name] = now;
  if (!wake()) return;
  tone(name).then((b) => {
    if (!b || muted || performance.now() - now > 400) return;        // too late is worse than silent
    const s = ctx.createBufferSource();
    s.buffer = b;
    s.playbackRate.value = rate;
    let end = out;
    if (gain !== 1) { end = ctx.createGain(); end.gain.value = gain; end.connect(out); }
    s.connect(end);
    s.start();
  });
}

// the quiet ground under a scan: fades in, and out again after twenty seconds or when the work ends
export function ground(on, fade = 0.9) {
  if (!on) {
    if (!bed) return;
    const { s, g } = bed;
    bed = null;
    const t = ctx.currentTime;
    g.gain.cancelScheduledValues(t);
    g.gain.setTargetAtTime(0, t, fade / 3);
    s.stop(t + fade * 2);
    return;
  }
  if (bed || !wake()) return;
  tone('bed').then((b) => {
    if (!b || bed || muted) return;
    const s = ctx.createBufferSource(), g = ctx.createGain(), t = ctx.currentTime;
    s.buffer = b;
    s.loop = true;
    s.loopStart = 1;
    s.loopEnd = 13;
    g.gain.setValueAtTime(0, t);
    g.gain.linearRampToValueAtTime(1, t + 2.2);
    g.gain.setValueAtTime(1, t + 18);
    g.gain.linearRampToValueAtTime(0, t + 25);
    s.connect(g).connect(out);
    s.start(t, 1);
    bed = { s, g };
  });
}

// what a page does tells which sound belongs to it
export function phase(from, to, o = {}) {
  if (from === to) return;
  const busy = from === 'leave' || from === 'scan' || from === 'run';
  if (to === 'leave') { play('start'); ground(true); return; }
  if (to === 'scan') return;
  if (to === 'run') { play('run'); return; }
  if (!busy) return;
  ground(false);
  if (to === 'done') play(o.bad ? 'warn' : 'done');
  else if (to === 'results' && from === 'scan') play('found');
  else play('stop');
}

document.addEventListener('click', (e) => {
  const b = e.target.closest && e.target.closest('button');
  if (b && !b.disabled && !b.matches('.big-btn, .nav, .toggle, .lt')) play('tap', { gap: 40 });
}, true);
