# Security policy

p2pRemote is experimental remote access software. A browser with the current invitation controls the graphical user's desktop, clipboard and permitted files. Do not expose the loopback companion through a reverse proxy.

The **Files** panel allows invitation holders to list and download visible regular files under the host account's home directory. The file browser and ZIP downloads exclude hidden entries, symbolic links and special files. Share invitations only with people you trust to see those files.

The browser integration uses standard compact JWS EdDSA/Ed25519 to authenticate complete bootstrap SDP and its DTLS fingerprints. The default share link contains a host public pin and a private Ed25519 invitation key in its URL fragment. Treat the full link as a bearer credential: anyone holding it may control the PC. Exchange it through a trusted channel independent of MiroTalk. The browser imports the invitation key as non-exportable and keeps it in memory; the original secret still exists in the URL and host private file. Media SDP is then exchanged only through the authenticated DataChannel API. Room knowledge alone never grants access. The Go↔Go prototype separately uses mutual TLS 1.3 inside its DataChannel.

The host checks the current invitation key on each request and keepalive. Rotating/deleting the invitation key revokes its active sessions at the next keepalive (approximately five seconds); stopping the service closes access immediately. Protect the host key and the trusted HTTPS viewer origin. A browser's non-exportable key does not protect against malicious code served by that origin. Transport authentication does not protect against endpoint compromise, denial of service or a host administrator's actions. Signaling can observe IP/SDP metadata and disrupt availability.

TURN credentials are opt-in and must never be committed, logged or embedded in invitations. MiroTalk-advertised credentials are ignored. Raw selected-pair test logs contain IP addresses: keep them private and publish anonymized evidence only.

See the [architecture and security boundary](docs/p2premote/ARCHITECTURE.md) and [executed validation](docs/p2premote/VALIDATION.md). Not all inherited desktop features, mobile browsers, NAT combinations or TURN providers have been tested. There has been no independent security audit.

Report p2pRemote-specific issues to this repository's maintainer. Use GitHub private vulnerability reporting if available; otherwise request a private contact channel without posting exploit details or secrets. Do not send p2pRemote issues to upstream or MiroTalk maintainers. The inherited policy is archived in [the original Git revision](https://github.com/vroby65/p2pRemote/tree/1aa2cf03cb71f5a2d273ef9e03dedeab66056b88/docs/p2premote) for provenance.
