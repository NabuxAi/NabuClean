// Sample data for looking at the interface in a plain browser (?demo). The app itself never uses it.
const GB = 1e9, MB = 1e6, now = Math.floor(Date.now() / 1000), day = 86400;
const it = (id, bytes, count, o = {}) => ({ id, bytes, count, selected: true, ...o });
const cleanup = {
  bytes: 35.4 * GB, recommended: 14.9 * GB, count: 48211,
  groups: [
    { id: 'system', items: [it('user_temp', 6.2 * GB, 21840, { note: 'recent' }), it('crash', 3.1 * GB, 42), it('shader', 2.4 * GB, 5120), it('thumbs', 412 * MB, 36), it('inet', 188 * MB, 2210), it('logs', 96 * MB, 310, { admin: true }), it('update', 1.9 * GB, 890, { admin: true }), it('leftover', 1.2 * GB, 1400, { selected: false })] },
    { id: 'browser', items: [it('app:Google Chrome', 1.3 * GB, 9211, { name: 'Google Chrome' }), it('app:Microsoft Edge', 420 * MB, 3400, { name: 'Microsoft Edge' }), it('app:Firefox', 210 * MB, 980, { name: 'Firefox' })] },
    { id: 'apps', items: [it('app:Discord', 640 * MB, 2210, { name: 'Discord' }), it('app:Spotify', 1.1 * GB, 4100, { name: 'Spotify' }), it('app:VS Code', 380 * MB, 1310, { name: 'VS Code' })] },
    { id: 'dev', items: [it('npm', 2.8 * GB, 88210, { selected: false, note: 'again' }), it('pip', 1.4 * GB, 5120, { selected: false, note: 'again' }), it('gradle', 3.3 * GB, 21200, { selected: false, note: 'again' })] },
    { id: 'bins', items: [it('bin:C', 11.2 * GB, 311, { drive: 'C:', selected: false, note: 'bin' }), it('bin:D', 7.3 * GB, 88, { drive: 'D:', selected: false, note: 'bin' })] },
  ],
};
const protection = {
  warnings: 2, lastQuick: now - 3 * day, threats: [],
  checks: [{ id: 'antivirus', state: 'ok' }, { id: 'signatures', state: 'ok', value: now - day }, { id: 'threats', state: 'ok' }, { id: 'firewall', state: 'ok' }, { id: 'uac', state: 'ok' }, { id: 'smartscreen', state: 'ok' }, { id: 'updates', state: 'ok', value: now - 5 * day }, { id: 'reboot', state: 'warn' }],
  disks: [{ name: 'Samsung SSD 970', kind: 'SSD', size: 1000 * GB, letters: ['C:'], state: 'ok', errors: 0 }, { name: 'WDC WD10EZEX', kind: 'HDD', size: 1000 * GB, letters: ['G:', 'H:'], state: 'bad', errors: 214 }, { name: 'Seagate ST4000DM004', kind: 'HDD', size: 4000 * GB, letters: ['D:', 'E:', 'F:'], state: 'ok', errors: 0 }],
  recent: { count: 21, bytes: 48e3 },
};
const performance_ = {
  recommended: ['dns', 'trim', 'icons', 'sigs', 'store'],
  tasks: [{ id: 'dns', recommended: true }, { id: 'trim', recommended: true, admin: true }, { id: 'icons', recommended: true }, { id: 'sigs', recommended: true }, { id: 'store', recommended: true }, { id: 'component', admin: true }, { id: 'explorer' }, { id: 'sfc', admin: true }],
  startup: ['Discord', 'Steam', 'Spotify', 'OneDrive', 'Docker Desktop'].map((n, i) => ({ id: `s${i}`, name: n, publisher: '', enabled: i !== 2, command: `C:\\Program Files\\${n}\\${n}.exe` })),
  processes: [['Google Chrome', 2.9, 6, 31], ['Ollama', 2.2, 2, 2], ['Visual Studio Code', 1.4, 3, 14], ['Discord', 0.7, 1, 6], ['Telegram', 0.4, 0, 1]].map(([n, g, c, k]) => ({ id: n, name: n, bytes: g * GB, cpu: c, count: k })),
  uptime: 3 * day + 4000, memory: { total: 34.2 * GB, used: 19.8 * GB },
};
const names = ['Adobe Photoshop 2026', 'Visual Studio Community', 'Blender', 'Google Chrome', 'Telegram Desktop', 'Discord', 'Steam', 'Docker Desktop', 'OBS Studio', '7-Zip', 'VLC media player', 'Node.js', 'Git', 'Notepad++', 'Figma'];
const apps = {
  apps: names.map((n, i) => ({ id: `a${i}`, name: n, publisher: ['Adobe Inc.', 'Microsoft', 'Blender Foundation', 'Google LLC'][i] || 'Publisher', version: `${20 - i}.${i}.1`, bytes: [4.8, 12.1, 1.1, 0.6, 0.3, 0.4, 1.9, 3.3, 0.4, 0.01, 0.2, 0.1, 0.4, 0.02, 0.4][i] * GB, installed: now - i * 40 * day })),
  updates: names.slice(3, 8).map((n, i) => ({ id: `u.${i}`, name: n, current: `1${i}.0.2`, available: `1${i}.2.0`, selected: true })),
};
const path = (s) => `C:\\Users\\Me\\${s}`;
const clutter = {
  bytes: 27.4 * GB, dupCount: 895, roots: [path('Desktop'), path('Documents'), path('Downloads'), path('Pictures'), path('Videos')],
  dups: Array.from({ length: 24 }, (_, i) => ({ id: `d${i}`, size: (900 - i * 34) * MB, files: [{ path: path(`Pictures\\Trip\\IMG_96${10 + i}.JPG`), mtime: now - 400 * day }, { path: path(`Downloads\\IMG_96${10 + i} copy.JPG`), mtime: now - 30 * day }] })),
  large: ['Videos\\Wedding 4K.mp4', 'Downloads\\ubuntu-24.04.iso', 'Documents\\Backup 2023.zip', 'Desktop\\Game capture.mp4', 'Videos\\Screen 2024-02.mkv'].map((n, i) => ({ path: path(n), bytes: (18 - i * 3.3) * GB, mtime: now - (900 - i * 90) * day })),
  folders: [['Pictures\\Trip 2023', 'Downloads\\Phone backup\\Trip 2023', 214, 1.9], ['Documents\\University', 'Desktop\\Old laptop\\University', 388, 0.8], ['Pictures\\Wallpapers', 'Downloads\\Wallpapers', 46, 0.3]].map(([a, b, n, g]) => ({ id: `f:${a}`, files: n, bytes: g * GB, folders: [{ path: path(a) }, { path: path(b) }] })),
  alike: [{ a: path('Pictures\\Camera Roll'), b: path('Downloads\\Phone backup\\DCIM'), same: 1184, bytes: 5.9 * GB, files: [1400, 1610] }, { a: path('Music\\Albums'), b: path('Desktop\\Old laptop\\Music'), same: 96, bytes: 0.9 * GB, files: [340, 121] }],
  downloads: ['ChromeSetup.exe', 'invoice-archive.zip', 'node-v22.msi', 'fonts.zip', 'Figma.exe'].map((n, i) => ({ path: path(`Downloads\\${n}`), bytes: (420 - i * 71) * MB, mtime: now - (300 - i * 20) * day })),
};
const cloudFiles = (root, n) => Array.from({ length: n }, (_, i) => ({ path: `${root}\\${['Videos\\Summer trip.mp4', 'Work\\Brand Book.pdf', 'Photos\\IMG_4471.HEIC', 'Archive\\site-2024.zip', 'Slides\\Pitch.pptx'][i % 5].replace('.', i > 4 ? ` ${i}.` : '.')}`, bytes: (4.1 * GB) / (i + 1.4), mtime: now - (i * 9 + 40) * day }));
const cloud = { bytes: 21.7 * GB, accounts: [{ id: 'onedrive', name: 'OneDrive', path: path('OneDrive'), local: 18.4 * GB, count: 4210, files: cloudFiles('C:\\Users\\Me\\OneDrive', 26) }, { id: 'gdrive', name: 'Google Drive', path: 'G:\\My Drive', local: 3.3 * GB, count: 214, files: cloudFiles('G:\\My Drive', 9) }] };
const lensTree = {
  'C:\\': [['Users', 212, 1], ['Program Files', 88, 1], ['Windows', 41, 1], ['ProgramData', 19, 1], ['Games', 64, 1], ['pagefile.sys', 12, 0], ['Projects', 33, 1], ['Recovery', 2, 1]],
  'C:\\Users': [['Me', 209, 1], ['Public', 3, 1]],
  'C:\\Users\\Me': [['Old phone backup.zip', 47.6, 0], ['Installers.zip', 11.1, 0], ['Photos 2019', 10.9, 1], ['Game recordings', 9.4, 1], ['Birthday', 4.8, 1], ['Trip part 2.mp4', 4.6, 0], ['Trip part 1.mp4', 4.4, 0], ['Voice notes.zip', 2.3, 0], ['Downloads', 31, 1], ['AppData', 74, 1]],
};
// loose files as they gather in a downloads folder, and what a language model makes of them
const loose = {
  en: [['Bills', 0, ['Electricity bill March.pdf', 'Electricity bill April.pdf', 'Internet invoice 2026-04.pdf', 'Water 2026 Q1.pdf', 'Rent receipt May.pdf', 'Insurance car 2026.pdf']], ['Trip to Istanbul', 0, ['Boarding pass IST.pdf', 'Hotel booking Istanbul.pdf', 'IMG_2041.JPG', 'IMG_2042.JPG', 'IMG_2043.JPG', 'IMG_2044.JPG', 'IMG_2045.JPG', 'Istanbul map.png', 'Travel insurance.pdf']], ['Python course', 0, ['python-lesson-01.mp4', 'python-lesson-02.mp4', 'python-lesson-03.mp4', 'exercises week 1.zip', 'python cheat sheet.pdf']], ['Job application', 0, ['CV final.docx', 'CV final 2.docx', 'Cover letter.docx', 'Portfolio 2026.pdf']], ['Screenshots', 1, ['Screenshot 2026-05-01 101122.png', 'Screenshot 2026-05-03 221540.png', 'Screenshot 2026-05-09 080312.png', 'Screenshot 2026-05-11 193001.png']], ['Installers', 1, ['ChromeSetup.exe', 'node-v22.msi', 'Figma.exe', 'obs-studio.exe', 'vlc-3.0.exe', '7z2409-x64.exe']], ['Music', 0, ['Evening Rain.mp3', 'Slow Morning.flac', 'Voice memo 14.m4a']], ['Fonts', 0, ['Vazirmatn.zip', 'Inter.zip', 'Playfair.zip']]],
  fa: [['قبض‌ها', 0, ['قبض برق فروردین.pdf', 'قبض برق اردیبهشت.pdf', 'فاکتور اینترنت.pdf', 'قبض آب بهار.pdf', 'رسید اجاره خرداد.pdf', 'بیمه ماشین ۱۴۰۵.pdf']], ['سفر استانبول', 0, ['بلیت استانبول.pdf', 'رزرو هتل استانبول.pdf', 'IMG_2041.JPG', 'IMG_2042.JPG', 'IMG_2043.JPG', 'IMG_2044.JPG', 'IMG_2045.JPG', 'نقشه استانبول.png', 'بیمه مسافرتی.pdf']], ['دوره پایتون', 0, ['python-lesson-01.mp4', 'python-lesson-02.mp4', 'python-lesson-03.mp4', 'تمرین هفته اول.zip', 'خلاصه پایتون.pdf']], ['رزومه و کار', 0, ['رزومه نهایی.docx', 'رزومه نهایی ۲.docx', 'نامه درخواست کار.docx', 'نمونه کار ۱۴۰۵.pdf']], ['اسکرین‌شات‌ها', 1, ['Screenshot 2026-05-01 101122.png', 'Screenshot 2026-05-03 221540.png', 'Screenshot 2026-05-09 080312.png', 'Screenshot 2026-05-11 193001.png']], ['فایل‌های نصب', 1, ['ChromeSetup.exe', 'node-v22.msi', 'Figma.exe', 'obs-studio.exe', 'vlc-3.0.exe', '7z2409-x64.exe']], ['موسیقی', 0, ['باران عصر.mp3', 'صبح آرام.flac', 'یادداشت صوتی ۱۴.m4a']], ['فونت‌ها', 0, ['Vazirmatn.zip', 'Inter.zip', 'Playfair.zip']]],
};
const weight = (n) => (/mp4$/.test(n) ? 412 : /zip|exe|msi$/.test(n) ? 64 : /JPG$/.test(n) ? 4.6 : /mp3|flac|m4a$/.test(n) ? 11 : 0.7) * MB;
const ref = (folder, n, i) => ({ path: `${path(folder)}\\${n}`, bytes: Math.round(weight(n) * (1 + (i % 5) * 0.13)), mtime: now - (i * 6 + 9) * day });
const kinds = { pictures: /JPG|png$/, videos: /mp4$/, documents: /pdf|docx$/, archives: /zip$/, programs: /exe|msi$/, music: /mp3|flac|m4a$/ };
function sortDemo(a) {
  const l = loose[a.lang] || loose.en;
  const all = l.flatMap((f) => f[2]);
  const rest = [ref('Downloads', 'x81.dat', 3), ref('Downloads', 'untitled', 5)];
  const folders = a.way === 'kind' ? Object.entries(kinds).map(([k, m]) => ({ kind: k, files: all.filter((n) => m.test(n)).map((n, i) => ref('Downloads', n, i)) })) : l.map(([name, exists, files]) => ({ name, exists: !!exists, files: files.map((n, i) => ref('Downloads', n, i)) }));
  return { path: a.path || path('Downloads'), count: all.length + 2, way: a.way, folders: folders.sort((x, y) => y.files.length - x.files.length), rest };
}
function mergeDemo(a) {
  const into = a.path, other = a.roots.filter((x) => x !== into);
  const line = (f, i, o) => ({ path: `${other[i % other.length]}\\${f}`, to: `${into}\\${o || f}`, bytes: (5.2 - (i % 9) * 0.4) * MB, mtime: now - (i * 3 + 200) * day });
  const pic = (n) => `2024\\IMG_${1200 + n}.JPG`;
  const same = Array.from({ length: 60 }, (_, i) => line(pic(i), i)), moves = Array.from({ length: 80 }, (_, i) => line(pic(400 + i), i));
  const both = Array.from({ length: 7 }, (_, i) => line(`2023\\IMG_${300 + i}.JPG`, i, `2023\\IMG_${300 + i} (2023-08-1${i}).JPG`));
  return { into, folders: a.roots.map((p, i) => ({ path: p, files: 1400 - i * 390, bytes: (9.8 - i * 2.7) * GB })), same, sameCount: 1184, sameBytes: 5.9 * GB, both, bothCount: 7, moves, moveCount: 426, moveBytes: 2.1 * GB, left: 0, need: 0, room: 77 * GB };
}

