# Validation record

A successful build or local test is not a WAN desktop test. The complete historical evidence and anonymized hashes are retained in the [original record](https://github.com/vroby65/p2pRemote/blob/1aa2cf03cb71f5a2d273ef9e03dedeab66056b88/docs/p2premote/VALIDATION.md).

## Go-to-Go WAN proof, 28 December 2026

The Linux desktop remained on its home network; the laptop used a cellular hotspot with phone Wi-Fi disabled. No VPN, new forwarding rule or MiroTalk configuration change was made. Both peers ran without TURN. At 12:42:04 UTC the authenticated direct pair was UDP/IPv4, srflx ↔ srflx, distinct public addresses. Mutual TLS succeeded, 34 bytes echoed, both peers recorded proof_complete and exited 0. The test establishes direct traversal only for those networks. The prototype also built on AMD64 and ARM64.

## Browser integration, isolated local environment

The host ran in isolated X11/Xvfb and Chrome used localhost in a secure context, with unchanged real MiroTalk signaling. These tests are not a second WAN desktop proof.

| Check | Result |
|---|---|
| Unauthorized browser in room | Offer rejected; no API access |
| Approved public key / host pin | Authenticated connection |
| H264 desktop | 1280×720, readyState 4 |
| Mouse and keyboard | Cursor moved; abc entered in virtual terminal |
| 1 MiB synthetic file upload | Byte count and SHA-256 matched |
| Clipboard file staging | Native text/uri-list and viewer notification |
| Download bytes over API | HTTP 200; 1 MiB and SHA-256 matched |
| Disallowed hidden upload destination | HTTP 403 |
| Native Opus to browser | Real samples received in isolated test |
| Download worker | Registered, active, routed to authorized peer |
| Revocation/reconnection | Media removed on revocation; restored after authorization |
| 390px browser viewport | Responsive width verified, not a physical phone test |

Browser download-manager final save has not been confirmed by automation. Byte verification is not a saved-file proof. Physical phones, desktop browser WAN, diverse NAT/firewalls, production TURN credentials and all inherited native functions remain untested.

## Experimental release

The [v0.2.0-rc.1 release](https://github.com/vroby65/p2pRemote/releases/tag/v0.2.0-rc.1) used source `d00142a4d507a4f9847113ede75260298ed7959a`; [AMD64/ARM64 CI](https://github.com/vroby65/p2pRemote/actions/runs/52319652342) succeeded. Hardware checks unavailable on CI were skipped. The actual HTTPS GitHub Pages viewer under /p2pRemote/ authenticated and displayed 1280×720 video from the package. Local package checks verified hashes and loopback authorization failure (403 without private capability). No private keys were published.

## Private invitations, 0.2.1

The real no-argument Go command opened its adjacent GTK dialog, and Xvfb tests verified copy, rotation and stop. Go and Web Crypto tests verified private JWK mode 0600, signature validation, link preservation and revocation. A real browser authenticated from a private invite without manual pairing; a second browser without its credential could not access the desktop. Rotation disconnected the original viewer; the new invite restored 1280×720 video. The test used isolated state and cache directories. This was an isolated browser test, not a new WAN test.

## Automatic invitation UI and tray, 28 December 2026

An isolated headless Chrome harness loaded a complete private invitation without a local extension or pairing input. The viewer showed no manual controls, kept the old interface hidden, and stayed on the automatic screen while reconnecting. That earlier version still offered manual setup for incomplete invitations. GTK/Xvfb with a separate D-Bus session verified that closing the window hides it in the tray, reopening activates the same application instance, a failed stop preserves the service and link, and a successful retry exits. Node, Python dialog, Go race, Go vet and diff checks passed. No physical-device or WAN test was repeated.

## Repository cleanup, 28 December 2026

After removing unsupported platforms and the obsolete C transport, local AMD64 compilation succeeded. Go race tests and vet, 58 Node tests, Python/GTK dialog tests and 36 applicable CTest tests passed. The removed Debian packaging test applied only to the deleted upstream packaging. A clean archive was unpacked and executable checksums, source revision and Pion shared-library resolution were verified. The original engine, authentication logic and viewer source were not rewritten. No new physical-device or WAN test was performed.

## Invitation-only viewer

Headless Chrome checked the desktop surface with a synthetic invitation and no reachable host. Missing, incomplete and malformed invitations did not start the viewer. A Go regression test checks that an entry in an old authorization file cannot restore a revoked invitation. These checks do not establish live video or WAN connectivity.


## Lossless desktop tiles

On AMD64, the native test verified that the initial batch contains all tiles, an unchanged frame leaves the revision unchanged, and a one-pixel change sends only its tile. A live test used an isolated 1280 × 720 Xvfb desktop, an isolated Chrome profile and MiroTalk signaling. Chrome rendered the tile overlay with exact RGB values before and after modifying a small area. This test covered X11 shared-memory capture on the local machine. Wayland, a connection from another device and performance over the Internet were not measured.

## Files panel and compact invitations

A local test with an isolated Chrome profile and X11 desktop opened a 197-character compact invitation, generated its QR image, uploaded a nested folder through the Files panel, and downloaded a ZIP through the browser with the original file contents and empty subfolder intact. The test host used a separate port and profile. Go tests also cover zero-byte files, restricted paths and interrupted ZIP reads. Existing invitation parsing remains covered by JavaScript tests.
