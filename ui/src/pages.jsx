// The pages of the single modules: intro, scan, result cards, work, end panel.
import { useEffect, useRef, useState } from 'preact/hooks';
import { Art } from './art.jsx';
import { Glass } from './glass.jsx';
import { Glyph, Line, kindOf } from './icons.jsx';
import { Jobs, Tick } from './smart.jsx';
import { S, act, scan, set, bump, fail } from './flows.js';
import { call } from './api.js';
import { itemGlyph, itemName } from './names.js';
import { ago, date, dateTime, num, size, useT } from './i18n.js';
import { MAC, MODULE } from './modules.js';
import { Board, explain } from './windows.jsx';

const base = (p) => p.split(/[\\/]/).filter(Boolean).pop() || p;
const dir = (p) => { const i = Math.max(p.lastIndexOf('\\'), p.lastIndexOf('/')); return i > 0 ? p.slice(0, i) : p; };

export function Intro({ id, out }) {
  const t = useT();
  const m = t[id];
  const box = useRef(null);
  // the object looks a little after the pointer
  useEffect(() => {
    const f = (e) => {
      const el = box.current;
      if (!el) return;
      const r = el.getBoundingClientRect();
      const x = Math.max(-1, Math.min(1, (e.clientX - r.left - r.width / 2) / (window.innerWidth / 2)));
      const y = Math.max(-1, Math.min(1, (e.clientY - r.top - r.height / 2) / (window.innerHeight / 2)));
      el.style.setProperty('--tx', x.toFixed(3));
      el.style.setProperty('--ty', y.toFixed(3));
    };
    window.addEventListener('pointermove', f, { passive: true });
    return () => window.removeEventListener('pointermove', f);
  }, []);
  return (
    <div class={`intro ${out ? 'out' : ''}`} key={id}>
      <div class="hero" ref={box}><i class="hero-halo" /><Art name={id} play /></div>
      <div class="intro-text">
        <h1>{m.name}</h1>
        <p>{m.desc}</p>
        <ul>{m.f.map(([g, l]) => <li key={l}><span class="feat"><Glyph name={g} tone="pale" size={18} /></span>{l}</li>)}</ul>
      </div>
      <span class="by">{t.by}</span>
    </div>
  );
}

export function Scanning({ id, st, acting, texts }) {
  const t = useT();
  const m = texts || t[id];
  if (acting && st.run && st.run.items && st.run.items.length) {
    return (
      <div class="working rise">
        <Glass class="panel-big acting" radius={26} bezel={20} thick={26} blur={8}>
          <span class="panel-glow" />
          <h2>{m.act}</h2>
          <Jobs items={st.run.items} id={id} room={6} />
        </Glass>
        <div class="panel-art right"><Art name={id} play /></div>
      </div>
    );
  }
  return (
    <div class="scanning rise">
      <h2>{acting ? m.act : m.look}</h2>
      <div class="scan-art"><i class="wave" /><i class="wave w2" /><i class="wave w3" /><Art name={id} play /></div>
      <p dir="ltr">{st.path}</p>
    </div>
  );
}

export function Done({ id, st, close, log, more }) {
  const t = useT();
  const m = t[id];
  const r = st.run || {};
  const own = id === 'windows' && !r.bytes;   // something was done, but no space came of it
  const amount = id === 'performance' || id === 'apps' ? num((r.items || []).length) : id === 'protection' ? (r.threats ? num(r.threats) : t.checks.threats[1]) : size(r.bytes);
  const row = own ? m.finCount(num((r.items || []).length)) : m.finRow(amount);
  // nothing worked: only say so, without a line that sounds like a success
  const empty = !!(r.failed && r.failed.length) && (id === 'protection' ? !r.threats : id === 'performance' || id === 'apps' || own ? !(r.items || []).length : !r.bytes);
  const reason = r.why && explain(Object.values(r.why)[0], t);
  return (
    <div class="finish">
      <Glass class="panel-big" radius={26} bezel={20} thick={26} blur={8}>
        <span class="panel-glow" />
        <div class="fin-text">
          <h2>{r.failed && r.failed.length ? t.smart.partly : m.fin}</h2>
          {!empty && <div class="fin-row"><Glyph name={{ cleanup: 'trash', protection: 'shieldok', performance: 'bolt', apps: 'update', clutter: 'trash', lens: 'trash', cloud: 'cloud', windows: own ? 'tune' : 'layers' }[id]} tone={id} size={46} /><div><b>{row[0]}</b><span>{row[1]}</span></div></div>}
          {(r.skipped > 0 || (r.failed && r.failed.length > 0)) && <p class="fin-note">{[r.skipped > 0 && t.skipped(num(r.skipped)), r.failed && r.failed.length > 0 && t.errors(num(r.failed.length))].filter(Boolean).join(' · ')}</p>}
          {reason && <p class="fin-note why">{reason}</p>}
        </div>
        <div class="fin-foot"><button class="link nodrag" onClick={log}>{t.viewLog}</button><span class="grow" />{more && <button class="btn soft nodrag" onClick={more}>{t.review}</button>}<button class="btn white nodrag" onClick={close}>{t.done}</button></div>
      </Glass>
      <div class="panel-art"><Art name={id} play /></div>
    </div>
  );
}

