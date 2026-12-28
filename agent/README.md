# Maintenance guide

p2pRemote is an AGPL-3.0 derivative of TailRemoteX11/TailRemote. The current implementation is a Go-to-Go transport proof of concept. Desktop integration is gated on a documented direct connection across real, different Internet networks. Never claim that a LAN test or a build satisfies that gate.

## Map and flow

- `poc/` is the independent Go module; commands are `cmd/p2p-keygen`, `cmd/p2p-listen`, `cmd/p2p-send`.
- `internal/signal` implements only the Engine.IO 4 / Socket.IO 4 WebSocket subset needed by MiroTalk.
- `internal/identity` generates local identities and builds mutual TLS 1.3 configurations with an exact authorized certificate pin.
- `internal/peer` owns Pion PeerConnections, selected-path verification, the detached byte stream and bounded application framing.
- `web/`, `linux/`, `tailrtc/`, `macos/`, `windows/` and `shared/` retain inherited desktop code. They are not integrated with Pion. The original README is archived in `docs/p2premote/`.
- `.github/workflows/poc.yml` verifies and builds only the prototype. Original workflows are documentation under `docs/p2premote/inherited-workflows/`.

Signaling joins a dedicated room. MiroTalk chooses the offerer. Complete SDP includes gathered candidates (non-trickle ICE). After DTLS/SCTP opens, mutual TLS runs inside the DataChannel. Only after both identity and selected-path validation may application frames be exchanged. Keepalive or transport failure recreates the connection with bounded backoff. After authentication, signaling loss/removal alone does not tear down the working DataChannel.

## Invariants

- Production MiroTalk configuration and the original TailRemote repository must not be modified.
- Room knowledge never authorizes application access. Certificates must be exchanged out of band through a trusted channel; private keys stay on their generating device.
- Never trust ICE server credentials received from signaling. TURN is configured only with the explicit `P2PREMOTE_TURN_*` environment variables.
- Do not log secrets or commit personal identities or raw test logs. Selected-pair logs include IP addresses and must be anonymized before publication.
- Bound frame sizes before allocation. Preserve SCTP message remainders in the stream adapter.
- Keep inherited licensing and attribution. Do not enable inherited release/sync workflows.

## Verification

From `poc/`:

```sh
go test -race -timeout=90s ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./cmd/...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build ./cmd/...
```

`poc/scripts/check-mirotalk.sh https://mirotalk.example.org` exercises two local processes through a real authorized signaling server after binaries have been built under `poc/bin/linux-<arch>/`. It checks orderly completion as well as echo delivery, and must be run only against a server the user authorized. It is not a WAN test.

Tests cover standard mTLS acceptance/rejection, key-file preservation, Socket.IO framing/heartbeat and a real local Pion authenticated echo. Real MiroTalk and WAN checks are manual integration tests: use the paired commands in the README and retain private evidence for both peers. `proof_complete` on both peers plus a verified non-relay pair is required; confirm network topology separately. IPv6 direct success does not prove IPv4 NAT traversal.

Keep both READMEs and `docs/p2premote/{ARCHITECTURE,SIGNALING,VALIDATION}.md` synchronized with configuration, protocol, lifecycle and gate changes. Do not report unexecuted validations as passed.
