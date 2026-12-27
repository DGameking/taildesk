# Third-party notices

TailDesk is an independent orchestrator. This repository and its release
assets do **not** bundle Tailscale or RustDesk binaries. Installers invoke
official channels/package managers or the user installs those vendors separately.

## Tailscale

- Project: https://github.com/tailscale/tailscale
- Client license: BSD-3-Clause (see the repository's `LICENSE`).
- Tailscale's control plane/service terms are separate; review them depending
  on how you deploy/use Tailscale.
- Trademark: Tailscale is a trademark of its respective owner. This project is
  not affiliated with or endorsed by Tailscale.

## RustDesk

- Project: https://github.com/rustdesk/rustdesk
- License: AGPL-3.0-or-later (see the repository's `LICENSE`).
- If you modify or distribute RustDesk itself, you must comply with AGPL-3.0,
  including providing corresponding source/license notices where required.
- Trademark: RustDesk is a trademark of its respective owner. This project is
  not affiliated with or endorsed by RustDesk.

## Go / standard library

TailDesk is written in Go and uses the Go standard library. The Go language
distribution is licensed under a BSD-style license; see
https://go.dev/LICENSE.

## Build tools / CI actions

GitHub Actions workflows use third-party actions (for example `actions/checkout`,
`actions/setup-go`, `actions/upload-artifact`, `softprops/action-gh-release`).
Their licenses and terms apply to those actions. See the respective repositories.