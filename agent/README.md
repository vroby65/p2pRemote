# Maintenance guide

p2pRemote is an AGPL-3.0 derivative of TailRemoteX11/TailRemote. The Go↔Go prototype passed a documented direct IPv4 connection across real, different Internet networks. A LAN test or a build never substitutes for that gate. Browser desktop integration uses a different, documented authentication flow and must be validated separately.

## Map and flow

- `poc/` is the Go module. `cmd/p2pRemote` manages browser host state and launches the C companion; `cmd/pion-tailrtc` is a c-shared implementation of the original TailRTC ABI.
- `internal/signal` implements only the Engine.IO 4 / Socket.IO 4 WebSocket subset needed by MiroTalk.
- `internal/webauth` and `web/p2p/auth.js` use standard compact JWS EdDSA with pinned authorized Ed25519 keys. They sign full bootstrap SDP, including DTLS fingerprints, room, audience, freshness and nonce bindings.
- `internal/browserhost` verifies authorization before creating Pion connections, serves bounded streaming HTTP-over-DataChannel to the private loopback companion, keeps sessions alive and tears down media on revocation/loss.
- `internal/native` owns Pion media/input and RTCP/GCC. `linux/src/` retains native capture, encoding, input, audio, clipboard and file handling. The bridge preserves the public `tailrtc/include/tailrtc.h` ABI.
- `web/p2p/loader.js` intercepts same-origin `/api/` requests; the viewer is static HTTPS. `web/p2p-sw.js` handles streaming browser downloads. Retain hosting subpaths and identity fragments across display changes.
- `internal/identity`, `internal/peer` and commands `p2p-keygen`, `p2p-listen`, `p2p-send` retain the standalone Go↔Go mTLS prototype; this is not browser authentication.
- `scripts/build-p2premote.sh` builds a native CGO package and executes CTest. `.github/workflows/desktop.yml` builds Linux AMD64/ARM64; `poc.yml` also cross compiles the standalone prototype.
- Historical `tailrtc/`, `macos/`, `windows/` remain for provenance. Original workflows are archived under `docs/p2premote/inherited-workflows/` and must not be re-enabled.

## Invariants

- Never modify production MiroTalk configuration or the original TailRemote repository.
- Room knowledge never authorizes access. Exchange host invitation pins and browser public pairing codes through a trusted channel independent of signaling. No media or native API before authenticated bootstrap.
- Never trust ICE server credentials received from signaling. Host TURN is explicit `P2PREMOTE_TURN_*`; browser bootstrap TURN remains in memory.
- Native companion must bind only loopback, use its private local capability and keep inherited direct/VPN/updater routes unavailable in Pion mode. Never expose the local listener through a proxy.
- Private state belongs outside the repository. Never log keys/TURN secrets; raw path logs contain IPs and must be anonymized before publication.
- Bound frames/queues before allocation and preserve backpressure. Keep SCTP remainders in the prototype stream adapter. File transfers must not require whole-file buffering.
- A peer owns its native media sessions. Close/revocation must cancel RPC and delete those sessions before host destruction. Never hold a session stats mutex across network writes or C callbacks. Guard C callback userdata lifetime across Go shutdown.
- A loaded shared library must be replaced atomically, never truncated in place.
- Retain inherited licenses/attribution, package third-party notices and keep the AGPL source link visible in the UI.

## Verification

From the repository root:

```sh
(cd poc && go test -race -timeout=90s ./... && go vet ./...)
node --test tests/*.test.mjs
scripts/build-p2premote.sh
```

Native packages require system C development dependencies listed in `desktop.yml` and a native Go toolchain per architecture. CGO-free cross compilation applies only to the three prototype commands. Build output is `dist/p2pRemote-linux-<arch>.tar.gz`.

Tests exercise JWS pin/context rejection, Go/Web Crypto interoperability, native Pion H264/input and streaming HTTP through real DataChannels, plus inherited native/browser behavior. Use `tests/p2p-browser-fixture.html` only in an isolated development server next to `web/`; never publish it as the viewer. Test with a separate config directory and Xvfb, avoiding the real user's clipboard/desktop. Real media, files, revocation/reconnection, mobile and WAN are integration checks; report only executed outcomes in `docs/p2premote/VALIDATION.md`.

`poc/scripts/check-mirotalk.sh URL` uses a real authorized signaling server and two local processes. It is not a WAN test. For a WAN proof keep private evidence from both peers: successful authenticated echo, `proof_complete`, exit 0, selected non-relay pair and separately confirmed distinct networks. IPv6 alone does not establish IPv4 NAT traversal.

Keep both READMEs, SECURITY and `docs/p2premote/{ARCHITECTURE,SIGNALING,VALIDATION,DEPENDENCIES}.md` synchronized with configuration, protocol, lifecycle and distribution changes. Do not report unexecuted validations as passed.
