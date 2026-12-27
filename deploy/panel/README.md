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

## SSH 管理菜单

新版安装完成后，在 SSH 输入 `natr`（或 `sudo natr`）打开菜单。根据安装状态显示新装或已安装实例的操作；选择编号并回车。菜单显示健康状态及已安装版本，危险操作另行确认。可运行 `natr status` 单独查看。终端不支持色彩或设置 `NO_COLOR=1` 时使用纯文本。

- **清空重装**：按菜单卸载标准原生面板后，再选「安装面板」。识别到标准卸载残留时，会在清除旧数据库和配置前单独确认。新装使用全新账号和规则，不重启或卸载 Agent；旧节点如需接回新面板，须重新配置。不会清理自定义文件、旧恢复点或其他 Caddy 站点。

- **更新**：下载最新正式发布的同架构包并校验，备份 SQLite 后更新前后端。面板会短暂重启，Agent 不重启。没有 `natr` 命令的标准原生安装，可以从正式版下载 `manage.sh` 和 `SHA256SUMS`，校验后执行 `sudo bash manage.sh update`；成功后会装上 `natr` 命令。更新需要 `sqlite3`。
- **修改凭据**：仅修改标准 SQLite 安装的初始管理员。账号留空则保留，密码输入不回显，已登录会话会失效，不会关闭两步验证。
- **管理域名**：只管理用 `/etc/natr/Caddyfile` 接入 Caddy 的标准单域名站点。先把新域名解析到服务器；脚本验证 HTTPS 后更新面板允许的来源。节点若仍使用旧域名连接，须另行修改节点地址；不要给依赖旧域名的节点直接切换域名。

## 卸载与恢复

根 [README](../../README.md#快速部署) 提供卸载命令。卸载会停用原生 `natr.service`，将程序和服务单元留在提示的 `/opt/.natr-uninstalled.*` 恢复点，保留 `/etc/natr`、`/var/lib/natr`、Caddy 配置及所有 Agent。面板停用后，原来的 Caddy 入口不会自动关闭；按需手动调整。

要恢复原面板，先确认 `/opt/natr` 和 `/etc/systemd/system/natr.service` 未被新安装占用。以 root 将恢复点中的 `program` 移回 `/opt/natr`，将 `natr.service` 复制回 `/etc/systemd/system/`，校验单元后执行 `systemctl daemon-reload` 和 `systemctl enable --now natr.service`。新装脚本会拒绝覆盖保留的数据，不要为重新安装直接删除旧库。
