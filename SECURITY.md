# Security policy

p2pRemote is currently a transport proof of concept, not a released remote desktop service. Only the Go programs in `poc/` use the new authentication model. The inherited desktop sources retain their original network and authentication behavior and have not been integrated with Pion.

The prototype requires out-of-band exchange of authorized peer certificates and mutual TLS 1.3 inside the WebRTC DataChannel. Never authorize a peer using only a room name or a certificate obtained from the signaling room. Keep private keys local, protect TURN credentials and redact IP addresses in public test reports.

See [the architecture and security boundary](docs/p2premote/ARCHITECTURE.md). Signaling availability, compromised endpoints, certificates whose private keys are stolen and denial of service from unauthorized room participants are outside the protection provided by transport authentication.

Report p2pRemote-specific security issues to this repository's maintainer. Use GitHub private vulnerability reporting if available; otherwise request a private contact channel without publishing exploit details or secrets. Do not send p2pRemote issues to TailRemote or MiroTalk maintainers. The inherited TailRemoteX11 security policy is archived in `docs/p2premote/TAILREMOTE-X11-SECURITY.md` for source provenance.
