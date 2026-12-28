// SPDX-License-Identifier: AGPL-3.0
import { decode, keyID, nonce, sign, verify } from './auth.js?v=0.2.1';
import { request, uploadRequest } from './transport.js?v=0.2.1';
import { invitationIdentity } from './invitation.js?v=0.2.1';
import { Signaling } from './socket.js?v=desktop-2';
const rootURL = new URL('../', import.meta.url);
export async function init() {
  const params = new URLSearchParams(location.hash.slice(1));
  if (!isSecureContext || !['signal', 'room', 'host', 'invite'].every(key => params.get(key))) return null;
  let keys, hostPublic;
  try {
    hostPublic = decode(params.get('host'));
    if (hostPublic.length !== 32) return null;
    keys = await invitationIdentity(params.get('invite'));
  } catch {
    return null;
  }
  let connection = null;
  const waiting = new Set();
  const downloads = new Map();
  let downloadSupport = Promise.resolve(false);
  const getConnection = signal => {
    if (signal?.aborted) return Promise.reject(new DOMException('Request cancelled', 'AbortError'));
    if (connection?.connectionState === 'connected') return Promise.resolve(connection);
    return new Promise((resolve, reject) => {
      const waiter = { resolve: pc => { signal?.removeEventListener('abort', abort); resolve(pc); } };
      const abort = () => { waiting.delete(waiter); reject(new DOMException('Request cancelled', 'AbortError')); };
      waiting.add(waiter);
      signal?.addEventListener('abort', abort, { once: true });
    });
  };
  const api = {
    iceServers: [],
    async fetch(path, options = {}) { return request(await getConnection(options.signal), path, options); },
    uploadRequest() { return uploadRequest((...args) => api.fetch(...args)); },
    async download(token) {
      if (!await downloadSupport) throw new Error('Streaming download is unavailable in this browser.');
      const id = nonce();
      const url = new URL('api/files/download', rootURL);
      url.searchParams.set('token', token);
      url.searchParams.set('p2pclient', pageToken);
      url.searchParams.set('p2pdownload', id);
      return new Promise((resolve, reject) => {
        const frame = document.createElement('iframe');
        frame.hidden = true;
        frame.src = url.href;
        const timer = setTimeout(() => finishDownload(id, new Error('Remote download did not start')), 30000);
        downloads.set(id, { frame, resolve, reject, timer });
        document.body.append(frame);
      });
    },
  };
  window.p2pRemote = api;
  function finishDownload(id, error) {
    const item = downloads.get(id);
    if (!item) return;
    downloads.delete(id);
    clearTimeout(item.timer);
    setTimeout(() => item.frame.remove(), 1000);
    if (error) item.reject(error); else item.resolve();
  }
  const pageToken = nonce();
  if ('serviceWorker' in navigator) {
    downloadSupport = navigator.serviceWorker.register(new URL('p2p-sw.js?v=0.2.1', rootURL), { scope: rootURL.pathname }).then(() => navigator.serviceWorker.ready).then(() => true).catch(() => false);
    navigator.serviceWorker.addEventListener('message', async event => {
      if (event.data?.kind !== 'p2p-download' || !event.ports[0]) return;
      const port = event.ports[0];
      if (event.data.client !== pageToken || !downloads.has(event.data.id)) { port.postMessage({ ignore: true }); port.close(); return; }
      const download = downloads.get(event.data.id);
      clearTimeout(download.timer);
      const controller = new AbortController();
      let resume;
      port.onmessage = ({ data }) => { if (data.kind === 'finished') { finishDownload(event.data.id); port.close(); } else if (data.kind === 'cancel') { controller.abort(); resume?.(); resume = null; finishDownload(event.data.id,new Error('Download cancelled')); } else if (data.kind === 'credit') { resume?.(); resume = null; } };
      try {
        const response = await api.fetch(event.data.path, { signal: controller.signal });
        if (!response.ok) { await response.body?.cancel(); throw new Error('Remote file unavailable'); }
        port.postMessage({ status: response.status, headers: Array.from(response.headers) });
        const reader = response.body?.getReader();
        if (reader) for (;;) {
          const { value, done } = await reader.read();
          if (done) break;
          const credit = new Promise(resolve => { resume = resolve; });
          port.postMessage({ bytes: value.buffer, offset: value.byteOffset, length: value.byteLength }, [value.buffer]);
          await credit;
        }
        port.postMessage({ done: true });
      } catch { port.postMessage({ error: 'Remote download failed' }); finishDownload(event.data.id,new Error('Remote download failed')); }
    });
  }
  try {
    const hostID = await keyID(hostPublic);
    const publicBytes = new Uint8Array(await crypto.subtle.exportKey('raw', keys.publicKey));
    const ownID = await keyID(publicBytes);
    const room = params.get('room');
    let signaling, active, stopped = false, retryTimer, candidate = 0;
    const peers = new Set();
    const ice = () => params.get('stun') ? [{ urls: params.get('stun') }] : [];
    const lost = session => {
      if (active !== session) return;
      active = null;
      connection = null;
      clearInterval(session.heartbeat);
      clearTimeout(session.timeout);
      session.pc.close();
      clearTimeout(retryTimer);
      retryTimer = setTimeout(tryPeer, 2000);
    };
    async function tryPeer() {
      if (stopped || active || !signaling?.ready || !peers.size) return;
      const peerID = Array.from(peers)[candidate++ % peers.size];
      const pc = new RTCPeerConnection({ iceServers: ice() });
      const session = { pc, peerID, nonce: nonce(), verified: false, lastPong: Date.now() };
      active = session;
      session.timeout = setTimeout(() => lost(session), 30000);
      const dc = pc.createDataChannel('p2p-control');
      pc.onconnectionstatechange = () => { if (['failed', 'closed'].includes(pc.connectionState)) lost(session); };
      dc.onclose = dc.onerror = () => lost(session);
      dc.onopen = () => {
        if (!session.verified) { lost(session); return; }
        dc.send(JSON.stringify({ kind: 'ping' }));
        session.heartbeat = setInterval(() => {
          if (Date.now() - session.lastPong > 15000 || dc.readyState !== 'open') { lost(session); return; }
          dc.send(JSON.stringify({ kind: 'ping' }));
        }, 5000);
      };
      dc.onmessage = ({ data }) => {
        try {
          if (!session.verified || active !== session) return;
          const value = JSON.parse(typeof data === 'string' ? data : new TextDecoder().decode(data));
          if (value.kind === 'config') {
            api.iceServers = value.iceServers || ice();
            connection = pc;
            clearTimeout(session.timeout);
            for (const waiter of waiting) waiter.resolve(pc);
            waiting.clear();
          } else if (value.kind === 'pong') {
            session.lastPong = Date.now();
          } else throw new Error('Invalid control message');
        } catch { lost(session); }
      };
      dc.binaryType = 'arraybuffer';
      try {
        await pc.setLocalDescription(await pc.createOffer());
        if (pc.iceGatheringState !== 'complete') await new Promise((resolve, reject) => {
          const timer = setTimeout(() => reject(new Error('ICE timeout')), 20000);
          pc.addEventListener('icegatheringstatechange', () => { if (pc.iceGatheringState === 'complete') { clearTimeout(timer); resolve(); } });
        });
        if (active !== session) return;
        const assertion = await sign(keys.privateKey, publicBytes, { v: 1, kind: 'offer', room, from: ownID, to: hostID, nonce: session.nonce, iat: Math.floor(Date.now() / 1000), sdp: pc.localDescription.sdp });
        signaling.emit('relaySDP', { peer_id: peerID, session_description: { type: 'offer', sdp: '', p2pRemote: assertion } });
      } catch { lost(session); }
    }
    function connect() {
      if (stopped) return;
      peers.clear();
      signaling = new Signaling(params.get('signal'), room, async (name, value) => {
        if (name === 'addPeer') { peers.add(value.peer_id); tryPeer(); }
        else if (name === 'removePeer') peers.delete(value.peer_id);
        else if (name === 'sessionDescription' && active && value.peer_id === active.peerID && value.session_description?.p2pRemote) {
          const session = active;
          try {
            const answer = await verify(value.session_description.p2pRemote, hostPublic, { room, to: ownID, kind: 'answer', reply: session.nonce });
            if (active !== session) return;
            session.verified = true;
            await session.pc.setRemoteDescription({ type: 'answer', sdp: answer.sdp });
          } catch { lost(session); }
        }
      }, () => {
        if (!stopped) setTimeout(connect, 3000);
      });
    }
    addEventListener('pagehide', () => { stopped = true; clearTimeout(retryTimer); signaling?.close(); if (active) { clearInterval(active.heartbeat); active.pc.close(); } }, { once: true });
    connect();
  } catch {
    return null;
  }
  return api;
}
