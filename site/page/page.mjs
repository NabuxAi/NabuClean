// The page as HTML, once per language. Everything is readable without JavaScript; the film only adds the motion.
let m = (n) => n;
const REPO = 'https://github.com/NabuxAi/NabuClean';
const esc = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
const D = '۰۱۲۳۴۵۶۷۸۹';
export const digits = (t, s) => (t.lang === 'fa' ? String(s).replace(/\d/g, (d) => D[d]).replace(/\./g, '٫') : String(s));
const ltr = (s) => `<bdi dir="ltr">${esc(s)}</bdi>`;

const I = {
  win: '<path d="M3 5.6 10.4 4.500v7H3zM11.600 4.300 21 3v8.500h-9.400zM3 12.700h7.400v7L3 18.600zM11.600 12.700H21V21l-9.400-1.300z"/>',
  play: '<path d="M8.300 5.200v13.600a1 1 0 0 0 1.520.85l11-6.800a1 1 0 0 0 0-1.700l-11-6.800a1 1 0 0 0-1.520.85z"/>',
  check: '<path d="m4.800 12.600 4.700 4.600L19.400 7" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"/>',
  warn: '<path d="M12 6v7.500M12 18v.1" fill="none" stroke="currentColor" stroke-width="3.400" stroke-linecap="round"/>',
  arrow: '<path d="M5 12h13M12.500 6l6 6-6 6" fill="none" stroke="currentColor" stroke-width="2.200" stroke-linecap="round" stroke-linejoin="round"/>',
  down: '<path d="M12 4v11.500M6.500 10.800l5.500 5.500 5.500-5.500M5 20h14" fill="none" stroke="currentColor" stroke-width="2.200" stroke-linecap="round" stroke-linejoin="round"/>',
  back: '<path d="M9 7 4.500 11.500 9 16M5 11.500h9a5.500 5.500 0 0 1 0 11" transform="translate(0 -2.500)" fill="none" stroke="currentColor" stroke-width="2.300" stroke-linecap="round" stroke-linejoin="round"/>',
  plus: '<path d="M12 5v14M5 12h14" fill="none" stroke="currentColor" stroke-width="2.200" stroke-linecap="round"/>',
  file: '<path d="M6 2.500h7.500L19 8v11.500a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2v-15a2 2 0 0 1 2-2z" opacity=".95"/><path d="M13.500 2.500 19 8h-4a1.500 1.500 0 0 1-1.500-1.500z" fill="#000" opacity=".22"/>',
  git: '<path d="M12 2.200a9.900 9.900 0 0 0-3.130 19.300c.5.09.68-.21.68-.48v-1.700c-2.760.6-3.340-1.330-3.340-1.330-.45-1.150-1.100-1.450-1.100-1.450-.9-.62.07-.6.07-.6 1 .07 1.520 1.030 1.520 1.030.88 1.520 2.320 1.080 2.890.83.09-.65.35-1.090.63-1.340-2.200-.25-4.520-1.100-4.520-4.900 0-1.080.390-1.970 1.020-2.660-.1-.25-.44-1.260.1-2.630 0 0 .83-.27 2.730 1.020a9.500 9.500 0 0 1 4.960 0c1.900-1.290 2.730-1.020 2.730-1.020.54 1.370.2 2.380.1 2.630.63.690 1.020 1.580 1.020 2.660 0 3.810-2.320 4.650-4.530 4.890.36.310.67.910.67 1.840v2.730c0 .27.18.58.69.480A9.900 9.900 0 0 0 12 2.200z"/>',
};
const icon = (n, s = 20) => `<svg class="i" width="${s}" height="${s}" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">${I[n]}</svg>`;
const art = (name, cls = '') => `<div class="art ${cls}" data-art="${name}"><img src="${m(`${name}.webp`)}" width="512" height="512" alt="" loading="lazy" decoding="async"></div>`;
const get = (t, cls = '') => `<a class="btn get ${cls}" href="#download" data-get>${icon('win', 21)}<span>${t.hero.get}</span></a>`;
const lines = (a) => (Array.isArray(a) ? a : [a]).map((l) => `<span class="line"><span>${esc(l)}</span></span>`).join(' ');
const head = (t, k, tag = 'h2') => `<p class="name">${esc(t[k].name)}</p><${tag}>${lines(t[k].h)}</${tag}>`;

