# p2pRemote architecture

A direct IPv4 Go-to-Go test across two real networks succeeded. See [validation](VALIDATION.md) for what has and has not been tested. The desktop implementation operates through a regular HTTPS browser. The upstream X11 repository and production MiroTalk service are unchanged.

```mermaid
flowchart LR
    V[HTTPS browser: viewer + Web Crypto] <-->|WSS Socket.IO: JWS SDP| M[Existing MiroTalk P2P]
    H[Go gateway + Pion] <-->|WSS Socket.IO| M
    V <-->|ICE + STUN| S[STUN]
    H <-->|ICE + STUN| S
    V <-->|DTLS / SCTP: control and APIs/files| H
    V <-->|DTLS-SRTP: H264/H265 + Opus| H
    H <-->|C shared ABI| C[Native capture, input, clipboard, files]
    H <-->|Private loopback HTTP| C
    V <-.->|Encrypted relay if configured| T[Optional TURN]
    T <-.-> H
```

## Component map

Base: the upstream X11 project commit `4f7dee6e76e13d3cbb41169e024362f6627f4889`. Native capture, codecs, input and transfers are reused. The viewer presents only the desktop and accepts remote input.

| Path | Responsibility |
|---|---|
| `host/cmd/p2pRemote` | Identity, configuration, invitation rotation, native companion launch |
| `host/internal/browserhost` | MiroTalk, authorization, DataChannel RPC, keepalive, revocation |
| `host/internal/webauth` | Standard EdDSA JWS, context and freshness checks |
| `host/internal/native` | Pion media/input, H264/H265, Opus, RTCP, NACK and GCC |
| `host/cmd/pion-tailrtc` | Go/C bridge implementing `shared/tailrtc.h` |
| `linux/src/` | Native desktop capture, codecs, input, audio, clipboard and file handling |
| `desktop/` | GTK share-link dialog |
| `web/p2p/`, `web/p2p-sw.js` | Signed bootstrap, signaling, DataChannel API and streamed downloads |

The companion `p2premote-native` loads `libpion-tailrtc.so`. The C ABI is retained, but only the Pion implementation is built. The native listener uses TCP loopback port 7446 and a private random capability in `runtime/local.key`. It must never be exposed on the LAN or through a proxy. The old direct/VPN and updater routes are disabled.

## Mutual authentication

Browser bootstrap uses compact EdDSA/Ed25519 JWS with Web Crypto and Go JOSE. The Go-to-Go prototype separately uses mutual TLS 1.3. No custom cryptography is introduced.

The default private share link includes the host public key pin and a revocable Ed25519 invitation key in the URL fragment. Possession of that invitation authorizes desktop control. The host stores the private key in `invitation.json` with mode 0600. The viewer imports it as non-exportable and signs the full SDP. Never expose the link or key to signaling, logs or process arguments. Old browser approvals are ignored.

The offer includes version, type, room, sender, audience, random nonce, timestamp, SDP and DTLS fingerprints. The host checks authorization, signature, context, freshness and replay before creating a PeerConnection. The signed answer is bound to the offer nonce and verified against the host pin. The second media PeerConnection is negotiated through the authenticated API.

`typ=p2pRemote-sdp+jws`, `kid=base64url(SHA256(pubkey))`; time window ±120 seconds, nonce 32 bytes, SDP maximum 256 KiB. Replay cache is bounded to 256 entries. Clocks must be synchronized.

Compact fragments use `k` for the concatenated 32-byte host public key, 32-byte invitation seed and 32-byte invitation public key, and `r` for the room. Standard signaling and STUN values are omitted. The viewer also accepts the previous JWK-based fragment. QR codes are rendered locally from the complete invitation.

Authorization is rechecked on API requests and keepalive. Rotation revokes the previous invitation and closes associated media sessions. Only one viewer is active per host; an authorized viewer has the graphical user's remote-control privileges.

## Transport and lifecycle

