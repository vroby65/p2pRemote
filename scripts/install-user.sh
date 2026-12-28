#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0
set -euo pipefail
package=$(cd "$(dirname "$0")" && pwd)
share="${XDG_DATA_HOME:-$HOME/.local/share}"
config="${XDG_CONFIG_HOME:-$HOME/.config}"
base="$share/p2pRemote"
revision=$(<"$package/SOURCE_REVISION")
if [[ ! "$revision" =~ ^[0-9a-f]{40}(-dirty)?$ ]]; then
  echo 'Invalid source revision.' >&2
  exit 1
fi
version_suffix="${revision:0:12}"
if [[ "$revision" == *-dirty ]]; then
  version_suffix+="-dirty"
fi
version_name="0.2.1-rc.1-$version_suffix"
version="$base/$version_name"
mkdir -p "$base" "$HOME/.local/bin" "$share/applications" "$config/systemd/user"
if [ -e "$version" ]; then
  echo "p2pRemote $version_name is already installed." >&2
  exit 1
fi
(cd "$package" && sha256sum -c SHA256SUMS)
/usr/bin/python3 -c 'import gi; gi.require_version("Gtk", "3.0"); gi.require_version("XApp", "1.0"); from gi.repository import Gtk, XApp'
stage=$(mktemp -d "$base/.install-XXXXXX")
trap 'rm -rf -- "$stage"' EXIT
cp -a "$package/." "$stage/"
systemctl --user stop p2premote.service 2>/dev/null || true
mv "$stage" "$version"
ln -sfn "$version_name" "$base/current.next"
mv -Tf "$base/current.next" "$base/current"
ln -sfn "$base/current/p2pRemote" "$HOME/.local/bin/p2pRemote"
ln -sfn "$base/current/p2pRemote" "$HOME/.local/bin/p2premote"
cat > "$HOME/.local/bin/p2pRemote-desktop" <<'EOF'
#!/bin/sh
exec "$HOME/.local/bin/p2pRemote" "$@"
EOF
chmod 755 "$HOME/.local/bin/p2pRemote-desktop"
if [ ! -f "$config/p2pRemote/config.json" ]; then
  "$HOME/.local/bin/p2pRemote" init -signal https://mirotalk.vroby.freeddns.org >/dev/null
fi
cat > "$config/systemd/user/p2premote.service" <<EOF
[Unit]
Description=p2pRemote host WebRTC
After=graphical-session.target

[Service]
Type=simple
ExecStart=$HOME/.local/bin/p2pRemote start
Restart=on-failure
RestartSec=3
TimeoutStopSec=15
UMask=0077

[Install]
WantedBy=default.target
EOF
cat > "$share/applications/p2pRemote.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=p2pRemote
Comment=Share this PC with a private link
Exec=$HOME/.local/bin/p2pRemote
Icon=preferences-desktop-remote-desktop
Terminal=false
Categories=Network;RemoteAccess;
EOF
systemctl --user daemon-reload
desktop-file-validate "$share/applications/p2pRemote.desktop"
echo 'Installed. Run p2pRemote without arguments to open the private share-link dialog.'
