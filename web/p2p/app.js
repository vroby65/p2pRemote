// SPDX-License-Identifier: AGPL-3.0
import { decode, encode, keyID, nonce, sign, verify } from './auth.js?v=0.2.1';
import { request, uploadRequest } from './transport.js?v=0.2.1';
import { invitationIdentity } from './invitation.js?v=0.2.1';
import { mediaMode } from './path-mode.js';
import { Signaling } from './socket.js?v=0.2.1';
const italian = navigator.language.toLowerCase().startsWith('it');
const tr = (it, en) => italian ? it : en;
const rootURL = new URL('../', import.meta.url);
async function browserIdentity() {
  const db = await new Promise((resolve, reject) => {
    const open = indexedDB.open('p2pRemote', 1);
    open.onupgradeneeded = () => open.result.createObjectStore('identity');
    open.onerror = () => reject(open.error);
    open.onsuccess = () => resolve(open.result);
  });
  const existing = await new Promise((resolve, reject) => {
    const read = db.transaction('identity').objectStore('identity').get('viewer');
    read.onsuccess = () => resolve(read.result);
    read.onerror = () => reject(read.error);
  });
  if (existing) { db.close(); return existing; }
  const keys = await crypto.subtle.generateKey('Ed25519', false, ['sign', 'verify']);
  await new Promise((resolve, reject) => {
    const tx = db.transaction('identity', 'readwrite');
    tx.objectStore('identity').put(keys, 'viewer');
    tx.oncomplete = resolve;
    tx.onerror = () => reject(tx.error);
  });
  db.close();
  return keys;
}
function panel() {
  const style = document.createElement('style');
  style.textContent = `.p2p-pair{position:fixed;inset:0;z-index:100000;background:#17171bf5;display:grid;place-items:center;color:#eee;font:15px system-ui}.p2p-pair article{width:min(560px,calc(100vw - 48px));padding:24px;border:1px solid #555;border-radius:16px;background:#28282e}.p2p-pair h1{margin-top:0}.p2p-pair input,.p2p-pair textarea{box-sizing:border-box;width:100%;margin:8px 0;padding:10px;background:#151519;color:#eee;border:1px solid #777;border-radius:6px}.p2p-pair textarea{resize:none;font:12px monospace}.p2p-pair button{padding:9px 14px;margin:6px 6px 6px 0;border-radius:8px;border:1px solid #d88b41;background:#39312c;color:#fff;cursor:pointer}.p2p-pair p{line-height:1.45}.p2p-status{pointer-events:none;position:fixed;left:8px;top:72px;z-index:50000;background:#29292f;color:#eee;border:1px solid #d88b41;border-radius:8px;padding:5px 9px;font:12px system-ui}.p2p-pair.invite-mode .p2p-manual{display:none}.p2p-pair [hidden]{display:none!important}`;
  document.head.append(style);
  const overlay = document.createElement('section');
  overlay.className = 'p2p-pair';
  overlay.innerHTML = `<article><h1>p2pRemote</h1><p class="p2p-message" role="status" aria-live="polite"></p><label>${tr('Collegamento del computer', 'Host invitation link')}<input class="p2p-invitation" type="url" autocomplete="off"></label><button class="p2p-open">${tr('Apri collegamento', 'Open invitation')}</button><section class="p2p-identity" hidden><p class="p2p-manual">${tr('Autorizza questo browser sul computer remoto usando il codice pubblico seguente. La stanza da sola non concede accesso.', 'Authorize this browser on the remote computer using the public code below. Room knowledge alone does not grant access.')}</p><label class="p2p-manual">${tr('Codice pubblico del browser', 'Browser public pairing code')}<textarea class="p2p-code" readonly rows="3"></textarea></label><button class="p2p-copy p2p-manual">${tr('Copia codice', 'Copy code')}</button><button class="p2p-retry">${tr('Riprova', 'Retry')}</button><p class="p2p-host"></p><details><summary>TURN (${tr('opzionale', 'optional')})</summary><label>URL<input class="p2p-turn" placeholder="turns:relay.example.org:443?transport=tcp"></label><label>Username<input class="p2p-turn-user" autocomplete="off"></label><label>Password<input class="p2p-turn-password" type="password" autocomplete="off"></label><p>${tr('Solo credenziali autorizzate; restano in memoria.', 'Authorized credentials only; kept in memory.')}</p></details></section><p><a href="https://github.com/vroby65/p2pRemote" target="_blank" rel="noopener noreferrer">Source · AGPL-3.0</a></p></article>`;
  document.body.append(overlay);
  const badge = document.createElement('output');
  badge.setAttribute('role','status');
  badge.className = 'p2p-status';
  badge.textContent = tr('Disconnesso', 'Disconnected');
  document.body.append(badge);
  return { overlay, badge, message: overlay.querySelector('.p2p-message') };
}
export async function init() {
  if (document.readyState === 'loading') await new Promise(resolve => document.addEventListener('DOMContentLoaded', resolve, { once: true }));
  const ui = panel();
  let connection = null, mediaConnection = null;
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
    setMediaConnection(pc) { mediaConnection = pc; },
    async fetch(path, options = {}) { return request(await getConnection(options.signal), path, options); },
    uploadRequest() { return uploadRequest((...args) => api.fetch(...args)); },
    async download(token) {
      if (!await downloadSupport) throw new Error(tr('Download in streaming non disponibile in questo browser.', 'Streaming download is unavailable in this browser.'));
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
  ui.overlay.querySelector('.p2p-open').onclick = () => {
    try { const link = new URL(ui.overlay.querySelector('.p2p-invitation').value); if (!link.hash) throw new Error('Missing invitation'); location.hash = link.hash; location.reload(); }
    catch { ui.message.textContent = tr('Collegamento non valido.', 'Invalid invitation link.'); }
  };
  const params = new URLSearchParams(location.hash.slice(1));
  if (!params.get('signal') || !params.get('room') || !params.get('host')) { ui.message.textContent = tr('Incolla il collegamento generato dal computer remoto.', 'Paste the invitation generated by the remote computer.'); return api; }
  try {
    if (!isSecureContext) throw new Error(tr('Apri il viewer tramite HTTPS.', 'Open the viewer over HTTPS.'));
    const hostPublic = decode(params.get('host'));
    if (hostPublic.length !== 32) throw new Error('Invalid host identity');
    const hostID = await keyID(hostPublic);
    const sharedInvitation = params.get('invite');
    const keys = sharedInvitation ? await invitationIdentity(sharedInvitation) : await browserIdentity();
    if (sharedInvitation) ui.overlay.classList.add('invite-mode');
    const publicBytes = new Uint8Array(await crypto.subtle.exportKey('raw', keys.publicKey));
    const ownID = await keyID(publicBytes);
    const code = encode(publicBytes);
    ui.overlay.querySelector('.p2p-code').value = code;
    ui.overlay.querySelector('.p2p-identity').hidden = false;
    ui.overlay.querySelector('.p2p-host').textContent = `Host: ${hostID}`;
    ui.overlay.querySelector('.p2p-copy').onclick = () => navigator.clipboard.writeText(code).catch(() => ui.overlay.querySelector('.p2p-code').select());
    const room = params.get('room');
    let signaling, active, stopped = false, retryTimer, candidate = 0;
    const peers = new Set();
    const status = text => { if(ui.message.textContent!==text)ui.message.textContent=text; if(ui.badge.textContent!==text)ui.badge.textContent=text; };
    const ice = () => {
      const values = params.get('stun') ? [{ urls: params.get('stun') }] : [];
      const turn = ui.overlay.querySelector('.p2p-turn').value.trim();
      if (turn) values.push({ urls: turn, username: ui.overlay.querySelector('.p2p-turn-user').value, credential: ui.overlay.querySelector('.p2p-turn-password').value });
      return values;
    };
    const lost = session => {
      if (active !== session) return;
      active = null;
      connection = null;
      clearInterval(session.heartbeat);
      clearTimeout(session.timeout);
      session.pc.close();
      status(tr('Riconnessione…', 'Reconnecting…'));
      ui.overlay.style.display = 'grid';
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
            ui.overlay.style.display = 'none';
            for (const waiter of waiting) waiter.resolve(pc);
            waiting.clear();
            status(tr('P2P autenticato', 'Authenticated P2P'));
          } else if (value.kind === 'pong') {
            session.lastPong = Date.now();
            const label = mode => mode === 'P2P direct' ? tr('P2P diretta', 'Direct P2P') : mode;
            mediaMode(mediaConnection).then(mode => { if (active === session) status(`API: ${label(value.mode)} · Desktop: ${label(mode)}`); }).catch(() => {});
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
        status(sharedInvitation ? tr('Connessione al computer…', 'Connecting to the computer…') : tr('In attesa dell’autorizzazione del browser…', 'Waiting for browser authorization…'));
      } catch { lost(session); }
    }
    function connect() {
      if (stopped) return;
      peers.clear();
      signaling = new Signaling(params.get('signal'), room, async (name, value) => {
        if (name === 'addPeer') { peers.add(value.peer_id); tryPeer(); }
        else if (name === 'removePeer') peers.delete(value.peer_id);
        else if (name === 'unauthorized' || name === 'roomIsLocked') status(tr('MiroTalk ha rifiutato l’ingresso.', 'MiroTalk refused the room join.'));
        else if (name === 'sessionDescription' && active && value.peer_id === active.peerID && value.session_description?.p2pRemote) {
          const session = active;
          try {
            const answer = await verify(value.session_description.p2pRemote, hostPublic, { room, to: ownID, kind: 'answer', reply: session.nonce });
            if (active !== session) return;
            session.verified = true;
            await session.pc.setRemoteDescription({ type: 'answer', sdp: answer.sdp });
          } catch { status(tr('Identità host non valida.', 'Invalid host identity.')); lost(session); }
        }
      }, () => status(tr('Signaling connesso.', 'Signaling connected.')), () => {
        if (!stopped) setTimeout(connect, 3000);
        if (!connection) status(tr('Riconnessione al signaling…', 'Reconnecting signaling…'));
      });
    }
    ui.overlay.querySelector('.p2p-retry').onclick = () => { if (active) lost(active); else tryPeer(); };
    addEventListener('pagehide', () => { stopped = true; clearTimeout(retryTimer); signaling?.close(); if (active) { clearInterval(active.heartbeat); active.pc.close(); } }, { once: true });
    status(tr('Connessione al signaling…', 'Connecting signaling…'));
    connect();
  } catch (error) { ui.message.textContent = error.message; }
  return api;
}