ICE attempts host/srflx/prflx candidates and relay only when explicitly configured. STUN discovers mappings; ICE keeps them open. Direct connectivity is not guaranteed. MiroTalk carries signaling metadata, not media or file content. Its advertised ICE credentials are ignored. TURN relays encrypted traffic and observes relay metadata.

Bootstrap uses `p2p-control`, ping every 5 seconds and timeout 15 seconds. Each HTTP request uses an ordered reliable `p2p-http` channel (maximum eight concurrent); JSON metadata ≤64 KiB, chunks ≤16 KiB, upload/download credits and explicit completion. Bodies are streamed without whole-file buffering, with a declared 1 TiB bound and two-minute inactivity timeout. Only `/api/` GET/POST/DELETE are forwarded. Authentication, cookie and hop-by-hop headers are excluded; the gateway inserts its private loopback capability. Interrupted transfers must restart.

The authenticated file browser opens on demand and lists visible regular files and directories under the host user's home. Uploads can target a selected visible directory in that home or one of the usual shortcuts. The native upload handler validates the selected directory before using the existing streaming transfer queue. Downloads stream over the DataChannel to the browser's save picker or, where the picker is unavailable, through the service worker to the browser download manager. Folders stream as ZIP archives. Download paths are resolved inside an OS file root, and directory archives skip hidden entries, links and special files.

Media uses H264/H265 and Opus WebRTC tracks and existing input/mouse channels. Pion interceptors handle RTCP/NACK/PLI/FIR and TWCC/GCC. Some legacy statistics remain zero; performance and compatibility depend on drivers.

The viewer may request lossless desktop tiles when creating a media session. For SDR RGB shared-memory capture up to 4096 × 2160, the host tracks changes in 128 × 128 tiles at the capture resolution. The viewer polls the authenticated session endpoint for tile changes by revision. After a tile stays still for 750 ms, the next poll receives its lossless pixels. Until then, a record with bit 31 set in the tile index clears that tile and exposes the video below. The viewer selects this behavior with `motion=1`. Earlier viewers retain their whole-frame idle check. Each batch contains a little-endian width, height, revision and tile count followed by tile indices and packed RGB data, compressed with zlib. A canvas mirrors the video layout, with video visible during motion or when tiles are unavailable. Only the peer that created the session can request its tiles.

ICE disconnected/failed/keepalive intervals are 5/20/2 seconds. The browser sends the signed offer or media offer when gathering completes, or after 4 seconds if candidates are available. Gathering has a 20-second deadline. The control channel has 30 seconds to open. Signaling reconnects after 3 seconds, browser peer retry after 2 seconds. An established transport survives signaling loss alone. Failed channels recreate the session; media is cleaned up on revocation or closure, before destroying the native host.

The viewer has no status panel. Missing or invalid invitations leave the viewer blank.

## Trust boundaries and distribution

The HTTPS viewer origin is trusted; a malicious origin can use browser-held keys. Compromised signaling can see SDP/IP metadata and disrupt availability, but cannot sign as an authorized peer. Transport authentication does not protect compromised endpoints or stolen keys. Protect Linux account, configuration and viewer origin. Do not expose loopback.

Linux AMD64/ARM64 are the supported build targets. The old C WebRTC implementation and unsupported hosts remain in Git history only. The upstream installation and MiroTalk service are independent. Native state is in the p2pRemote config/runtime and cache directories.

The host dialog starts only the p2pRemote service, preserves a running invitation, and rotates it on new-link or after stopping. Closing its window hides it in the system tray; the tray icon restores the same dialog, and its stop action exits only after the service stops successfully. A failed stop leaves the service and invitation intact. Closing the viewer browser does not revoke the invitation. Read [SECURITY.md](../../SECURITY.md) before deploying.

For the detailed historical architecture and test record, see the [original revision](https://github.com/vroby65/p2pRemote/blob/1aa2cf03cb71f5a2d273ef9e03dedeab66056b88/docs/p2premote/ARCHITECTURE.md).
