// The big glass objects: a still picture, and a seamless film of the same object while it is busy.
import { useEffect, useRef, useState } from 'preact/hooks';
import { reduced } from './spring.js';
import { MAC } from './modules.js';

// The film is fetched whole and played from memory: the app's own file server gives no parts of a file, and a loop needs them.
// A Mac shows see-through films only in Apple's own format.
const [END, TYPE] = MAC ? ['mov', 'video/quicktime'] : ['webm', 'video/webm'];
const films = {};
const film = (name) => (films[name] ||= fetch(`art/${name}.${END}`).then((r) => { if (!r.ok) throw new Error(name); return r.blob(); }).then((b) => URL.createObjectURL(b.type.startsWith('video/') ? b : new Blob([b], { type: TYPE }))).catch(() => { delete films[name]; return null; }));

export function Art({ name, play, class: c = '', innerRef }) {
  const v = useRef(null);
  const [on, setOn] = useState(false);
  const [src, setSrc] = useState(null);
  useEffect(() => {
    if (!play || reduced) return undefined;
    let live = true;
    film(name).then((u) => { if (live) setSrc(u); });
    return () => { live = false; };
  }, [play, name]);
  useEffect(() => { setOn(false); setSrc(null); }, [name]);
  useEffect(() => {
    const el = v.current;
    if (!el || reduced) return;
    if (play) { const p = el.play(); if (p) p.catch(() => {}); } else el.pause();
  }, [play, src, name]);
  return (
    <div class={`art ${c}`} ref={innerRef}>
      <img src={`art/${name}.webp`} alt="" draggable={false} style={{ opacity: on ? 0 : 1 }} />
      {src && !reduced && (
        <video key={name} ref={v} src={src} muted loop playsInline autoPlay={!!play} preload="auto" onPlaying={() => setOn(true)} style={{ opacity: on ? 1 : 0 }} />
      )}
    </div>
  );
}
