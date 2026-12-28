# p2pRemote

[Italiano](README.md)

Independent derivative of [TailRemoteX11](https://github.com/iamcheyan/tailremotex11) and [TailRemote](https://github.com/LewisOrton/tailremote), under **AGPL-3.0**. Original notices and Git history are retained.

**Stage 1: proof of concept.** The Go programs in `poc/` exchange text over a Pion WebRTC DataChannel using an existing MiroTalk P2P Socket.IO signaling server. Desktop control is not integrated. Original C sources and the browser UI are retained for the next stage; running them still runs the original product and its network/authentication model.

**WAN IPv4 validation passed on December 28, 2026:** different real networks, srflx candidates, direct data without TURN, mutual authentication and exit code 0 on both peers. Stage 2 can now target a pure-browser viewer; desktop integration is not implemented yet. LAN and simulated NAT tests do not satisfy that gate. See the [validation record](docs/p2premote/VALIDATION.md).

## Build

Go 1.26 is required. The prototype has no C build dependencies.

```sh
cd poc
go test -race -timeout=90s ./...
go vet ./...
mkdir -p bin
for name in p2p-keygen p2p-listen p2p-send; do
  CGO_ENABLED=0 go build -trimpath -o "bin/$name" "./cmd/$name"
done
```

The regression script `poc/scripts/check-mirotalk.sh https://mirotalk.example.org` uses two local processes with an authorized real server. Build binaries under `poc/bin/linux-<arch>/` first. It checks orderly completion on both peers, not WAN traversal.

Use `GOOS=linux GOARCH=amd64` or `GOARCH=arm64` with `CGO_ENABLED=0` for cross-compilation. This builds the prototype, not the inherited desktop host.

## Run on different networks

Generate a separate identity on each peer:

```sh
umask 077
./bin/p2p-keygen -cert identity.pem -key identity.key
```

Exchange **only the public certificate** through a trusted channel, such as verified SSH, and save the remote certificate as `peer.pem`. Keep each `.key` on the device that generated it. Never trust a certificate obtained from the MiroTalk room. Certificates expire after one year; renew through another trusted exchange.

On B:

```sh
./bin/p2p-listen -signal https://mirotalk.example.org -room p2premote-test \
  -cert identity.pem -key identity.key -peer-cert peer.pem \
  -once -duration 15m -require-wan -ipv4
```

On A, using a different Internet connection:

```sh
./bin/p2p-send -signal https://mirotalk.example.org -room p2premote-test \
  -cert identity.pem -key identity.key -peer-cert peer.pem \
  -once -duration 15m -require-wan -ipv4 -message 'p2pRemote test'
```

`-require-wan` implies `-require-direct`: it requires distinct local public/STUN and selected remote public addresses, and rejects relay candidates. A private selected local host candidate is accepted only when the same socket has a recorded public STUN mapping. This intentionally strict check may reject valid direct paths. Also record the actual networks and confirm that VPN and port forwarding were not used. `-ipv4` restricts candidates to UDP/IPv4 for an IPv4 NAT traversal test. For LAN tests replace it with `-require-direct`.

Both peers must log `proof_complete` and exit 0. `authenticated_path` records the selected ICE pair after mutual authentication. Keep logs private because they contain IP addresses. With no explicitly configured TURN server, relay is unavailable even when MiroTalk advertises one.

The prototype reconnects signaling and recreates the PeerConnection after loss, with bounded backoff and an overall `-duration` limit. Use a background process manager with persistent logs and an exit-status-based desktop notification for unattended tests.

## Optional TURN

Set all three environment variables on both peers using authorized credentials:

```text
P2PREMOTE_TURN_URL
P2PREMOTE_TURN_USERNAME
P2PREMOTE_TURN_PASSWORD
```

Use the provider's authorized `turn:` or `turns:` URL and transport. Port 443 alone does not mean TLS. Default ICE policy `all` permits direct or relay selection; `-ice-policy relay` forces a separate relay test and conflicts with direct verification flags. Certain NAT/firewall combinations require TURN. Never commit credentials or include them in command arguments.

See the [architecture/security notes](docs/p2premote/ARCHITECTURE.md), [signaling protocol](docs/p2premote/SIGNALING.md), [original README](docs/p2premote/TAILREMOTE-X11-README.md), [license](LICENSE) and [dependency notes](docs/p2premote/DEPENDENCIES.md).

Only prototype CI is active. Original workflows are archived to prevent inherited TailRemote synchronization or releases in this independent repository. The original checkout, installed services and production MiroTalk configuration are separate from this project.