function hero(t) {
  const h = t.hero, f = t.film;
  return `
<section class="act" id="top" data-sky="smart" data-scene="act">
  <div class="pin">
    <div class="shot" aria-hidden="true"><canvas class="shot-cv" width="1280" height="800"></canvas></div>
    <div class="star"><img src="${m('hero.webp')}" srcset="${m('hero-s.webp')} 560w, ${m('hero.webp')} 900w" sizes="(max-width: 760px) 92vw, 52vw" width="900" height="900" alt="${esc(h.alt)}" fetchpriority="high"></div>
    <div class="hero">
      <h1>${lines(h.h)}</h1>
      <p class="lead">${esc(h.p)}</p>
      <div class="go">${get(t)}<a class="btn quiet" href="#film" data-see>${icon('play', 18)}<span>${esc(h.see)}</span></a></div>
      <ul class="facts">${h.facts.map((x) => `<li>${esc(x)}</li>`).join('')}</ul>
    </div>
    <div class="film" id="film">
      <div class="dim" aria-hidden="true"></div><div class="glow" aria-hidden="true"></div>
      <div class="win" role="img" aria-label="${esc(f.label)}"><img class="win-still" src="${m(`window-${t.lang}.webp`)}" width="1252" height="804" alt="" loading="lazy" decoding="async"><canvas class="win-cv"></canvas></div>
      <ol class="subs">${f.subs.map((s) => `<li><b>${esc(s[0])}</b> <span>${esc(s[1])}</span></li>`).join('')}</ol>
      <div class="reel" aria-hidden="true">${f.subs.map(() => '<i><b></b></i>').join('')}</div>
      <p class="note">${esc(f.note)}</p>
    </div>
    <div class="cue" aria-hidden="true"><i></i></div>
  </div>
</section>`;
}

const clean = (t) => `
<section class="junk" id="clean" data-sky="cleanup" data-scene="junk" style="--hot:#5dff8f">
  <div class="pin"><canvas class="dust" aria-hidden="true"></canvas>
    <div class="wrap">
      <div class="say">${head(t, 'clean')}<p class="body">${esc(t.clean.p)}</p>
        <ul class="ticks">${t.clean.li.map((x) => `<li>${icon('check', 17)}<span>${esc(x)}</span></li>`).join('')}</ul></div>
      <div class="fan">${art('cleanup')}
        <div class="chips" aria-hidden="true">${t.clean.chips.map(([n, g]) => `<span class="chip"><span><b>${esc(n)}</b><i>${digits(t, g)} ${esc(t.clean.unit)}</i></span></span>`).join('')}</div></div>
      <p class="big"><b class="count">${digits(t, t.clean.chips.reduce((s, c) => s + c[1], 0).toFixed(1))}</b><span>${esc(t.clean.unit)}<br>${esc(t.clean.num)}</span></p>
    </div>
  </div>
</section>`;

const guard = (t) => `
<section class="guard" data-sky="protection" data-scene="guard" style="--hot:#ff8fe0">
  <div class="wrap">
    <div class="shield">${art('protection')}</div>
    <div class="side">${head(t, 'guard')}<p class="body">${esc(t.guard.p)}</p>
      <ul class="rows">${t.guard.rows.map(([n, s, ok]) => `<li class="${ok ? 'ok' : 'bad'}"><span class="dot">${icon(ok ? 'check' : 'warn', 16)}</span><b>${esc(n)}</b><span>${esc(s)}</span></li>`).join('')}</ul></div>
  </div>
</section>`;

const speed = (t) => `
<section class="speed" data-sky="performance" data-scene="speed" style="--hot:#ffab4a">
  <div class="wrap">
    <div class="top"><div>${head(t, 'speed')}</div><p class="body">${esc(t.speed.p)}</p></div>
    <ul class="apps">${t.speed.apps.map((n, i) => `<li data-keep="${t.speed.keep.includes(i) ? 1 : 0}"><span dir="ltr">${esc(n)}</span><i class="tog" aria-hidden="true"><i></i></i><small class="on">${esc(t.speed.on)}</small><small class="off">${esc(t.speed.off)}</small></li>`).join('')}</ul>
    ${art('performance', 'gauge')}
  </div>
</section>`;

