# p2pRemote

[Source](https://github.com/vroby65/p2pRemote) · [Linux downloads](https://github.com/vroby65/p2pRemote/releases)

Linux remote access from a **pure browser**, including phones/tablets, using Pion WebRTC for Go. Based on the work of [iamcheyan](https://github.com/iamcheyan) and [LewisOrton](https://github.com/LewisOrton). **AGPL-3.0**; original history, attribution and notices preserved.

**Experimental 0.2.1 (current source).** ICE/STUN connectivity without a VPN or manual port forwarding; optional TURN for restrictive NAT/firewalls. An existing MiroTalk P2P instance supplies signaling only, with no production configuration changes. Room knowledge never authorizes access: the host and recipient verify Ed25519 signatures; the private invitation grants access without exposing its credential to signaling.

The Go↔Go IPv4 WAN test succeeded across two real Internet networks, with srflx candidates and no TURN. Browser integration is tested separately in a local environment; this does not establish desktop WAN or every mobile browser's compatibility. See [validation and limitations](docs/p2premote/VALIDATION.md).

## Install and share

Extract the Linux AMD64/ARM64 package matching your architecture (or build the current source below) and run from its directory:

```sh
./install.sh
p2pRemote
```

Installation is per user. Each source revision is installed separately, keeping earlier installations available for rollback. The lowercase command `p2premote` and the **p2pRemote** application menu entry also work. Running without arguments starts its background service and opens a dialog containing the address for controlling this PC.

1. Click **Copy link**.
2. Send it through Telegram, email, WhatsApp or another trusted channel.
3. The recipient opens the link in a compatible browser and connects to the desktop, including from phones/tablets. They do not install anything locally; the browser needs secure HTTPS plus WebRTC and Web Crypto Ed25519 support.

**Anyone holding the link can control the PC.** It contains a private credential in its URL fragment, independent of the room identifier. **New link** revokes the previous invitation; **Stop service** closes access and revokes it. Closing the window hides the dialog in the system tray without stopping access: use the tray icon to open it again, or choose **Stop service and quit** to stop the service and exit. Closing the browser does not revoke the link. If stopping fails, the link and service remain available so the operation can be retried. Automatic startup at login remains disabled.

Only the host dialog opens locally. The program does not open a local browser or start Tailscale. It uses the configured MiroTalk signaling without opening its site, installing it or changing its configuration. The public viewer is [vroby65.github.io/p2pRemote](https://vroby65.github.io/p2pRemote/); share the complete link shown in the dialog.

Private state lives in `~/.config/p2pRemote/`: host identity, `config.json`, `invitation.json`, `runtime/`. `invitation.json` is a private key: never publish or commit it. File staging uses `~/.cache/p2pRemote/`. Reopening the dialog preserves a running invitation; opening after stopping creates a new one. Automatic service recovery after failure preserves the link so reconnection can work.

Advanced commands: `start` runs in the foreground, `link` prints the private invitation, `renew-link` rotates it. Service logs never print the private link. Place `-config-dir DIR` before the subcommand. To configure another signaling server/static hosting, use `init -signal https://mirotalk.example.org -viewer https://viewer.example.org/project/` on a new profile.

The Linux dialog needs Python 3, GTK3 and XApp (`python3-gi`, `gir1.2-gtk-3.0`, `gir1.2-xapp-1.0`); capture and codecs retain native project requirements. Run within the graphical user's session. The recipient's browser requires secure HTTPS, WebRTC and Web Crypto Ed25519. Service Workers are optional and are needed only for streamed downloads, together with browser download permission. One viewer connection is active per host.

Use **Copy link** to share a private invitation or **Show QR code** to scan it on another device. New links use a shorter fragment with the same revocable credential. Older invitation links still work.

## Copy files and folders

Open **Files** in the browser toolbar. Choose **Downloads** or **Desktop** on the remote PC, then select files or drop files or folders into the panel. Drag a folder to preserve empty subfolders. Colliding filenames are renamed. Upload progress and cancellation are available in the transfer queue.

For downloads, browse the visible files in the remote user's home directory. Use **Download** for files or **Download ZIP** for folders. Folder downloads stream a ZIP archive and preserve nested and empty folders. Hidden entries, symbolic links and special files are excluded. The browser manages download progress and cancellation.

## Transport and status

APIs/files use reliable encrypted DataChannels; input/clipboard retain the original channels, video H264/H265 and Opus audio use WebRTC tracks. The initial SDP is JWS EdDSA signed and verified before transport access. Media SDP is then exchanged only through authenticated API requests. The C companion listens on `127.0.0.1:7446` only, with a private local capability; never expose it through a proxy.

The toolbar appears when the desktop starts and hides after a few seconds. Use **Controls** at the top center to reopen the toolbar or pin it to keep it visible. Without a valid invitation, the page stays blank. Keepalive runs every 5 seconds with a 15-second timeout and automatic reconnection. Interrupted files do not resume automatically. Signaling loss alone does not close a working DataChannel.

For supported SDR captures in shared memory, the viewer updates each 128 × 128 tile independently. A tile that stays still for 750 ms is drawn with lossless RGB pixels at the capture resolution. Moving tiles show the video below until they settle. Unchanged tiles stay sharp without being resent. Data Saver mode and unsupported capture formats use the video stream. The browser still fits the desktop to its available space.

## Optional TURN

The host accepts only authorized credentials supplied through environment variables:

```text
P2PREMOTE_TURN_URL
P2PREMOTE_TURN_USERNAME
P2PREMOTE_TURN_PASSWORD
```

For example, `turns:relay.example.org:443?transport=tcp`, according to your provider. The browser uses STUN for bootstrap. After authentication, the host ICE configuration is used for media. MiroTalk-advertised credentials are ignored. Never place secrets in the repository or invitation. Port 443 alone does not imply TLS. Production TURN fallback has not yet been tested with authorized credentials.

## Project layout

- `host/` — Go service, WebRTC/Pion and authentication.
- `linux/` — native desktop capture, audio, input and codecs.
- `desktop/` — GTK share-link dialog.
- `web/` — browser viewer.
- `shared/` — shared code and inherited native ABI.
- `scripts/`, `tests/`, `docs/` — build, tests and documentation.

## Building

Requires Go 1.26, a C compiler, CMake, pkg-config and native libraries. The [desktop workflow](.github/workflows/desktop.yml) lists exact Ubuntu 24.04 build dependencies. Build natively on each architecture: the `c-shared` bridge requires CGO and destination libraries. Only the standalone proof of concept supports CGO-free cross compilation.

```sh
(cd host && go test -race -timeout=90s ./... && go vet ./...)
node --test tests/*.test.mjs
scripts/build-p2premote.sh
```

The build also runs CTest and produces `dist/p2pRemote-linux-<arch>.tar.gz` containing binaries, viewer, licenses, source revision and checksums. CI builds AMD64 and ARM64. No additional JavaScript dependencies or dedicated signaling service. The small Socket.IO client implements only MiroTalk's required subset.

## Documentation and license

- [Architecture and authentication](docs/p2premote/ARCHITECTURE.md), [security](SECURITY.md).
- [MiroTalk protocol](docs/p2premote/SIGNALING.md), [validation](docs/p2premote/VALIDATION.md).
- [Go↔Go prototype and WAN procedure](docs/p2premote/POC.md).
- [Original README](https://github.com/vroby65/p2pRemote/tree/1aa2cf03cb71f5a2d273ef9e03dedeab66056b88/docs/p2premote), [license](LICENSE), [dependencies](docs/p2premote/DEPENDENCIES.md).

Not all inherited native features have been retested on this transport. Original automatic updates and direct/VPN listeners are disabled in p2pRemote mode. Unsupported historical macOS/Windows sources and the original website remain in Git history, not in the active tree. The host dialog’s **Source code (AGPL-3.0)** link provides corresponding source access; modified deployments must comply with the license.