// the page Windows: a PC as many people have it, a year after they bought it
const at = (d, h) => now - d * day + h * 3600;
const windows = {
  bytes: 72.2 * GB,
  switches: [['start_ads', 'ads', 0, 1], ['silent_apps', 'ads', 0, 1], ['lock_ads', 'ads', 0, 1], ['settings_ads', 'ads', 1, 1], ['tips', 'ads', 0, 1], ['explorer_ads', 'ads', 0, 1], ['search_ads', 'ads', 0, 1, 'explorer'], ['search_web', 'ads', 0, 1, 'explorer'],
    ['ad_id', 'privacy', 0, 1], ['telemetry', 'privacy', 0, 1], ['tailored', 'privacy', 1, 1], ['typing', 'privacy', 0, 1], ['activity_feed', 'privacy', 0, 1], ['sharing', 'privacy', 0, 1], ['feedback', 'privacy', 1, 1], ['languages', 'privacy', 0, 1], ['launches', 'privacy', 0, 0],
    ['recall', 'ai', 0, 1], ['click_to_do', 'ai', 0, 1], ['copilot', 'ai', 0, 0], ['ai_apps', 'ai', 0, 0],
    ['extensions', 'comfort', 1, 0, 'explorer'], ['old_menu', 'comfort', 0, 0, 'explorer'], ['end_task', 'comfort', 0, 0], ['taskbar_left', 'comfort', 0, 0], ['widgets', 'comfort', 0, 0, 'explorer'], ['this_pc', 'comfort', 1, 0], ['sticky_keys', 'comfort', 0, 0, 'windows'], ['game_dvr', 'comfort', 0, 0], ['edge_idle', 'comfort', 0, 0], ['long_paths', 'comfort', 0, 0, 'windows']].map(([id, group, on, want, after]) => ({ id, group, on: !!on, want: !!want, after })),
  squeeze: [['Cyberpunk 2077', 1, 78.2, 9.1], ['Baldur’s Gate 3', 1, 146.3, 14.8], ['Adobe Photoshop 2026', 0, 4.8, 2.1], ['Visual Studio Community', 0, 12.1, 5.9], ['Blender 5.0', 0, 1.1, 0.6], ['Unreal Engine 5.6', 0, 41.7, 11.3], ['DaVinci Resolve', 0, 5.4, 2.2]].map(([n, g, s, b]) => ({ id: `zip:${n.toLowerCase()}`, name: n, path: g ? `D:\\Games\\${n}` : `C:\\Program Files\\${n}`, game: !!g, size: s * GB, bytes: b * GB, done: n === 'Blender 5.0', open: n === 'DaVinci Resolve' })),
  space: [{ id: 'drv:oem42.inf', kind: 'driver', name: 'NVIDIA', detail: 'Display · nv_dispi.inf', path: 'C:\\Windows\\System32\\DriverStore', bytes: 1.7 * GB, size: 1.7 * GB, want: true, time: now - 420 * day }, { id: 'drv:oem17.inf', kind: 'driver', name: 'Realtek', detail: 'Media · hdxrt.inf', bytes: 0.3 * GB, size: 0.3 * GB, want: true, time: now - 700 * day },
    { id: 'disk:ubuntu', kind: 'linux', name: 'Ubuntu-24.04', path: path('AppData\\Local\\wsl\\ext4.vhdx'), bytes: 18.4 * GB, size: 41.2 * GB }, { id: 'disk:docker', kind: 'docker', name: 'Docker', path: path('AppData\\Local\\Docker\\wsl\\disk\\docker_data.vhdx'), bytes: 0, size: 22.6 * GB, busy: true },
    { id: 'sleep', kind: 'sleep', name: '', path: 'C:\\hiberfil.sys', bytes: 6.4 * GB, size: 6.4 * GB }, { id: 'restore', kind: 'restore', name: '', bytes: 0, size: 9.8 * GB, fixed: true }, { id: 'search', kind: 'search', name: '', path: 'C:\\ProgramData\\Microsoft\\Search', bytes: 0, size: 11.8 * GB, fixed: true }],
  names: { adapter: 'Wi-Fi', auto: true, vpn: false, six: false, changed: false, locked: false, best: 'electro', list: [['now', 48, 0, 0, '192.168.1.1'], ['shecan', 19, 0, 0, '178.22.122.100'], ['electro', 12, 0, 0, '78.157.42.100'], ['radar', 0, 100, 0, '10.202.10.10'], ['403', 0, 100, 0, '10.202.10.202'], ['begzar', 23, 0, 0, '185.55.226.26'], ['cloudflare', 71, 0, 1, '1.1.1.1'], ['google', 88, 0, 1, '8.8.8.8'], ['quad9', 102, 0, 0, '9.9.9.9'], ['adguard', 96, 0, 0, '94.140.14.14'], ['opendns', 134, 12, 0, '208.67.222.222']].map(([id, ms, lost, bent, ip]) => ({ id, ms, lost, bent: !!bent, ips: [ip], now: id === 'now' })) },
  boots: { state: 'ok', list: [[31, 21, 19], [28, 20, 22], [26, 22, 18], [21, 24, 31], [18, 23, 27], [16, 22, 29], [12, 25, 41], [9, 23, 38], [7, 24, 33], [5, 22, 36], [3, 26, 44], [1, 24, 35]].map(([d, a, b]) => ({ time: at(d, (d * 5) % 9), desktop: a * 1000, quiet: b * 1000 })), cut: [],
    slow: [['Docker Desktop', 'Docker Inc.', 'app', 9, 11400], ['NVIDIA Display Container', 'NVIDIA', 'service', 7, 6200], ['Adobe Update Service', 'Adobe', 'service', 5, 4100], ['Realtek HD Audio', 'Realtek', 'driver', 3, 2300]].map(([name, maker, kind, count, extra]) => ({ name, maker, kind, count, extra })) },
  crashes: [{ id: 'b1', kind: 'blue', name: 'DRIVER_IRQL_NOT_LESS_OR_EQUAL', code: '0xD1', why: 'driver', count: 2, last: now - 4 * day }, { id: 'p1', kind: 'power', name: 'power', why: 'power', count: 1, last: now - 11 * day }, { id: 'a1', kind: 'app', name: 'Cyberpunk 2077', file: 'nvwgf2umx.dll', code: '0xc0000005', why: 'graphics', count: 5, last: now - 2 * day }, { id: 'a2', kind: 'app', name: 'Explorer', file: 'oldzip.dll', code: '0xc0000005', why: 'guest', count: 3, last: now - 6 * day }, { id: 'h1', kind: 'hang', name: 'Adobe Photoshop 2026', why: 'hang', count: 2, last: now - 9 * day }],
  menu: [['7-Zip', 'Igor Pavlov', ['files', 'folders']], ['WinRAR', 'win.rar GmbH', ['files', 'folders', 'drives']], ['VLC media player', 'VideoLAN', ['files', 'folders']], ['Visual Studio Code', 'Microsoft', ['files', 'folders', 'back']], ['Git', 'The Git Development Community', ['folders', 'back']], ['Dropbox', 'Dropbox, Inc.', ['files', 'folders']]].map(([name, maker, where], i) => ({ id: `m${i}`, name, maker, where, on: i !== 5 })).concat(['share', 'access', 'library', 'versions', 'cast'].map((known) => ({ id: known, name: '', where: known === 'library' ? ['folders'] : ['files', 'folders'], known, on: true }))),
  devices: [{ id: 'd1', name: '', class: '', code: 28, why: 'driver', search: 'https://www.catalog.update.microsoft.com/Search.aspx?q=PCI' }, { id: 'd2', name: 'Bluetooth Adapter', class: 'Bluetooth', code: 43, why: 'fault' }],
};
if (typeof window !== 'undefined' && window.NC_REAL) Object.assign(windows, window.NC_REAL);   // what a real PC answered, for looking at it
if (typeof location !== 'undefined' && new URLSearchParams(location.search).has('slow')) { apps.updates = []; apps.unknown = true; windows.later = 7; }   // a PC that is too busy to answer
if (typeof location !== 'undefined' && new URLSearchParams(location.search).has('plain')) {   // without administrator rights
  windows.switches.forEach((s) => { s.locked = /search_web|telemetry|activity_feed|sharing|recall|click_to_do|ai_apps|widgets|edge_idle|long_paths/.test(s.id); });
  windows.space.forEach((h) => { h.locked = !h.fixed; });
  windows.boots = { state: 'locked', list: [], cut: [], slow: [] };
  windows.names.locked = true;
}
const icon = null;
export const demo = {
  emit: () => {},
  jobs: {},
  async call(m, a) {
    if (m === 'Info') return { os: 'Windows 11', build: 26100, elevated: false, transparent: true, version: '1.1.0', drives: [{ id: 'C:\\', letter: 'C:', label: 'Windows', total: 999 * GB, free: 77 * GB, kind: 'SSD' }, { id: 'D:\\', letter: 'D:', label: 'Work', total: 2600 * GB, free: 647 * GB, kind: 'HDD' }, { id: 'E:\\', letter: 'E:', label: 'Media', total: 2700 * GB, free: 181 * GB, kind: 'HDD' }] };
    if (m === 'Settings') return JSON.parse(localStorage.getItem('nc-demo') || '{}');
    if (m === 'SaveSettings') { localStorage.setItem('nc-demo', JSON.stringify(a)); return a; }
    if (m === 'News') return { state: new URLSearchParams(location.search).get('news') || '', version: '1.1.0', notes: { en: 'Faster.', fa: 'سریع‌تر.' }, pct: 0.42 };
    if (m === 'Facts') return { version: '1.1.0', windows: 'Windows 11 Pro', build: '26300.1200', cpu: 'Intel(R) Core(TM) i7-10700 CPU @ 2.90GHz', cores: 8, threads: 16, memory: 32, graphics: ['NVIDIA GeForce RTX 3070', 'Intel(R) UHD Graphics 630'], drives: [{ kind: 'nvme', size: 1000 }, { kind: 'hdd', size: 8001 }], screen: '1920x1080', scale: 100, laptop: false, lang: 'fa', region: 'IR' };
    if (m === 'LookForUpdate') { demo.emit({ type: 'news', result: { state: 'asking' } }); setTimeout(() => demo.emit({ type: 'news', result: { state: 'current' } }), 900); return {}; }
    if (m === 'Activity') return { total: 214.6 * GB, month: 62.3 * GB, entries: [['cleanup', 14.9, 0], ['clutter', 6.1, 2], ['performance', 0, 2], ['lens', 47.6, 9], ['cleanup', 9.4, 16], ['cloud', 11.2, 23], ['sort', 0, 24], ['merge', 5.9, 25]].map(([mod, g, d], i) => ({ id: i, module: mod, undo: mod === 'sort' ? '1766480000000000' : '', undone: mod === 'merge', bytes: g * GB, count: 1200 - i * 77, time: now - d * day - i * 3000 })) };
    if (m === 'Places') return [['downloads', 'Downloads', 214], ['desktop', 'Desktop', 37], ['documents', 'Documents', 61]].map(([id, n, k]) => ({ id, path: path(n), files: k }));
    if (m === 'PickFolder') { const l = [path('Pictures\\Camera Roll'), path('Downloads\\Phone backup\\DCIM'), 'E:\\Old PC\\Photos']; this.picks = (this.picks || 0) + 1; return { path: l[(this.picks - 1) % 3] }; }
    if (m === 'List') return { files: Array.from({ length: 40 }, (_, i) => ({ path: path(`AppData\\Local\\Temp\\cache_${i}.tmp`), bytes: (90 - i * 2) * MB })) };
    if (m === 'LensOpen') {
      const p = a.path.replace(/\\$/, '') + (a.path.length < 4 ? '\\' : '');
      const l = lensTree[p] || Array.from({ length: 7 }, (_, i) => [`Folder ${i + 1}`, 9 - i, 1]);
      return { path: p, bytes: l.reduce((s, x) => s + x[1] * GB, 0), count: l.length, items: l.map(([n, g, d]) => ({ name: n, path: `${p.replace(/\\$/, '')}\\${n}`, bytes: g * GB, dir: !!d, count: d ? 211 : 1, mtime: now - 90 * day })).sort((x, y) => y.bytes - x.bytes) };
    }
    if (m === 'Elevate') return {};
    if (m === 'Explain') { await new Promise((r) => setTimeout(r, 900)); return { what: 'A folder in which the program keeps copies of what it has already loaded.', safe: ['yes', 'care', 'no'][a.name.length % 3], why: 'It is made again by itself, only the first start takes a little longer.' }; }
    if (m === 'Ask') { await new Promise((r) => setTimeout(r, 1200)); return { answer: 'Most of the room is taken by junk and by the Recycle Bin.\nEmpty the bin first, then look at the large files.', open: ['cleanup:bins', 'clutter:large'] }; }
    if (m === 'PickFile') return { path: path('Documents\\Thesis final.docx') };
    if (m === 'Holders') { await new Promise((r) => setTimeout(r, 700)); return { path: a.path, holders: this.quit ? [] : [{ id: '4711', name: 'Microsoft Word', path: 'C:\\Program Files\\Microsoft Office\\WINWORD.EXE', count: 1 }, { id: '812', name: 'Dropbox', path: 'C:\\Program Files\\Dropbox\\Dropbox.exe', count: 2, service: true }] }; }
    if (m === 'Quit') { this.quit = true; return {}; }
    if (m === 'Switch') { await new Promise((r) => setTimeout(r, 250)); return { refused: [], switches: windows.switches.filter((x) => a.ids.includes(x.id)).map((x) => ({ ...x, on: a.enabled })) }; }
    if (m === 'Menu') return windows.menu.map((x) => { if (a.ids.includes(x.id)) x.on = a.enabled; return { ...x }; });
    if (m === 'Names') { await new Promise((r) => setTimeout(r, 900)); return { ...windows.names, changed: a.id !== 'back', auto: a.id === 'back', list: windows.names.list.filter((x) => a.id === 'back' || x.id !== 'now').map((x) => ({ ...x, now: x.id === (a.id === 'back' ? 'now' : a.id) })) }; }
    if (m === 'Start') { this.run(a); return {}; }
    if (m === 'Stop') { this.jobs[a.job] = 'stop'; return {}; }
    return {};
  },
  async run({ job, kind, module, args }) {
    const files = ['Adobe\\Common\\Media Cache\\a1.pek', 'CrashDumps\\game.exe.4120.dmp', 'chrome_shutdown_ms.txt', 'NVIDIA Corporation\\DXCache\\a91f.bin', 'thumbcache_1280.db', 'node_modules.cache', 'WER7F21.tmp.dmp', 'f_00a91c', 'setup-2026-11-04.log'];
    const speed = Number(new URLSearchParams(location.search).get('speed') || 1);
    const steps = Math.round((kind === 'run' ? 34 : 26) / speed);
    const ids = (args && (args.items || (args.groups && args.groups.map((g) => g.name)))) || (module === 'merge' ? ['same', 'moves', 'empty'] : []);
    for (let i = 1; i <= steps; i++) {
      await new Promise((r) => setTimeout(r, 90));
      if (this.jobs[job]) { this.emit({ job, type: 'done', stopped: true }); return; }
      const e = { job, type: 'progress', pct: i / steps, path: files[(i * 7) % files.length], bytes: cleanup.recommended * (i / steps), count: i * 1200 };
      if (kind === 'run' && ids.length) { const k = Math.min(ids.length - 1, Math.floor((i / steps) * ids.length)); e.item = ids[k]; e.itemPct = (i / steps) * ids.length - k; e.finished = ids.slice(0, k); }
      this.emit(e);
    }
    const res = { cleanup, protection, performance: performance_, apps, windows, clutter, cloud, lens: { path: (args && args.path) || 'C:\\' }, sort: kind === 'scan' && module === 'sort' && sortDemo(args), merge: kind === 'scan' && module === 'merge' && mergeDemo(args) }[module];
    const moved = module === 'sort' ? { bytes: 0, count: args.groups ? args.groups.reduce((s, g) => s + g.files.length, 0) : 0, undo: '1766480000000001' } : module === 'merge' ? { bytes: 5.9 * GB, count: 1610, undo: '1766480000000002' } : module === 'tidy' ? { bytes: 0, count: 42 } : null;
    if (moved && kind !== 'scan') { this.emit({ job, type: 'done', result: { items: ids, failed: [], skipped: 0, ...moved } }); return; }
    this.emit({ job, type: 'done', result: kind === 'run' ? { bytes: args.bytes || 19.2 * GB, count: ids.length || 1, items: ids, failed: [], skipped: 12 } : JSON.parse(JSON.stringify(res)) });
  },
};
export { icon };
