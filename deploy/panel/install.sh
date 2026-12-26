#!/usr/bin/env bash
set -euo pipefail
umask 022

fail() { printf '%s\n' "$*" >&2; exit 1; }
usage() {
  echo '校验包：bash deploy/panel/install.sh --check /path/to/bundle'
  echo '新装：sudo bash deploy/panel/install.sh [--with-caddy] /path/to/bundle panel.example.com'
}
if [[ $# = 1 && $1 = --help ]]; then usage; exit 0; fi
check=0
with_caddy=0
case ${1:-} in
  --check) check=1; shift ;;
  --with-caddy) with_caddy=1; shift ;;
esac
if ((check ? $# != 1 : $# != 2)); then usage >&2; exit 2; fi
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
for cmd in systemctl getent useradd install curl flock; do
  command -v "$cmd" >/dev/null || fail "缺少依赖：$cmd"
done
[[ -s $dir/natr.service && -s $dir/Caddyfile.example ]] || fail '缺少部署模板。'
exec 9>/run/lock/natr-panel-deploy.lock
flock -n 9 || fail '另一个 NATR 部署正在运行。'
for path in /opt/natr /etc/systemd/system/natr.service; do
  [[ ! -e $path && ! -L $path ]] || fail '已有 NATR 面板程序或服务，请使用更新功能；安装不覆盖运行中的部署。'
done
[[ $(systemctl show -p LoadState --value natr.service) == not-found &&
   $(systemctl show -p ActiveState --value natr.service) == inactive ]] || fail '已有 NATR systemd 服务。'
account=$(getent passwd natr || true)
group=$(getent group natr || true)
reinstall=0
if [[ -e /etc/natr || -L /etc/natr || -e /var/lib/natr || -L /var/lib/natr || -n $account || -n $group ]]; then
  ((with_caddy)) || fail '发现 NATR 卸载残留；请通过一键安装进入清空重装。'
  [[ -d /etc/natr && ! -L /etc/natr && -d /var/lib/natr && ! -L /var/lib/natr &&
     -f /etc/natr/panel.env && ! -L /etc/natr/panel.env &&
     -f /var/lib/natr/natr.db && ! -L /var/lib/natr/natr.db ]] || fail '残留不是标准 NATR 原生安装，未清理任何数据。'
  grep -Fxq 'DB_PATH=/var/lib/natr/natr.db' /etc/natr/panel.env || fail '检测到自定义数据库路径，未清理任何数据。'
  IFS=: read -r name _ uid gid _ home shell <<< "$account"
  IFS=: read -r group_name _ group_id _ <<< "$group"
  [[ $name == natr && $group_name == natr && $uid =~ ^[1-9][0-9]*$ && $gid == "$group_id" &&
     $home == /var/lib/natr && $shell == */nologin &&
     $(stat -c '%u:%g' /var/lib/natr) == "$uid:$gid" && $(stat -c %u /etc/natr) == 0 ]] || fail 'NATR 系统账号或目录归属不符，未清理任何数据。'
  reinstall=1
fi

if ((with_caddy)); then
  { exec {tty}<>/dev/tty; } 2>/dev/null || fail '自动安装需从交互式终端运行。'
  [[ -d /run/systemd/system ]] || fail '系统未使用 systemd 启动。'
  getent ahosts "$host" >/dev/null || fail '域名尚未解析，请先配置 DNS。'
  packages=()
  need_caddy=0
  command -v ss >/dev/null || packages+=(iproute2)
  command -v openssl >/dev/null || packages+=(openssl)
  command -v sqlite3 >/dev/null || packages+=(sqlite3)
  command -v caddy >/dev/null || need_caddy=1
  if ((${#packages[@]} || need_caddy)); then
    distro=$(awk -F= '$1 == "ID" {gsub(/"/, "", $2); print $2; exit}' /etc/os-release)
    [[ $distro == debian || $distro == ubuntu ]] && command -v apt-get >/dev/null || fail '仅支持在 Debian/Ubuntu 自动安装缺少的依赖。'
    apt-get update
    if ((${#packages[@]})); then DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends "${packages[@]}"; fi
  fi
fi
for cmd in ss openssl; do command -v "$cmd" >/dev/null || fail "缺少依赖：$cmd"; done
[[ -z $(ss -H -ltn '( sport = :6365 )') ]] || fail '6365 已有监听服务。'
if ((with_caddy)); then
  if ! systemctl is-active --quiet caddy.service; then
    [[ -z $(ss -H -ltn '( sport = :80 or sport = :443 )') ]] || fail '80 或 443 已被占用，不会替换现有 Web 服务。'
  fi
  if ((need_caddy)); then DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends caddy; fi
  caddy_config=/etc/caddy/Caddyfile
  [[ -f $caddy_config && ! -L $caddy_config ]] || fail '找不到标准 Caddyfile，需要手动接入。'
  [[ $(systemctl show -p LoadState --value caddy.service) == loaded &&
     -z $(systemctl show -p DropInPaths --value caddy.service) ]] || fail '自定义或缺少 Caddy 服务，需要手动接入。'
  caddy_start=$(systemctl show -p ExecStart --value caddy.service)
  caddy_reload=$(systemctl show -p ExecReload --value caddy.service)
  [[ $caddy_start == *'--config /etc/caddy/Caddyfile '* &&
     $caddy_reload == *'--config /etc/caddy/Caddyfile '* ]] || fail 'Caddy 服务未使用标准配置路径。'
fi

# The low-level installer remains available for manual reverse proxy setup.
secret=$(openssl rand -hex 32)
if ((reinstall)); then
  # Delete only known files; never recursively delete a directory that might
  # hold custom data, a mount, or a previous backup.
  for path in /etc/natr/* /etc/natr/.[!.]* /etc/natr/..?* /var/lib/natr/* /var/lib/natr/.[!.]* /var/lib/natr/..?*; do
    [[ -e $path || -L $path ]] || continue
    case $path in
      /etc/natr/panel.env|/etc/natr/Caddyfile|/etc/natr/Caddyfile.before-install|/var/lib/natr/natr.db|/var/lib/natr/natr.db-wal|/var/lib/natr/natr.db-shm|/var/lib/natr/natr.db-journal|/var/lib/natr/initial-admin-credentials.txt)
        [[ -f $path && ! -L $path ]] || fail "发现非普通文件 $path，未清理任何数据。" ;;
      *) fail "发现自定义文件或备份 $path，请先手动移出，未清理任何数据。" ;;
    esac
  done
  printf '%s' '检测到已卸载的 NATR。将永久清除旧面板的账号、规则、数据库和配置，生成新登录凭据。不会卸载 Agent 或删除既有恢复点。确认清空重装？输入 y / n：' >&"$tty"
  IFS= read -r answer <&"$tty" || exit 1
  [[ $answer == y ]] || { echo '已取消，未清理任何数据。'; exit 0; }
  rm -f -- /etc/natr/{panel.env,Caddyfile,Caddyfile.before-install} /var/lib/natr/{natr.db,natr.db-wal,natr.db-shm,natr.db-journal,initial-admin-credentials.txt}
else
  useradd --system --user-group --home-dir /var/lib/natr --no-create-home --shell /usr/sbin/nologin natr
fi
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
  if [[ $(curl -fsS --max-time 2 http://127.0.0.1:6365/flow/test 2>/dev/null) == test ]]; then break; fi
  sleep 1
done
((i < 15)) || fail '面板未通过健康检查。安装文件已保留，请查看 journalctl -u natr.service。'
creds=/var/lib/natr/initial-admin-credentials.txt
installed_version=
if [[ -f $dir/manage.sh ]]; then
  installed_version=$(sed -nE 's/^version=([0-9]+\.[0-9]+\.[0-9]+)$/\1/p' "$dir/manage.sh")
  [[ -z $installed_version ]] || printf '%s\n' "$installed_version" > /opt/natr/version
  entry=/usr/local/bin/natr
  if [[ ! -L $entry ]] && { [[ ! -e $entry ]] || { [[ -f $entry ]] && grep -Fxq 'repo=3922510-creator/natr' "$entry"; }; }; then
    tmp_entry=$(mktemp /usr/local/bin/.natr.XXXXXX)
    if ! install -m 0755 -- "$dir/manage.sh" "$tmp_entry" || ! mv -fT -- "$tmp_entry" "$entry"; then
      rm -f -- "$tmp_entry"
      fail '安装 natr 命令失败。'
    fi
    echo '在 SSH 终端输入 natr 可打开管理菜单。'
  fi
fi
printf '面板状态：运行中（本机健康检查通过）\n已安装版本：%s\n' "${installed_version:-未记录}"
if ((!with_caddy)); then
  printf '%s\n' '本机面板健康检查通过。将 /etc/natr/Caddyfile 导入 Caddy 后才会对外开放。' \
    "首次登录信息在 $creds，登录后立即更换。"
  exit 0
fi

[[ -f $creds && ! -L $creds && $(stat -c %a "$creds") == 600 ]] || fail '没有找到权限为 0600 的初始登录凭据。'
# Keep the candidate next to the original so relative imports resolve as before.
backup=/etc/natr/Caddyfile.before-install
cp -p -- "$caddy_config" "$backup"
chmod 0600 "$backup"
candidate=$(mktemp /etc/caddy/.natr-candidate.XXXXXX)
cp -p -- "$caddy_config" "$candidate"
if ! grep -Eq '^[[:space:]]*import[[:space:]]+/etc/natr/Caddyfile[[:space:]]*(#.*)?$' "$candidate"; then
  printf '\n# NATR panel\nimport /etc/natr/Caddyfile\n' >> "$candidate"
fi
was_active=0; changed=0; attempted=0
if systemctl is-active --quiet caddy.service; then was_active=1; fi
cleanup_caddy() {
  local rc=$? restore
  trap - EXIT
  if ((rc)); then
    if ((changed)); then
      [[ -f $caddy_config && ! -L $caddy_config && $(sha256sum < "$caddy_config") == "$applied_digest" ]] || {
        echo "Caddy 配置已被其他操作修改，不自动覆盖。原配置备份：$backup" >&2; return "$rc";
      }
      restore=$(mktemp /etc/caddy/.natr-restore.XXXXXX) && cp -p -- "$caddy_config" "$restore" && cat -- "$backup" > "$restore" && mv -fT -- "$restore" "$caddy_config" || {
        echo "Caddy 配置未能自动恢复，请检查 $backup。" >&2; return "$rc";
      }
    fi
    if ((attempted)); then
      if ((was_active)); then systemctl reload caddy.service || echo '原 Caddy 配置重载失败，请检查服务。' >&2
      else systemctl stop caddy.service || echo 'Caddy 未能停止，请检查服务。' >&2; fi
    fi
    printf '面板已在本机运行。请修复 HTTPS 后再登录，初始凭据保留在 %s。\n' "$creds" >&2
  fi
  rm -f -- "$candidate"
  exit "$rc"
}
trap cleanup_caddy EXIT
caddy validate --config "$candidate" --adapter caddyfile
cmp -s "$caddy_config" "$backup" || fail '安装期间 Caddyfile 已被其他操作修改，停止接入。'
if ! cmp -s "$candidate" "$backup"; then
  applied_digest=$(sha256sum < "$candidate")
  mv -fT -- "$candidate" "$caddy_config"
  changed=1
fi
attempted=1
if ((was_active)); then systemctl reload caddy.service; else systemctl start caddy.service; fi
printf '正在等待 Caddy 签发 HTTPS 证书…\n'
https_ok=0
for ((i=0; i<24; i++)); do
  if [[ $(curl -q --noproxy '*' --resolve "$host:443:127.0.0.1" --max-time 3 -fsS "https://$host/flow/test" 2>/dev/null) == test ]]; then
    https_ok=1; break
  fi
  sleep 3
done
((https_ok)) || fail 'HTTPS 检查未通过，请核对 DNS（包括 AAAA）、防火墙及 Caddy 日志。'
systemctl enable caddy.service
trap - EXIT
rm -f -- "$candidate"
printf '\n面板已安装\n登录地址：https://%s/login\n' "$host" >&"$tty"
sed -e 's/^username=/登录账号：/' -e 's/^password=/登录密码：/' "$creds" >&"$tty"
printf '首次登录后请立即更换初始凭据。\n' >&"$tty"
