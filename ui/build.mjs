// Bundles the interface into dist/. Lengths in style.css are written for a 1200x720 window
// and turned into rem, so the whole window scales together (1rem = 16px at 1200x720).
// With --mac it becomes the interface for a Mac: other words, no page "Windows", films in Apple's format.
import { build, context } from 'esbuild';
import fs from 'node:fs';
import path from 'node:path';
import { spawnSync } from 'node:child_process';

const root = path.dirname(new URL(import.meta.url).pathname);
const dist = path.join(root, 'dist');
const watch = process.argv.includes('--watch');
const mac = process.argv.includes('--mac');

// The see-through films once more in the only format the web view of a Mac can show (HEVC with alpha). Making them takes
// a Mac with ffmpeg, and the colours have to be multiplied by the alpha; they are kept, so it happens once. Without them the still pictures are shown.
function films() {
  const kept = path.join(root, 'art-mac');
  fs.mkdirSync(kept, { recursive: true });
  for (const f of fs.readdirSync(path.join(root, 'art')).filter((n) => n.endsWith('.webm') && n !== 'windows.webm')) {
    const from = path.join(root, 'art', f), to = path.join(kept, f.replace('.webm', '.mov'));
    if (!fs.existsSync(to)) {
      const r = spawnSync('ffmpeg', ['-v', 'error', '-y', '-c:v', 'libvpx-vp9', '-i', from, '-vf', 'format=gbrap,premultiply=inplace=1', '-c:v', 'hevc_videotoolbox', '-allow_sw', '1', '-q:v', '55', '-alpha_quality', '0.8', '-tag:v', 'hvc1', '-pix_fmt', 'bgra', to], { stdio: 'inherit' });
      if (r.status !== 0) { fs.rmSync(to, { force: true }); console.warn(`no film for ${f}`); continue; }
    }
    fs.copyFileSync(to, path.join(dist, 'art', path.basename(to)));
  }
}

const pxToRem = {
  name: 'px-to-rem',
  setup(b) {
    b.onLoad({ filter: /style\.css$/ }, async (a) => {
      let css = await fs.promises.readFile(a.path, 'utf8');
      css = css.replace(/(^|[^\w#.-])(-?\d*\.?\d+)px\b(?!\s*\/\*\s*keep)/g, (m, pre, n) => {
        const v = parseFloat(n);
        if (Math.abs(v) <= 1) return m;                       // hairlines stay hairlines
        return `${pre}${+(v / 16).toFixed(5)}rem`;
      });
      return { contents: css, loader: 'css' };
    });
  },
};

const opts = {
  entryPoints: { app: path.join(root, 'src/main.jsx') },
  outdir: dist,
  bundle: true,
  minify: !watch,
  sourcemap: watch,
  target: mac ? 'safari16.4' : 'chrome110',
  jsx: 'automatic',
  jsxImportSource: 'preact',
  loader: { '.woff2': 'file', '.webm': 'file', '.webp': 'file', '.svg': 'dataurl' },
  assetNames: 'a/[name]-[hash]',
  define: { 'process.env.NODE_ENV': '"production"', 'process.env.PLATFORM': mac ? '"mac"' : '"windows"' },
  plugins: [pxToRem],
  logLevel: 'warning',
};

fs.rmSync(dist, { recursive: true, force: true });
fs.mkdirSync(dist, { recursive: true });
fs.copyFileSync(path.join(root, 'index.html'), path.join(dist, 'index.html'));
fs.copyFileSync(path.join(root, 'licenses.txt'), path.join(dist, 'licenses.txt'));
for (const d of ['art', 'sound']) fs.cpSync(path.join(root, d), path.join(dist, d), { recursive: true, filter: (p) => !(mac && /\.webm$|windows\.webp$/.test(p)) });
if (mac) films();
if (watch) {
  const c = await context(opts);
  await c.watch();
  console.log('watching');
} else {
  await build(opts);
  const size = (d) => fs.readdirSync(d, { withFileTypes: true }).reduce((s, e) => s + (e.isDirectory() ? size(path.join(d, e.name)) : fs.statSync(path.join(d, e.name)).size), 0);
  console.log('dist', (size(dist) / 1e6).toFixed(2), 'MB');
}