// ---- result cards ------------------------------------------------------------------------------------
function Card({ c, id, i }) {
  return (
    <section class={`card lit ${c.shape}`} style={{ animationDelay: `${60 + i * 55}ms`, gridArea: c.area }}>
      <div class="card-head">
        <div class="grow"><h3>{c.title}</h3>{c.desc && <p>{c.desc}</p>}</div>
        {!c.trio && <div class="card-pics">{c.icons && c.icons.length ? c.icons.map((x) => <img key={x} src={x} alt="" />) : <Glyph name={c.glyph} tone={id} size={40} />}</div>}
      </div>
      {c.trio && <div class="trio"><Glyph name={c.trio[1]} tone={id} size={40} /><Glyph name={c.trio[0]} tone={id} size={80} /><Glyph name={c.trio[2]} tone={id} size={40} /></div>}
      <div class="card-foot">
        {c.note && <span class={`card-note ${c.bad ? 'bad' : ''}`}>{c.note}</span>}
        <span class="grow" />
        {c.review && <button class="btn soft small nodrag" onClick={c.review}>{c.reviewLabel}</button>}
        {c.go && <button class="btn white small nodrag" onClick={c.go}>{c.goLabel}</button>}
      </div>
    </section>
  );
}

const sum = (l, f) => l.reduce((s, x) => s + (f(x) || 0), 0);
export function smartArgs(id) { return id; }