const photo = (n) => `<svg viewBox="0 0 320 200" preserveAspectRatio="xMidYMid slice" aria-hidden="true"><defs><linearGradient id="s${n}" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#1d2f7a"/><stop offset=".5" stop-color="#e0578a"/><stop offset=".72" stop-color="#ffb55e"/><stop offset="1" stop-color="#ffe6a8"/></linearGradient><linearGradient id="w${n}" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#ff9d6b"/><stop offset="1" stop-color="#274a86"/></linearGradient></defs><rect width="320" height="200" fill="url(#s${n})"/><circle cx="214" cy="112" r="25" fill="#fff3c9"/><path d="M0 118 46 84l36 22 48-46 52 52 34-22 46 34 58-26v44H0z" fill="#5a2a6e" opacity=".75"/><path d="M0 132c50-20 92-8 140-2s110-16 180 4v12H0z" fill="#2a1a52"/><rect y="142" width="320" height="58" fill="url(#w${n})"/><path d="M190 146h48l-10 8h30l-22 8h26l-30 10h-44l14-10h-28l20-8h-18z" fill="#fff3c9" opacity=".55"/></svg>`;
const hush = (t) => `
<section class="hush" id="windows" data-sky="windows" data-scene="hush" style="--hot:#7ae9ff">
  <div class="pin"><div class="wrap">
    <div class="say">${head(t, 'hush')}<p class="body">${esc(t.hush.p)}</p></div>
    <div class="noise">${art('windows')}
      <ul class="nags">${t.hush.nags.map(([a, b]) => `<li><span class="nag"><b>${esc(a)}</b><span>${esc(b)}</span><i class="tog" aria-hidden="true"><i></i></i></span></li>`).join('')}</ul></div>
    <p class="big"><b class="count">${digits(t, 0)}</b><span>${t.hush.num.map(esc).join('<br>')}</span></p>
  </div></div>
</section>`;

// a chapter that is only read: names on one side, one sentence on the other
const plain = (t, k, sky, hot) => `
<section class="plain" data-sky="${sky}" style="--hot:${hot}">
  <div class="wrap"><h3>${esc(t[k].h)}</h3>
    <dl>${t[k].list.map(([a, b]) => `<div><dt>${esc(a)}</dt><dd>${esc(b)}</dd></div>`).join('')}</dl></div>
</section>`;

// This chapter shows the AI sorting by subject. The page only tells of what works: when our gateway does not answer for a
// longer time, false takes the chapter out. The program itself then sorts by type, and says so.
const AI = true;
const heap = (t) => `
<section class="heap" id="sort" data-sky="sort" data-scene="heap" style="--hot:#ffd970">
  <div class="pin"><div class="wrap">
    <div class="say">${head(t, 'heap')}<p class="body">${esc(t.heap.p)}</p><p class="undo">${icon('back', 20)}<span>${esc(t.heap.back)}</span></p></div>
    <div class="desk" role="group" aria-label="${esc(t.heap.label)}">
      <ul class="loose">${t.heap.files.map(([n, i]) => `<li data-to="${i}"><span class="slip" dir="auto">${icon('file', 18)}${esc(n)}</span></li>`).join('')}</ul>
      <ul class="bins">${t.heap.into.map((n, i) => `<li><span class="folder" aria-hidden="true"><i></i></span><b>${esc(n)}</b><small class="has">${digits(t, t.heap.files.filter((f) => f[1] === i).length)}</small></li>`).join('')}</ul></div>
  </div></div>
</section>`;

const twins = (t) => `
<section class="twins" data-sky="clutter" data-scene="twins" style="--hot:#57ffc4">
  <div class="pin"><div class="wrap">
    <div class="say">${head(t, 'twins')}<p class="body">${esc(t.twins.p)}</p></div>
    <div class="deck">${t.twins.at.map((p, i) => `<figure class="copy"><div class="pic">${photo(i)}<span class="tri">${icon('play', 26)}</span></div><figcaption><b dir="ltr">${esc(t.twins.file)}</b><span dir="ltr">${esc(p)}</span><i dir="auto">${esc(t.twins.size)}</i></figcaption>${i === 0 ? `<em>${icon('check', 15)}${esc(t.twins.stays)}</em>` : ''}</figure>`).join('')}</div>
    <p class="big"><b class="count">${digits(t, '16.4')}</b><span>${esc(t.twins.unit)}<br>${esc(t.twins.free)}</span></p>
  </div></div>
</section>`;

const map = (t) => `
<section class="map" data-sky="lens" data-scene="map" style="--hot:#d6b8ff">
  <div class="pin">
    <canvas class="map-cv" role="img" aria-label="${esc(t.map.label)}"></canvas>
    <div class="wrap"><div class="say">${head(t, 'map')}<p class="body">${esc(t.map.p)}</p></div>
      <div class="found"><b>${esc(t.map.found[0])}</b><span>${esc(t.map.found[1])}</span></div></div>
  </div>
</section>`;

