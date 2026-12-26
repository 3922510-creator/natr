#!/usr/bin/env bash
set -euo pipefail
umask 077

version=0.1.1
repo=3922510-creator/natr
self=${BASH_SOURCE[0]}
fail() { printf '%s\n' "$*" >&2; exit 1; }
usage() { printf '%s\n' '用法：bash manage.sh [install|uninstall]（省略参数打开菜单）'; }

(( $# <= 1 )) || { usage >&2; exit 2; }
case ${1:-menu} in
  --help|-h) usage; exit 0 ;;
  menu|install|uninstall) action=${1:-menu} ;;
  *) usage >&2; exit 2 ;;
esac
{ exec {tty}<>/dev/tty; } 2>/dev/null || fail '请在交互式 SSH 终端执行（远程传入命令时使用 ssh -t）。'
if [[ $action == menu ]]; then
  printf 'NATR 面板\n1) 新装面板\n2) 卸载面板（保留数据库与配置）\n0) 退出\n请选择：' >&"$tty"
  IFS= read -r choice <&"$tty" || exit 1
  case $choice in
    1) action=install ;;
    2) action=uninstall ;;
    0) exit 0 ;;
    *) fail '无效选项。' ;;
  esac
fi

if [[ $action == install ]]; then
  [[ $(uname -s) == Linux ]] || fail '仅支持 Linux。'
  case $(uname -m) in
    x86_64) arch=amd64 ;;
    aarch64) arch=arm64 ;;
    *) fail '仅支持 AMD64 / ARM64。' ;;
  esac
  for cmd in curl sha256sum tar caddy; do command -v "$cmd" >/dev/null || fail "缺少依赖：$cmd"; done
  printf '请输入面板域名（不带协议、端口或路径）：' >&"$tty"
  IFS= read -r host <&"$tty" || exit 1
  host=${host,,}
  label='[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?'
  [[ ${#host} -le 253 && $host =~ ^($label\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$ ]] || fail '域名格式有误。'
  printf '确认在此机器新装 NATR %s（%s）？输入 y 继续：' "$version" "$host" >&"$tty"
  IFS= read -r confirm <&"$tty" || exit 1
  [[ $confirm == y ]] || { echo '已取消。'; exit 0; }
  asset="natr-panel-${version}-linux-${arch}.tar.gz"
  base="https://github.com/$repo/releases/download/$version"
  work=$(mktemp -d)
  trap 'rm -rf -- "$work"' EXIT
  cd -- "$work"
  for file in SHA256SUMS "$asset"; do
    curl --proto '=https' --proto-redir '=https' -fsSL --retry 2 -o "$file" "$base/$file"
  done
  awk -v asset="$asset" '$2 == asset {print; n++} END {exit n != 1}' SHA256SUMS > panel.sha256
  sha256sum -c panel.sha256
  tar -xzf "$asset"
  bash ./installer/install.sh --check ./bundle
  if ((EUID == 0)); then
    bash ./installer/install.sh ./bundle "$host"
  else
    sudo bash ./installer/install.sh ./bundle "$host" <&"$tty"
  fi
  exit 0
fi

if ((EUID != 0)); then exec sudo bash "$self" uninstall <&"$tty"; fi
unit=/etc/systemd/system/natr.service
program=/opt/natr
exec 9>/run/lock/natr-panel-deploy.lock
flock -n 9 || fail '另一个 NATR 部署正在运行。'
[[ -f $unit && ! -L $unit && -d $program && ! -L $program && -x $program/paneld && ! -L $program/paneld ]] || fail '未找到可识别的 NATR 原生面板，不处理。'
[[ $(systemctl show -p FragmentPath --value natr.service) == "$unit" ]] || fail '不是受支持的 NATR 原生服务。'
[[ -z $(systemctl show -p DropInPaths --value natr.service) ]] || fail '检测到自定义 systemd 配置，请手动卸载。'
grep -Fxq 'ExecStart=/opt/natr/paneld' "$unit" || fail '启动路径不符，不处理。'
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
