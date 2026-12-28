// SPDX-License-Identifier: AGPL-3.0
const encoder = new TextEncoder();
const decoder = new TextDecoder('utf-8', { fatal: true });
const chunkSize = 16384;
function packet(kind, bytes = new Uint8Array()) {
  const value = new Uint8Array(bytes.length + 1);
  value[0] = kind;
  value.set(bytes, 1);
  return value;
}
function bodySource(body) {
  if (body === undefined || body === null) return { length: 0, stream: null };
  if (body instanceof Blob) return { length: body.size, stream: body.stream() };
  const bytes = typeof body === 'string' ? encoder.encode(body) : body instanceof ArrayBuffer ? new Uint8Array(body) : ArrayBuffer.isView(body) ? new Uint8Array(body.buffer, body.byteOffset, body.byteLength) : null;
  if (!bytes) throw new TypeError('Unsupported request body');
  return { length: bytes.byteLength, stream: new Blob([bytes]).stream() };
}
export function request(pc, path, init = {}) {
  const source = bodySource(init.body);
  const headers = Object.fromEntries(new Headers(init.headers || {}));
  if (init.body instanceof Blob && init.body.type && !headers['content-type']) headers['content-type'] = init.body.type;
  const meta = encoder.encode(JSON.stringify({ method: init.method || 'GET', path, headers, length: source.length }));
  if (meta.length > 65535) throw new TypeError('Request headers too large');
  return new Promise((resolve, reject) => {
    const dc = pc.createDataChannel('p2p-http');
    dc.binaryType = 'arraybuffer';
    let controller, responseStarted = false, complete = false, settled = false, timer;
    let uploadCredit = 0, releaseUpload, pendingDownloadCredit = false, uploaded = 0, uploadReader;
    const fail = error => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      init.signal?.removeEventListener('abort', abort);
      releaseUpload?.reject(error);
      uploadReader?.cancel().catch(() => {});
      if (!responseStarted) reject(error);
      else if (!complete) controller?.error(error);
      dc.close();
    };
    const touch = () => { clearTimeout(timer); timer = setTimeout(() => fail(new TypeError('Remote request timed out')), 120000); };
    const abort = () => fail(new DOMException('Request cancelled', 'AbortError'));
    const send = (kind, bytes) => { if (dc.readyState !== 'open') throw new TypeError('Remote connection closed'); dc.send(packet(kind, bytes)); };
    const waitUpload = () => uploadCredit ? (uploadCredit--, Promise.resolve()) : new Promise((resolve, reject) => { releaseUpload = { resolve, reject }; });
    const acknowledgeDownload = () => { if (pendingDownloadCredit && dc.readyState === 'open') { pendingDownloadCredit = false; send(4); } };
    if (init.signal?.aborted) { abort(); return; }
    init.signal?.addEventListener('abort', abort, { once: true });
    touch();
    dc.onerror = () => fail(new TypeError('Remote DataChannel failed'));
    dc.onclose = () => { if (!complete) fail(new TypeError('Remote connection lost')); else { settled = true; clearTimeout(timer); init.signal?.removeEventListener('abort', abort); } };
    dc.onmessage = ({ data }) => {
      try {
        touch();
        const bytes = new Uint8Array(data);
        if (!bytes.length) throw new Error('Empty frame');
        switch (bytes[0]) {
          case 0: {
            if (responseStarted || bytes.length > 65536) throw new Error('Invalid response headers');
            const value = JSON.parse(decoder.decode(bytes.subarray(1)));
            if (!Number.isInteger(value.status) || value.status < 200 || value.status > 599) throw new Error('Invalid status');
            const headers = new Headers();
            for (const [key, values] of Object.entries(value.headers || {})) for (const value of values) headers.append(key, value);
            const noBody = [204, 205, 304].includes(value.status);
            const stream = noBody ? null : new ReadableStream({
              start(value) { controller = value; },
              pull() { acknowledgeDownload(); },
              cancel() { abort(); },
            }, { highWaterMark: 32768, size: chunk => chunk.byteLength });
            responseStarted = true;
            resolve(new Response(stream, { status: value.status, headers }));
            break;
          }
          case 1:
            if (!responseStarted || complete || bytes.length > chunkSize + 1) throw new Error('Invalid body frame');
            pendingDownloadCredit = true;
            controller?.enqueue(bytes.subarray(1));
            if (!controller || controller.desiredSize > 0) acknowledgeDownload();
            break;
          case 2:
            if (!responseStarted || complete) throw new Error('Invalid end frame');
            complete = true;
            controller?.close();
            releaseUpload?.reject(new DOMException("Response completed", "AbortError"));
            releaseUpload = null;
            uploadReader?.cancel().catch(() => {});
            clearTimeout(timer);
            break;
          case 3:
            if (releaseUpload) { const waiter = releaseUpload; releaseUpload = null; waiter.resolve(); }
            else uploadCredit = 1;
            break;
          default: throw new Error('Invalid HTTP frame');
        }
      } catch (error) { fail(new TypeError(error.message)); }
    };
    dc.onopen = async () => {
      try {
        send(0, meta);
        if (source.stream) {
          uploadReader = source.stream.getReader();
          for (;;) {
            const { value, done } = await uploadReader.read();
            if (done) break;
            for (let offset = 0; offset < value.length; offset += chunkSize) {
              const chunk = value.subarray(offset, offset + chunkSize);
              send(1, chunk);
              await waitUpload();
              uploaded += chunk.length;
              touch();
              init.onUploadProgress?.(uploaded, source.length);
            }
          }
        }
        send(2);
      } catch (error) { fail(error); }
    };
  });
}
export function uploadRequest(fetchRemote) {
  const controller = new AbortController();
  const headers = new Headers();
  return {
    upload: {}, status: 0, responseText: '',
    open(method, path) { this.method = method; this.path = path; },
    setRequestHeader(name, value) { headers.set(name, value); },
    abort() { controller.abort(); },
    async send(body) {
      try {
        const response = await fetchRemote(this.path, { method: this.method, headers, body, signal: controller.signal, onUploadProgress: (loaded, total) => this.upload.onprogress?.({ loaded, total, lengthComputable: true }) });
        this.status = response.status;
        this.responseText = await response.text();
        this.onload?.();
      } catch (error) { if (controller.signal.aborted) this.onabort?.(); else this.onerror?.(); }
    },
  };
}