// Everything a module shows after its scan: the headline, the cards and the groups of its manager.
export function describe(id, r, t, ui) {
  const c = t.cards, f = t.foundT;
  const D = { cleanup: () => {
    const g = Object.fromEntries(r.groups.map((x) => [x.id, x]));
    const of = (k) => (g[k] ? g[k].items : []);
    const cleanIds = (list) => { const l = list.filter((i) => !i.locked); return () => ui.clean(l); };
    const mk = (k, shape, trio) => {
      const list = of(k), all = sum(list, (i) => i.bytes);
      const pick = k === 'bins' || k === 'dev' ? list : list.filter((i) => i.selected);
      const b = sum(pick, (i) => i.bytes);
      return all > 0 && { key: k, shape, trio, title: f.junk(size(k === 'system' ? b || all : all), c[k][0]), desc: shape !== 'half' && c[k][1], about: c[k][1], glyph: { browser: 'globe', apps: 'app', bins: 'trash', dev: 'code' }[k], review: () => ui.open(k), reviewLabel: t.review, go: pick.some((i) => !i.locked) && k !== 'dev' ? cleanIds(pick) : null, goLabel: t.clean };
    };
    return {
      head: t.cleanup.head(size(r.bytes)), all: () => ui.open('system'), allLabel: t.cleanup.all,
      cards: [mk('system', 'tall', ['temp', 'clock', 'logs']), mk('bins', 'half'), mk('browser', 'half'), mk('apps', 'half'), mk('dev', 'half')],
      act: { label: t.clean, run: (l, b) => ui.clean(l.map((x) => x.raw), b) },
      groups: r.groups.filter((x) => x.items.length).map((x) => ({ id: x.id, title: c[x.id][0], desc: c[x.id][1], glyph: { system: 'temp', browser: 'globe', apps: 'app', dev: 'code', bins: 'trash' }[x.id], rows: x.items.map((i) => ({ id: i.id, raw: i, name: itemName(i, t), glyph: itemGlyph(i, x.id), icon: i.icon, bytes: i.bytes, selected: i.selected, locked: i.locked, lock: i.admin && i.locked, sub: [t.lensOnline && t.scanned(num(i.count)), i.note && t.note[i.note]].filter(Boolean).join(' · '), path: i.path })) })),
    };
  }, protection: () => {
    const bad = r.checks.filter((k) => k.state !== 'ok' && k.state !== 'unknown');
    const sick = r.disks.filter((d) => d.state !== 'ok');
    const val = (k) => (k.id === 'signatures' || k.id === 'updates' ? ago(k.value) : k.id === 'space' ? k.text : '');
    return {
      head: t.protection.head(num(r.warnings)), all: () => ui.open('guards'), allLabel: t.protection.all,
      cards: [
        { key: 'guards', shape: 'tall', trio: ['shieldok', 'wall', 'user'], title: `${num(r.checks.length)} ${c.guards[0]}`, desc: c.guards[1], review: () => ui.open('guards'), reviewLabel: t.review, note: bad.length ? t.protection.found(num(bad.length))[0] : '', bad: true },
        { key: 'health', shape: 'wide', glyph: 'heart', title: c.health[0], desc: sick.length ? `${sick.map((d) => `${d.name} (${d.letters.join(' ')})`).join(t.dir === 'rtl' ? '، ' : ', ')}: ${t.proto.bad(num(sum(sick, (d) => d.errors)))}` : c.health[1], review: () => ui.open('health'), reviewLabel: t.review },
        !MAC && { key: 'threats', shape: 'half', glyph: 'bug', title: r.threats.length ? f.count(num(r.threats.length), c.threats[0]) : f.none(c.threats[0]), note: t.proto.last(ago(r.lastQuick)), go: () => ui.run(['quick'], [{ id: 'quick', name: t.proto.quick, glyph: 'bug' }]), goLabel: t.proto.quick },
        r.recent.count > 0 && { key: 'recent', shape: 'half', glyph: 'doc', title: f.count(num(r.recent.count), c.recent[0]), go: () => ui.ask({ title: t.confirmDelete(t.items(num(r.recent.count)), c.recent[0]), text: c.recent[1], yes: t.remove }, () => ui.run(['recent'], [{ id: 'recent', name: c.recent[0], glyph: 'doc' }])), goLabel: t.remove },
      ],
      groups: [
        { id: 'guards', title: c.guards[0], desc: c.guards[1], glyph: 'shieldok', pick: false, fixed: true, right: num(r.checks.length), rows: r.checks.map((k) => { const w = t.checks[k.id]; return { id: k.id, name: w[0] + (k.text && k.id === 'space' ? ` ${k.text}` : ''), sub: k.state === 'ok' ? w[1] : k.state === 'unknown' ? '—' : w[2], glyph: itemGlyph(k), state: k.state === 'unknown' ? null : k.state, right: val(k) || ' ', button: k.uri ? { label: t.open, run: () => call('OpenSettings', { uri: k.uri }).catch(fail) } : null }; }) },
        { id: 'health', title: c.health[0], desc: c.health[1], glyph: 'heart', pick: false, fixed: true, right: num(r.disks.length), rows: r.disks.map((d, i) => ({ id: `disk${i}`, name: `${d.name}`, sub: d.state === 'ok' ? `${t.checks.disk[1]} · ${d.letters.join(' ')}` : `${d.letters.join(' ')} · ${t.proto.bad(num(d.errors))}`, glyph: 'disk', state: d.state, right: `${d.kind} ${size(d.size)}` })) },
        MAC ? null : { id: 'threats', title: c.threats[0], desc: c.threats[1], glyph: 'bug', pick: false, fixed: true, right: num(r.threats.length), rows: r.threats.map((x, i) => ({ id: `t${i}`, name: x.name, sub: x.path, subLtr: true, glyph: 'bug', state: x.active ? 'bad' : 'ok', right: ago(x.time) })) },
      ].filter(Boolean),
    };
  }, performance: () => {
    const rec = r.tasks.filter((k) => k.recommended);
    const can = rec.filter((k) => !k.locked);
    const mem = (p) => ({ id: `p:${p.id}`, name: p.name, glyph: 'chip', icon: p.icon, sub: t.items(num(p.count)), bytes: p.bytes, path: p.path, button: p.system ? null : { label: t.quit, run: () => ui.ask({ title: t.quitAsk(p.name), text: t.quitText, yes: t.quit }, async () => { try { await call('Quit', { id: p.id }); r.processes = r.processes.filter((x) => x !== p); bump(); } catch (e) { fail(e); } }) } });
    const flip = (s) => async () => { try { const n = await call('Startup', { id: s.id, enabled: !s.enabled }); s.enabled = n ? n.enabled : !s.enabled; bump(); } catch (e) { fail(e); } };
    return {
      head: t.performance.head(), all: () => ui.open('tasks'), allLabel: t.performance.all,
      cards: [
        { key: 'tasks', shape: 'tall', trio: ['dns', 'disk', 'images'], title: MAC && !rec.length ? c.tasks[0] : f.recommended(num(rec.length)), desc: c.tasks[1], review: () => ui.open('tasks'), reviewLabel: t.review, go: can.length ? () => ui.run(can.map((k) => k.id), can.map((k) => ({ id: k.id, name: t.tasks[k.id][0], glyph: itemGlyph(k, 'tasks') }))) : null, goLabel: t.run },
        { key: 'startup', shape: 'wide', glyph: 'rocket', icons: r.startup.filter((s) => s.icon && s.enabled).slice(0, 3).map((s) => s.icon), title: f.startup(num(r.startup.filter((s) => s.enabled).length)), desc: c.startup[1], review: () => ui.open('startup'), reviewLabel: t.review },
        { key: 'processes', shape: 'wide', glyph: 'chip', icons: r.processes.filter((s) => s.icon).slice(0, 3).map((s) => s.icon), title: f.count(num(r.processes.length), c.processes[0]), desc: c.processes[1], review: () => ui.open('processes'), reviewLabel: t.review },
      ],
      act: { label: t.run, run: (l) => ui.run(l.map((x) => x.id), l.map((x) => ({ id: x.id, name: x.name, glyph: x.glyph }))) },
      groups: [
        { id: 'tasks', title: c.tasks[0], desc: c.tasks[1], glyph: 'bolt', fixed: true, right: num(r.tasks.length), rows: r.tasks.map((k) => ({ id: k.id, name: t.tasks[k.id][0], sub: t.tasks[k.id][1], glyph: itemGlyph(k, 'tasks'), selected: k.recommended, locked: k.locked, lock: k.locked, right: k.last ? ago(k.last) : ' ' })) },
        { id: 'startup', title: c.startup[0], desc: c.startup[1], glyph: 'rocket', pick: false, right: num(r.startup.length), fixed: true, rows: r.startup.map((s) => ({ id: s.id, name: s.name, sub: s.publisher || s.command, subLtr: true, glyph: 'rocket', icon: s.icon, toggle: s.enabled, flip: flip(s), path: s.path, lock: s.locked, locked: false, right: s.missing ? '—' : ' ' })) },
        { id: 'processes', title: c.processes[0], desc: c.processes[1], glyph: 'chip', pick: false, rows: r.processes.map(mem) },
      ],
    };
  }, apps: () => {
    const upd = r.updates;
    const app = (a) => ({ id: a.id, name: a.name, sub: [a.publisher, a.version].filter(Boolean).join(' · '), glyph: 'app', icon: a.icon, bytes: a.bytes, time: a.installed, right: a.installed ? date(a.installed) : ' ', path: a.path, button: { label: t.uninstall, run: () => ui.ask({ title: t.uninstallAsk(a.name), text: t.uninstallText, yes: t.uninstall }, async () => { try { await call('Uninstall', { id: a.id }); if (MAC) { r.apps = r.apps.filter((x) => x.id !== a.id); bump(); } } catch (e) { fail(e); } }) } });
    const list = upd.map((u) => ({ id: u.id, name: u.name, glyph: 'app', value: u.available }));
    return {
      head: r.unknown && !upd.length ? t.apps.unknownHead(num(r.apps.length)) : t.apps.head(num(upd.length), num(r.apps.length)), all: () => ui.open('uninstall'), allLabel: t.apps.all,
      cards: [
        { key: 'updates', shape: 'tall', trio: ['update', 'app', 'store'], title: upd.length ? f.count(num(upd.length), c.updates[0]) : r.unknown ? t.apps.unknownCard[0] : f.none(c.updates[0]), desc: r.unknown && !upd.length ? t.apps.unknownCard[1] : c.updates[1], review: upd.length ? () => ui.open('updates') : null, reviewLabel: t.review, go: upd.length ? () => ui.run(upd.map((u) => u.id), list) : null, goLabel: t.update },
        { key: 'uninstall', shape: 'wide', glyph: 'app', icons: r.apps.filter((a) => a.icon).slice(0, 3).map((a) => a.icon), title: c.uninstall[0], desc: c.uninstall[1], review: () => ui.open('uninstall'), reviewLabel: t.review },
        { key: 'big', shape: 'wide', glyph: 'disk', icons: [...r.apps].sort((a, b) => b.bytes - a.bytes).filter((a) => a.icon).slice(0, 3).map((a) => a.icon), title: c.big[0], desc: [...r.apps].sort((a, b) => b.bytes - a.bytes).slice(0, 3).map((a) => `${a.name} (${size(a.bytes)})`).join(t.dir === 'rtl' ? '، ' : ', '), review: () => ui.open('uninstall'), reviewLabel: t.review },
      ],
      act: { label: t.update, run: (l) => ui.run(l.map((x) => x.id), l.map((x) => ({ id: x.id, name: x.name, glyph: 'app' }))) },
      groups: [
        { id: 'updates', title: c.updates[0], desc: c.updates[1], glyph: 'update', right: num(upd.length), rows: upd.map((u) => ({ id: u.id, name: u.name, sub: `${u.current} → ${u.available}`, subLtr: true, glyph: 'app', icon: u.icon, selected: true, right: ' ' })) },
        { id: 'uninstall', title: c.uninstall[0], desc: c.uninstall[1], glyph: 'app', pick: false, dated: true, rows: r.apps.map(app) },
      ],
    };
  }, clutter: () => {
    const file = (x) => ({ id: x.path, name: base(x.path), sub: dir(x.path), subLtr: true, glyph: kindOf(x.path), bytes: x.bytes, time: x.mtime, path: x.path });
    const dups = r.dups.flatMap((d) => [{ id: `h${d.id}`, head: true, name: base(d.files[0].path), glyph: kindOf(d.files[0].path), right: `${num(d.files.length)} × ${size(d.size)}` }, ...d.files.map((x, i) => ({ ...file({ ...x, bytes: d.size }), set: d.files, indent: true, right: i ? ago(x.mtime) : t.keep }))]);
    const left = (row, s) => row.set.filter((x) => !s.has(x.path)).length > 1;       // one copy must stay
    const twins = (r.folders || []).flatMap((d) => [{ id: `h${d.id}`, head: true, name: base(d.folders[0].path), glyph: 'folder', right: `${num(d.folders.length)} × ${size(d.bytes)}` }, ...d.folders.map((x, i) => ({ id: x.path, name: base(x.path), sub: dir(x.path), subLtr: true, glyph: 'folder', bytes: d.bytes, path: x.path, set: d.folders, indent: true, right: i ? t.scanned(num(d.files)) : t.keep }))]);
    const alike = (r.alike || []).flatMap((a) => [{ id: `${a.a}|${a.b}`, head: true, name: `${base(a.a)} + ${base(a.b)}`, glyph: 'dup', right: t.shared(num(a.same), size(a.bytes)), button: { label: t.mergeThem, run: () => ui.merge([a.a, a.b]) } }, ...[a.a, a.b].map((p, i) => ({ id: `${a.a}|${a.b}|${i}`, name: base(p), sub: dir(p), subLtr: true, glyph: 'folder', path: p, indent: true, right: t.scanned(num(a.files[i])) }))]);
    const pairs = (r.alike || []).length;
    const tb = sum(r.folders || [], (d) => d.bytes * (d.folders.length - 1));
    const act_ = (l, b) => ui.trash('clutter', l, b);
    const db = sum(r.dups, (d) => d.size * (d.files.length - 1));
    return {
      head: t.clutter.head(size(r.bytes)), all: () => ui.open('dups'), allLabel: t.clutter.all,
      cards: [
        { key: 'dups', shape: 'tall', trio: ['dup', 'photo', 'doc'], title: r.dupCount ? f.count(num(r.dupCount), c.dups[0]) : f.none(c.dups[0]), desc: c.dups[1], note: db ? size(db) : '', review: r.dupCount ? () => ui.open('dups') : null, reviewLabel: t.review },
        twins.length > 0 && { key: 'twins', shape: 'half', glyph: 'folder', title: f.count(num(sum(r.folders, (d) => d.folders.length - 1)), c.twins[0]), note: size(tb), desc: c.twins[1], review: () => ui.open('twins'), reviewLabel: t.review },
        alike.length > 0 && { key: 'alike', shape: 'half', glyph: 'dup', title: f.count(num(pairs * 2), c.alike[0]), desc: c.alike[1], review: () => ui.open('alike'), reviewLabel: t.review },
        { key: 'large', shape: twins.length + alike.length ? 'half' : 'wide', glyph: 'archive', title: r.large.length ? f.junk(size(sum(r.large, (x) => x.bytes)), c.large[0]) : f.none(c.large[0]), desc: c.large[1], review: r.large.length ? () => ui.open('large') : null, reviewLabel: t.review },
        { key: 'downloads', shape: twins.length + alike.length ? 'half' : 'wide', glyph: 'folder', title: r.downloads.length ? f.junk(size(sum(r.downloads, (x) => x.bytes)), c.downloads[0]) : f.none(c.downloads[0]), desc: c.downloads[1], review: r.downloads.length ? () => ui.open('downloads') : null, reviewLabel: t.review },
      ],
      act: { label: t.toBin, run: act_ },
      groups: [
        { id: 'dups', title: c.dups[0], desc: t.keepOne, glyph: 'dup', fixed: true, bytes: db, guard: left, rows: dups },
        ...(twins.length ? [{ id: 'twins', title: c.twins[0], desc: c.twins[1], glyph: 'folder', fixed: true, bytes: tb, guard: left, rows: twins }] : []),
        ...(alike.length ? [{ id: 'alike', title: c.alike[0], desc: c.alike[1], glyph: 'dup', pick: false, fixed: true, right: num(pairs), rows: alike }] : []),
        { id: 'large', title: c.large[0], desc: c.large[1], glyph: 'archive', dated: true, rows: r.large.map(file) },
        { id: 'downloads', title: c.downloads[0], desc: c.downloads[1], glyph: 'folder', dated: true, rows: r.downloads.map(file) },
      ],
    };
  }, cloud: () => ({
    head: t.cloud.head(size(r.bytes), num(r.accounts.length)), all: r.accounts.length ? () => ui.open(r.accounts[0].id) : null, allLabel: t.cloud.all,
    cards: r.accounts.slice(0, 3).map((a, i) => ({ key: a.id, shape: i ? 'wide' : 'tall', trio: i ? null : ['cloud', 'folder', 'photo'], glyph: 'cloud', title: `${a.name}: ${size(a.local)}`, desc: a.path, review: () => ui.open(a.id), reviewLabel: t.review })),
    act: { label: t.cloud.f[1][1], run: (l, b) => ui.online(l, b) },
    groups: r.accounts.map((a) => ({ id: a.id, title: a.name, desc: a.path, glyph: 'cloud', bytes: a.local, dated: true, rows: a.files.map((x) => ({ id: x.path, name: base(x.path), sub: dir(x.path), subLtr: true, glyph: kindOf(x.path), bytes: x.bytes, time: x.mtime, path: x.path })) })),
  }) };
  return arrange(D[id]());
}

