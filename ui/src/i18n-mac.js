// The words for a Mac. Most texts only need other names for the same things; what is really different stands below.
const WORDS = {
  en: [[/\bthe Recycle Bins?\b/g, 'the Trash'], [/\bRecycle Bins?\b/g, 'Trash'], [/\bExplorer\b/g, 'Finder'], [/\bPC\b/g, 'Mac'], [/\bWindows\b/g, 'macOS']],
  fa: [[/سطل بازیافت/g, 'سطل زباله'], [/Explorer/g, 'Finder'], [/ویندوز/g, 'مک'], [/Windows/g, 'macOS']],
};
const OWN = {
  en: {
    adminNeed: 'Only an administrator can change this', adminGo: 'Allow full access', adminWhy: 'With "Full Disk Access" NabuClean also sees the Trash and the caches of apps from the App Store. System Settings opens; switch NabuClean on there and open it again.',
    uninstallText: 'The app, its settings and its caches go to the Trash. What it keeps in "Application Support" stays, because your own work may be in there.', quitText: 'The app is asked to quit, as in its own menu.',
    aboutText: 'NabuClean finds what your Mac no longer needs. Your files stay on this Mac, and so do their names, unless you sort them with AI or ask the assistant about them. Nothing else is sent anywhere.',
    cleanup: { f: [['temp', 'System and temporary files'], ['globe', 'Browser and app caches'], ['trash', 'The Trash on every drive']] },
    protection: { desc: 'Checks the guards of your Mac: Gatekeeper, FileVault, firewall, updates and the health of your drives.', f: [['shieldok', 'Guards of macOS'], ['wall', 'Firewall and encryption'], ['heart', 'Drive health']], look: 'Looking at the guards…' },
    performance: { desc: 'Keep your Mac quick: run upkeep tasks and decide what may start with it.', head: () => 'Run a task when something is stuck\nand decide what starts by itself.' },
    apps: { unknownCard: ['App Updates Not Checked', 'Homebrew did not answer in time. Scan again later.'], unknownHead: (m) => `${m} apps are installed on your Mac.\nThe list of updates did not come in time.`, head: (n, m) => `${m} apps are installed on your Mac.\n${n === '0' ? 'Homebrew knows no updates for them.' : `${n} of them can be updated.`}` },
    cloud: { f: [['cloud', 'iCloud Drive'], ['disk', 'Keep files online only'], ['shieldok', 'Nothing is deleted from the cloud']] },
    cards: { bins: ['Trash', 'Empty the Trash on all drives for good.'], guards: ['System Guards', 'Gatekeeper, FileVault, firewall, updates and more.'], tasks: ['Maintenance Tasks', 'They help when websites do not open or previews are wrong. None of them has to run regularly.'], startup: ['Startup Programs', 'Services that start with your Mac. A change counts from the next start. Login items are in System Settings.'], updates: ['App Updates', 'New versions of the apps you installed with Homebrew.'], dev: ['Developer Caches', 'Packages that npm, Xcode, Gradle and others download or build again when needed.'] },
    junk: { crash: 'Crash reports', logs: 'Log files older than 30 days', firmware: 'iPhone and iPad system downloads', bin: (d) => (d ? `Trash on ${d}` : 'Trash'), homebrew: 'Homebrew downloads', bun: 'Bun cache', cocoapods: 'CocoaPods cache', swiftpm: 'Swift packages', pub: 'Dart and Flutter packages', xcode: 'Xcode build data', xcdevice: 'Xcode device support', xcsim: 'iOS Simulator caches' },
    tasks: { dns: ['Flush DNS cache', 'Helps when websites do not open. macOS asks for your password'], icons: ['Refresh previews', 'Fixes wrong pictures of files in the Finder'], explorer: ['Restart Finder', 'Helps when windows or the desktop are stuck'] },
    checks: { gatekeeper: ['Gatekeeper', 'Checks apps before they open', 'Unknown apps open without a check'], sip: ['System Integrity Protection', 'macOS cannot be changed by apps', 'Switched off'], filevault: ['FileVault', 'Your drive is encrypted', 'Your drive is not encrypted'], signatures: ['XProtect', 'The list of known malware is fresh', 'The list of known malware is old'], firewall: ['Firewall', 'Switched on', 'Switched off'], updates: ['Software Update', 'macOS is up to date', 'An update waits, or the check is off'] },
    sort: { place: { system: 'This folder belongs to macOS or to your apps. Its files have to stay where they are.' } },
  },
  fa: {
    adminNeed: 'فقط مدیر سیستم می‌تواند عوضش کند', adminGo: 'اجازهٔ دسترسی کامل', adminWhy: 'با «Full Disk Access» نابوکلین سطل زباله و حافظهٔ پنهان برنامه‌های App Store را هم می‌بیند. تنظیمات مک باز می‌شود؛ آنجا NabuClean را روشن کنید و برنامه را دوباره باز کنید.',
    uninstallText: 'برنامه با تنظیمات و حافظهٔ پنهانش به سطل زباله می‌رود. چیزی که در «Application Support» نگه داشته می‌ماند، چون شاید کار خودتان آنجا باشد.', quitText: 'از برنامه خواسته می‌شود بسته شود، مثل گزینهٔ Quit در منوی خودش.',
    aboutText: 'نابوکلین چیزهایی را پیدا می‌کند که مک شما دیگر لازم ندارد. فایل‌ها روی همین مک می‌مانند؛ نامشان هم، مگر اینکه با هوش مصنوعی مرتبشان کنید یا از دستیار دربارهٔ آن‌ها بپرسید. چیز دیگری جایی فرستاده نمی‌شود.',
    cleanup: { f: [['temp', 'فایل‌های موقت و سیستمی'], ['globe', 'حافظهٔ پنهان مرورگر و برنامه‌ها'], ['trash', 'سطل زبالهٔ همهٔ درایوها']] },
    protection: { desc: 'نگهبان‌های مک را بررسی می‌کند: Gatekeeper، FileVault، فایروال، به‌روزرسانی و سلامت هارد.', f: [['shieldok', 'نگهبان‌های macOS'], ['wall', 'فایروال و رمزگذاری'], ['heart', 'سلامت هارد']], look: 'نگاه به نگهبان‌ها…' },
    performance: { desc: 'مک را سریع نگه دارید: کارهای نگهداری را اجرا کنید و ببینید چه چیزی خودکار اجرا می‌شود.', head: () => 'وقتی چیزی گیر کرد یک کار را اجرا کنید\nو ببینید چه چیزی خودکار اجرا می‌شود.' },
    apps: { unknownCard: ['به‌روزرسانی‌ها بررسی نشد', 'Homebrew به‌موقع جواب نداد. بعداً دوباره اسکن کنید.'], unknownHead: (m) => `${m} برنامه روی مک شما نصب است.\nفهرست به‌روزرسانی‌ها به‌موقع نرسید.`, head: (n, m) => `${m} برنامه روی مک شما نصب است.\n${n === '۰' ? 'Homebrew نسخهٔ تازه‌ای برایشان نمی‌شناسد.' : `${n} برنامه نسخهٔ تازه دارد.`}` },
    cloud: { f: [['cloud', 'iCloud Drive'], ['disk', 'نگه‌داشتن فایل‌ها فقط آنلاین'], ['shieldok', 'از ابر چیزی حذف نمی‌شود']] },
    cards: { bins: ['سطل زباله', 'سطل زبالهٔ همهٔ درایوها را برای همیشه خالی کنید.'], guards: ['نگهبان سیستم', 'Gatekeeper، FileVault، فایروال، به‌روزرسانی و بقیه.'], tasks: ['کار نگهداری', 'وقتی سایت‌ها باز نمی‌شوند یا پیش‌نمایش‌ها خراب است کمک می‌کند. هیچ‌کدام اجرای مرتب لازم ندارد.'], startup: ['برنامهٔ خودکار', 'سرویس‌هایی که با مک اجرا می‌شوند. تغییر از روشن شدن بعدی اثر دارد. Login Items در تنظیمات مک است.'], updates: ['به‌روزرسانی برنامه', 'نسخهٔ تازهٔ برنامه‌هایی که با Homebrew نصب کرده‌اید.'], dev: ['حافظهٔ پنهان برنامه‌نویسی', 'بسته‌هایی که npm، Xcode، Gradle و بقیه اگر لازم شد دوباره می‌گیرند یا می‌سازند.'] },
    junk: { crash: 'گزارش‌های خرابی', logs: 'گزارش‌های قدیمی‌تر از ۳۰ روز', firmware: 'دانلودهای سیستم آیفون و آیپد', bin: (d) => (d ? `سطل زبالهٔ ${d}` : 'سطل زباله'), homebrew: 'دانلودهای Homebrew', bun: 'حافظهٔ Bun', cocoapods: 'حافظهٔ CocoaPods', swiftpm: 'بسته‌های Swift', pub: 'بسته‌های Dart و Flutter', xcode: 'دادهٔ ساخت Xcode', xcdevice: 'پشتیبانی دستگاه‌های Xcode', xcsim: 'حافظهٔ شبیه‌ساز iOS' },
    tasks: { dns: ['خالی کردن حافظهٔ DNS', 'وقتی سایت‌ها باز نمی‌شوند کمک می‌کند. مک رمز شما را می‌پرسد'], icons: ['تازه کردن پیش‌نمایش‌ها', 'عکس‌های اشتباه فایل‌ها در Finder را درست می‌کند'], explorer: ['راه‌اندازی دوبارهٔ Finder', 'وقتی پنجره‌ها یا دسکتاپ گیر کرده کمک می‌کند'] },
    checks: { gatekeeper: ['Gatekeeper', 'برنامه‌ها را پیش از باز شدن بررسی می‌کند', 'برنامه‌های ناشناس بدون بررسی باز می‌شوند'], sip: ['محافظت از هستهٔ سیستم (SIP)', 'برنامه‌ها نمی‌توانند macOS را تغییر دهند', 'خاموش است'], filevault: ['FileVault', 'هارد رمزگذاری شده', 'هارد رمزگذاری نشده'], signatures: ['XProtect', 'فهرست بدافزارها تازه است', 'فهرست بدافزارها قدیمی است'], firewall: ['فایروال', 'روشن است', 'خاموش است'], updates: ['به‌روزرسانی macOS', 'مک به‌روز است', 'به‌روزرسانی منتظر است یا بررسی خاموش است'] },
    sort: { place: { system: 'این پوشه مال macOS یا برنامه‌هاست. فایل‌هایش باید سر جایشان بمانند.' } },
  },
};

// renamed gives the same table with the other names in every text, also in those a function makes.
const renamed = (v, words) => (typeof v === 'string' ? words.reduce((s, [a, b]) => s.replace(a, b), v)
  : typeof v === 'function' ? (...a) => renamed(v(...a), words)
    : Array.isArray(v) ? v.map((x) => renamed(x, words))
      : v && typeof v === 'object' ? Object.fromEntries(Object.entries(v).map(([k, x]) => [k, renamed(x, words)])) : v);
const plain = (v) => v && typeof v === 'object' && !Array.isArray(v);
const laid = (a, b) => { const o = { ...a }; for (const k of Object.keys(b)) o[k] = plain(b[k]) && plain(a[k]) ? laid(a[k], b[k]) : b[k]; return o; };
export const onMac = (table, lang) => laid(renamed(table, WORDS[lang]), OWN[lang]);
