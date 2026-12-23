// Writes the shooting plans of record.mjs: node plans.mjs <folder> <folder with the pictures of the 3D objects>
import fs from 'node:fs';
import path from 'node:path';

const [, , out, loops] = process.argv;
fs.mkdirSync(out, { recursive: true });
const F = 1 / 30;
const span = (from, to, every) => { const l = []; for (let t = from; t < to - 1e-6; t += every) l.push(+(Math.round(t / F) * F).toFixed(4)); return l; };
const tidy = (l) => [...new Set(l.map((t) => Math.round(t / F)))].sort((a, b) => a - b).map((i) => +(i * F).toFixed(4));
const save = (name, plan) => fs.writeFileSync(path.join(out, `${name}.json`), JSON.stringify({ loops, ...plan, at: tidy(plan.at) }));

// The checkup from the first click to the end. Close pictures while things move, few while they wait.
const click = 0.8, first = click + 1.13, each = 1.7, results = first + 5 * each + 0.35, run = results + 1.4, act = 1.9, end = run + 3 * act + 0.5;
save('checkup', {
  size: [1252, 804], alpha: true, steps: [[click, 'click:.big-btn'], [run, 'click:.big-btn']],
  at: [
    ...span(0.1, click, 0.14), ...span(click, first, F * 2),
    ...[0, 1, 2, 3, 4].flatMap((i) => [...span(first + i * each, first + i * each + 0.56, F * 2), ...span(first + i * each + 0.6, first + (i + 1) * each, 0.23)]),
    ...span(results - 0.3, results + 0.75, F * 2), ...span(results + 0.8, run, 0.3),
    ...span(run, run + 0.7, F * 2), ...[0, 1, 2].flatMap((i) => [...span(run + i * act, run + i * act + 0.56, F * 2), ...span(run + i * act + 0.6, run + (i + 1) * act, 0.27)]),
    ...span(end - 0.3, end + 0.8, F * 2), end + 1, end + 1.3,
  ],
});

// One short film per page, in the plain window: click, look, what it found.
const film = (steps, secs) => ({ size: [1200, 756], steps, at: span(0, secs, F) });
save('page', film([[0.7, 'click:.big-btn']], 6.4));
