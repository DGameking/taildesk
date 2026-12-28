#!/usr/bin/env bash
set -euo pipefail

# Install a TailDesk release and create a user systemd service.
# This script does NOT install Tailscale/RustDesk; install those with the official
# package/repo first. It does not set the RustDesk password; use the UI/CLI.
#
# Environment overrides:
#   TAILDESK_REPO (default: DGameking/taildesk)
#   TAILDESK_VERSION (default: latest)
#   INSTALL_DIR (default: /usr/local/bin if root, otherwise ~/.local/bin)
#   BIN_NAME (default: taildesk)

REPO="${TAILDESK_REPO:-DGameking/taildesk}"
VERSION="${TAILDESK_VERSION:-latest}"
BIN_NAME="${BIN_NAME:-taildesk}"

die() { echo "error: $*" >&2; exit 1; }
info() { echo "$*"; }

command -v curl >/dev/null 2>&1 || die "curl is required"
command -v tar  >/dev/null 2>&1 || die "tar is required"

case "$(uname -m)" in
  x86_64|amd64) ARCH=amd64 ;;
  arm64|aarch64) ARCH=arm64 ;;
  *) die "unsupported architecture: $(uname -m)" ;;
esac

if [ "$(id -u)" -eq 0 ]; then
  INSTALL_DIR="${INSTALL_DIR:-/usr/local/bin}"
else
  INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"
fi

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

if [ "$VERSION" = "latest" ]; then
  TAG="latest"
else
  TAG="$VERSION"
  case "$VERSION" in v*) ;; *) VERSION="v$VERSION"; TAG="$VERSION" ;; esac
fi

ARCHIVE="taildesk-linux-${ARCH}.tar.gz"
if [ "$TAG" = "latest" ]; then
  URL="https://github.com/${REPO}/releases/latest/download/${ARCHIVE}"
else
  URL="https://github.com/${REPO}/releases/download/${VERSION}/${ARCHIVE}"
fi

info "==> Downloading $URL"
curl -fL --connect-timeout 10 --max-time 300 "$URL" -o "$TMP/$ARCHIVE"

# Optional checksum: fetch the release checksums file when present.
CHECKSUM_URL="https://github.com/${REPO}/releases/download/${TAG}/checksums.txt"
if curl -fsSL --connect-timeout 10 --max-time 30 "$CHECKSUM_URL" -o "$TMP/checksums.txt" 2>/dev/null; then
  (cd "$TMP" && grep -F "  $ARCHIVE" checksums.txt | sha256sum -c -)
fi

info "==> Extracting"
tar -xzf "$TMP/$ARCHIVE" -C "$TMP"
[ -f "$TMP/taildesk" ] || die "archive does not contain taildesk"

info "==> Installing to $INSTALL_DIR/$BIN_NAME"
mkdir -p "$INSTALL_DIR"
install -m 755 "$TMP/taildesk" "$INSTALL_DIR/$BIN_NAME"
case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *) info "note: add $INSTALL_DIR to PATH" ;;
esac

# Check upstream clients (do not install them here).
MISSING=0
for cmd in tailscale rustdesk; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "warning: $cmd not found in PATH" >&2
    MISSING=1
  fi
done
if [ "$MISSING" -eq 1 ]; then
  echo
  echo "Install Tailscale and RustDesk first (official package/repo), then:"
  echo "  taildesk password --set"
  echo "  taildesk set <hostname-or-100.x.x.x> on"
  echo "  taildesk ui"
  exit 2
fi

# User unit. Keep the web UI on loopback; auto-connect is configured in the UI.
UNIT_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"
UNIT="$UNIT_DIR/taildesk.service"
mkdir -p "$UNIT_DIR"
cat > "$UNIT" <<EOF
[Unit]
Description=TailDesk Tailscale/RustDesk connector
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=$INSTALL_DIR/$BIN_NAME serve --addr 127.0.0.1:7777
Restart=on-failure
RestartSec=5
WorkingDirectory=$HOME

[Install]
WantedBy=default.target
EOF

info "==> Enabling taildesk.service"
if [ "$(uname -s)" = "Linux" ] && command -v systemctl >/dev/null 2>&1; then
  systemctl --user daemon-reload
  systemctl --user enable --now taildesk.service
else
  echo "warning: systemd user service unavailable; start manually: $INSTALL_DIR/$BIN_NAME ui" >&2
fi

echo
echo "Installed."
echo "Next:"
echo "  1) Open http://127.0.0.1:7777 (or run: taildesk ui)"
echo "  2) Set the same RustDesk permanent password."
echo "  3) Choose one default target and enable auto-connect if desired."
echo "  4) Check: taildesk doctor / taildesk list"