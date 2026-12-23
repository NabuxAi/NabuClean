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
  downloads: ['ChromeSetup.exe', 'invoice-archive.zip', 'node-v22.msi', 'fonts.zip', 'Figma.exe'].map((n, i) => ({ path: path(`Downloads\\${n}`), bytes: (420 - i * 71) * MB, mtime: now - (300 - i * 20) * day })),
};
const cloudFiles = (root, n) => Array.from({ length: n }, (_, i) => ({ path: `${root}\\${['Videos\\Summer trip.mp4', 'Work\\Brand Book.pdf', 'Photos\\IMG_4471.HEIC', 'Archive\\site-2024.zip', 'Slides\\Pitch.pptx'][i % 5].replace('.', i > 4 ? ` ${i}.` : '.')}`, bytes: (4.1 * GB) / (i + 1.4), mtime: now - (i * 9 + 40) * day }));
const cloud = { bytes: 21.7 * GB, accounts: [{ id: 'onedrive', name: 'OneDrive', path: path('OneDrive'), local: 18.4 * GB, count: 4210, files: cloudFiles('C:\\Users\\Me\\OneDrive', 26) }, { id: 'gdrive', name: 'Google Drive', path: 'G:\\My Drive', local: 3.3 * GB, count: 214, files: cloudFiles('G:\\My Drive', 9) }] };
const lensTree = {
  'C:\\': [['Users', 212, 1], ['Program Files', 88, 1], ['Windows', 41, 1], ['ProgramData', 19, 1], ['Games', 64, 1], ['pagefile.sys', 12, 0], ['Projects', 33, 1], ['Recovery', 2, 1]],
  'C:\\Users': [['Me', 209, 1], ['Public', 3, 1]],
  'C:\\Users\\Me': [['Old phone backup.zip', 47.6, 0], ['Installers.zip', 11.1, 0], ['Photos 2019', 10.9, 1], ['Game recordings', 9.4, 1], ['Birthday', 4.8, 1], ['Trip part 2.mp4', 4.6, 0], ['Trip part 1.mp4', 4.4, 0], ['Voice notes.zip', 2.3, 0], ['Downloads', 31, 1], ['AppData', 74, 1]],
};
const icon = null;
export const demo = {
  emit: () => {},
  jobs: {},
  async call(m, a) {
    if (m === 'Info') return { os: 'Windows 11', build: 26100, elevated: false, transparent: true, version: '1.0.1', drives: [{ id: 'C:\\', letter: 'C:', label: 'Windows', total: 999 * GB, free: 77 * GB, kind: 'SSD' }, { id: 'D:\\', letter: 'D:', label: 'Work', total: 2600 * GB, free: 647 * GB, kind: 'HDD' }, { id: 'E:\\', letter: 'E:', label: 'Media', total: 2700 * GB, free: 181 * GB, kind: 'HDD' }] };
    if (m === 'Settings') return JSON.parse(localStorage.getItem('nc-demo') || '{}');
    if (m === 'SaveSettings') { localStorage.setItem('nc-demo', JSON.stringify(a)); return a; }
    if (m === 'News') return { state: new URLSearchParams(location.search).get('news') || '', version: '1.1.0', notes: { en: 'Faster.', fa: 'سریع‌تر.' }, pct: 0.42 };
    if (m === 'Facts') return { version: '1.0.1', windows: 'Windows 11 Pro', build: '26300.1200', cpu: 'Intel(R) Core(TM) i7-10700 CPU @ 2.90GHz', cores: 8, threads: 16, memory: 32, graphics: ['NVIDIA GeForce RTX 3070', 'Intel(R) UHD Graphics 630'], drives: [{ kind: 'nvme', size: 1000 }, { kind: 'hdd', size: 8001 }], screen: '1920x1080', scale: 100, laptop: false, lang: 'fa', region: 'IR' };
    if (m === 'LookForUpdate') { demo.emit({ type: 'news', result: { state: 'asking' } }); setTimeout(() => demo.emit({ type: 'news', result: { state: 'current' } }), 900); return {}; }
    if (m === 'Activity') return { total: 214.6 * GB, month: 62.3 * GB, entries: [['cleanup', 14.9, 0], ['clutter', 6.1, 2], ['performance', 0, 2], ['lens', 47.6, 9], ['cleanup', 9.4, 16], ['cloud', 11.2, 23]].map(([mod, g, d], i) => ({ id: i, module: mod, bytes: g * GB, count: 1200 - i * 77, time: now - d * day - i * 3000 })) };
    if (m === 'List') return { files: Array.from({ length: 40 }, (_, i) => ({ path: path(`AppData\\Local\\Temp\\cache_${i}.tmp`), bytes: (90 - i * 2) * MB })) };
    if (m === 'LensOpen') {
      const p = a.path.replace(/\\$/, '') + (a.path.length < 4 ? '\\' : '');
      const l = lensTree[p] || Array.from({ length: 7 }, (_, i) => [`Folder ${i + 1}`, 9 - i, 1]);
      return { path: p, bytes: l.reduce((s, x) => s + x[1] * GB, 0), count: l.length, items: l.map(([n, g, d]) => ({ name: n, path: `${p.replace(/\\$/, '')}\\${n}`, bytes: g * GB, dir: !!d, count: d ? 211 : 1, mtime: now - 90 * day })).sort((x, y) => y.bytes - x.bytes) };
    }
    if (m === 'Start') { this.run(a); return {}; }
    if (m === 'Stop') { this.jobs[a.job] = 'stop'; return {}; }
    return {};
  },
  async run({ job, kind, module, args }) {
    const files = ['Adobe\\Common\\Media Cache\\a1.pek', 'CrashDumps\\game.exe.4120.dmp', 'chrome_shutdown_ms.txt', 'NVIDIA Corporation\\DXCache\\a91f.bin', 'thumbcache_1280.db', 'node_modules.cache', 'WER7F21.tmp.dmp', 'f_00a91c', 'setup-2026-11-04.log'];
    const speed = Number(new URLSearchParams(location.search).get('speed') || 1);
    const steps = Math.round((kind === 'run' ? 34 : 26) / speed);
    const ids = (args && args.items) || [];
    for (let i = 1; i <= steps; i++) {
      await new Promise((r) => setTimeout(r, 90));
      if (this.jobs[job]) { this.emit({ job, type: 'done', stopped: true }); return; }
      const e = { job, type: 'progress', pct: i / steps, path: files[(i * 7) % files.length], bytes: cleanup.recommended * (i / steps), count: i * 1200 };
      if (kind === 'run' && ids.length) { const k = Math.min(ids.length - 1, Math.floor((i / steps) * ids.length)); e.item = ids[k]; e.itemPct = (i / steps) * ids.length - k; e.finished = ids.slice(0, k); }
      this.emit(e);
    }
    const res = { cleanup, protection, performance: performance_, apps, clutter, cloud, lens: { path: (args && args.path) || 'C:\\' } }[module];
    this.emit({ job, type: 'done', result: kind === 'run' ? { bytes: args.bytes || 19.2 * GB, count: ids.length || 1, items: ids, failed: [], skipped: 12 } : JSON.parse(JSON.stringify(res)) });
  },
};
export { icon };
