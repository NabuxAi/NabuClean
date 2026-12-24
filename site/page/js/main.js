import { startBackground } from '../../../ui/src/bg.js';
import { LIVE, FILES, start, wake, root } from './stage.js';
import { liquid } from './liquid.js';
import './act.js';
import './junk.js';
import './hush.js';
import './twins.js';
import './heap.js';
import './map.js';
import './flow.js';

// one sky for the whole page: it takes the colours of the chapter in the middle of the window
const sky = startBackground(document.querySelector('.sky canvas'));
if (sky) {
  const parts = [...document.querySelectorAll('[data-sky]')];
  let now = '';
  const pick = () => {
    const mid = innerHeight * 0.55;
    const s = parts.find((e) => { const r = e.getBoundingClientRect(); return r.top <= mid && r.bottom > mid; });
    if (s && s.dataset.sky !== now) { now = s.dataset.sky; sky.set(now); }
  };
  addEventListener('scroll', pick, { passive: true });
  sky.now('smart');
  pick();
  const name = parts.find((e) => e.dataset.sky === now);
  if (name) sky.now(now);
}

// 3D objects start to turn when they come near. Safari cannot show these films with transparency and keeps the stills.
const apple = /apple/i.test(navigator.vendor || '');
const saver = navigator.connection && navigator.connection.saveData;
if (LIVE && !apple && !saver && 'IntersectionObserver' in window) {
  const films = new Map();
  const io = new IntersectionObserver((list) => list.forEach((e) => {
    const box = e.target;
    let v = films.get(box);
    if (e.isIntersecting) {
      if (!v) {
        v = document.createElement('video');
        Object.assign(v, { muted: true, loop: true, playsInline: true, preload: 'auto', src: box.classList.contains('star') ? FILES.hero : FILES.art[box.dataset.art] });
        v.setAttribute('aria-hidden', 'true');
        v.style.visibility = 'hidden';
        v.addEventListener('playing', () => { v.style.visibility = 'visible'; const i = box.querySelector('img'); if (i) i.style.visibility = 'hidden'; }, { once: true });
        box.append(v);
        films.set(box, v);
      }
      v.play().catch(() => {});
    } else if (v) v.pause();
  }), { rootMargin: '30% 0px' });
  document.querySelectorAll('.art[data-art], .star').forEach((b) => io.observe(b));
}

// what comes up once
if (LIVE) {
  const io = new IntersectionObserver((list) => list.forEach((e) => { if (e.isIntersecting) { e.target.classList.add('in'); io.unobserve(e.target); } }), { rootMargin: '0px 0px -12% 0px' });
  document.querySelectorAll('.guard .side > *:not(.rows), .speed .top > *, .plain h3, .plain dl > div, .pair article, .center > h2, .steps li, .faq .wrap > *').forEach((e, i) => { e.dataset.in = ''; e.style.transitionDelay = `${(i % 3) * 70}ms`; io.observe(e); });
}

liquid(document.querySelector('.bar-in'), { radius: 31, bezel: 18, thick: 22, blur: 7, saturate: 1.6 });

// download: an email address first, then a link of one's own
const phone = /android|iphone|ipad|ipod|mobile/i.test(navigator.userAgent);
const form = document.querySelector('.ask'), field = form.querySelector('#email'), bad = form.querySelector('.wrong');
const round = form.querySelector('.round'), word = round.querySelector('.word'), says = JSON.parse(form.dataset.says);
if (phone) { root.classList.add('on-phone'); word.textContent = round.dataset.phone; }
form.noValidate = true; // our own words, in the language of the page
let link = '', busy = false;
const wrong = (why) => { bad.textContent = why ? says[why] || says.later : ''; field.setAttribute('aria-invalid', !!why); if (why) field.focus(); };
const fetchIt = () => {
  round.classList.remove('go'); void round.offsetWidth; round.classList.add('go');
  word.textContent = round.dataset.again;
  location.href = link;
};
document.querySelectorAll('a[data-get]').forEach((a) => a.addEventListener('click', () => { if (!phone && !link) setTimeout(() => field.focus({ preventScroll: true }), 60); })); // after the browser has gone to the chapter
field.addEventListener('input', () => { if (bad.textContent) wrong(''); });
form.addEventListener('submit', async (e) => {
  e.preventDefault();
  if (busy) return;
  if (link) { fetchIt(); return; }
  if (!field.value.trim() || !field.checkValidity()) { wrong('email'); return; }
  busy = true; wrong(''); form.classList.add('wait');
  let r, a = {};
  try { r = await fetch(form.action, { method: 'POST', headers: { accept: 'application/json' }, body: new URLSearchParams(new FormData(form)) }); a = await r.json(); } catch { /* no answer, or one that is not ours */ }
  busy = false; form.classList.remove('wait');
  if (!r || !r.ok || !a.url) { wrong(a.error || 'later'); return; }
  link = new URL(a.url, location.href).href;
  form.classList.add('done');
  form.querySelector('[data-link]').href = link;
  form.querySelector('[data-copy]').dataset.copy = link;
  form.querySelector(phone ? '.send' : '.got').hidden = false;
  if (phone) document.getElementById('download').scrollIntoView(); else fetchIt();
});
document.querySelectorAll('[data-copy]').forEach((b) => b.addEventListener('click', async () => {
  try { await navigator.clipboard.writeText(b.dataset.copy); const old = b.textContent; b.textContent = b.dataset.done; setTimeout(() => { b.textContent = old; }, 1800); } catch { getSelection().selectAllChildren(b.previousElementSibling); }
}));
const share = document.querySelector('[data-share]');
if (!navigator.share) share.remove(); else share.addEventListener('click', () => navigator.share({ title: document.title, url: link }).catch(() => {}));

// "Watch it work" goes to the point where the film begins
document.querySelectorAll('[data-see]').forEach((a) => a.addEventListener('click', (e) => { if (!LIVE) return; e.preventDefault(); scrollTo({ top: innerHeight * 1.56, behavior: 'smooth' }); }));

start();
wake();
