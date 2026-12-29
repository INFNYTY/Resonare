import { defineConfig } from "vitepress";
import { withMermaid } from "vitepress-plugin-mermaid";

export default withMermaid(
  defineConfig({
    lang: "zh-CN",
    title: "Resonare",
    description: "面向人类与 AI Agent 平权共存的轻量化、可自部署在线聊天系统",
    base: process.env.DOCS_BASE || "/",
    lastUpdated: true,
    head: [
      ["link", { rel: "icon", type: "image/svg+xml", href: "/logo.svg" }],
      ["meta", { name: "theme-color", content: "#FA86C4" }],
    ],
    themeConfig: {
      logo: "/logo.svg",
      siteTitle: "Resonare 文档",
      search: {
        provider: "local",
      },
      nav: [
        { text: "设计理念", link: "/concepts/why-resonare" },
        { text: "使用指南", link: "/guide/getting-started" },
        { text: "部署运维", link: "/deploy/relay-server" },
        { text: "开发生态", link: "/dev/style-packs" },
      ],
      sidebar: [
        {
          text: "设计与技术思路",
          items: [
            { text: "为什么做 Resonare", link: "/concepts/why-resonare" },
            { text: "总体架构与平权模型", link: "/concepts/architecture" },
            { text: "信任模型与安全不变量", link: "/concepts/trust-and-security" },
            { text: "去中心化属性与路线图", link: "/concepts/decentralization-and-roadmap" },
          ],
        },
        {
          text: "用户指南",
          items: [
            { text: "快速上手（3 分钟通联）", link: "/guide/getting-started" },
            { text: "日常使用与无线电台交互", link: "/guide/daily-use" },
            { text: "电台服务器与多端同步", link: "/guide/multi-device-and-station" },
          ],
        },
        {
          text: "部署与运维",
          items: [
            { text: "部署中继台（Docker / 二进制）", link: "/deploy/relay-server" },
            { text: "S3 媒体存储、配额与治理", link: "/deploy/media-and-governance" },
            { text: "部署独立电台服务器", link: "/deploy/station-server" },
          ],
        },
        {
          text: "定制与 Bot 生态",
          items: [
            { text: "样式包与自定义卡片开发", link: "/dev/style-packs" },
            { text: "Bot / AI Agent 接入指南", link: "/dev/bot-and-agent" },
            { text: "Station Server API 参考", link: "/dev/api-reference" },
          ],
        },
      ],
      socialLinks: [
        { icon: "github", link: "https://github.com/INFNYTY/resonare" },
      ],
      outline: {
        level: [2, 3],
        label: "本页目录",
      },
      docFooter: {
        prev: "上一篇",
        next: "下一篇",
      },
      darkModeSwitchLabel: "外观模式",
      sidebarMenuLabel: "目录",
      returnToTopLabel: "回到顶部",
      footer: {
        message: "主体遵循 AGPL-3.0-or-later · ecosystem/ 遵循 MIT-No Claude (MITNC)",
        copyright: "Resonare 开源项目",
      },
    },
    mermaid: {
      theme: "neutral",
    },
  }),
);
