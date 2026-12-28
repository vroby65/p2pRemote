// SPDX-License-Identifier: AGPL-3.0
// Engine.IO 4 / Socket.IO 4, WebSocket-only default namespace.
export class Signaling {
  constructor(origin, room, onEvent, onReady, onLost) {
    const url = new URL(origin);
    if (url.protocol !== 'https:' || url.username || url.password || url.search || url.hash || !['', '/'].includes(url.pathname)) throw new Error('Signaling requires an HTTPS origin');
    url.protocol = 'wss:';
    url.pathname = '/socket.io/';
    url.search = 'EIO=4&transport=websocket';
    this.ws = new WebSocket(url);
    this.ready = false;
    this.timeout = 45000;
    let timer;
    const touch = () => { clearTimeout(timer); timer = setTimeout(() => this.ws.close(), this.timeout); };
    touch();
    this.ws.onmessage = ({ data }) => {
      try {
        if (typeof data !== 'string') throw new Error('Unexpected signaling packet');
        touch();
        if (data.startsWith('0')) {
          const hello = JSON.parse(data.slice(1));
          this.timeout = Math.min(120000, hello.pingInterval + hello.pingTimeout);
          this.ws.send('40');
        } else if (data.startsWith('2')) this.ws.send('3' + data.slice(1));
        else if (data.startsWith('40')) {
          this.ready = true;
          this.emit('join', { channel: room, peer_uuid: crypto.randomUUID(), peer_name: 'p2pRemote browser', peer_info: { browserName: 'WebRTC', osName: 'Browser' }, peer_video: false, peer_audio: false, peer_video_status: false, peer_audio_status: false });
          onReady();
        } else if (data.startsWith('42')) {
          const event = JSON.parse(data.slice(2));
          if (!Array.isArray(event) || event.length !== 2) throw new Error('Invalid signaling event');
          onEvent(event[0], event[1]);
        } else if (data === '41' || data === '1' || data.startsWith('44')) this.ws.close();
      } catch { this.ws.close(); }
    };
    this.ws.onclose = () => { clearTimeout(timer); this.ready = false; onLost(); };
    this.ws.onerror = () => this.ws.close();
  }
  emit(name, value) { if (this.ready) this.ws.send('42' + JSON.stringify([name, value])); }
  close() { this.ws.close(); }
}
