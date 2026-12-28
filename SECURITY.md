# Security policy

p2pRemote is experimental remote access software. A paired browser controls the graphical user's desktop, clipboard and permitted files. Do not expose the loopback companion through a reverse proxy.

The browser integration uses standard compact JWS EdDSA/Ed25519 to authenticate complete bootstrap SDP and its DTLS fingerprints. Host public pins and browser pairing codes must be exchanged through a trusted channel independent of MiroTalk. Media SDP is then exchanged only through the authenticated DataChannel API. Room knowledge alone never grants access. The Go↔Go prototype separately uses mutual TLS 1.3 inside its DataChannel.

The host checks its private authorization list on each request and keepalive. Removing a key revokes its active sessions. Protect the host key and the trusted HTTPS viewer origin. A browser's non-exportable key does not protect against malicious code served by that origin. Transport authentication does not protect against endpoint compromise, denial of service or a host administrator's actions. Signaling can observe IP/SDP metadata and disrupt availability.

TURN credentials are opt-in and must never be committed, logged or embedded in invitations. MiroTalk-advertised credentials are ignored. Raw selected-pair test logs contain IP addresses: keep them private and publish anonymized evidence only.

See the [architecture and security boundary](docs/p2premote/ARCHITECTURE.md) and [executed validation](docs/p2premote/VALIDATION.md). Not all inherited desktop features, mobile browsers, NAT combinations or TURN providers have been tested. There has been no independent security audit.

Report p2pRemote-specific issues to this repository's maintainer. Use GitHub private vulnerability reporting if available; otherwise request a private contact channel without posting exploit details or secrets. Do not send p2pRemote issues to TailRemote or MiroTalk maintainers. The inherited policy is archived in `docs/p2premote/TAILREMOTE-X11-SECURITY.md` for provenance.
