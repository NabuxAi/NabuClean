// Fills the dashboard. Whatever the programs have sent is only ever written as text, never as HTML.
const $ = (s) => document.querySelector(s);
const NS = 'http://www.w3.org/2000/svg';
const add = (e, kids) => { for (const k of kids.flat()) if (k != null) e.append(k); return e; };
const el = (tag, props = {}, ...kids) => { const e = document.createElement(tag); for (const [k, v] of Object.entries(props)) k in e && k !== 'style' ? (e[k] = v) : e.setAttribute(k, v); return add(e, kids); };
const sv = (tag, props = {}, ...kids) => { const e = document.createElementNS(NS, tag); for (const [k, v] of Object.entries(props)) e.setAttribute(k, v); return add(e, kids); };
const num = (n) => Math.round(n).toLocaleString('fa-IR');
const fa = (s) => String(s).replace(/\d/g, (d) => '۰۱۲۳۴۵۶۷۸۹'[d]);
const day = (d, long) => new Date(`${d}T12:00:00Z`).toLocaleDateString('fa-IR-u-ca-persian', long ? { weekday: 'long', day: 'numeric', month: 'long' } : { day: 'numeric', month: 'short' });
const iso = (s) => `\u2067${s}\u2069`; // keeps Persian words in order inside a drawing that runs from left to right
const word = (s) => el('bdi', { dir: /[آ-ی]/.test(s) ? 'rtl' : 'ltr', textContent: s });
const back = (d, n) => new Date(Date.parse(`${d}T12:00:00Z`) - n * 864e5).toISOString().slice(0, 10);

let data, range = 30, sort = ['last', -1], shown = 100, mails = 20;

/* ---- tip ---- */
const tip = $('#tip');
function say(value, label, x, y) {
  tip.replaceChildren(el('b', { textContent: value }), el('span', { textContent: label }));
  tip.hidden = false;
  const w = tip.offsetWidth, h = tip.offsetHeight;
  tip.style.left = `${Math.max(8, Math.min(innerWidth - w - 8, x - w / 2))}px`;
  tip.style.top = `${y - h - 14 < 8 ? y + 18 : y - h - 14}px`;
}
const hush = () => { tip.hidden = true; };

/* ---- charts over time ---- */
const steps = (max) => { const p = 10 ** Math.floor(Math.log10(Math.max(1, max))); const s = [1, 2, 5, 10].map((k) => (k * p) / 5).find((v) => v >= 1 && v * 4 >= max && Number.isInteger(v)) || Math.ceil(max / 4); return Array.from({ length: Math.max(1, Math.ceil(max / s)) + 1 }, (_, i) => i * s); };

