#!/usr/bin/env bash
# Build, but do not publish, both native panel and Agent release assets.
set -euo pipefail
umask 022
[[ $# == 2 && $1 =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo '用法：bash deploy/build-release.sh <版本号> <新输出目录>' >&2; exit 2; }
version=$1
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
out=$(realpath -m -- "$2")
grep -Fxq "version=$version" "$root/deploy/panel/manage.sh" || { echo '版本号必须与面板管理脚本一致。' >&2; exit 1; }
mkdir -- "$out"
work=$(mktemp -d "${out%/*}/.natr-build.XXXXXX")
trap 'rm -rf -- "$work"' EXIT
NATR_PANEL_VERSION=$version GOOS=linux GOARCH=amd64 bash "$root/deploy/panel/build.sh" "$work/bundle"
mkdir "$work/installer"
for name in manage.sh install.sh natr.service Caddyfile.example; do cp -- "$root/deploy/panel/$name" "$work/installer/"; done
for arch in amd64 arm64; do
  if [[ $arch == arm64 ]]; then
    (cd "$root/go-backend" && CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -ldflags='-s -w' -o "$work/bundle/paneld" ./cmd/paneld)
    printf 'linux\n%s\n' "$arch" > "$work/bundle/platform"
    (cd "$work/bundle" && { printf '%s\0' paneld platform; find web -type f -print0 | LC_ALL=C sort -z; } | xargs -0 sha256sum > SHA256SUMS)
  fi
  (cd "$work/bundle" && sha256sum --quiet -c SHA256SUMS)
  tar -C "$work" -czf "$out/natr-panel-$version-linux-$arch.tar.gz" bundle installer
done
install -m 0755 "$work/installer/manage.sh" "$out/manage.sh"
bash "$root/deploy/agent/build.sh" "$version" --github-release "$work/agent"
cp -- "$work/agent/"{install.sh,install.sh.sha256,natr-agent-amd64,natr-agent-amd64.sha256,natr-agent-arm64,natr-agent-arm64.sha256} "$out/"
tar -C "$work/agent" -czf "$out/natr-agent-$version-linux.tar.gz" install.sh install.sh.sha256 natr-agent-amd64 natr-agent-amd64.sha256 natr-agent-arm64 natr-agent-arm64.sha256 SHA256SUMS
(cd "$out" && sha256sum manage.sh install.sh install.sh.sha256 natr-agent-* natr-panel-* > "$work/SHA256SUMS" && mv -- "$work/SHA256SUMS" SHA256SUMS && sha256sum --quiet -c SHA256SUMS)
printf '发布包：%s\n' "$out"
