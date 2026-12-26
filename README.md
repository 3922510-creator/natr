<p align="center">
  <img src="doc/public/logo.png" alt="" width="72" height="72">
</p>

<h1 align="center">NATR</h1>

<p align="center"><strong>独立维护的多用户 TCP / UDP 转发面板，支持多入口组合隧道与 IX 单点计量</strong></p>

<p align="center">
  <a href="doc/index.md">文档</a> ·
  <a href="#快速部署">快速部署</a> ·
  <a href="#界面预览">截图</a> ·
  <a href="https://github.com/3922510-creator/natr/releases">下载</a> ·
  <a href="doc/changelog.md">更新日志</a>
</p>

<p align="center">
  <a href="doc/screenshots/desktop-overview-light.png"><img src="doc/screenshots/desktop-overview-light.png" width="49%" alt="桌面端浅色概览，显示服务器、隧道、转发规则和近 24 小时流量"></a>
  <a href="doc/screenshots/desktop-overview-dark.png"><img src="doc/screenshots/desktop-overview-dark.png" width="49%" alt="桌面端深色概览，显示服务器、隧道、转发规则和近 24 小时流量"></a>
</p>

NATR 支持在电脑和手机浏览器中集中管理多台服务器的端口转发。管理员负责接入服务器、分配隧道和设置配额。普通用户可以在授权范围内创建自己的规则，随时查看用量和套餐余量。

