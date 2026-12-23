// The dashboard of the owner, only in Persian. Everything it shows is filled in by page/js/admin.js after the login.
export const admin = ({ js, css, media }) => `<!doctype html>
<html lang="fa" dir="rtl">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>آمار نابوکلین</title>
<link rel="icon" type="image/png" href="${media('icon.png')}">
<link rel="stylesheet" href="${css}">
</head>
<body>
<form class="door" id="door" hidden>
  <img src="${media('icon.png')}" width="72" height="72" alt="">
  <h1>آمار نابوکلین</h1>
  <label for="key">کلید ورود</label>
  <input id="key" type="password" autocomplete="current-password" dir="ltr" required>
  <p class="bad" id="bad" role="alert"></p>
  <button class="go">ورود</button>
  <p class="hint">این کلید روی سرور، در متغیر <bdi dir="ltr">ADMIN_KEY</bdi> نوشته شده است.</p>
</form>
<main id="main" hidden>
  <header>
    <img src="${media('icon.png')}" width="40" height="40" alt="">
    <h1>آمار نابوکلین</h1><p id="version"></p>
    <button class="plain" id="out">خروج</button>
  </header>
  <div class="range" id="range" role="group" aria-label="بازه"></div>
  <section class="tiles" id="tiles" aria-label="خلاصه"></section>
  <section class="two" id="time"></section>
  <section class="grid" id="kinds" aria-label="مشخصات سیستم‌ها"></section>
  <section class="card list" id="mails">
    <div class="top"><h2>ایمیل‌ها</h2><p class="hint" id="mailsum"></p><a class="plain" id="mailcsv" href="/admin/emails.csv">گرفتن همهٔ ایمیل‌ها</a></div>
    <div class="scroll"><table><thead><tr><th scope="col">ایمیل</th><th scope="col">اولین بار</th><th scope="col">آخرین بار</th><th scope="col">خبر می‌خواهد</th><th scope="col">زبان</th></tr></thead><tbody id="mailrows"></tbody></table></div>
    <button class="plain more" id="mailmore" hidden>بقیه را نشان بده</button>
  </section>
  <section class="card list">
    <div class="top"><h2>سیستم‌ها</h2><input id="find" type="search" placeholder="جست‌وجو: پردازنده، گرافیک، نسخه…" aria-label="جست‌وجو در سیستم‌ها"><button class="plain" id="csv">گرفتن فایل اکسل</button></div>
    <div class="scroll"><table><thead id="head"></thead><tbody id="rows"></tbody></table></div>
    <button class="plain more" id="more" hidden>بقیه را نشان بده</button>
  </section>
</main>
<div class="tip" id="tip" role="status" hidden></div>
<script type="module" src="${js}"></script>
</body>
</html>
`;
