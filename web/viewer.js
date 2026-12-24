(async () => {
  const OVERSCAN = 2;
  const SCALE = parseFloat(document.documentElement.style.getPropertyValue('--scale')) || 1;
  const $ = id => document.getElementById(id);
  const scroll = $('scroll'), doc = $('doc'), input = $('page'), msg = $('msg');
  const id = decodeURIComponent(location.pathname.split('/').filter(Boolean).pop());
  const url = encodeURIComponent(id);
  const mounted = new Map();
  let pages, version, tops = [], heights = [], zoom = 1, width = 0, gap = 16, queued = false, shown = -1;

  $('title').textContent = document.title = id;
  try {
    const res = await fetch(`../docs/${url}`);
    if (!res.ok) throw new Error(res.status);
    ({ pages, version } = await res.json());
  } catch {
    $('title').textContent = 'Not found';
    msg.textContent = 'Could not open this document.';
    msg.hidden = false;
    return;
  }
  $('total').textContent = pages.length;

  function layout() {
    const old = tops.length ? current() : start();
    const frac = tops.length ? (scroll.scrollTop - tops[old]) / heights[old] : 0;
    gap = scroll.clientWidth < 640 ? 8 : 16;
    width = Math.min(scroll.clientWidth - 2 * gap, 900 * SCALE) * zoom;
    let y = gap;
    pages.forEach((p, i) => { tops[i] = y; heights[i] = width * p.h / p.w; y += heights[i] + gap; });
    doc.style.width = `${width}px`;
    doc.style.height = `${y}px`;
    mounted.forEach(place);
    scroll.scrollTop = tops[old] - (frac ? 0 : gap) + frac * heights[old];
    $('fit').textContent = `${Math.round(zoom * 100)}%`;
    update();
  }

  function start() {
    const n = parseInt(new URLSearchParams(location.hash.slice(1)).get('page'), 10);
    return n >= 1 && n <= pages.length ? n - 1 : 0;
  }

  function current() {
    let lo = 0, hi = tops.length - 1;
    const y = scroll.scrollTop + scroll.clientHeight * 0.3;
    while (lo < hi) {
      const mid = (lo + hi + 1) >> 1;
      if (tops[mid] <= y) lo = mid; else hi = mid - 1;
    }
    return lo;
  }

  function place(img, i) {
    Object.assign(img.style, { top: `${tops[i]}px`, width: `${width}px`, height: `${heights[i]}px` });
  }

  function update() {
    queued = false;
    const top = scroll.scrollTop, bottom = top + scroll.clientHeight;
    let first = current();
    while (first > 0 && tops[first] > top) first--;
    let last = first;
    while (last + 1 < pages.length && tops[last + 1] < bottom) last++;
    const from = Math.max(0, first - OVERSCAN), to = Math.min(pages.length - 1, last + OVERSCAN);
    mounted.forEach((img, i) => {
      if (i < from || i > to) { img.removeAttribute('src'); img.remove(); mounted.delete(i); }
    });
    for (let i = from; i <= to; i++) {
      if (mounted.has(i)) continue;
      const img = new Image();
      img.alt = `Page ${i + 1}`;
      img.decoding = 'async';
      img.src = `../docs/${url}/pages/${i + 1}?v=${version}`;
      place(img, i);
      mounted.set(i, img);
      doc.append(img);
    }
    show(current());
  }

  function show(i) {
    if (i === shown) return;
    shown = i;
    if (document.activeElement !== input) input.value = i + 1;
    $('prev').disabled = i === 0;
    $('next').disabled = i === pages.length - 1;
    $('bar').style.width = `${((i + 1) / pages.length) * 100}%`;
    history.replaceState(null, '', `#page=${i + 1}`);
  }

  function go(n) {
    const i = Math.min(pages.length - 1, Math.max(0, n));
    scroll.scrollTop = tops[i] - gap;
    update();
  }

  function setZoom(z) { zoom = Math.min(4, Math.max(0.4, z)); layout(); }

  $('prev').onclick = () => go(shown - 1);
  $('next').onclick = () => go(shown + 1);
  $('in').onclick = () => setZoom(zoom * 1.2);
  $('out').onclick = () => setZoom(zoom / 1.2);
  $('fit').onclick = () => setZoom(1);
  $('jump').onsubmit = e => {
    e.preventDefault();
    const n = parseInt(input.value, 10);
    if (n) go(n - 1); else input.value = shown + 1;
    input.blur();
  };
  input.onfocus = () => input.select();
  input.onblur = () => { input.value = shown + 1; };

  document.addEventListener('keydown', e => {
    if (e.target === input || e.metaKey || e.altKey) return;
    if (e.ctrlKey && !['+', '=', '-', '0'].includes(e.key)) return;
    const k = e.key;
    if (k === 'ArrowRight' || (k === 'PageDown' && e.shiftKey)) go(shown + 1);
    else if (k === 'ArrowLeft' || (k === 'PageUp' && e.shiftKey)) go(shown - 1);
    else if (k === 'Home') go(0);
    else if (k === 'End') go(pages.length - 1);
    else if (k === '+' || k === '=') setZoom(zoom * 1.2);
    else if (k === '-') setZoom(zoom / 1.2);
    else if (k === '0') setZoom(1);
    else if (k === 'g' || k === '/') { input.focus(); }
    else return;
    e.preventDefault();
  });

  scroll.addEventListener('wheel', e => {
    if (!e.ctrlKey) return;
    e.preventDefault();
    setZoom(zoom * Math.exp(-e.deltaY * 0.01));
  }, { passive: false });
  scroll.addEventListener('scroll', () => {
    if (!queued) { queued = true; requestAnimationFrame(update); }
  }, { passive: true });
  window.addEventListener('hashchange', () => { const i = start(); if (i !== shown) go(i); });
  new ResizeObserver(layout).observe(scroll);
})();
