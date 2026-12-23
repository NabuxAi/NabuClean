// Bundles the interface into dist/. Lengths in style.css are written for a 1200x720 window
// and turned into rem, so the whole window scales together (1rem = 16px at 1200x720).
import { build, context } from 'esbuild';
import fs from 'node:fs';
import path from 'node:path';

const root = path.dirname(new URL(import.meta.url).pathname);
const dist = path.join(root, 'dist');
const watch = process.argv.includes('--watch');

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
  target: 'chrome110',
  jsx: 'automatic',
  jsxImportSource: 'preact',
  loader: { '.woff2': 'file', '.webm': 'file', '.webp': 'file', '.svg': 'dataurl' },
  assetNames: 'a/[name]-[hash]',
  define: { 'process.env.NODE_ENV': '"production"' },
  plugins: [pxToRem],
  logLevel: 'warning',
};

fs.rmSync(dist, { recursive: true, force: true });
fs.mkdirSync(dist, { recursive: true });
fs.copyFileSync(path.join(root, 'index.html'), path.join(dist, 'index.html'));
fs.copyFileSync(path.join(root, 'licenses.txt'), path.join(dist, 'licenses.txt'));
for (const d of ['art', 'sound']) fs.cpSync(path.join(root, d), path.join(dist, d), { recursive: true });
if (watch) {
  const c = await context(opts);
  await c.watch();
  console.log('watching');
} else {
  await build(opts);
  const size = (d) => fs.readdirSync(d, { withFileTypes: true }).reduce((s, e) => s + (e.isDirectory() ? size(path.join(d, e.name)) : fs.statSync(path.join(d, e.name)).size), 0);
  console.log('dist', (size(dist) / 1e6).toFixed(2), 'MB');
}