function chart(title, days, values, bars) {
  const box = el('div', { className: 'plot' });
  const card = el('div', { className: 'card' }, el('h2', { textContent: title }), box,
    el('details', {}, el('summary', { textContent: 'دیدن به‌شکل جدول' }), el('div', {}, el('table', {}, el('tbody', {}, days.map((d, i) => el('tr', {}, el('th', { textContent: day(d, true) }), el('td', { textContent: num(values[i]) }))).reverse())))));
  let at = -1;
  const draw = () => {
    const W = box.clientWidth, H = 210, L = 38, R = 14, T = 16, B = 26;
    if (!W) return;
    const ticks = steps(Math.max(...values)), top = ticks.at(-1);
    const n = days.length, band = (W - L - R) / n;
    const x = (i) => (bars ? L + band * (i + 0.5) : L + ((W - L - R) * i) / Math.max(1, n - 1));
    const y = (v) => H - B - ((H - B - T) * v) / top;
    const g = sv('svg', { viewBox: `0 0 ${W} ${H}`, tabindex: 0, role: 'img', 'aria-label': `${title}، ${day(days[0])} تا ${day(days.at(-1))}، بیشترین ${num(Math.max(...values))}` });
    for (const t of ticks) g.append(sv('line', { x1: L, x2: W - R, y1: y(t), y2: y(t), stroke: t ? 'var(--line)' : 'var(--axis)' }), add(sv('text', { x: L - 8, y: y(t) + 4, 'text-anchor': 'end' }), [num(t)]));
    const every = Math.max(1, Math.ceil(n / Math.floor((W - L - R) / 74)));
    days.forEach((d, i) => { if ((n - 1 - i) % every === 0) g.append(add(sv('text', { x: x(i), y: H - 6, 'text-anchor': i === n - 1 && !bars ? 'end' : 'middle' }), [iso(day(d))])); });
    const marks = [];
    if (bars) values.forEach((v, i) => {
      const w = Math.min(24, Math.max(2, band - 2)), h = H - B - y(v), r = Math.min(4, w / 2, h);
      const m = sv('path', { fill: 'var(--mark)', d: v ? `M${x(i) - w / 2} ${H - B}v${-(h - r)}q0 ${-r} ${r} ${-r}h${w - 2 * r}q${r} 0 ${r} ${r}v${h - r}z` : '' });
      marks.push(m); g.append(m);
    });
    else {
      const line = values.map((v, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)} ${y(v).toFixed(1)}`).join('');
      g.append(sv('path', { d: `${line}L${x(n - 1)} ${H - B}L${x(0)} ${H - B}z`, fill: 'var(--wash)' }), sv('path', { d: line, fill: 'none', stroke: 'var(--mark)', 'stroke-width': 2, 'stroke-linejoin': 'round', 'stroke-linecap': 'round' }));
      g.append(sv('circle', { cx: x(n - 1), cy: y(values[n - 1]), r: 4, fill: 'var(--mark)', stroke: 'var(--surface)', 'stroke-width': 2 }));
    }
    const hair = sv('line', { y1: T, y2: H - B, stroke: 'var(--ink-2)', visibility: 'hidden' }), dot = sv('circle', { r: 5, fill: 'var(--mark)', stroke: 'var(--surface)', 'stroke-width': 2, visibility: 'hidden' });
    g.append(hair, dot);
    const show = (i) => {
      at = Math.max(0, Math.min(n - 1, i));
      marks.forEach((m, k) => m.setAttribute('opacity', k === at ? 1 : 0.55));
      if (!bars) { hair.setAttribute('x1', x(at)); hair.setAttribute('x2', x(at)); hair.setAttribute('visibility', 'visible'); dot.setAttribute('cx', x(at)); dot.setAttribute('cy', y(values[at])); dot.setAttribute('visibility', 'visible'); }
      const r = g.getBoundingClientRect();
      say(num(values[at]), day(days[at], true), r.left + x(at), r.top + y(values[at]));
    };
    const end = () => { marks.forEach((m) => m.setAttribute('opacity', 1)); hair.setAttribute('visibility', 'hidden'); dot.setAttribute('visibility', 'hidden'); hush(); };
    g.addEventListener('pointermove', (e) => { const p = e.clientX - g.getBoundingClientRect().left; show(bars ? Math.floor((p - L) / band) : Math.round(((p - L) / (W - L - R)) * (n - 1))); });
    g.addEventListener('pointerleave', end);
    g.addEventListener('focus', () => show(at < 0 ? n - 1 : at));
    g.addEventListener('blur', end);
    g.addEventListener('keydown', (e) => { const s = { ArrowLeft: -1, ArrowRight: 1 }[e.key]; if (s) { e.preventDefault(); show(at + s); } });
    box.replaceChildren(g);
  };
  new ResizeObserver(draw).observe(box);
  return card;
}

/* ---- kinds of computers ---- */
const maker = (s) => (/nvidia|geforce|quadro|rtx|gtx/i.test(s) ? 'NVIDIA' : /amd|radeon/i.test(s) ? 'AMD' : /intel|iris|uhd|arc/i.test(s) ? 'Intel' : s ? 'سازندهٔ دیگر' : 'نامعلوم');
const plain = (s) => s.replace(/\((R|TM|C)\)/gi, '').replace(/\b(CPU|Processor|Graphics|\d+-Core|with Radeon.*|@.*)\b.*$/i, (m) => (/^Graphics/i.test(m) ? m : '')).replace(/\s+/g, ' ').trim();
const MEM = [[4, 'تا ۴ گیگابایت'], [8, '۵ تا ۸ گیگابایت'], [16, '۹ تا ۱۶ گیگابایت'], [32, '۱۷ تا ۳۲ گیگابایت'], [64, '۳۳ تا ۶۴ گیگابایت'], [1e9, 'بیشتر از ۶۴ گیگابایت']];
const KIND = { nvme: 'NVMe', ssd: 'SSD', hdd: 'هارد', usb: 'USB', '': 'نامعلوم' };
const place = new Intl.DisplayNames(['fa'], { type: 'region' });
const region = (r) => { try { return r ? place.of(r) : 'نامعلوم'; } catch { return r; } };

function kinds(rows) {
  const card = (title, pick, order) => {
    const n = new Map();
    for (const r of rows) for (const k of new Set([pick(r)].flat())) n.set(k, (n.get(k) || 0) + 1);
    let list = [...n].sort(order ? (a, b) => order.indexOf(a[0]) - order.indexOf(b[0]) : (a, b) => b[1] - a[1]);
    if (!order && list.length > 7) list = [...list.slice(0, 6), [`${num(list.length - 6)} مورد دیگر`, list.slice(6).reduce((s, x) => s + x[1], 0)]];
    const most = Math.max(1, ...list.map((x) => x[1]));
    return el('div', { className: 'card' }, el('h2', { textContent: title }), list.length ? el('ul', { className: 'bars' }, list.map(([k, v]) => {
      const li = el('li', { tabIndex: 0 }, el('span', {}, word(k)), el('b', { textContent: num(v) }), el('i', { style: `--w:${(100 * v) / most}%` }));
      const on = () => { const r = li.getBoundingClientRect(); say(`${num((100 * v) / rows.length)}٪`, `${k}: ${num(v)} از ${num(rows.length)} سیستم`, r.left + r.width / 2, r.top); };
      li.addEventListener('pointerenter', on); li.addEventListener('focus', on); li.addEventListener('pointerleave', hush); li.addEventListener('blur', hush);
      return li;
    })) : el('p', { className: 'none', textContent: 'هنوز چیزی نرسیده است.' }));
  };
  return [
    card('ویندوز', (r) => r.windows || 'نامعلوم'), card('نسخهٔ نابوکلین', (r) => (r.version ? fa(r.version) : 'نامعلوم')),
    card('رم', (r) => (r.memory ? MEM.find((m) => r.memory <= m[0])[1] : 'نامعلوم'), [...MEM.map((m) => m[1]), 'نامعلوم']),
    card('پردازنده', (r) => plain(r.cpu) || 'نامعلوم'), card('سازندهٔ کارت گرافیک', (r) => (r.graphics?.length ? r.graphics.map(maker) : 'نامعلوم')), card('نوع درایو', (r) => (r.drives?.length ? r.drives.map((d) => KIND[d.kind] || KIND['']) : 'نامعلوم')),
    card('کشور تنظیم‌شده در ویندوز', (r) => region(r.region)), card('زبان برنامه', (r) => (r.lang === 'fa' ? 'فارسی' : 'انگلیسی')), card('صفحه‌نمایش', (r) => (r.screen ? fa(r.screen.replace('x', ' × ')) : 'نامعلوم')),
  ];
}

/* ---- table ---- */
const COLS = [
  ['last', 'آخرین بار', (r) => [day(r.last), `${num(r.days)} روز استفاده`]],
  ['first', 'نصب', (r) => [day(r.first), region(r.region)]],
  ['windows', 'ویندوز', (r) => [r.windows || '—', r.build && fa(r.build)]],
  ['cpu', 'پردازنده', (r) => [plain(r.cpu) || '—', r.cores ? `${num(r.cores)} هسته، ${num(r.threads)} رشته` : ''], 1],
  ['memory', 'رم', (r) => [r.memory ? `${num(r.memory)} گیگابایت` : '—', r.laptop ? 'لپ‌تاپ' : 'رومیزی']],
  ['graphics', 'گرافیک', (r) => [(r.graphics || []).map(plain).join('، ') || '—'], 1],
  ['drives', 'درایوها', (r) => [(r.drives || []).map((d) => `${KIND[d.kind] || KIND['']}\u200f ${d.size >= 1000 ? `${(d.size / 1000).toLocaleString('fa-IR', { maximumFractionDigits: 1 })} ترابایت` : `${num(d.size)} گیگابایت`}`).join('، ') || '—'], 1],
  ['screen', 'صفحه', (r) => [r.screen ? fa(r.screen.replace('x', ' × ')) : '—', r.scale ? `${num(r.scale)}٪` : '']],
  ['version', 'نسخه', (r) => [r.version ? fa(r.version) : '—', r.lang === 'fa' ? 'فارسی' : 'انگلیسی']],
];
const flat = (v) => (Array.isArray(v) ? v.reduce((s, x) => s + (x.size || 0), 0) || v.map((x) => x.name || x).join() : v ?? '');
function table() {
  const q = $('#find').value.trim().toLowerCase().replace(/[۰-۹]/g, (d) => '۰۱۲۳۴۵۶۷۸۹'.indexOf(d));
  const rows = data.rows.filter((r) => !q || q.split(/\s+/).every((w) => JSON.stringify(r).toLowerCase().includes(w)));
  rows.sort((a, b) => { const x = flat(a[sort[0]]), y = flat(b[sort[0]]); return (typeof x === 'number' && typeof y === 'number' ? x - y : String(x).localeCompare(String(y), 'en', { numeric: true })) * sort[1] || (a.last < b.last ? 1 : -1); });
  $('#head').replaceChildren(el('tr', {}, COLS.map(([k, name]) => {
    const b = el('button', { type: 'button', textContent: name + (sort[0] === k ? (sort[1] > 0 ? ' ↑' : ' ↓') : '') });
    b.addEventListener('click', () => { sort = [k, sort[0] === k ? -sort[1] : k === 'last' || k === 'first' || k === 'memory' || k === 'drives' ? -1 : 1]; table(); });
    const th = el('th', { scope: 'col' }, b);
    if (sort[0] === k) th.setAttribute('aria-sort', sort[1] > 0 ? 'ascending' : 'descending');
    return th;
  })));
  $('#rows').replaceChildren(...(rows.length ? rows.slice(0, shown).map((r) => el('tr', {}, COLS.map(([, , f, free]) => { const [a, b] = f(r); return el('td', { className: free ? 'free' : '' }, word(a), b ? el('small', { textContent: b }) : null); }))) : [el('tr', {}, el('td', { colSpan: COLS.length, textContent: q ? 'چیزی پیدا نشد.' : 'هنوز هیچ برنامه‌ای مشخصاتی نفرستاده است.' }))]));
  $('#more').hidden = rows.length <= shown;
  return rows;
}
function csv() {
  const rows = table(), keys = ['id', 'first', 'last', 'days', 'version', 'windows', 'build', 'cpu', 'cores', 'threads', 'memory', 'graphics', 'drives', 'screen', 'scale', 'laptop', 'lang', 'region'];
  // a cell that begins like a formula would be run by Excel
  const cell = (v) => { let s = Array.isArray(v) ? v.map((x) => (x.size ? `${x.kind} ${x.size}GB` : x)).join(' + ') : String(v ?? ''); if (/^[=+\-@\t\r]/.test(s)) s = `'${s}`; return `"${s.replace(/"/g, '""')}"`; };
  const a = el('a', { href: URL.createObjectURL(new Blob(['\ufeff', [keys.join(','), ...rows.map((r) => keys.map((k) => cell(r[k])).join(','))].join('\r\n')], { type: 'text/csv' })), download: `nabuclean-${data.today}.csv` });
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 1e4);
}

/* ---- email addresses ---- */
function letters() {
  const l = data.emails || [];
  $('#mailsum').textContent = `${num(data.readers)} نفر، ${num(data.news)} نفر خبر می‌خواهند`;
  $('#mailrows').replaceChildren(...(l.length ? l.slice(0, mails).map((r) => el('tr', {}, el('td', {}, word(r.email)), ...[day(r.first), day(r.last), r.news ? 'بله' : 'نه', r.lang === 'fa' ? 'فارسی' : 'انگلیسی'].map((s) => el('td', { textContent: s })))) : [el('tr', {}, el('td', { colSpan: 5, textContent: 'هنوز کسی ایمیل نداده است.' }))]));
  $('#mailmore').hidden = l.length <= mails;
}

/* ---- all of it ---- */
function draw() {
  const days = Array.from({ length: range }, (_, i) => back(data.today, range - 1 - i)), before = days.map((d) => back(d, range));
  const down = (d) => Object.values(data.downloads[d] || {}).reduce((a, b) => a + b, 0), fresh = (d) => data.new[d] || 0;
  const sum = (l, f) => l.reduce((a, d) => a + f(d), 0);
  const change = (f) => { const a = sum(days, f), b = sum(before, f); return b ? `${a >= b ? '↑' : '↓'} ${num(Math.abs(a - b))} نسبت به ${num(range)} روز قبل‌تر` : `در ${num(range)} روز گذشته`; };
  const week = back(data.today, 6);
  $('#version').textContent = data.version ? `نسخهٔ منتشرشده: ${fa(data.version)}` : 'هنوز نسخه‌ای منتشر نشده است';
  $('#range').replaceChildren(...[7, 30, 90].map((n) => { const b = el('button', { type: 'button', textContent: `${num(n)} روز` }); b.setAttribute('aria-pressed', n === range); b.addEventListener('click', () => { range = n; draw(); }); return b; }));
  $('#tiles').replaceChildren(...[
    ['دانلود', sum(days, down), change(down)], ['نصب تازه', sum(days, fresh), change(fresh)],
    ['فعال در ۷ روز گذشته', data.rows.filter((r) => r.last >= week).length, `امروز: ${num(data.active[data.today] || 0)}`], ['همهٔ نصب‌ها', data.total, 'فقط آن‌هایی که اجازه داده‌اند'],
  ].map(([a, b, c]) => el('div', { className: 'tile' }, el('p', { textContent: a }), el('b', { textContent: num(b) }), el('small', { textContent: c }))));
  $('#time').replaceChildren(chart('سیستم‌های فعال در هر روز', days, days.map((d) => data.active[d] || 0)), chart('دانلود در هر روز', days, days.map(down), true));
  const seen = data.rows.filter((r) => r.last >= days[0]);
  $('#kinds').replaceChildren(...kinds(seen));
  letters();
  table();
}
async function open() {
  $('#main').classList.add('wait');
  const r = await fetch('/admin/data');
  $('#main').classList.remove('wait');
  const ok = r.ok;
  if (ok) data = await r.json();
  $('#door').hidden = ok; $('#main').hidden = !ok;
  if (ok) draw(); else $('#key').focus();
}
$('#door').addEventListener('submit', async (e) => {
  e.preventDefault();
  $('#bad').textContent = '';
  const r = await fetch('/admin/login', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ key: $('#key').value }) });
  if (r.ok) { $('#key').value = ''; open(); } else $('#bad').textContent = r.status === 429 ? 'تلاش‌ها زیاد شد. یک ساعت دیگر دوباره امتحان کنید.' : 'این کلید درست نیست.';
});
$('#out').addEventListener('click', async () => { await fetch('/admin/logout', { method: 'POST' }); open(); });
$('#find').addEventListener('input', () => { shown = 100; table(); });
$('#more').addEventListener('click', () => { shown += 400; table(); });
$('#csv').addEventListener('click', csv);
$('#mailmore').addEventListener('click', () => { mails += 200; letters(); });
open();
