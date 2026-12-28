# Standalone Go-to-Go proof of concept

The desktop product is documented in the [main README](../../README.md). These separate prototype commands exchange authenticated data through WebRTC without the GUI. A direct IPv4 WAN proof passed on 28 December 2026; see [VALIDATION.md](VALIDATION.md).

## Build

Go 1.26; no C compiler needed for these three prototype commands.

```sh
cd host
go test -race -timeout=90s ./...
go vet ./...
mkdir -p bin
for name in p2p-keygen p2p-listen p2p-send; do
  CGO_ENABLED=0 go build -trimpath -o "bin/$name" "./cmd/$name"
done
```

For ARM64 cross-compilation set GOOS=linux GOARCH=arm64; AMD64 uses GOARCH=amd64. This is not a cross-build of the native desktop host.

The regression helper `host/scripts/check-mirotalk.sh https://mirotalk.example.org` runs two local processes using an authorized server and binaries under host/bin/linux-<arch>/. It does not prove WAN connectivity.

## Two-computer test

Generate distinct identities on each computer:

```sh
umask 077
./bin/p2p-keygen -cert identity.pem -key identity.key
```

Exchange only the public certificates through a trusted channel, saving the other as peer.pem. Never share private keys or obtain identity from the signaling room. Certificates expire after one year.

On computer B:

```sh
./bin/p2p-listen -signal https://mirotalk.example.org -room p2premote-test \
  -cert identity.pem -key identity.key -peer-cert peer.pem \
  -once -duration 15m -require-wan -ipv4
```

On computer A on a distinct Internet network:

```sh
./bin/p2p-send -signal https://mirotalk.example.org -room p2premote-test \
  -cert identity.pem -key identity.key -peer-cert peer.pem \
  -once -duration 15m -require-wan -ipv4 -message 'p2pRemote test'
```

Require-wan implies require-direct and checks distinct public mappings with no relay. A local private host candidate is accepted only with a recorded public STUN mapping for its socket. This restrictive condition can reject valid direct paths and does not prove universal topology. Document networks and absence of VPN/forwarding separately. For LAN tests use require-direct instead. The authenticated_path log contains selected ICE addresses; keep raw logs private. Both proof_complete and exit status 0 attest the authenticated echo.

Optional TURN credentials must be provided explicitly to each peer via P2PREMOTE_TURN_URL, P2PREMOTE_TURN_USERNAME and P2PREMOTE_TURN_PASSWORD, never in the repository or command arguments. ICE policy relay forces a separate relay test and is incompatible with direct/WAN requirements. Direct connections are not guaranteed for all NAT/firewall combinations.

See [architecture](ARCHITECTURE.md), [signaling](SIGNALING.md) and [dependencies](DEPENDENCIES.md). The [original prototype record](https://github.com/vroby65/p2pRemote/blob/1aa2cf03cb71f5a2d273ef9e03dedeab66056b88/docs/p2premote/POC.md) is available in Git history.
