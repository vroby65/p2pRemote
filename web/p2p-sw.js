// SPDX-License-Identifier: AGPL-3.0
// Stream authorized downloads from the live viewer tab into the browser's
// download manager without buffering the whole file in JavaScript memory.
self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', event => event.waitUntil(self.clients.claim()));
self.addEventListener('fetch', event => {
  const url = new URL(event.request.url);
  const prefix = new URL('api/files/download', self.registration.scope);
  if (url.origin !== prefix.origin || url.pathname !== prefix.pathname) return;
  event.respondWith((async () => {
    const token = url.searchParams.get('p2pclient');
    url.searchParams.delete('p2pclient');
    const id = url.searchParams.get('p2pdownload');
    url.searchParams.delete('p2pdownload');
    const path = '/api/files/download' + url.search;
    const clients = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
    if (!clients.length) return new Response('Open the paired p2pRemote viewer first.', { status: 503 });
    return new Promise(resolve => {
      const channels = [];
      let chosen = false, ignored = 0;
      const timeout = setTimeout(() => { if (!chosen) { chosen = true; for (const port of channels) port.close(); resolve(new Response('Paired viewer unavailable.', { status: 503 })); } }, 30000);
      for (const client of clients) {
        const channel = new MessageChannel();
        const port = channel.port1;
        channels.push(port);
        let controller, ended = false, pendingCredit = false;
        port.onmessage = ({ data }) => {
          if (data.ignore) { ignored++; port.close(); if (!chosen && ignored === clients.length) { chosen = true; clearTimeout(timeout); resolve(new Response('Paired viewer unavailable.', { status: 503 })); } return; }
          if (data.status && !chosen) {
            chosen = true;
            clearTimeout(timeout);
            for (const other of channels) if (other !== port) other.close();
            const stream = new ReadableStream({
              start(value) { controller = value; },
              pull() { if (pendingCredit) { pendingCredit = false; port.postMessage({ kind: 'credit' }); } },
              cancel() { ended = true; port.postMessage({ kind: 'cancel' }); port.close(); },
            }, { highWaterMark: 32768, size: chunk => chunk.byteLength });
            const headers = new Headers(data.headers);
            headers.delete('X-Frame-Options');
            resolve(new Response(stream, { status: data.status, headers }));
          } else if (data.bytes && controller && !ended) {
            pendingCredit = true;
            controller.enqueue(new Uint8Array(data.bytes, data.offset || 0, data.length));
            if (pendingCredit && controller.desiredSize > 0) { pendingCredit = false; port.postMessage({ kind: 'credit' }); }
          } else if (data.done && controller && !ended) { ended = true; controller.close(); port.postMessage({kind:'finished'}); }
          else if (data.error) {
            if (!chosen) { chosen = true; clearTimeout(timeout); resolve(new Response(data.error, { status: 502 })); }
            else if (controller && !ended) { ended = true; controller.error(new Error(data.error)); }
            port.close();
          }
        };
        client.postMessage({ kind: 'p2p-download', client: token, id, path }, [channel.port2]);
      }
    });
  })());
});
