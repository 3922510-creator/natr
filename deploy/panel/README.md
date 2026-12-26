# NATR 面板独立安装

适用于全新的 Linux x86_64 / ARM64 机器，使用 systemd、SQLite 和 Caddy。构建来自本仓库，不拉取原版 NATR 二进制或 Docker 镜像。Go 模块与前端依赖仍照常通过依赖管理器安装。

## 构建

在目标架构的 Linux 构建机上，准备仓库要求的 Go、Node.js 和 pnpm：

```bash
(cd vite-frontend && pnpm install --frozen-lockfile)
bash deploy/panel/build.sh "$PWD/natr-panel-bundle"
bash deploy/panel/install.sh --check "$PWD/natr-panel-bundle"
```

输出目录必须不存在。将 `natr-panel-bundle/` 和本仓库的 `deploy/panel/` 一起传到新服务器。仅安装自己构建或可信来源的包；SHA-256 清单用于检查文件完整性，不是来源签名。

## 一键新装（自动 HTTPS）

在使用 systemd 的 Debian / Ubuntu 服务器上，先把域名解析到服务器，放通 TCP 80/443，再从交互式终端运行[根 README 的命令](../../README.md#快速部署)并输入域名。服务器需已有 `curl`。脚本会安装缺少的 Caddy、OpenSSL、iproute2。已有标准 Caddy 服务会复用；脚本备份主配置，只加入 NATR 站点的 `import`，验证配置后才接入。遇到自定义 Caddy unit 或其他服务占用端口时，需要手动处理，不会替换现有反代服务。

成功后 HTTPS 探测通过，安装终端显示登录地址和一次性初始凭据。登录后立即更换账号和密码，不要分享终端输出。若 HTTPS 检查失败，脚本恢复本次接入前的 Caddy 配置，保留本机面板与数据。修正 DNS（也检查 AAAA）及防火墙后，按下文手动接入，勿重复新装覆盖数据。初始凭据文件为 `/var/lib/natr/initial-admin-credentials.txt`，权限 0600。

## 手动新装

确保目标机器运行 systemd，装有 Caddy、curl、OpenSSL 和 iproute2，并将域名解析到该机器。以下命令会创建独立的 `natr` 系统用户、SQLite 状态目录和 `natr.service`，并启动服务；不会覆盖现有 NATR 或 Caddy 配置。

```bash
sudo bash deploy/panel/install.sh /path/to/natr-panel-bundle panel.example.com
```

后端只监听 `127.0.0.1:6365`。本机通过检查后，在自己的 Caddy 配置中加入 `import /etc/natr/Caddyfile`，执行 `sudo caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile`。校验通过后重载 Caddy，检查 `https://panel.example.com/flow/test` 返回 `test`，并尽快登录、换掉初始凭据。初始登录文件在 `/var/lib/natr/initial-admin-credentials.txt`，不要发给他人。

这套脚本只管**面板新装**，不迁移已有数据、不升级线上实例，也不安装或替换 Agent。旧 FLZX 不会自动切换为 NATR。面板内安装命令默认使用 NATR 仓库；私有仓库建议按[自托管 Agent](../agent/README.md)配置固定版本、安装脚本摘要和下载地址。

## 卸载与恢复

根 [README](../../README.md#快速部署) 提供卸载命令。卸载会停用原生 `natr.service`，将程序和服务单元留在提示的 `/opt/.natr-uninstalled.*` 恢复点，保留 `/etc/natr`、`/var/lib/natr`、Caddy 配置及所有 Agent。面板停用后，原来的 Caddy 入口不会自动关闭；按需手动调整。

要恢复原面板，先确认 `/opt/natr` 和 `/etc/systemd/system/natr.service` 未被新安装占用。以 root 将恢复点中的 `program` 移回 `/opt/natr`，将 `natr.service` 复制回 `/etc/systemd/system/`，校验单元后执行 `systemctl daemon-reload` 和 `systemctl enable --now natr.service`。新装脚本会拒绝覆盖保留的数据，不要为重新安装直接删除旧库。