// arrange gives the cards their places.
export function arrange(d) {
  d.cards = d.cards.filter(Boolean);
  // one tall card at the start, the others in a 2x2 raster
  const rest = d.cards.filter((x) => x.shape !== 'tall');
  if (rest.length !== d.cards.length) d.cards.find((x) => x.shape === 'tall').area = '1/1/3/2';
  const from = rest.length === d.cards.length ? 1 : 2;
  let cell = 0;
  rest.forEach((x, i) => {
    if (x.shape === 'half' && cell % 2 === 0 && (i === rest.length - 1 || rest[i + 1].shape !== 'half')) { x.shape = 'wide'; x.desc = x.desc || x.about; }
    const row = 1 + Math.floor(cell / 2), col = cell % 2;
    x.area = x.shape === 'wide' ? `${row}/${from}/${row + 1}/4` : `${row}/${from + col}/${row + 1}/${from + col + 1}`;
    if (from === 1) x.area = `${row}/${x.shape === 'wide' ? 1 : col * 2 + 1}/${row + 1}/4`;
    cell += x.shape === 'wide' ? 2 : 1;
  });
  return d;
}

export function Results({ id, d, big }) {
  const t = useT();
  if (!d.cards.length && !d.board) {
    return (
      <div class="results nothing">
        <div class="scan-art"><i class="wave" /><i class="wave w2" /><Art name={id} play /></div>
        <h2>{d.head}</h2>
        <p>{t[id].desc}</p>
      </div>
    );
  }
  return (
    <div class={`results ${big ? 'over-big' : ''} ${d.board ? 'on-board' : ''}`}>
      <div class="res-head"><h2>{d.head}</h2>{d.all && <Glass as="button" class="btn nodrag" radius={10} bezel={7} thick={9} onClick={d.all}>{d.allLabel}</Glass>}</div>
      {d.board ? <Board d={d} t={t} /> : <div class={`cards n${d.cards.length}`}>{d.cards.map((c, i) => <Card key={c.key} c={c} id={id} i={i} />)}</div>}
    </div>
  );
}

