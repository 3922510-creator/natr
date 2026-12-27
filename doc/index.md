---
layout: home

hero:
  name: NATR
  text: 自托管 TCP / UDP 转发面板
  tagline: 管理多入口转发、分段连通诊断和多用户流量配额。
  image:
    src: /natr-mark.svg
    alt: NATR 标志
  actions:
    - theme: brand
      text: 快速上手
      link: /guide/getting-started
    - theme: alt
      text: 界面预览
      link: /guide/preview
    - theme: alt
      text: GitHub
      link: https://github.com/3922510-creator/natr

features:
  - title: Realm 端口转发
    details: 支持 TCP / UDP 单跳转发、多入口、多目标轮询、IP 哈希和 PROXY Protocol。管理员可按服务器屏蔽 TCP 连接上的 HTTP、TLS 和 SOCKS。
  - title: 多用户与独立配额
    details: 为普通用户分配可用隧道、流量、到期时间、规则数和每月重置日，并为单条隧道设置独立权限。节点重新下发规则时会复核账号与授权。
  - title: 链路诊断
    details: 单跳和组合转发用拓扑图显示 TCP 握手延迟和连通状态；组合链路可分别查看入口到中转、中转到目标的结果。
  - title: 运行概览
    details: 在电脑或手机上查看服务器、隧道和转发状态。管理员可从概览的铃铛查看到期提醒。所有用户都能查看近 24 小时流量与峰值，普通用户还可查看套餐余量。
  - title: nftables 流量统计
    details: 通过节点侧 nftables（inet natr_kernel）按端口统计流量，支持单/双向计费模式、流量倍率与超额自动停用/重置恢复。切换计量表时，节点可补交未确认的计量回执，面板按回执去重。
  - title: 账号安全
    details: 账号只使用网页会话，最长 24 小时，可查看和退出登录设备。用户可自行启用动态验证码。管理员可按来源 IP 查询登录结果，并选择是否启用 Telegram 提醒。
  - title: 原生部署与升级
    details: Debian / Ubuntu 可一键安装并配置 Caddy HTTPS。SSH 输入 natr 管理面板；原地更新保留 SQLite 数据和部署配置，不重启 Agent。
---
