#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
revision=$(git -C "$root" rev-parse HEAD)
if ! git -C "$root" diff --quiet HEAD; then revision="$revision-dirty"; fi
arch=$(go env GOARCH)
out="$root/dist/p2pRemote-linux-$arch"
build="$root/linux/build-p2premote-$arch"
mkdir -p "$out"
(cd "$root/host" && go build -trimpath -ldflags="-s -w" -buildmode=c-shared -o "$out/libpion-tailrtc.next.so" ./cmd/pion-tailrtc && go build -trimpath -ldflags="-s -w" -o "$out/p2pRemote.next" ./cmd/p2pRemote)
rm "$out/libpion-tailrtc.next.h"
mv "$out/libpion-tailrtc.next.so" "$out/libpion-tailrtc.so"
mv "$out/p2pRemote.next" "$out/p2pRemote"
cmake -S "$root/linux" -B "$build" -DCMAKE_BUILD_TYPE=Release \
  -DP2PREMOTE_PION_LIBRARY="$out/libpion-tailrtc.so" -DP2PREMOTE_VERSION=0.2.1
cmake --build "$build" --parallel "${BUILD_JOBS:-2}"
cmake -E create_symlink "$out/libpion-tailrtc.so" "$build/libpion-tailrtc.so"
env -u DISPLAY -u XAUTHORITY -u WAYLAND_DISPLAY -u XDG_SESSION_TYPE ctest --test-dir "$build" --output-on-failure
install -m755 "$build/p2premote-native" "$out/p2premote-native"
rm -rf -- "$out/web"
cp -a "$root/web" "$out/"
install -m755 "$root/desktop/p2premote-dialog.py" "$out/p2premote-dialog.py"
install -m755 "$root/scripts/install-user.sh" "$out/install.sh"
cp "$root/LICENSE" "$root/README.md" "$root/THIRD_PARTY_LICENSES.md" "$out/"
cp "$root/host/THIRD_PARTY_LICENSES.txt" "$out/GO_LICENSES.txt"
printf '%s\n' "$revision" > "$out/SOURCE_REVISION"
(cd "$out" && sha256sum p2pRemote p2premote-native libpion-tailrtc.so p2premote-dialog.py install.sh web/icon.svg web/icon-180.png > SHA256SUMS)
tar -C "$root/dist" -czf "$root/dist/p2pRemote-linux-$arch.tar.gz" "p2pRemote-linux-$arch"