NATR 源自 [FLZX](https://github.com/shanyang242/flzx)，现在由本仓库独立维护、独立构建和发布。面板和 Agent 不跟随上游版本，也不使用上游安装产物。来源及许可见 [NOTICE](NOTICE) 与 [LICENSE](LICENSE)。Realm 是独立的上游依赖，仍固定版本并校验下载。

> **反馈范围**　[GitHub Issues](https://github.com/3922510-creator/natr/issues/new?template=bug_report.yml) 仅接受 NATR 自身的软件缺陷反馈。本项目不提供服务器、转发线路或代搭建服务，也不为商业运营或第三方业务提供技术支持。
>
> **仅供技术交流与学习。** 请在自己拥有或已获授权的环境中使用，自行承担使用风险。详见[免责声明](#免责声明)。

## 主要功能

### 隧道与转发

- **单跳与组合转发**：入口可直接转发到目标，也可走「多个入口 → 共享 IX 中转 → 目标」。组合隧道为每条规则独立分配中转端口，只在中转节点计量，避免重复统计。
- **一条规则可配置多个目标**，按轮询或 IP 哈希分配连接。目标支持域名、IPv4 和 IPv6，普通用户只能使用允许的公网地址。
- 上下游支持 **PROXY Protocol** 时，可分别开启接收和发送功能，传递客户端 IP。
- **按用户和隧道分组管理规则**，支持搜索、拖动排序、导入和导出。可以批量启停、重新下发或切换隧道，也可以对单条规则执行连通性诊断。

### 用户与流量配额

- **账号和隧道可分别设置配额**。管理员可为用户设置总流量、规则数、到期时间和每月重置日，也可为该用户的[每条隧道单独设置](doc/guide/users.md#每条隧道的独立权限)。两层限制同时生效。
- 节点用 `nftables` 按端口统计上下行流量。规则详情分别显示**原始流量和计费流量**。每条隧道可选单向或双向计费，并自定义[流量倍率](doc/guide/forward.md#计费设置)。倍率为 `0` 时只统计、不扣量。
- 账号或隧道授权到期、流量用尽时，面板暂停相关规则。**续期或重置流量后**，面板重新检查授权和配额，自动恢复符合条件的规则。手动暂停的规则保持暂停。

### 运行监控与账号安全

- **概览**显示服务器、隧道和转发规则的运行状态，以及近 24 小时的流量与峰值。手机上点按流量摘要即可查看逐小时用量。
- 在[服务器](doc/guide/servers.md)页面查看 CPU、内存、磁盘和实时网速。管理员可点击概览中的**到期提醒**，查看已到期及未来 30 天内到期的服务器。
- 用户可启用**动态验证码（TOTP）**、查看[登录设备](doc/guide/users.md#登录设备)并远程退出。管理员可按来源 IP 查询登录结果，也可通过 Telegram 接收管理员登录成功提醒和连续失败告警。

## 快速部署

**面板一键安装**：在 Debian / Ubuntu（AMD64 或 ARM64，使用 systemd）上，先把域名解析到服务器并放通 TCP 80、443。通过有 root 或 sudo 权限的 SSH 终端执行命令，**只需输入域名**。脚本会校验发布包、安装面板和缺少的 Caddy、配置 HTTPS；检查通过后在当前终端显示登录地址、初始账号和密码。需要 `curl` 下载脚本，不需要登录 GitHub。**支持新装和卸载后的清空重装，不能迁移现役 FLZX 或覆盖运行中的 NATR。**

```bash
bash -c 'set -e; f=$(mktemp); trap '\''rm -f -- "$f"'\'' EXIT; curl -q --proto "=https" --proto-redir "=https" -fsSL -o "$f" https://raw.githubusercontent.com/3922510-creator/natr/0.1.7/deploy/panel/manage.sh; bash "$f" "$@"' natr
```

新版安装后，在 SSH 输入 **`natr`** 打开[管理菜单](deploy/panel/README.md#ssh-管理菜单)，可安装、更新、卸载、修改管理员账号和密码，或管理 NATR 的 Caddy 域名。

**面板卸载命令**：

```bash
bash -c 'set -e; f=$(mktemp); trap '\''rm -f -- "$f"'\'' EXIT; curl -q --proto "=https" --proto-redir "=https" -fsSL -o "$f" https://raw.githubusercontent.com/3922510-creator/natr/0.1.7/deploy/panel/manage.sh; bash "$f" "$@"' natr uninstall
```

卸载需终端确认；停用面板并移走程序，不删除数据库和配置，不卸载节点，不自动修改 Caddy。重新安装前先[处理保留的数据](deploy/panel/README.md#卸载与恢复)。

1. **登录面板**：用安装完成后显示的初始凭据登录并立即更换。HTTPS 检查失败时，先看 `journalctl -u caddy` 并核对 DNS 和防火墙；脚本不会把失败报成安装成功。详见[面板部署说明](deploy/panel/README.md)。
2. **安装节点**：在面板「设置 → 基本」填写节点可访问的 HTTPS 地址，再在「服务器」添加节点。从 [0.1.3 发布页](https://github.com/3922510-creator/natr/releases/tag/0.1.3) 下载 `natr-agent-0.1.3-linux.tar.gz` 与 `SHA256SUMS`，用 `sha256sum --ignore-missing -c SHA256SUMS` 核对 Agent 包后解压。解压目录内执行 `sudo env NATR_AGENT_LOCAL_BUNDLE="$PWD" bash ./install.sh`，按提示填入面板地址和该节点的密钥；节点不需要 GitHub 凭据。详见 [Agent 安装说明](deploy/agent/README.md)。
3. **创建转发**：在「隧道」选择入口服务器，再到「转发」[创建第一条规则](doc/guide/forward.md)，填写目标 `主机:端口`。入口端口留空可自动分配。保存后核对入口地址并执行诊断。

[上手指南](doc/guide/getting-started.md) · [接口权限](doc/ai-skill.md) · [升级与备份](doc/guide/upgrade.md) · [常见问题](doc/guide/faq.md)

## 界面预览

可用 `VITE_DEMO=true` 从源码构建演示，在管理员和普通用户之间切换。演示使用模拟数据，不连接真实节点。以下是界面参考截图，可能显示改名前的品牌。

每组截图展示同一页面，**左侧为浅色，右侧为深色**。点击图片可查看原图，也可在面板的「设置 → 外观」中切换主题或选择跟随系统。

### 桌面端

**服务器** · 对比各节点的资源占用、上下行速率与续费时间。

<p align="center">
  <a href="doc/screenshots/desktop-servers-light.png"><img src="doc/screenshots/desktop-servers-light.png" width="49%" alt="桌面端服务器监控，浅色"></a>
  <a href="doc/screenshots/desktop-servers-dark.png"><img src="doc/screenshots/desktop-servers-dark.png" width="49%" alt="桌面端服务器监控，深色"></a>
</p>

**转发规则** · 按用户和隧道展开，逐条核对入口、目标与用量。

<p align="center">
  <a href="doc/screenshots/desktop-rules-light.png"><img src="doc/screenshots/desktop-rules-light.png" width="49%" alt="桌面端转发规则分组，浅色"></a>
  <a href="doc/screenshots/desktop-rules-dark.png"><img src="doc/screenshots/desktop-rules-dark.png" width="49%" alt="桌面端转发规则分组，深色"></a>
</p>

### 移动端

**转发规则** · 在手机上核对端口、查看用量，点按开关就能暂停或启用规则。

<p align="center">
  <a href="doc/screenshots/mobile-rules-light.png"><img src="doc/screenshots/mobile-rules-light.png" width="38%" alt="手机端转发规则，浅色"></a>
  <a href="doc/screenshots/mobile-rules-dark.png"><img src="doc/screenshots/mobile-rules-dark.png" width="38%" alt="手机端转发规则，深色"></a>
</p>

**普通用户概览** · 查看套餐用量、剩余有效期、每月重置日和自己的转发。

<p align="center">
  <a href="doc/screenshots/mobile-account-light.png"><img src="doc/screenshots/mobile-account-light.png" width="38%" alt="手机端普通用户套餐和流量图，浅色"></a>
  <a href="doc/screenshots/mobile-account-dark.png"><img src="doc/screenshots/mobile-account-dark.png" width="38%" alt="手机端普通用户套餐和流量图，深色"></a>
</p>

<details>
<summary>展开管理员概览、服务器监控和规则详情</summary>

**管理员概览**

<p align="center">
  <a href="doc/screenshots/mobile-overview-light.png"><img src="doc/screenshots/mobile-overview-light.png" width="38%" alt="手机端管理员概览，浅色"></a>
  <a href="doc/screenshots/mobile-overview-dark.png"><img src="doc/screenshots/mobile-overview-dark.png" width="38%" alt="手机端管理员概览，深色"></a>
</p>

**服务器监控**

<p align="center">
  <a href="doc/screenshots/mobile-servers-light.png"><img src="doc/screenshots/mobile-servers-light.png" width="38%" alt="手机端服务器监控，浅色"></a>
  <a href="doc/screenshots/mobile-servers-dark.png"><img src="doc/screenshots/mobile-servers-dark.png" width="38%" alt="手机端服务器监控，深色"></a>
</p>

**规则详情**

<p align="center">
  <a href="doc/screenshots/mobile-rule-details-light.png"><img src="doc/screenshots/mobile-rule-details-light.png" width="38%" alt="手机端规则详情与诊断入口，浅色"></a>
  <a href="doc/screenshots/mobile-rule-details-dark.png"><img src="doc/screenshots/mobile-rule-details-dark.png" width="38%" alt="手机端规则详情与诊断入口，深色"></a>
</p>

</details>

[查看全部截图与操作说明](doc/guide/preview.md)

## 免责声明

NATR 仅供技术交流、学习与研究。请遵守适用的法律法规及服务提供商的使用条款，确保对所使用的服务器、网络和目标服务拥有合法授权。请勿用于未经授权的访问、网络攻击、窃取数据或其他违法活动。

请妥善管理访问权限、保护账号与密钥，并定期备份数据。使用者自行承担因配置、部署和使用本软件产生的风险及法律责任。

本软件按现状提供。在适用法律允许的范围内，作者和贡献者不提供任何明示或默示的担保。除适用法律另有要求或另有书面约定外，作者和贡献者不对因使用或无法使用本软件造成的任何直接或间接损失承担责任，包括服务中断、数据丢失或泄露、额外流量费用及账号封禁等。详见 [GPLv3 第 15 至 17 条](LICENSE)。

## 致谢

感谢以下上游项目的作者和贡献者。

- [FLYX — kure29/flyx](https://github.com/kure29/flyx)
- [FLVX — Sagit-chu/flvx](https://github.com/Sagit-chu/flvx)
- [flux-panel — bqlpfy/flux-panel](https://github.com/bqlpfy/flux-panel)

也感谢项目所使用的其他开源组件及其维护者。

## 开源许可

本项目沿用仓库中的 [GPLv3 许可证](LICENSE)，并保留上游项目的版权及许可声明，详见 [NOTICE](NOTICE) 和 [Apache-2.0 许可证](LICENSE-APACHE)。
