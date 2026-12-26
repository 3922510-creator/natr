#!/usr/bin/env bash
set -euo pipefail
umask 022

fail() { printf '%s\n' "$*" >&2; exit 1; }
usage() {
  echo '校验包：bash deploy/panel/install.sh --check /path/to/bundle'
  echo '新装：sudo bash deploy/panel/install.sh /path/to/bundle panel.example.com'
}
if [[ $# = 1 && $1 = --help ]]; then usage; exit 0; fi
if [[ $# != 2 ]]; then usage >&2; exit 2; fi
check=0
if [[ $1 == --check ]]; then check=1; shift; fi
[[ -d $1 ]] || fail '找不到面板包目录。'
release=$(cd -- "${1}" && pwd -P)
[[ -z $(find "$release" ! -type f ! -type d -print -quit) ]] || fail '包内不允许有符号链接或特殊文件。'
[[ -x $release/paneld && -s $release/web/index.html && -s $release/platform && -s $release/SHA256SUMS ]] || fail '面板包不完整。'
case $(uname -m) in
  x86_64) arch=amd64 ;;
  aarch64) arch=arm64 ;;
  *) fail '不支持当前架构。' ;;
esac
[[ $(<"$release/platform") == "$(printf 'linux\n%s' "$arch")" ]] || fail '面板包和目标平台不匹配。'
(
  cd "$release"
  { printf '%s\0' paneld platform; find web -type f -print0 | LC_ALL=C sort -z; } |
    xargs -0 sha256sum | cmp - SHA256SUMS
) || fail '面板包内容与校验清单不符。'
if (( check )); then printf '面板包校验通过：%s\n' "$release"; exit 0; fi

host=${2,,}
label='[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?'
[[ ${#host} -le 253 && $host =~ ^($label\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$ ]] || fail '请输入不带协议、端口和路径的域名。'
(( EUID == 0 )) || fail '新装须以 root 运行。'
dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)
for cmd in systemctl getent useradd install curl flock ss openssl; do command -v "$cmd" >/dev/null; done
[[ -s $dir/natr.service && -s $dir/Caddyfile.example ]] || fail '缺少部署模板。'
exec 9>/run/lock/natr-panel-deploy.lock
flock -n 9 || fail '另一个 NATR 部署正在运行。'
for path in /opt/natr /etc/natr /var/lib/natr /etc/systemd/system/natr.service; do
  [[ ! -e $path && ! -L $path ]] || fail "发现 $path：只支持新装，不覆盖现有部署。"
done
[[ $(systemctl show -p LoadState --value natr.service) == not-found ]] || fail '已有 NATR systemd 服务。'
if getent passwd natr >/dev/null || getent group natr >/dev/null; then fail '已有 natr 账号或组，不复用。'; fi
[[ -z $(ss -H -ltn '( sport = :6365 )') ]] || fail '6365 已有监听服务。'

# Avoid touching the host Caddy configuration. The operator imports the site after reviewing it.
secret=$(openssl rand -hex 32)
useradd --system --user-group --home-dir /var/lib/natr --no-create-home --shell /usr/sbin/nologin natr
install -d -m 0755 /opt/natr /etc/natr
install -d -o natr -g natr -m 0700 /var/lib/natr
install -m 0755 "$release/paneld" /opt/natr/paneld
cp -R --no-preserve=ownership,mode -- "$release/web" /opt/natr/web
chmod -R u=rwX,go=rX /opt/natr/web
(umask 077; set -C; printf '%s\n' 'SERVER_ADDR=127.0.0.1:6365' 'DB_TYPE=sqlite' 'DB_PATH=/var/lib/natr/natr.db' 'NATR_TRUSTED_PROXIES=127.0.0.1' "NATR_ALLOWED_ORIGINS=https://$host" "JWT_SECRET=$secret" > /etc/natr/panel.env)
unset secret
sed "s/^PANEL_HOST {/$host {/" "$dir/Caddyfile.example" > /etc/natr/Caddyfile
install -m 0644 "$dir/natr.service" /etc/systemd/system/natr.service
systemctl daemon-reload
systemctl enable --now natr.service
for ((i=0; i<15; i++)); do
  if [[ $(curl -fsS --max-time 2 http://127.0.0.1:6365/flow/test 2>/dev/null) == test ]]; then
    printf '%s\n' '本机面板健康检查通过。将 /etc/natr/Caddyfile 导入 Caddy 后才会对外开放。' \
      '首次登录信息在 /var/lib/natr/initial-admin-credentials.txt，登录后立即更换。'
    exit 0
  fi
  sleep 1
done
fail '面板未通过健康检查。已保留本次安装文件，先查看 journalctl -u natr.service；脚本不会修改 Caddy。'
