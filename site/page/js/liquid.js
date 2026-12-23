// The bar bends what lies behind its rim, the same optics as in the program (ui/src/glass.jsx). Chromium only.
export function liquid(el, { radius, bezel, thick, ior = 1.5, blur, saturate }) {
  if (!el || !window.chrome || !CSS.supports('backdrop-filter', 'url(#a)')) return;
  const back = document.createElement('span');
  back.style.cssText = 'position:absolute;inset:0;border-radius:inherit;z-index:-1;background:rgba(38,6,66,.36)';
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  svg.setAttribute('width', 0); svg.setAttribute('height', 0); svg.style.position = 'absolute'; svg.setAttribute('aria-hidden', 'true');
  let was = '';
  const make = () => {
    const w = el.offsetWidth, h = el.offsetHeight;
    if (!w || was === `${w}x${h}`) return;
    was = `${w}x${h}`;
    const r = Math.min(radius, h / 2), N = 128, bend = [];
    let max = 0;
    for (let i = 0; i <= N; i++) {
      const u = 1 - Math.max(0.004, i / N), hg = Math.pow(1 - u ** 4, 0.25), a = Math.atan((u ** 3 / Math.pow(1 - u ** 4, 0.75)) * (thick / bezel));
      bend.push(Math.tan(a - Math.asin(Math.sin(a) / ior)) * (hg * thick + thick * 0.35));
      max = Math.max(max, bend[i]);
    }
    const cv = document.createElement('canvas'); cv.width = w; cv.height = h;
    const g = cv.getContext('2d'), im = g.createImageData(w, h);
    for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) {
      const px = x + 0.5 - w / 2, py = y + 0.5 - h / 2, qx = Math.abs(px) - (w / 2 - r), qy = Math.abs(py) - (h / 2 - r);
      const ox = Math.max(qx, 0), oy = Math.max(qy, 0), len = Math.hypot(ox, oy), d = r - len - Math.min(Math.max(qx, qy), 0);
      const nx = len > 1e-6 ? ox / len : qx > qy ? 1 : 0, ny = len > 1e-6 ? oy / len : qx > qy ? 0 : 1;
      const m = d <= 0 || d >= bezel ? 0 : bend[Math.round((d / bezel) * N)] / max, i = (y * w + x) * 4;
      im.data[i] = 128 - nx * Math.sign(px || 1) * m * 127; im.data[i + 1] = 128 - ny * Math.sign(py || 1) * m * 127; im.data[i + 2] = 128; im.data[i + 3] = 255;
    }
    g.putImageData(im, 0, 0);
    svg.innerHTML = `<filter id="lq" x="0" y="0" width="${w}" height="${h}" filterUnits="userSpaceOnUse" primitiveUnits="userSpaceOnUse" color-interpolation-filters="sRGB"><feGaussianBlur in="SourceGraphic" stdDeviation="${blur}" result="b"/><feImage href="${cv.toDataURL()}" x="0" y="0" width="${w}" height="${h}" preserveAspectRatio="none" result="m"/><feDisplacementMap in="b" in2="m" scale="${max * 2}" xChannelSelector="R" yChannelSelector="G"/></filter>`;
    back.style.backdropFilter = `url(#lq) saturate(${saturate})`;
  };
  el.classList.add('bends');
  el.prepend(svg, back);
  make();
  new ResizeObserver(make).observe(el);
}