// ---- history and all tools ------------------------------------------------------------------------------
export function Activity({ back }) {
  const t = useT();
  const a = S.activity;
  return (
    <div class="plain rise">
      <header><h2>{t.activity.name}</h2><p>{t.activity.desc}</p></header>
      <div class="stats">
        {[[t.activity.total, size(a ? a.total : 0)], [t.activity.month, size(a ? a.month : 0)], [t.activity.times, num(a ? a.entries.length : 0)]].map(([l, v]) => <div class="stat lit" key={l}><b>{v}</b><span>{l}</span></div>)}
      </div>
      <div class="rows log nodrag">
        {(!a || !a.entries.length) && <p class="empty">{t.activity.empty}</p>}
        {a && a.entries.map((e) => <div class="row lit" key={e.id}><Glyph name={{ cleanup: 'trash', protection: 'shieldok', performance: 'bolt', apps: 'app', clutter: 'dup', lens: 'search', cloud: 'cloud', sort: 'spark', merge: 'dup', windows: 'layers' }[e.module] || 'doc'} tone={MODULE[e.module] || e.module} size={28} /><span class="grow two"><b>{t[e.module] ? t[e.module].name : e.module}</b><small>{e.title || t.items(num(e.count))}</small></span>{e.undone && <span class="dimmer">{t.sort.undone}</span>}{e.undo && <button class="btn tiny nodrag" onClick={() => back(e)}>{t.sort.putBack}</button>}<span class="dimmer num">{dateTime(e.time)}</span><span class="num">{e.bytes > 0 ? size(e.bytes) : <Tick />}</span></div>)}
      </div>
    </div>
  );
}

