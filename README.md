<p align="center"><img src="doc/public/natr-mark.svg" width="76" height="76" alt="NATR 标志"></p>
<h1 align="center">NATR</h1>
<p align="center"><strong>自托管 TCP / UDP 转发面板</strong><br>用一个面板管理入口、转发、链路诊断和流量配额。</p>
<p align="center">
  <a href="#快速部署">快速部署</a> ·
  <a href="doc/guide/getting-started.md">使用指南</a> ·
  <a href="doc/guide/preview.md">界面预览</a> ·
  <a href="https://github.com/3922510-creator/natr/releases/latest">正式版下载</a>
</p>

![NATR 桌面管理概览，使用演示数据](doc/screenshots/desktop-overview-dark.png)

## NATR 能做什么

- **转发与编排**：单跳可从入口直接到目标；组合隧道可让多个入口共用一个中转。支持多目标轮询、IP 哈希；单跳支持 PROXY Protocol。
- **计费与授权**：可按用户和隧道限制流量、规则数和到期时间。组合链路只在中转计量，规则详情区分原始用量和计费用量。
- **运行与诊断**：查看节点负载、实时速率和转发状态。诊断按链路显示 TCP 握手；单跳入口显示实际地址和监听端口，不把分段结果当作公网端到端探测。
- **日常运维**：浏览器适配电脑和手机；支持动态验证码、登录设备管理和 Telegram 登录通知。SSH 菜单可查看面板状态、保留数据升级及卸载。

## 快速部署

**新装面板**：在全新的 Debian / Ubuntu（systemd，AMD64 / ARM64）上，先解析面板域名、放通 TCP 80/443，在交互式 SSH 执行。脚本校验发布包、配置 Caddy HTTPS；只需输入域名。

```bash
(f=$(mktemp) && trap 'rm -f -- "$f"' EXIT && curl -qfsSL --proto '=https' --proto-redir '=https' https://github.com/3922510-creator/natr/releases/latest/download/manage.sh -o "$f" && bash "$f" install)
```

1. 用安装终端显示的初始账号登录并立即改密。
2. 在「设置 → 基本」填写 Agent 可访问的 HTTPS 地址，再到「服务器」添加节点并按面板提示安装 Agent。
3. 创建隧道，再添加转发规则；核对入口地址后，用实际客户端测试业务。

**旧版原地升级**：标准原生安装执行 `natr update`，不需要卸载或重新安装。脚本会备份 SQLite、短暂重启面板，保留数据和配置，不重启 Agent。SSH 输入 `natr` 打开管理菜单，或执行 `natr status` 查看状态。卸载可选菜单中的「卸载面板」或执行 `natr uninstall`，保留数据和配置。

**换机迁移**：与原地升级不同，需要另外迁移数据库及对应密钥，配置新机 HTTPS 后切换域名。先读[原生部署说明](deploy/panel/README.md)和[升级与备份](doc/guide/upgrade.md)。安装命令不能覆盖正在运行的面板，也不会自动迁移 FLZX。

## 界面预览

以下截图由当前 NATR 演示版生成，使用示例数据，不包含生产节点或账号信息。更多浅色 / 深色对照见[界面预览](doc/guide/preview.md)。

| 桌面 · 转发规则 | 手机 · 运营概览 |
| --- | --- |
| <img src="doc/screenshots/desktop-rules-light.png" alt="桌面端转发规则" width="680"> | <img src="doc/screenshots/mobile-overview-dark.png" alt="手机端运营概览" width="240"> |

## 反馈与许可

[GitHub Issues](https://github.com/3922510-creator/natr/issues) 用于反馈 NATR 自身的软件缺陷，不提供服务器、线路或代搭建服务。请在自有或已授权的环境中使用，妥善保管账号和密钥并定期备份。

NATR 源自 FLZX，由本仓库独立维护和发布。项目使用 [GPLv3](LICENSE)，保留的开源归属与第三方许可见 [NOTICE](NOTICE) 和 [Apache-2.0 许可证](LICENSE-APACHE)。软件按许可证条款提供，不作额外担保。
