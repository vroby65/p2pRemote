# p2pRemote

[Italiano](README.md) · [Source](https://github.com/vroby65/p2pRemote) · [Linux downloads](https://github.com/vroby65/p2pRemote/releases/tag/v0.2.0-rc.1)

Linux remote access from a **pure browser**, including phones/tablets, using Pion WebRTC for Go. An independent fork of [TailRemoteX11](https://github.com/iamcheyan/tailremotex11) and [TailRemote](https://github.com/LewisOrton/tailremote), retaining the UI and native capture/input/audio/clipboard/file features. **AGPL-3.0**; original history, attribution and notices preserved.

**Experimental 0.2.0.** ICE/STUN connectivity without a VPN or manual port forwarding; optional TURN for restrictive NAT/firewalls. An existing MiroTalk P2P instance supplies signaling only, with no production configuration changes. Room knowledge never authorizes access: the host and browser verify mutually pinned Ed25519 identities paired out of band.

The Go↔Go IPv4 WAN test succeeded across two real Internet networks, with srflx candidates and no TURN. Browser integration is tested separately in a local environment; this does not establish desktop WAN or every mobile browser's compatibility. See [validation and limitations](docs/p2premote/VALIDATION.md).

## Getting started

Use the Linux AMD64/ARM64 package matching your machine or [build from source](#building). Keep `p2pRemote`, `p2premote-native`, `libpion-tailrtc.so` and `web/` together. Run as the desktop user inside the graphical session, without root. The host retains TailRemote's native requirements: X11 is the tested capture path, PipeWire/PulseAudio for audio and system codecs. No service is installed automatically.

```sh
./p2pRemote init -signal https://mirotalk.example.org -viewer https://viewer.example.org/p2pRemote/
./p2pRemote start
```

Use an authorized MiroTalk server compatible with the [documented protocol](docs/p2premote/SIGNALING.md). Publish `web/` on a trusted static HTTPS origin, optionally under a subpath. No API server or Go agent is needed on the phone. HTTP localhost is permitted for development. The default public viewer is [vroby65.github.io/p2pRemote](https://vroby65.github.io/p2pRemote/); your own static hosting can also be specified.

1. Open the host's printed invitation, received through a trusted channel. Its URL fragment contains the host's public identity pin.
2. The browser displays a public pairing code. Check it on the intended device and authorize it on the host:

   ```sh
   ./p2pRemote pair BROWSER_PUBLIC_CODE
   ```

3. Press **Retry** or wait for reconnection. This public code is not a password. Only authorize known browsers; never accept an unknown participant's code from the signaling room.

Each browser profile keeps a non-exportable private key in IndexedDB. Pair each phone/browser/profile independently. Clearing site data or using private browsing requires a new pairing. WebRTC, Web Crypto Ed25519 and a secure context are required; older browsers may lack support. Streaming downloads need Service Workers and browser download permission.

Private host state lives in `~/.config/p2pRemote/`: `config.json`, `identity.pem`, `identity.key`, `authorized.json`, `runtime/`. Set `-config-dir DIR` **before** the subcommand to override it. `link` prints the invitation again. To revoke a browser, remove its code from `authorized.json`: every request checks authorization, and keepalive also closes media sessions within approximately 5 seconds. Keep clocks synchronized. One viewer is active per host; a new authorized connection replaces the previous one.

## Transport and status

APIs/files use reliable encrypted DataChannels; input/clipboard retain the original channels, video H264/H265 and Opus audio use WebRTC tracks. The initial SDP is JWS EdDSA signed and verified before transport access. Media SDP is then exchanged only through authenticated API requests. The C companion listens on `127.0.0.1:7446` only, with a private local capability; never expose it through a proxy.

The indicator shows separate **API** and **Desktop** paths: `LAN`, `Direct P2P`, `TURN relay` or gathering ICE. LAN is a private-address heuristic, not a topology proof. Keepalive runs every 5 seconds with a 15-second timeout and automatic reconnection. Interrupted files do not resume automatically. Signaling loss alone does not close a working DataChannel.

## Optional TURN

The host accepts only authorized credentials supplied through environment variables:

```text
P2PREMOTE_TURN_URL
P2PREMOTE_TURN_USERNAME
P2PREMOTE_TURN_PASSWORD
```

For example, `turns:relay.example.org:443?transport=tcp`, according to your provider. Browser bootstrap credentials can be entered in the pairing panel's TURN section and stay in memory. After authentication, the host ICE configuration is used for media. MiroTalk-advertised credentials are ignored. Never place secrets in the repository or invitation. Port 443 alone does not imply TLS. Production TURN fallback has not yet been tested with authorized credentials.

## Building

Requires Go 1.26, a C compiler, CMake, pkg-config and native libraries. The [desktop workflow](.github/workflows/desktop.yml) lists exact Ubuntu 24.04 build dependencies. Build natively on each architecture: the `c-shared` bridge requires CGO and destination libraries. Only the standalone proof of concept supports CGO-free cross compilation.

```sh
(cd poc && go test -race -timeout=90s ./... && go vet ./...)
node --test tests/*.test.mjs
scripts/build-p2premote.sh
```

The build also runs CTest and produces `dist/p2pRemote-linux-<arch>.tar.gz` containing binaries, viewer, licenses, source revision and checksums. CI builds AMD64 and ARM64. No additional JavaScript dependencies or dedicated signaling service. The small Socket.IO client implements only MiroTalk's required subset.

## Documentation and license

- [Architecture and authentication](docs/p2premote/ARCHITECTURE.md), [security](SECURITY.md).
- [MiroTalk protocol](docs/p2premote/SIGNALING.md), [validation](docs/p2premote/VALIDATION.md).
- [Go↔Go prototype and WAN procedure](docs/p2premote/POC.md).
- [Original README](docs/p2premote/TAILREMOTE-X11-README.md), [license](LICENSE), [dependencies](docs/p2premote/DEPENDENCIES.md).

Not all inherited native features have been retested on this transport. Original automatic updates and direct/VPN listeners are disabled in p2pRemote mode. Historical macOS/Windows sources remain available, but are not supported Pion distributions. The UI's **Source · AGPL-3.0** link provides corresponding source access; modified deployments must comply with the license.
