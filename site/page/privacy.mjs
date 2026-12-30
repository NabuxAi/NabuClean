// What the website and the program know about people, in plain words. Kept next to the code that does it:
// site/get.go keeps the email addresses, site/stats.go takes in exactly the list below, internal/engine/hello.go sends it.
const en = {
  title: 'Privacy – NabuClean', back: 'Back to NabuClean', h: 'What we know about you: very little.', date: 'Last changed on 30 December 2026',
  parts: [
    ['This website', ['There are no cookies, no advertising and no tracking services. We count how often the program is downloaded each day and in which of the two languages. The internet address of your device is used only for the answer and to stop floods of requests, stays in memory for at most an hour and is not written down.']],
    ['Your email address', ['To download the program you give us your email address. We keep it on our own server together with the day, the language of the page and whether you want news. It is not connected with what the program tells about a PC, and nobody else gets it. We send news only if you tick the box for it.', 'You can delete the address here at any time. We then forget everything that belonged to it.'], null, null, { label: 'Your email address', go: 'Delete it', gone: 'Done. If the address was on our list, it is deleted.' }],
    ['The program: your files', ['Names, contents and lists of your files stay on your PC. There are two exceptions, and only you can start them: sorting with AI and questions to the assistant, see below. The program has no account, and nobody can look into your PC through it.']],
    ['The program: sorting with AI, only if you choose it', ['When you sort a folder “With AI”, the program sends this about the loose files in that one folder:'],
      ['the names of the files', 'their size in megabytes and the month they were last changed', 'the names of the folders that are already there', 'your wish, if you type one', 'the language of the program and whether it runs on Windows or a Mac'],
      ['The files themselves are never sent. Our server passes the question on to a language model of another company and stores neither the question nor the answer. That company may keep them for a short time under its own rules. If you do not want this, sort “By type”. That happens on your PC alone.']],
    ['The program: the AI assistant, only if you allow it', ['Before the first question the program asks for your permission. After that it sends this each time you ask something, and never by itself:'],
      ['your question and the last few answers of the same talk', 'what the program has found so far: sizes and counts, the state of the protection and of the drives, the names of programs that are installed, running or start by themselves', 'when you ask “What is this?”: the name, the folder and the size of that one item, without your user name', 'the language of the program and whether it runs on Windows or a Mac'],
      ['Files and what is in them are never sent. As with sorting, our server passes the question on to a language model of another company and stores neither the question nor the answer. The assistant only gives advice, it cannot delete or change anything. You can switch it off in the settings.']],
    ['The program: statistics, only if you agree', ['At the first start the program asks whether it may tell us what kind of PC it runs on. If you say no, it sends nothing of the kind. If you say yes, it sends this once a day:'],
      ['version of NabuClean and its language', 'Windows edition and build', 'processor, number of cores, memory', 'graphics card', 'kind and size of the drives', 'resolution and scaling of the screen, laptop or desktop', 'country set in Windows', 'a random number that only tells one installation from the next'],
      ['We use it to decide which computers to test on. You can change your mind in the settings at any time. When you switch it off, the program asks our server to delete what it had sent, and the server does so at once.']],
    ['The program: updates', ['Once a day the program asks our server for the number of the newest version. The question carries nothing but the version you have. You can switch this off in the settings. Updates are signed, and the program refuses one that is not from us.']],
    ['Other places the program asks', ['When you look for updates of your other programs, Windows itself asks its own sources through winget. Virus definitions come from Microsoft. When you measure DNS servers, the program asks each of them for the addresses of eight well-known websites, always the same ones.']],
    ['Questions', ['Write to us through “Report a problem” at the bottom of the page. Please do not post anything private there, it is public.']],
  ],
};
const fa = {
  title: 'حریم خصوصی – نابوکلین', back: 'برگشت به نابوکلین', h: 'چیزی که از شما می‌دانیم: خیلی کم.', date: 'آخرین تغییر: ۹ دی ۱۴۰۵',
  parts: [
    ['این سایت', ['کوکی، تبلیغ و سرویس ردیابی ندارد. فقط می‌شماریم برنامه هر روز چند بار و به کدام یک از دو زبان دانلود شده است. نشانی اینترنتی (IP) دستگاه شما فقط برای پاسخ دادن و جلوگیری از هجوم درخواست‌ها به کار می‌رود، حداکثر یک ساعت در حافظه می‌ماند و جایی نوشته نمی‌شود.']],
    ['ایمیل شما', ['برای دانلود برنامه ایمیلتان را از شما می‌گیریم. آن را همراه با روز، زبان صفحه و اینکه خبر می‌خواهید یا نه روی سرور خودمان نگه می‌داریم. ایمیل به مشخصاتی که برنامه از سیستم می‌فرستد وصل نیست و به کس دیگری داده نمی‌شود. فقط اگر تیک خبرها را بزنید برایتان خبر می‌فرستیم.', 'هر وقت بخواهید می‌توانید ایمیلتان را همین‌جا پاک کنید. بعد از آن هر چیزی که به آن مربوط بود هم پاک می‌شود.'], null, null, { label: 'ایمیل شما', go: 'پاک کردن', gone: 'انجام شد. اگر این ایمیل در فهرست ما بود، پاک شد.' }],
    ['برنامه: فایل‌های شما', ['نام، محتوا و فهرست فایل‌هایتان روی سیستم خودتان می‌ماند. فقط دو استثنا دارد که خودتان شروعشان می‌کنید: مرتب کردن با هوش مصنوعی و پرسیدن از دستیار، پایین‌تر. برنامه حساب کاربری ندارد و هیچ‌کس نمی‌تواند از راه آن سیستم شما را ببیند.']],
    ['برنامه: مرتب کردن با هوش مصنوعی، فقط اگر انتخابش کنید', ['وقتی پوشه‌ای را «با هوش مصنوعی» مرتب می‌کنید، برنامه دربارهٔ فایل‌های پخش‌شدهٔ همان یک پوشه این‌ها را می‌فرستد:'],
      ['نام فایل‌ها', 'اندازه‌شان به مگابایت و ماهی که آخرین بار عوض شده‌اند', 'نام پوشه‌هایی که از قبل آنجا هست', 'خواستهٔ شما، اگر چیزی بنویسید', 'زبان برنامه و اینکه روی ویندوز است یا مک'],
      ['خود فایل‌ها هرگز فرستاده نمی‌شوند. سرور ما سؤال را به مدل زبانی یک شرکت دیگر می‌دهد و نه سؤال را نگه می‌دارد نه جواب را. آن شرکت ممکن است طبق قاعدهٔ خودش مدت کوتاهی نگهشان دارد. اگر این را نمی‌خواهید، «بر اساس نوع» مرتب کنید که فقط روی سیستم خودتان انجام می‌شود.']],
    ['برنامه: دستیار هوش مصنوعی، فقط اگر اجازه بدهید', ['برنامه پیش از اولین سؤال از شما اجازه می‌گیرد. بعد از آن هر بار که چیزی بپرسید این‌ها را می‌فرستد و هیچ‌وقت خودسرانه:'],
      ['سؤال شما و چند جواب آخر همان گفتگو', 'چیزی که برنامه تا آن لحظه پیدا کرده است: اندازه‌ها و تعدادها، وضع محافظت و درایوها، نام برنامه‌هایی که نصب‌اند، باز هستند یا خودکار اجرا می‌شوند', 'وقتی بپرسید «این چیست؟»: نام و پوشه و اندازهٔ همان یک مورد، بدون نام کاربری شما', 'زبان برنامه و اینکه روی ویندوز است یا مک'],
      ['فایل‌ها و محتوایشان هرگز فرستاده نمی‌شوند. مثل مرتب کردن، سرور ما سؤال را به مدل زبانی یک شرکت دیگر می‌دهد و نه سؤال را نگه می‌دارد نه جواب را. دستیار فقط راهنمایی می‌کند و نمی‌تواند چیزی را پاک کند یا تغییر دهد. در تنظیمات خاموشش می‌کنید.']],
    ['برنامه: آمار، فقط با اجازهٔ شما', ['برنامه بار اول می‌پرسد آیا اجازه دارد بگوید روی چه سیستمی اجرا می‌شود. اگر بگویید نه، چنین چیزی نمی‌فرستد. اگر بگویید بله، روزی یک بار این‌ها را می‌فرستد:'],
      ['نسخه و زبان نابوکلین', 'نوع و شمارهٔ ویندوز', 'پردازنده، تعداد هسته‌ها، رم', 'کارت گرافیک', 'نوع و اندازهٔ درایوها', 'وضوح و بزرگ‌نمایی صفحه، لپ‌تاپ یا رومیزی بودن', 'کشوری که در ویندوز تنظیم شده', 'یک عدد تصادفی که فقط یک نصب را از نصب دیگر جدا می‌کند'],
      ['با این آمار تصمیم می‌گیریم برنامه را روی چه سیستم‌هایی آزمایش کنیم. هر وقت بخواهید در تنظیمات نظرتان را عوض می‌کنید. وقتی خاموشش کنید، برنامه از سرور ما می‌خواهد چیزی را که فرستاده بود پاک کند و سرور همان لحظه پاک می‌کند.']],
    ['برنامه: به‌روزرسانی', ['برنامه روزی یک بار شمارهٔ تازه‌ترین نسخه را از سرور ما می‌پرسد. در این پرسش فقط شمارهٔ نسخهٔ شما هست. می‌توانید در تنظیمات خاموشش کنید. به‌روزرسانی‌ها امضا دارند و برنامه چیزی را که از ما نباشد نمی‌پذیرد.']],
    ['جاهای دیگری که برنامه از آن‌ها می‌پرسد', ['وقتی دنبال به‌روزرسانی برنامه‌های دیگرتان می‌گردید، خود ویندوز با winget از منابع خودش می‌پرسد. شناسهٔ ویروس‌ها از مایکروسافت می‌آید. وقتی سرورهای DNS را اندازه می‌گیرید، برنامه از هر کدام نشانی هشت سایت شناخته‌شده را می‌پرسد؛ همیشه همان هشت سایت.']],
    ['سؤال', ['از «گزارش مشکل» در پایین صفحه برای ما بنویسید. لطفاً چیز خصوصی آنجا ننویسید، چون همه می‌بینند.']],
  ],
};
const esc = (s) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;');
const page = (t, l, { css, media }) => `<!doctype html>
<html lang="${l}" dir="${l === 'fa' ? 'rtl' : 'ltr'}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${t.title}</title>
<link rel="canonical" href="{canonical}">
<link rel="alternate" hreflang="en" href="{site_en}"><link rel="alternate" hreflang="fa" href="{site_fa}">
<meta name="theme-color" content="#2a0552">
<link rel="icon" type="image/png" href="${media('icon.png')}">
<link rel="stylesheet" href="${css}">
</head>
<body class="paper">
<div class="sky" aria-hidden="true"></div>
<main>
  <a class="back" href="/${l}">${l === 'fa' ? '→' : '←'} ${t.back}</a>
  <h1>${t.h}</h1>
  ${t.parts.map(([h, a, li, b, f]) => `<section><h2>${esc(h)}</h2>${a.map((x) => `<p>${esc(x)}</p>`).join('')}${li ? `<ul>${li.map((x) => `<li>${esc(x)}</li>`).join('')}</ul>` : ''}${b ? b.map((x) => `<p>${esc(x)}</p>`).join('') : ''}${f ? `<form class="erase" action="/drop" method="post"><input type="hidden" name="lang" value="${l}"><input type="email" name="email" required maxlength="254" autocomplete="email" dir="ltr" placeholder="name@example.com" aria-label="${esc(f.label)}"><button class="btn quiet">${esc(f.go)}</button></form><p id="gone" role="status">${esc(f.gone)}</p>` : ''}</section>`).join('\n  ')}
  <p class="date">${t.date}</p>
</main>
</body>
</html>
`;
export const privacy = (o) => ({ 'privacy-en': page(en, 'en', o), 'privacy-fa': page(fa, 'fa', o) });