const pair = (t) => `
<section class="pair" data-sky="apps" data-scene="pair" style="--hot:#8fc8ff">
  <div class="wrap">
    <article class="weigh"><div class="say">${head(t, 'apps', 'h3')}<p class="body">${esc(t.apps.p)}</p></div>
      <ul>${t.apps.list.map(([n, g]) => `<li style="--w:${(g / t.apps.list[0][1]).toFixed(3)}"><i></i><b dir="ltr">${esc(n)}</b><span>${digits(t, g)} ${esc(t.apps.unit)}</span></li>`).join('')}</ul>${art('apps')}</article>
    <article class="sky-files"><div class="rise">${t.cloud.files.map((n) => `<span class="fchip" dir="ltr">${icon('file', 20)}${esc(n)}</span>`).join('')}${art('cloud')}</div>
      <div class="say">${head(t, 'cloud', 'h3')}<p class="body">${esc(t.cloud.p)}</p><p class="who">${esc(t.cloud.who)}</p></div></article>
  </div>
</section>`;

const promise = (t) => `
<section class="promise" id="promise" data-sky="tools" data-scene="promise">
  <div class="wrap"><h2 class="name">${esc(t.promise.name)}</h2>
    <ul>${t.promise.say.map((s) => `<li>${s.split(' ').map((w) => `<span>${esc(w)}</span>`).join(' ')}</li>`).join('')}</ul>
    <a class="btn quiet" href="${REPO}" rel="noopener">${icon('git', 21)}<span>${esc(t.promise.code)}</span></a></div>
</section>`;

const down = (t) => `
<section class="down" id="download" data-sky="smart" data-scene="down" style="--hot:#ff9bf0">
  <div class="wrap">
    <div class="center"><h2>${lines(t.down.h)}</h2>
      <form class="ask" action="/get" method="post" data-says="${esc(JSON.stringify(t.ask.says))}">
        <div class="fields"><p class="phone">${esc(t.ask.phone)}</p>
          <label for="email">${esc(t.ask.label)}</label>
          <input id="email" name="email" type="email" required maxlength="254" autocomplete="email" inputmode="email" autocapitalize="none" spellcheck="false" dir="ltr" placeholder="name@example.com" aria-describedby="ask-bad ask-note">
          <p class="wrong" id="ask-bad" role="alert"></p>
          <label class="news"><input type="checkbox" name="news" value="1"><span>${esc(t.ask.news)}</span></label>
          <p class="kept" id="ask-note">${esc(t.ask.note)} <a class="link" href="/${t.lang}/privacy">${esc(t.foot.privacy)}</a></p></div>
        <input type="hidden" name="lang" value="${t.lang}">
      <button class="round" data-again="${esc(t.down.again)}" data-phone="${esc(t.ask.link)}"><span class="aura" aria-hidden="true"><i></i><i></i><i></i></span><span class="face"></span><svg class="ring" viewBox="0 0 240 240" aria-hidden="true"><circle cx="120" cy="120" r="104"/></svg><span class="word">${esc(t.down.btn)}</span></button>
      <div class="given" role="status"><p class="got" hidden>${esc(t.ask.got[0])} <a class="link" data-link>${esc(t.ask.got[1])}</a></p>
        <div class="send" hidden><p>${esc(t.ask.send)}</p><button type="button" class="btn quiet" data-share>${esc(t.down.share)}</button> <button type="button" class="btn quiet" data-copy="" data-done="${esc(t.down.copied)}">${esc(t.ask.copy)}</button></div></div></form>
      <dl>${t.down.facts.map(([k, v]) => `<div><dt>${esc(k)}</dt><dd>${esc(v)}</dd></div>`).join('')}</dl>
      <p class="sha"><span>${t.down.sha}</span><code dir="ltr">{sha}</code><button type="button" class="link" data-copy="{sha}" data-done="${esc(t.down.copied)}">${esc(t.down.copy)}</button></p></div>
    <ol class="steps">${t.down.steps.map(([a, b], i) => `<li><b>${esc(a)}</b><p>${esc(b)}</p>${i === 1 ? `<div class="blue" dir="ltr" aria-hidden="true"><strong>${esc(t.down.blue[0])}</strong><span>${esc(t.down.blue[1])}</span><u>${esc(t.down.blue[2])}</u><em>${esc(t.down.blue[3])}</em></div>` : ''}</li>`).join('')}</ol>
  </div>
</section>`;

