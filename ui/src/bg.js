// The living background: twelve colours on a 4x3 grid melt into each other and slowly turn.
import { reduced } from './spring.js';

const P = {
  smart: ['5a1392', '3c0470', '5e0689', '6b0b98', '540890', '52007b', '43006b', '37025f', '29004e', '1c0040', '100043', '09003c'],
  cleanup: ['134a0f', '2f620d', '41740d', '36680d', '016019', '0f5012', '1a4c10', '1c4a0e', '014f15', '02380d', '022c0a', '053009'],
  protection: ['590029', '5c002e', '84016a', '94007f', '5c0027', '620232', '8a0470', '930078', '700a40', '921a68', 'a8247c', '8c1263'],
  performance: ['771b00', '701b00', '781e00', '9a2700', '902d00', '8a2800', 'a02a00', 'c43400', 'b84a00', 'b04400', '982e00', '8a2600'],
  apps: ['00255e', '01245c', '142069', '321e8a', '042e73', '0a2f74', '2a2686', '431d9d', '0a419e', '114aaf', '0b3e96', '242582'],
  clutter: ['006268', '01696a', '00807f', '00807e', '017080', '016866', '007a74', '01706c', '00606a', '015a5c', '014947', '014f4f'],
  lens: ['180a3c', '150a36', '12072f', '170838', '390d7b', '250b58', '240a54', '300968', '480f96', '48109a', '38097a', '330970'],
  cloud: ['3077b2', '2d6ba7', '1a4480', '0f2e68', '22598f', '2a62a0', '1c4580', '0d2b61', '1f4d88', '245a97', '1b4883', '0e2d5d'],
  sort: ['7a4a00', '6b3d00', '8a5200', 'a86a00', '7d3f00', '8f4e00', 'a45c08', 'b87410', '6d2f06', '5e2608', '56200e', '4a1a12'],
  windows: ['00455e', '003a55', '004f66', '0a5f7d', '005266', '006078', '0a4a78', '12408a', '003d52', '01324c', '062a55', '0d2566'],
  tools: ['2a1470', '241065', '34107c', '4a1090', '2c1678', '30127a', '3a1080', '3c0f7c', '1c0c56', '160a4a', '120848', '0e063e'],
  activity: ['1d2470', '1a1f66', '2a1c78', '431a8c', '1e2a7a', '24247a', '301e80', '38187c', '121a56', '10144c', '0e1048', '0b0b3e'],
};
const rgb = (h) => [0, 2, 4].map((i) => parseInt(h.slice(i, i + 2), 16) / 255);
export const palette = Object.fromEntries(Object.entries(P).map(([k, v]) => [k, v.map(rgb)]));
export const cssBackground = (name) => {
  const c = P[name] || P.smart;
  const at = [[12, 10], [37, 6], [66, 8], [92, 8], [5, 50], [36, 46], [64, 50], [95, 50], [8, 95], [38, 96], [66, 96], [94, 94]];
  return c.map((h, i) => `radial-gradient(circle at ${at[i][0]}% ${at[i][1]}%, #${h} 0%, #${h}00 46%)`).join(',') + `,#${c[5]}`;
};

const VS = 'attribute vec2 p;varying vec2 v;void main(){v=p*.5+.5;gl_Position=vec4(p,0.,1.);}';
const FS = `precision highp float;varying vec2 v;uniform vec3 c[12];uniform float t,a,asp,lift;
float h(vec2 p){return fract(sin(dot(p,vec2(12.9898,78.233)))*43758.5453);}
void main(){
  vec2 q=v-.5;q.y=-q.y;q.x*=asp;
  float s=sin(a),k=cos(a);
  q=mat2(k,s,-s,k)*q;
  q+=.055*vec2(sin(q.y*3.1+t*.35)+.6*sin(q.y*5.3-t*.22),cos(q.x*2.7-t*.31)+.6*cos(q.x*4.6+t*.19));
  q.x/=mix(asp,1.25,.35);
  vec3 sum=vec3(0.);float w=0.;
  for(int i=0;i<12;i++){
    float fi=float(i);float col=mod(fi,4.);float row=floor(fi/4.+.001);
    vec2 g=vec2(-.42+.28*col,-.40+.40*row);
    g+=.035*vec2(sin(t*.23+fi*1.7),cos(t*.27+fi*2.3));
    vec2 d=(q-g)*vec2(1.,.86);
    float f=exp(-dot(d,d)*15.)+1e-4;
    sum+=c[i]*c[i]*f;w+=f;
  }
  vec3 o=sqrt(sum/w);
  o*=1.+lift;
  o+=(h(gl_FragCoord.xy+fract(t)*61.)-.5)/200.;
  gl_FragColor=vec4(o,1.);
}`;

