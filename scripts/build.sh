#!/usr/bin/env bash
set -euo pipefail

# Cross-build TailDesk binaries. Usage: ./scripts/build.sh [version]
VERSION="${1:-dev}"
mkdir -p dist

for target in darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64; do
  os="${target%/*}"
  arch="${target#*/}"
  out="dist/taildesk-${os}-${arch}"
  if [ "$os" = "windows" ]; then out="$out.exe"; fi
  echo "==> $out"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" \
    go build -ldflags "-s -w -X github.com/DGameking/taildesk/internal/version.Version=${VERSION}" \
    -o "$out" ./cmd/taildesk
done

echo "Done. Artifacts in dist/"