const faq = (t) => `
<section class="faq" id="questions" data-sky="activity">
  <div class="wrap"><div><p class="name">${esc(t.faq.name)}</p><h2>${lines(t.faq.h)}</h2></div>
    <div class="list">${t.faq.list.map(([q, a]) => `<details><summary><span>${esc(q)}</span>${icon('plus', 22)}</summary><p>${esc(a).replace(/(NabuClean\.exe|%LOCALAPPDATA%\\NabuClean|SHA-256|WebView2)/g, '<bdi dir="ltr">$1</bdi>')}</p></details>`).join('')}</div></div>
</section>`;

const foot = (t) => `
<footer data-sky="activity"><div class="wrap">
  <a class="brand" href="#top"><img src="${m('icon.png')}" width="34" height="34" alt="">${esc(t.brand)}</a>
  <nav aria-label="${esc(t.foot.by)}"><a href="${REPO}" rel="noopener">${esc(t.foot.code)}</a><a href="${REPO}/issues" rel="noopener">${esc(t.foot.report)}</a><a href="/${t.lang}/privacy">${esc(t.foot.privacy)}</a><a href="/${t.other}" hreflang="${t.other}" lang="${t.other}">${esc(t.otherName)}</a></nav>
  <p>${esc(t.foot.by)}. ${esc(t.foot.note)}</p>
</div></footer>`;

const FILES = (t) => ({ hero: m('hero.webm'), flight: m('flight.reel'), flightS: m('flight-s.reel'), film: m(`window-${t.lang}.reel`), filmS: m(`window-s-${t.lang}.reel`), art: Object.fromEntries(['cleanup', 'protection', 'performance', 'windows', 'apps', 'cloud'].map((n) => [n, m(`${n}.webm`)])), tree: t.map.tree });

export const page = (t, { js, css, media }) => ((m = media), `<!doctype html>
<html lang="${t.lang}" dir="${t.dir}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<title>${esc(t.title)}</title>
<meta name="description" content="${esc(t.description)}">
<meta name="theme-color" content="#3c0470">
<link rel="canonical" href="{canonical}">
<link rel="alternate" hreflang="en" href="{site_en}">
<link rel="alternate" hreflang="fa" href="{site_fa}">
<link rel="alternate" hreflang="x-default" href="{site_en}">
<meta property="og:type" content="website">
<meta property="og:title" content="${esc(t.title)}">
<meta property="og:description" content="${esc(t.description)}">
<meta property="og:image" content="{origin}${m(`card-${t.lang}.jpg`)}">
<meta property="og:url" content="{canonical}">
<meta name="twitter:card" content="summary_large_image">
<link rel="icon" href="${m('icon.png')}" type="image/png">
<link rel="preload" as="font" type="font/woff2" href="${m(t.lang === 'fa' ? 'vazirmatn-arabic.woff2' : 'inter-latin.woff2')}" crossorigin>
<link rel="stylesheet" href="${css}">
<script>document.documentElement.classList.add('js');if(!matchMedia('(prefers-reduced-motion: reduce)').matches)document.documentElement.classList.add('live')</script>
<script type="module" src="${js}"></script>
</head>
<body>
<a class="skip" href="#content">${esc(t.skip)}</a>
<div class="sky" aria-hidden="true"><canvas></canvas></div>
<header class="bar"><div class="bar-in">
  <a class="brand" href="#top"><img src="${m('icon.png')}" width="30" height="30" alt="">${esc(t.brand)}</a>
  <nav>${t.nav.map(([h, n]) => `<a href="${h}">${esc(n)}</a>`).join('')}</nav>
  <a class="lang" href="/${t.other}" hreflang="${t.other}" lang="${t.other}">${esc(t.otherName)}</a>
  <a class="btn small" href="#download">${esc(t.get)}</a>
</div></header>
<main id="content">${[hero, clean, guard, speed, hush, (x) => plain(x, 'only', 'windows', '#7ae9ff'), twins, ...(AI ? [heap] : []), (x) => plain(x, 'both', AI ? 'sort' : 'clutter', AI ? '#ffd970' : '#57ffc4'), map, pair, promise, down, faq].map((f) => f(t)).join('')}
</main>${foot(t)}
<script type="application/json" id="files">${JSON.stringify(FILES(t)).replace(/</g, '\\u003c')}</script>
</body>
</html>`);
