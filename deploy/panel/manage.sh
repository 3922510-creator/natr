#!/usr/bin/env bash
set -euo pipefail
umask 077

version=0.1.10
repo=3922510-creator/natr
self=$(realpath -- "${BASH_SOURCE[0]}")
default=install
[[ ${0##*/} != natr ]] || default=menu
fail() { printf '%s\n' "$*" >&2; exit 1; }
usage() { printf '%s\n' '用法：natr [menu|status|install|update|uninstall|reset-admin|domain]'; }

panel=/opt/natr
unit=/etc/systemd/system/natr.service
config=/etc/natr/panel.env
state=/var/lib/natr
site=/etc/natr/Caddyfile
main_caddy=/etc/caddy/Caddyfile

prompt() { printf '%s' "$1" >&"$tty"; }
confirm() { local answer; printf '\n  %s\n' "$1" >&"$tty"; prompt '  输入 y 确认，回车取消：'; IFS= read -r answer <&"$tty" && [[ $answer == y ]]; }
ui_init() {
  strong= accent= dim= reset=
  if [[ -t $tty && ${TERM:-dumb} != dumb && -z ${NO_COLOR+x} ]]; then
    strong=$'\e[1m'; accent=$'\e[36m'; dim=$'\e[2m'; reset=$'\e[0m'
  fi
}
ui_line() { printf '  %s\n' "$1" >&"$tty"; }
ui_title() {
  printf '\n  %s%sNATR%s  /  %s\n' "$strong" "$accent" "$reset" "$1" >&"$tty"
  printf '  %s--------------------------------------%s\n' "$dim" "$reset" >&"$tty"
}
ui_option() { printf '  %s[%s]%s %s\n      %s%s%s\n' "$accent" "$1" "$reset" "$2" "$dim" "$3" "$reset" >&"$tty"; }
lock() { exec 9>/run/lock/natr-panel-deploy.lock; flock -n 9 || fail '另一个 NATR 部署正在运行。'; }
valid_host() { local label='[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?'; [[ ${#1} -le 253 && $1 =~ ^($label\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$ ]]; }
check_native() {
  [[ -f $unit && ! -L $unit && -d $panel && ! -L $panel && -x $panel/paneld && ! -L $panel/paneld ]] || fail '未找到 NATR 原生面板。'
  [[ $(systemctl show -p FragmentPath --value natr.service) == "$unit" && -z $(systemctl show -p DropInPaths --value natr.service) ]] || fail '检测到自定义服务，请手动处理。'
  grep -Fxq 'ExecStart=/opt/natr/paneld' "$unit" || fail '面板启动路径不符。'
}
healthy() {
  local i
  for ((i=0;i<15;i++)); do
    if [[ $(curl -q --noproxy '*' -fsS --max-time 2 http://127.0.0.1:6365/flow/test 2>/dev/null) == test ]]; then return 0; fi
    sleep 1
  done
  return 1
}
show_status() {
  local properties load=unknown active=unknown key value version_text=未记录 status
  if properties=$(systemctl show --property=LoadState,ActiveState natr.service 2>/dev/null); then
    while IFS='=' read -r key value; do
      case $key in
        LoadState) load=$value ;;
        ActiveState) active=$value ;;
      esac
    done <<< "$properties"
  fi
  if [[ -f $panel/version && ! -L $panel/version ]]; then
    value=$(cat -- "$panel/version" 2>/dev/null) || value=
    if [[ $value =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then version_text=$value; fi
  fi
  case $active:$load in
    active:*)
      if [[ $(curl -q --noproxy '*' -fsS --max-time 2 http://127.0.0.1:6365/flow/test 2>/dev/null) == test ]]; then
        status='运行中（本机健康检查通过）'
      else
        status='已启动（本机健康检查未通过）'
      fi ;;
    failed:*) status='启动失败' ;;
    activating:*) status='启动中' ;;
    deactivating:*) status='停止中' ;;
    inactive:not-found)
      if [[ -e $panel || -e $unit ]]; then
        status='安装不完整（未找到服务）'
      elif [[ -e $state || -e ${config%/*} ]]; then
        status='未安装（有旧数据，安装时可确认清空）'; version_text='—'
      else
        status='未安装'; version_text='—'
      fi ;;
    inactive:*) status='已安装，未运行' ;;
    *) status='无法确认（无法读取 systemd 状态）' ;;
  esac
  printf '面板状态：%s\n已安装版本：%s\n' "$status" "$version_text"
}
fetch_bundle() {
  local tag=$1 arch asset file base
  [[ $(uname -s) == Linux ]] || fail '仅支持 Linux。'
  case $(uname -m) in x86_64) arch=amd64 ;; aarch64) arch=arm64 ;; *) fail '仅支持 AMD64 / ARM64。';; esac
  asset="natr-panel-${tag}-linux-${arch}.tar.gz"
  base="https://github.com/$repo/releases/download/$tag"
  for file in SHA256SUMS "$asset"; do
    curl -q --proto '=https' --proto-redir '=https' -fsSL --retry 2 -o "$file" "$base/$file"
  done
  awk -v asset="$asset" '$2 == asset {print; n++} END {exit n != 1}' SHA256SUMS > panel.sha256
  sha256sum -c panel.sha256
  tar -xzf "$asset"
  bash ./installer/install.sh --check ./bundle
}

(( $# <= 1 )) || { usage >&2; exit 2; }
case ${1:-$default} in
  --help|-h) usage; exit 0 ;;
  status) show_status; exit 0 ;;
  menu|install|update|uninstall|reset-admin|domain) action=${1:-$default} ;;
  *) usage >&2; exit 2 ;;
esac
{ exec {tty}<>/dev/tty; } 2>/dev/null || fail '请在交互式 SSH 终端执行（远程传入命令时使用 ssh -t）。'
ui_init
if [[ $action == menu ]]; then
  while true; do
    ui_title '面板管理'
    status_info=$(show_status)
    while IFS= read -r line; do ui_line "$line"; done <<< "$status_info"
    printf '\n' >&"$tty"
    if [[ -e $panel || -L $panel || -e $unit || -L $unit ]]; then
      ui_option 2 '更新面板' '保留数据库和配置，不重启 Agent'
      ui_option 4 '修改管理员凭据' '旧会话失效；保留两步验证'
      ui_option 5 '调整面板域名' '适用于脚本管理的 Caddy 站点'
      ui_option 3 '卸载面板' '停止面板，保留数据、配置和 Agent'
    else
      if [[ -e $state || -e ${config%/*} ]]; then
        ui_option 1 '安装面板' '检测到旧数据；不会自动清空'
      else
        ui_option 1 '安装面板' '输入域名，配置 HTTPS'
      fi
    fi
    printf '\n' >&"$tty"
    ui_line '[0] 退出'
    prompt '  选择编号：'
    IFS= read -r choice <&"$tty" || exit 0
    case $choice in
      1) next=install ;; 2) next=update ;; 3) next=uninstall ;;
      4) next=reset-admin ;; 5) next=domain ;; 0|'') exit 0 ;;
      *) ui_line '无效编号，请重试。'; continue ;;
    esac
    if [[ $next == install && ( -e $panel || -L $panel || -e $unit || -L $unit ) ]]; then
      ui_line '已有面板。保留数据请选 [2] 更新。'
      continue
    fi
    bash "$self" "$next" <&"$tty" || ui_line '操作未完成，请查看上方提示。'
    prompt '  按回车返回菜单。'
    IFS= read -r _ <&"$tty" || exit 0
  done
fi

if [[ $action == install ]]; then
  [[ ! -e $panel && ! -L $panel && ! -e $unit && ! -L $unit ]] || fail '检测到已有面板。请用 natr update 保留数据升级。'
  for cmd in curl sha256sum tar; do command -v "$cmd" >/dev/null || fail "缺少依赖：$cmd"; done
  ui_title '新装面板'
  ui_line "安装版本：$version"
  ui_line '请先解析域名并放通 TCP 80/443。'
  prompt '  面板域名（如 panel.example.com；留空退出）：'
  IFS= read -r host <&"$tty" || exit 1
  host=${host,,}
  [[ -n $host ]] || exit 0
  valid_host "$host" || fail '域名格式有误。'
  ui_line "下载并校验安装包：$host"
  work=$(mktemp -d)
  trap 'rm -rf -- "$work"' EXIT
  cd -- "$work"
  fetch_bundle "$version"
  if ((EUID == 0)); then
    bash ./installer/install.sh --with-caddy ./bundle "$host"
  else
    sudo bash ./installer/install.sh --with-caddy ./bundle "$host" <&"$tty"
  fi
  exit 0
fi

if ((EUID != 0)); then exec sudo bash "$self" "$action" <&"$tty"; fi
lock
check_native
if [[ $action == reset-admin ]]; then
  [[ -f $panel/version ]] || fail '旧版面板请先通过菜单更新，再修改凭据。'
  [[ -f $config && ! -L $config ]] && grep -Fxq 'DB_PATH=/var/lib/natr/natr.db' "$config" || fail '仅支持标准安装的 SQLite 数据库。'
  prompt '新管理员账号（留空保留）：'; IFS= read -r name <&"$tty" || exit 1
  prompt '新密码（输入不显示）：'; IFS= read -rs password <&"$tty" || exit 1; prompt $'\n'
  prompt '再次输入新密码：'; IFS= read -rs repeat <&"$tty" || exit 1; prompt $'\n'
  [[ $password == "$repeat" ]] || fail '两次密码不一致。'
  confirm '将使管理员旧登录会话失效，不会关闭两步验证。' || exit 0
  printf '%s\n%s\n' "$name" "$password" | runuser -u natr -- env DB_PATH="$state/natr.db" DB_TYPE=sqlite "$panel/paneld" reset-admin
  unset password repeat
  echo '管理员凭据已更新。'; exit 0
fi

if [[ $action == domain ]]; then
  [[ -f $site && ! -L $site && -f $config && ! -L $config && -f $main_caddy && ! -L $main_caddy ]] || fail '未找到受支持的 Caddy 站点。'
  [[ $(grep -Ec '^[[:space:]]*import[[:space:]]+/etc/natr/Caddyfile[[:space:]]*(#.*)?$' "$main_caddy") == 1 ]] || fail '只管理由标准 Caddy import 接入的 NATR 站点。'
  [[ -z $(systemctl show -p DropInPaths --value caddy.service) && $(systemctl show -p ExecReload --value caddy.service) == *'--config /etc/caddy/Caddyfile '* ]] || fail '检测到自定义 Caddy 服务。'
  systemctl is-active --quiet caddy.service && systemctl is-active --quiet natr.service || fail '请先启动面板和 Caddy。'
  read -r old brace extra < "$site"
  [[ $brace == '{' && -z $extra ]] && valid_host "$old" || fail '不支持修改多域名或自定义站点。'
  [[ $(grep -c '^NATR_ALLOWED_ORIGINS=' "$config") == 1 ]] && grep -Fxq "NATR_ALLOWED_ORIGINS=https://$old" "$config" || fail '检测到自定义站点来源，请手动修改。'
  printf '当前域名：%s\n' "$old"
  prompt '请输入新域名（留空返回）：'; IFS= read -r host <&"$tty" || exit 1
  host=${host,,}; [[ -n $host && $host != "$old" ]] || exit 0
  valid_host "$host" && getent ahosts "$host" >/dev/null || fail '新域名无效或尚未解析。'
  confirm '将修改 NATR 域名并重载 Caddy、重启面板。使用旧域名的 Agent 需另行修改面板地址。' || exit 0
  backup=$(mktemp -d /etc/natr/.domain-backup.XXXXXX)
  cp -p -- "$site" "$config" "$backup/"
  sed "1c\\$host {" "$site" > "$backup/site.next"
  sed "s|^NATR_ALLOWED_ORIGINS=.*|NATR_ALLOWED_ORIGINS=https://$host|" "$config" > "$backup/env.next"
  swap_file() { local tmp; tmp=$(mktemp "${2%/*}/.natr-swap.XXXXXX") && install -m "$3" -- "$1" "$tmp" && mv -fT -- "$tmp" "$2"; }
  changed_env=0
  domain_rollback() {
    local rc=$?; trap - EXIT; set +e
    swap_file "$backup/Caddyfile" "$site" 0644 && systemctl reload caddy.service || echo 'Caddy 回滚未通过。' >&2
    if ((changed_env)); then swap_file "$backup/panel.env" "$config" 0600 && systemctl restart natr.service && healthy || echo '面板回滚未通过。' >&2; fi
    echo "域名未更新；恢复点：$backup" >&2; exit "$rc"
  }
  trap domain_rollback EXIT
  swap_file "$backup/site.next" "$site" 0644
  caddy validate --config "$main_caddy" --adapter caddyfile
  systemctl reload caddy.service
  verified=0
  for ((i=0;i<24;i++)); do
    if [[ $(curl -q --noproxy '*' --resolve "$host:443:127.0.0.1" -fsS --max-time 3 "https://$host/flow/test" 2>/dev/null) == test ]]; then verified=1; break; fi
    sleep 3
  done
  ((verified)) || fail '新域名 HTTPS 检查未通过。'
  swap_file "$backup/env.next" "$config" 0600; changed_env=1
  systemctl restart natr.service; healthy || fail '面板健康检查失败。'
  trap - EXIT
  printf '已切换到 https://%s/login；恢复点：%s\n' "$host" "$backup"
  exit 0
fi

if [[ $action == update ]]; then
  ui_title '保留数据更新'
  [[ -f $config && ! -L $config ]] && grep -Fxq 'DB_PATH=/var/lib/natr/natr.db' "$config" || fail '仅支持标准安装的 SQLite 数据库。'
  command -v sqlite3 >/dev/null || fail '更新需要 sqlite3，请先安装该系统包。'
  systemctl is-active --quiet natr.service && healthy || fail '现役面板不健康，停止更新。'
  current=$(cat "$panel/version" 2>/dev/null || true)
  url=$(curl -q --proto '=https' --proto-redir '=https' -fsSL --retry 2 -o /dev/null -w '%{url_effective}' "https://github.com/$repo/releases/latest")
  tag=${url##*/}
  [[ $url == "https://github.com/$repo/releases/tag/$tag" && $tag =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail '无法确认最新正式发布。'
  if [[ $tag == "$current" ]]; then echo "已是最新版本 $tag。"; exit 0; fi
  if [[ $current =~ ^[0-9]+\.[0-9]+\.[0-9]+$ && $(printf '%s\n' "$tag" "$current" | sort -V | tail -1) == "$current" ]]; then fail '不允许自动降级。'; fi
  ui_line "版本：${current:-未记录} -> $tag"
  confirm '保留配置，备份 SQLite 后短暂重启面板；不重启 Agent。' || exit 0
  ui_line '下载并校验安装包；面板继续运行。'
  work=$(mktemp -d); trap 'rm -rf -- "$work"' EXIT; cd -- "$work"; fetch_bundle "$tag"
  [[ -s installer/manage.sh && -f $state/natr.db && ! -L $state/natr.db ]] || fail '安装包或 SQLite 文件不完整。'
  bash -n installer/manage.sh
  entry=/usr/local/bin/natr
  if [[ -e $entry || -L $entry ]]; then
    [[ -f $entry && ! -L $entry ]] && grep -Fxq "repo=$repo" "$entry" || fail 'natr 命令已被其他程序占用。'
  fi
  backup=$(mktemp -d /opt/.natr-update.XXXXXX)
  install -d -m 0755 "$backup/next"
  install -m 0755 bundle/paneld "$backup/next/paneld"
  cp -R --no-preserve=ownership,mode bundle/web "$backup/next/web"
  chmod -R u=rwX,go=rX "$backup/next/web"
  printf '%s\n' "$tag" > "$backup/next/version"; chmod 0644 "$backup/next/version"
  swapped=0
  echo "更新恢复点：$backup"
  update_rollback() {
    local rc=$?; trap - EXIT; set +e
    if ((swapped)); then
      if systemctl stop natr.service && ! systemctl is-active --quiet natr.service; then
        if [[ -e $panel ]]; then mv -T -- "$panel" "$backup/failed" || exit "$rc"; fi
        mv -T -- "$backup/previous" "$panel" || exit "$rc"
        for suffix in -wal -shm; do
          if [[ -e $state/natr.db$suffix ]]; then mv -- "$state/natr.db$suffix" "$backup/failed.db$suffix" || exit "$rc"; fi
        done
        install -m 0600 -o natr -g natr "$backup/panel.db" "$state/natr.db" || exit "$rc"
      else echo "无法停止面板，需从 $backup 手动恢复。" >&2; exit "$rc"; fi
    fi
    systemctl start natr.service && healthy && echo '已恢复旧面板。' >&2
    rm -rf -- "$work"
    exit "$rc"
  }
  trap update_rollback EXIT
  systemctl stop natr.service
  sqlite3 -readonly "$state/natr.db" ".backup $backup/panel.db"
  [[ $(sqlite3 -readonly "$backup/panel.db" 'PRAGMA quick_check;') == ok ]] || fail '数据库备份校验失败。'
  mv -T -- "$panel" "$backup/previous"; swapped=1
  mv -T -- "$backup/next" "$panel"
  systemctl start natr.service; healthy || fail '新面板健康检查失败。'
  entry_tmp=$(mktemp /usr/local/bin/.natr.XXXXXX)
  if ! install -m 0755 installer/manage.sh "$entry_tmp" || ! mv -fT -- "$entry_tmp" "$entry"; then
    rm -f -- "$entry_tmp"
    fail '更新 natr 命令失败。'
  fi
  trap 'rm -rf -- "$work"' EXIT
  printf '面板已升级到 %s；恢复点：%s\n' "$tag" "$backup"
  exit 0
fi

program=$panel
printf '将停用 NATR 面板并移走程序和服务文件，保留数据库、配置、Caddy 和所有 Agent。输入 y 确认：' >&"$tty"
IFS= read -r confirm <&"$tty" || exit 1
[[ $confirm == y ]] || { echo '已取消。'; exit 0; }
backup=$(mktemp -d /opt/.natr-uninstalled.XXXXXX)
cp -p -- "$unit" "$backup/natr.service"
cmp -- "$unit" "$backup/natr.service"
printf '恢复点：%s\n' "$backup"
systemctl disable --now natr.service
! systemctl is-active --quiet natr.service || fail '服务尚未停止。'
mv -T -- "$program" "$backup/program"
rm -- "$unit"
systemctl daemon-reload
printf '面板已卸载；数据与配置留在 /var/lib/natr 和 /etc/natr。\n如需关闭站点，请手动移除 Caddy 中的站点配置并重载。\n'
