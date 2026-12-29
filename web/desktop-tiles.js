const tileEdge = 128;
const maxWidth = 4096;
const maxHeight = 2160;
const maxBytes = 16 + 4 * 544 + 3 * maxWidth * maxHeight;

async function decodeBatch(response) {
  const reader = response.body.pipeThrough(new DecompressionStream('deflate')).getReader();
  const chunks = [];
  let length = 0;
  try {
    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      length += value.length;
      if (length > maxBytes) throw new Error('Desktop tile batch too large');
      chunks.push(value);
    }
  } finally {
    await reader.cancel().catch(() => {});
  }
  const bytes = new Uint8Array(length);
  let offset = 0;
  for (const chunk of chunks) {
    bytes.set(chunk, offset);
    offset += chunk.length;
  }
  return bytes;
}

export function paintTiles(canvas, context, bytes) {
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  const width = view.getUint32(0, true);
  const height = view.getUint32(4, true);
  const revision = view.getUint32(8, true);
  const count = view.getUint32(12, true);
  const columns = Math.ceil(width / tileEdge);
  const total = columns * Math.ceil(height / tileEdge);
  const resized = canvas.width !== width || canvas.height !== height;
  if (!width || !height || width > maxWidth || height > maxHeight || !revision ||
      count > total || (resized && count !== total)) throw new Error('Invalid desktop tile header');

  const tiles = [];
  let offset = 16;
  let previous = -1;
  for (let i = 0; i < count; ++i) {
    const record = view.getUint32(offset, true);
    const moving = Boolean(record >>> 31);
    const index = record & 0x7fffffff;
    if (index >= total || index <= previous) throw new Error('Invalid desktop tile index');
    previous = index;
    const x = (index % columns) * tileEdge;
    const y = Math.floor(index / columns) * tileEdge;
    const w = Math.min(tileEdge, width - x);
    const h = Math.min(tileEdge, height - y);
    offset += 4;
    tiles.push({ x, y, w, h, offset, moving });
    if (!moving) offset += w * h * 3;
  }
  if (offset !== bytes.length) throw new Error('Invalid desktop tile length');
  if (resized) {
    canvas.width = width;
    canvas.height = height;
  }
  for (const { x, y, w, h, offset, moving } of tiles) {
    if (moving) {
      context.clearRect(x, y, w, h);
      continue;
    }
    const image = context.createImageData(w, h);
    const rgba = image.data;
    let src = offset;
    for (let dst = 0; dst < rgba.length; dst += 4) {
      rgba[dst] = bytes[src++];
      rgba[dst + 1] = bytes[src++];
      rgba[dst + 2] = bytes[src++];
      rgba[dst + 3] = 255;
    }
    context.putImageData(image, x, y);
  }
  return revision;
}

export function startDesktopTiles(video, sessionID) {
  const canvas = document.createElement('canvas');
  canvas.id = 'desktopTiles';
  canvas.hidden = true;
  canvas.setAttribute('aria-hidden', 'true');
  const context = canvas.getContext('2d');
  if (!context) return;
  const syncLayout = () => {
    canvas.style.cssText = video.style.cssText;
    canvas.classList.toggle('kb-pan', video.classList.contains('kb-pan'));
  };
  syncLayout();
  video.after(canvas);
  const observer = new MutationObserver(syncLayout);
  observer.observe(video, { attributes: true, attributeFilter: ['style', 'class'] });

  const controller = new AbortController();
  const path = '/api/sessions/' + encodeURIComponent(sessionID) + '/tiles';
  let timer;
  let revision = 0;
  async function poll() {
    try {
      const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(6000)]);
      const response = await fetch(path + '?motion=1&since=' + revision, { cache: 'no-store', signal });
      if ([403, 404].includes(response.status)) {
        await response.body?.cancel();
        stop();
        return;
      }
      if (response.status === 200) revision = paintTiles(canvas, context, await decodeBatch(response));
      else await response.body?.cancel();
      canvas.hidden = !revision || !video.videoWidth || ![200, 204].includes(response.status) ||
        Math.abs(canvas.width / canvas.height - video.videoWidth / video.videoHeight) > 0.02;
    } catch {
      canvas.hidden = true;
    }
    if (!controller.signal.aborted) timer = setTimeout(poll, 180);
  }

  function stop() {
    controller.abort();
    clearTimeout(timer);
    observer.disconnect();
    canvas.remove();
  }
  void poll();
  return stop;
}
