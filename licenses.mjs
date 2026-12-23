// Collects the licences of everything the program contains into ui/licenses.txt.  node licenses.mjs [program]
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';

const root = path.dirname(new URL(import.meta.url).pathname);
const run = (...a) => execFileSync('go', a, { cwd: root, encoding: 'utf8' });
const text = (dir) => {
  const f = fs.readdirSync(dir).find((n) => /^(licen[cs]e|copying|unlicense)/i.test(n));
  if (!f) throw new Error(`no licence in ${dir}`);
  return fs.readFileSync(path.join(dir, f), 'utf8').replace(/\r/g, '').trim();
};
const parts = [];
for (const [name, dir] of [['Inter (font)', '@fontsource-variable/inter'], ['Vazirmatn (font)', '@fontsource-variable/vazirmatn'], ['Preact', 'preact']]) parts.push([name, text(path.join(root, 'ui/node_modules', dir))]);
parts.push(['Go', text(run('env', 'GOROOT').trim())]);
const deps = run('version', '-m', process.argv[2] || 'out/NabuClean.exe').split('\n').map((l) => l.trim().split(/\s+/)).filter((l) => l[0] === 'dep');
for (const [, name, version] of deps) parts.push([`${name} ${version}`, text(run('list', '-m', '-f', '{{.Dir}}', name).trim())]);
const line = '-'.repeat(40);
fs.writeFileSync(path.join(root, 'ui/licenses.txt'), `NabuClean contains work of others. Thank you!\n\n${parts.map(([n, t]) => `${line}\n${n}\n${line}\n\n${t}\n`).join('\n')}`);
console.log(parts.length, 'licences');
