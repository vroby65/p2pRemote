# MiroTalk P2P compatibility

Verified on 28 December 2026 against the active production deployment, without modification. The active source declared Socket.IO `^4.7.5`; the deployment is not a Git checkout, so no upstream commit is asserted.

- Engine.IO 4 with WebSocket transport; HTTP polling returns `400 Transport unknown` as expected.
- WSS upgrade, Engine.IO OPEN and Socket.IO CONNECT succeeded. OPEN advertises ping every 25 seconds and timeout 20 seconds.

## Wire protocol

1. `GET /socket.io/?EIO=4&transport=websocket` over verified WSS.
2. Server sends `0{...}`; client sends `40`; server returns `40{...}`.
3. Events use `42["name",{...}]`; Engine.IO ping `2...` receives pong `3...` with the same payload.
4. `join` includes channel, channel_password, peer_uuid, peer_name, peer_info and audio/video/status flags. peer_info is required even for non-media peers.
5. `addPeer` supplies peer_id, should_create_offer, peers and iceServers. The prototype uses the first two fields; advertised ICE credentials are intentionally ignored.
6. `relaySDP` conveys peer_id and session_description; the recipient receives `sessionDescription` with the sender ID.
7. Non-trickle ICE collects candidates into SDP, so relayICE/iceCandidate events are not needed.
8. removePeer causes session reconstruction; unauthorized or roomIsLocked prevents joining. Authenticated MiroTalk deployments would require an authorized token; these controls are not bypassed.

The browser sends a session_description object with type "offer", empty sdp and a compact JWS in the p2pRemote field. The host returns type "answer" in the same format. Actual SDP is in the verified signed payload. Browser is the offerer regardless of should_create_offer. Host key IDs, not temporary Socket.IO IDs, identify peers. Media negotiation takes place via the authenticated DataChannel. Use a dedicated room; standard MiroTalk clients do not handle this application payload.

No real meeting rooms, webcam, microphone, chat, whiteboard or administrative configuration are used by the signaling client. The service may log IP/room/SDP metadata. MiroTalk is not a standardized signaling API; compatibility is deployment-dependent. Admission restrictions still apply. A separate minimal signaling service is an unimplemented alternative if required. Do not change production MiroTalk for this client.

See [MiroTalk](https://github.com/miroslavpejic85/mirotalk), [Engine.IO protocol](https://socket.io/docs/v4/engine-io-protocol/), [Socket.IO protocol](https://socket.io/docs/v4/socket-io-protocol/) and [Pion WebRTC](https://pkg.go.dev/github.com/pion/webrtc/v4).
