#!/usr/bin/env bash
set -euo pipefail
umask 022
if [[ $# != 3 || ! $1 =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z]+([.-][0-9A-Za-z]+)*)?$ || -z $2 || -z $3 ]]; then
  echo '用法：bash deploy/agent/build.sh <版本号> <HTTPS 发布根地址|--github-release> <新输出目录>' >&2
  exit 2
fi
version=$1
artifact_root=$2
tag="agent-$version"
if [[ "$artifact_root" == --github-release ]]; then
  tag="$version"
  artifact_root=""
else
  [[ "$artifact_root" =~ ^https://[0-9A-Za-z.-]+(:[0-9]+)?(/[0-9A-Za-z_.-]+)*/?$ && "/${artifact_root#https://}/" != *'/../'* && "/${artifact_root#https://}/" != *'/./'* ]] || { echo '发布根地址必须是 HTTPS 地址，不得包含凭据、查询参数或相对路径' >&2; exit 2; }
fi
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd -P)
out=$(realpath -m -- "$3")
mkdir -- "$out"
trap 'if [[ ! -f "$out/SHA256SUMS" ]]; then echo "构建未完成，不要使用 $out" >&2; fi' EXIT
for arch in amd64 arm64; do
  (
    cd "$root/go-agent"
    CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath \
      -ldflags="-s -w -X main.version=$version" -o "$out/natr-agent-$arch" .
  )
done
(
  cd "$root"
  GITHUB_OUTPUT=/dev/null bash .github/scripts/agent-bundle.sh "$tag" 3922510-creator/natr "$out" "$artifact_root"
)
(
  cd "$out"
  sha256sum -c natr-agent-amd64.sha256 natr-agent-arm64.sha256 install.sh.sha256
  sha256sum natr-agent-amd64 natr-agent-arm64 install.sh > .SHA256SUMS
  mv .SHA256SUMS SHA256SUMS
)
printf 'Agent 候选包：%s（未发布）\n' "$out"