export const TOOLS = [['cleanup', 'system', 'temp'], ['cleanup', 'browser', 'globe'], ['cleanup', 'bins', 'trash'], ['cleanup', 'dev', 'code'], ['protection', 'guards', 'shieldok'], ['protection', 'health', 'heart'], ['performance', 'tasks', 'bolt'], ['performance', 'startup', 'rocket'], ['performance', 'processes', 'chip'], ['apps', 'uninstall', 'app'], ['apps', 'updates', 'update'], ['windows', 'switches', 'ads'], ['windows', 'squeeze', 'shrink'], ['windows', 'space', 'layers'], ['windows', 'boots', 'power'], ['windows', 'crashes', 'crash'], ['windows', 'names', 'dns'], ['windows', 'menu', 'menu'], ['windows', 'holders', 'held'], ['clutter', 'dups', 'dup'], ['clutter', 'large', 'archive'], ['clutter', 'downloads', 'folder'], ['sort', null, 'spark'], ['sort', 'merge', 'dup'], ['lens', null, 'search'], ['cloud', null, 'cloud']].filter(([m]) => !(MAC && m === 'windows'));
export const toolName = ([m, g], t) => (m === 'sort' ? (g ? t.sort.mergeTitle : t.sort.kindTitle) : g ? (m === 'windows' ? t.win.g : t.cards)[g][0] : t[m].name);
export function Tools({ open }) {
  const t = useT();
  return (
    <div class="plain toolbox rise">
      <header><h2>{t.tools.name}</h2><p>{t.tools.desc}</p></header>
      <div class="tool-grid nodrag">
        {TOOLS.map(([m, g, gl], i) => <button key={`${m}${g}`} class="tool lit" style={{ animationDelay: `${i * 22}ms` }} onClick={() => open(m, g)}><Glyph name={gl} tone={m} size={34} /><b>{toolName([m, g], t)}</b><small>{t[m].name}</small></button>)}
      </div>
    </div>
  );
}
export { act, scan, set };
