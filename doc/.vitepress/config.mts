import { defineConfig } from "vitepress";

export default defineConfig({
  lang: "zh-CN",
  title: "NATR",
  description: "自托管 TCP / UDP 转发、链路诊断与多用户流量配额",
  base: "/natr/",
  cleanUrls: true,
  lastUpdated: true,
  head: [["link", { rel: "icon", type: "image/svg+xml", href: "/natr/natr-mark.svg" }]],
  themeConfig: {
    logo: "/natr-mark.svg",
    nav: [
      { text: "指南", link: "/guide/getting-started" },
      { text: "界面预览", link: "/guide/preview" },
      { text: "登录与接口权限", link: "/ai-skill" },
      { text: "更新日志", link: "/changelog" },
      { text: "下载", link: "https://github.com/3922510-creator/natr/releases" },
    ],
    sidebar: [
      {
        text: "开始使用",
        items: [
          { text: "界面预览", link: "/guide/preview" },
          { text: "基本概念", link: "/guide/concepts" },
          { text: "快速上手", link: "/guide/getting-started" },
          { text: "安装面板", link: "/guide/install" },
          { text: "安装节点", link: "/guide/agent" },
        ],
      },
      {
        text: "转发管理",
        items: [
          { text: "服务器设置", link: "/guide/servers" },
          { text: "隧道与转发", link: "/guide/forward" },
          { text: "用户与配额", link: "/guide/users" },
        ],
      },
      {
        text: "维护与集成",
        items: [
          { text: "版本升级与数据恢复", link: "/guide/upgrade" },
          { text: "登录与接口权限", link: "/ai-skill" },
          { text: "常见问题", link: "/guide/faq" },
          { text: "更新日志", link: "/changelog" },
        ],
      },
    ],
    socialLinks: [{ icon: "github", link: "https://github.com/3922510-creator/natr" }],
    search: { provider: "local" },
    outline: { level: [2, 3], label: "本页目录" },
    docFooter: { prev: "上一页", next: "下一页" },
    lastUpdated: { text: "最后更新" },
    returnToTopLabel: "回到顶部",
    sidebarMenuLabel: "菜单",
    darkModeSwitchLabel: "外观",
    footer: { message: "基于 GPLv3 发布" },
  },
});