export function startBackground(canvas) {
  const gl = canvas.getContext('webgl', { alpha: false, antialias: false, powerPreference: 'low-power' });
  if (!gl) return null;
  const sh = (type, src) => { const s = gl.createShader(type); gl.shaderSource(s, src); gl.compileShader(s); return s; };
  const pr = gl.createProgram();
  gl.attachShader(pr, sh(gl.VERTEX_SHADER, VS));
  gl.attachShader(pr, sh(gl.FRAGMENT_SHADER, FS));
  gl.linkProgram(pr);
  if (!gl.getProgramParameter(pr, gl.LINK_STATUS)) return null;
  gl.useProgram(pr);
  gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer());
  gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW);
  gl.enableVertexAttribArray(0);
  gl.bindAttribLocation(pr, 0, 'p');
  gl.vertexAttribPointer(gl.getAttribLocation(pr, 'p'), 2, gl.FLOAT, false, 0, 0);
  const U = (n) => gl.getUniformLocation(pr, n);
  const uc = U('c[0]') || U('c');
  const [ut, ua, uasp, ul] = ['t', 'a', 'asp', 'lift'].map(U);
  const cur = palette.smart.map((c) => [...c]);
  let goal = palette.smart;
  let angle = 0, speed = 0, want = 0, time = 0, last = 0, acc = 0, lift = 0, liftTo = 0, run = true, raf = 0;
  const flat = new Float32Array(36);

  function draw(now) {
    raf = run ? requestAnimationFrame(draw) : 0;
    const dt = Math.min(0.1, (now - last) / 1000 || 0);
    last = now;
    acc += dt;
    if (acc < 1 / 31 && !draw.force) return;
    draw.force = false;
    const step = acc;
    acc = 0;
    time += step;
    speed += (want - speed) * Math.min(1, step * 1.6);
    angle += speed * step;
    if (!want) angle += (Math.round(angle / (2 * Math.PI)) * 2 * Math.PI + 0.10 * Math.sin(time * 0.21) - angle) * Math.min(1, step * 0.9);
    lift += (liftTo - lift) * Math.min(1, step * 3);
    const e = 1 - Math.exp(-step * 4.2);
    for (let i = 0; i < 12; i++) for (let j = 0; j < 3; j++) { cur[i][j] += (goal[i][j] - cur[i][j]) * e; flat[i * 3 + j] = cur[i][j]; }
    const w = Math.max(2, Math.round(canvas.clientWidth / 2));
    const h = Math.max(2, Math.round(canvas.clientHeight / 2));
    if (canvas.width !== w || canvas.height !== h) { canvas.width = w; canvas.height = h; gl.viewport(0, 0, w, h); }
    gl.uniform3fv(uc, flat);
    gl.uniform1f(ut, reduced ? 1 : time);
    gl.uniform1f(ua, angle);
    gl.uniform1f(uasp, w / h);
    gl.uniform1f(ul, lift);
    gl.drawArrays(gl.TRIANGLES, 0, 3);
  }
  raf = requestAnimationFrame(draw);
  const onVis = () => { run = !document.hidden; if (run && !raf) { last = performance.now(); raf = requestAnimationFrame(draw); } };
  document.addEventListener('visibilitychange', onVis);
  return {
    set(name, busy) { goal = palette[name] || palette.smart; want = busy && !reduced ? 0.66 : 0; liftTo = busy ? 0.06 : 0; },
    now(name) { goal = palette[name] || palette.smart; goal.forEach((c, i) => { cur[i] = [...c]; }); draw.force = true; },
    stop() { run = false; cancelAnimationFrame(raf); document.removeEventListener('visibilitychange', onVis); },
  };
}
