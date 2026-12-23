// Builds the website into dist/: two pages, one style, one script and the media, every file with its hash in the name.
import { build } from 'esbuild';
import crypto from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';

const root = path.dirname(new URL(import.meta.url).pathname);
const dist = path.join(root, 'dist'), out = path.join(dist, 's');
fs.rmSync(dist, { recursive: true, force: true });
fs.mkdirSync(out, { recursive: true });

// media of the site, and the films of the 3D objects that the program itself uses
const names = {};
const from = [path.join(root, 'media'), path.join(root, 'fonts'), path.join(root, '../ui/art')];
for (const dir of from) for (const f of fs.readdirSync(dir)) {
  if (f.startsWith('.') || names[f]) continue;
  const data = fs.readFileSync(path.join(dir, f));
  const h = crypto.createHash('sha256').update(data).digest('hex').slice(0, 8);
  const ext = path.extname(f);
  names[f] = { url: `/s/${path.basename(f, ext)}.${h}${ext}`, data };
}
const used = new Set();
const media = (n) => { if (!names[n]) { console.warn('missing media:', n); return `/s/${n}`; } used.add(n); return names[n].url; };

const res = await build({
  entryPoints: { page: path.join(root, 'page/js/main.js'), style: path.join(root, 'page/page.css'), admin: path.join(root, 'page/js/admin.js'), adminstyle: path.join(root, 'page/admin.css') },
  outdir: out, entryNames: '[name].[hash]', bundle: true, minify: true, format: 'esm', target: ['chrome111', 'firefox113', 'safari16.4'],
  metafile: true, logLevel: 'warning', external: ['/s/*'],
  plugins: [{
    name: 'fonts',
    setup(b) { b.onLoad({ filter: /page[\\/]\w+\.css$/ }, (a) => ({ loader: 'css', contents: fs.readFileSync(a.path, 'utf8').replace(/url\("\.\.\/fonts\/([^"]+)"\)/g, (_, f) => `url("${media(f)}")`) })); },
  }],
});
const made = (name, ext) => `/s/${Object.keys(res.metafile.outputs).map((f) => path.basename(f)).find((f) => f.startsWith(`${name}.`) && f.endsWith(ext))}`;
const js = made('page', '.js'), css = made('style', '.css');

const { page } = await import(`./page/page.mjs?${Date.now()}`);
const { LANGS } = await import(`./page/text.mjs?${Date.now()}`);
const { privacy } = await import(`./page/privacy.mjs?${Date.now()}`);
const { admin } = await import(`./page/admin.mjs?${Date.now()}`);
for (const [l, t] of Object.entries(LANGS)) fs.writeFileSync(path.join(dist, `${l}.html`), page(t, { js, css, media }));
for (const [n, html] of Object.entries(privacy({ css, media }))) fs.writeFileSync(path.join(dist, `${n}.html`), html);
fs.writeFileSync(path.join(dist, 'admin.html'), admin({ js: made('admin', '.js'), css: made('adminstyle', '.css'), media }));
for (const n of used) if (names[n]) fs.writeFileSync(path.join(out, path.basename(names[n].url)), names[n].data);
const size = (d) => fs.readdirSync(d, { withFileTypes: true }).reduce((s, f) => s + (f.isDirectory() ? size(path.join(d, f.name)) : fs.statSync(path.join(d, f.name)).size), 0);
console.log('dist', (size(dist) / 1e6).toFixed(2), 'MB,', used.size, 'media files,', 'script', (fs.statSync(path.join(dist, js)).size / 1e3).toFixed(1), 'kB, style', (fs.statSync(path.join(dist, css)).size / 1e3).toFixed(1), 'kB');
