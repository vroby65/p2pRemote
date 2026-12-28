# Dependencies and provenance

The original code and derivative are distributed under AGPL-3.0, preserved in `LICENSE`. Original authors and copyrights remain in their files. See `THIRD_PARTY_LICENSES.md` for notices from the original project.

Go uses Pion WebRTC v4 (MIT), Pion DataChannel (MIT), Gorilla WebSocket (BSD-2-Clause), and Go JOSE v4 (Apache-2.0). Exact direct and transitive versions are recorded in `host/go.mod` and `host/go.sum`. The prototype uses standard Go TLS and X.509; browser authentication uses Web Crypto Ed25519 and JWS. The c-shared library integrates Pion RTCP/TWCC/GCC interceptors. The viewer adds no external JavaScript dependencies.

The project includes no MiroTalk source: its client implements the observed signaling protocol. Production secrets are neither read nor distributed. Generated packages include the project license and applicable dependency notices; the UI links to corresponding source. Complete Go dependency notices in `host/THIRD_PARTY_LICENSES.txt` ship as `GO_LICENSES.txt`.
