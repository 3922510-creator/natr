#!/usr/bin/env bash
set -euo pipefail
umask 022

if [[ $# != 1 || -z $1 ]]; then
  echo '用法：bash deploy/panel/build.sh /path/to/new-bundle' >&2
  exit 2
fi
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd -P)
for cmd in go git node sha256sum; do command -v "$cmd" >/dev/null; done
if [[ ! -x $root/vite-frontend/node_modules/.bin/vite ]]; then
  echo '请先在 vite-frontend 执行 pnpm install --frozen-lockfile。' >&2
  exit 1
fi
bundle=$(realpath -m -- "$1")
mkdir -- "$bundle"
complete=0
trap 'if (( ! complete )); then echo "构建未完成，不要使用 $bundle" >&2; fi' EXIT
version=${NATR_PANEL_VERSION:-$(git -C "$root" rev-parse --short HEAD)}
(
  cd "$root/go-backend"
  CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o "$bundle/paneld" ./cmd/paneld
  go env GOOS GOARCH > "$bundle/platform"
)
(
  cd "$root/vite-frontend"
  ./node_modules/.bin/tsc --noEmit
  VITE_DEMO=false VITE_BASE=/ VITE_API_BASE= VITE_APP_VERSION="$version" \
    VITE_GITHUB_REPO=https://github.com/3922510-creator/natr \
    ./node_modules/.bin/vite build --outDir "$bundle/web"
)
(
  cd "$bundle"
  { printf '%s\0' paneld platform; find web -type f -print0 | LC_ALL=C sort -z; } |
    xargs -0 sha256sum > SHA256SUMS
)
complete=1
printf '面板包：%s\n' "$bundle"
