// Looks at the page without the service: node tools/serve.mjs [port]
import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';

const dist = path.join(path.dirname(new URL(import.meta.url).pathname), '../dist');
const fill = { download: '/download', sha: '8a35547619bc6fdc451a4c6b9d82d33de87bc7bfbda71d545c6e838f5fb6e6c1', origin: '', canonical: '/', site_en: '/en', site_fa: '/fa' };
const type = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript', '.css': 'text/css', '.webp': 'image/webp', '.webm': 'video/webm', '.png': 'image/png', '.jpg': 'image/jpeg', '.woff2': 'font/woff2', '.reel': 'application/octet-stream' };
http.createServer((q, r) => {
  const p = new URL(q.url, 'http://x').pathname;
  if (p === '/' || p === '/en' || p === '/fa') {
    const l = p === '/fa' ? 'fa' : 'en', D = '۰۱۲۳۴۵۶۷۸۹';
    const num = (s) => (l === 'fa' ? s.replace(/\d/g, (d) => D[d]).replace(/\./g, '٫') : s);
    const html = fs.readFileSync(path.join(dist, `${l}.html`), 'utf8').replace(/\{(\w+)\}/g, (m, k) => (k === 'version' ? num('1.0.1') : k === 'size' ? (l === 'fa' ? '۱۹ مگابایت' : '19 MB') : k in fill ? fill[k] : m));
    r.writeHead(200, { 'content-type': type['.html'] }); r.end(html); return;
  }
  const f = path.join(dist, path.normalize(p));
  if (!f.startsWith(dist) || !fs.existsSync(f) || fs.statSync(f).isDirectory()) { r.writeHead(404); r.end('no'); return; }
  const size = fs.statSync(f).size, m = /bytes=(\d+)-(\d*)/.exec(q.headers.range || '');
  const h = { 'content-type': type[path.extname(f)] || 'application/octet-stream', 'accept-ranges': 'bytes' };
  if (m) { const a = +m[1], b = m[2] ? +m[2] : size - 1; r.writeHead(206, { ...h, 'content-range': `bytes ${a}-${b}/${size}`, 'content-length': b - a + 1 }); fs.createReadStream(f, { start: a, end: b }).pipe(r); return; }
  r.writeHead(200, { ...h, 'content-length': size }); fs.createReadStream(f).pipe(r);
}).listen(+process.argv[2] || 7801, '127.0.0.1', () => console.log('ready'));
