#!/bin/bash
# SPDX-License-Identifier: AGPL-3.0
# Two local processes exercise a real, authorized MiroTalk signaling endpoint.
# This regression check does NOT validate WAN NAT traversal.
set -euo pipefail
if [ "$#" -ne 1 ]; then echo "Usage: $0 https://mirotalk.example.org" >&2; exit 2; fi
cd "$(dirname "$0")/.."
bin="$PWD/bin/linux-$(go env GOARCH)"
work=$(mktemp -d)
listener=
cleanup() {
 if [ -n "$listener" ]; then kill "$listener" 2>/dev/null || true; wait "$listener" 2>/dev/null || true; fi
 rm -rf "$work"
}
trap cleanup EXIT
for name in a b; do "$bin/p2p-keygen" -cert "$work/$name.pem" -key "$work/$name.key"; done
room="p2premote-regression-$(date -u +%Y%m%d%H%M%S)-$RANDOM"
unset P2PREMOTE_TURN_URL P2PREMOTE_TURN_USERNAME P2PREMOTE_TURN_PASSWORD
"$bin/p2p-listen" -signal "$1" -room "$room" -cert "$work/b.pem" -key "$work/b.key" -peer-cert "$work/a.pem" -once -duration 30s -require-direct -ipv4 > "$work/listen.log" 2>&1 &
listener=$!
if "$bin/p2p-send" -signal "$1" -room "$room" -cert "$work/a.pem" -key "$work/a.key" -peer-cert "$work/b.pem" -once -duration 30s -require-direct -ipv4 > "$work/send.log" 2>&1; then
 status=0
else
 status=$?
fi
if [ "$status" = 0 ]; then
 if wait "$listener"; then listener=; else status=$?; listener=; fi
fi
cat "$work/listen.log" "$work/send.log"
exit "$status"
