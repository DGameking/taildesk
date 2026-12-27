#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="${TAILDESK_BIN:-$ROOT/taildesk-integration-bin}"
TMP="$(mktemp -d)"
LISTENER=""

cleanup() {
  if [ -n "$LISTENER" ]; then kill "$LISTENER" 2>/dev/null || true; fi
  rm -rf "$TMP"
}
trap cleanup EXIT

echo "== building =="
go build -o "$BIN" ./cmd/taildesk

mkdir -p "$TMP/bin"
cat > "$TMP/bin/tailscale" <<'SH'
#!/usr/bin/env bash
set -euo pipefail
case "$*" in
  "status --json")
    cat <<'JSON'
{"Self":{"ID":"self","HostName":"test-mac","TailscaleIPs":["100.0.0.1"],"OS":"macOS","Online":true},"Peer":{"p1":{"ID":"p1","HostName":"test-target","TailscaleIPs":["127.0.0.1"],"OS":"Linux","Online":true}}}
JSON
    ;;
  "version")
    echo "tailscale version 1.2.3"
    ;;
  *)
    exit 0
    ;;
esac
SH

cat > "$TMP/bin/rustdesk" <<'SH'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$@" > "${FAKE_RUSTDESK_ARGS:?}"
exit 0
SH
chmod +x "$TMP/bin/tailscale" "$TMP/bin/rustdesk"

# A TCP listener on 127.0.0.2:21118 stands in for the target's RustDesk port.
python3 - <<'PY' &
import socket
s = socket.socket()
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
s.bind(("127.0.0.1", 21119))
s.listen(5)
while True:
    conn, _ = s.accept()
    conn.close()
PY
LISTENER=$!
sleep 1

export PATH="$TMP/bin:$PATH"
export TAILDESK_CONFIG_DIR="$TMP/config"
export TAILDESK_PASSWORD_FILE="$TMP/password"
export TAILDESK_DIRECT_PORT="21119"
export FAKE_RUSTDESK_ARGS="$TMP/args"

echo "== password =="
"$BIN" password --set <<< "test-password"
test -f "$TMP/password"

echo "== list =="
"$BIN" list | tee "$TMP/list.txt"
grep -q "test-target" "$TMP/list.txt"
grep -q "open" "$TMP/list.txt"

echo "== set/auto =="
"$BIN" set 127.0.0.1 on
"$BIN" auto
test -s "$TMP/args"
grep -qx -- "--connect" "$TMP/args"
grep -qx -- "127.0.0.1" "$TMP/args"
grep -qx -- "--password" "$TMP/args"
grep -qx -- "test-password" "$TMP/args"

echo "== connect by IP =="
"$BIN" connect 127.0.0.1
grep -qx -- "--connect" "$TMP/args"
grep -qx -- "127.0.0.1" "$TMP/args"

echo "== status JSON =="
"$BIN" status --json > "$TMP/status.json"
jq -e '.tailscale.running == true and .rustdesk.installed == true and .config.password_set == true' "$TMP/status.json" >/dev/null

echo "INTEGRATION_OK"