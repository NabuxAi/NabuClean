// A film whose every picture can be shown at any moment. One file holds all pictures, coarse ones first, so that
// scrubbing works long before everything has arrived. Only the neighbours of the current picture stay decoded.
const KEEP = 26, AHEAD = 9, AT_ONCE = 4;

export class Reel {
  constructor(url, on) {
    this.url = url; this.on = on; this.blobs = []; this.open = new Map(); this.busy = new Set(); this.i = 0; this.dir = 1; this.n = 0; this.dead = false;
  }

  async load() {
    if (this.started) return;
    this.started = true;
    try {
      const res = await fetch(this.url);
      if (!res.ok || !res.body) throw new Error(res.status);
      const rd = res.body.getReader();
      let head = null, box = new Uint8Array(0), at = 0, k = 0, end = 0, start = 0;
      for (;;) {
        const { done, value } = await rd.read();
        if (done) break;
        if (!head) {
          const b = new Uint8Array(box.length + value.length); b.set(box); b.set(value, box.length); box = b;
          if (box.length < 4) continue;
          const len = new DataView(box.buffer).getUint32(0, true);
          if (box.length < 4 + len) continue;
          head = JSON.parse(new TextDecoder().decode(box.subarray(4, 4 + len)));
          this.n = head.n; this.w = head.w; this.h = head.h; this.at = head.at; this.path = head.path; this.type = head.type;
          const rest = box.subarray(4 + len);
          box = new Uint8Array(head.size.reduce((s, x) => s + x, 0));
          box.set(rest); at = rest.length; end = head.size[0];
        } else { box.set(value, at); at += value.length; }
        while (k < head.n && at >= end) {
          this.blobs[head.order[k]] = new Blob([box.slice(start, end)], { type: head.type });
          start = end; k++; end += head.size[k] || 0;
        }
        this.pump();
      }
    } catch (e) { if (!this.n) this.dead = true; }
  }

  nearest(i, has) {
    for (let d = 0; d < this.n; d++) { if (has(i - d)) return i - d; if (has(i + d)) return i + d; }
    return -1;
  }

  // the best picture there is for place i; the right one follows as soon as it is decoded
  show(i) {
    i = Math.max(0, Math.min(this.n - 1, Math.round(i)));
    if (i !== this.i) { this.dir = i > this.i ? 1 : -1; this.i = i; }
    this.pump();
    const k = this.nearest(i, (x) => this.open.has(x));
    return k < 0 ? null : { k, bitmap: this.open.get(k) };
  }

  pump() {
    if (!this.n || this.dead) return;
    const base = this.nearest(this.i, (x) => !!this.blobs[x]);
    if (base < 0) return;
    const list = [base];
    for (let d = 1; d <= AHEAD; d++) { list.push(this.i + d * this.dir); if (d < 4) list.push(this.i - d * this.dir); }
    for (const x of list) {
      if (this.busy.size >= AT_ONCE) break;
      if (!this.blobs[x] || this.open.has(x) || this.busy.has(x)) continue;
      this.busy.add(x);
      createImageBitmap(this.blobs[x]).then((b) => {
        this.open.set(x, b);
        if (this.open.size > KEEP) {
          const far = [...this.open.keys()].sort((p, q) => Math.abs(q - this.i) - Math.abs(p - this.i))[0];
          this.open.get(far).close(); this.open.delete(far);
        }
      }, () => { this.fails = (this.fails || 0) + 1; this.blobs[x] = null; if (this.fails > 6) this.dead = true; }).finally(() => { this.busy.delete(x); this.on(); this.pump(); });
    }
  }
}
