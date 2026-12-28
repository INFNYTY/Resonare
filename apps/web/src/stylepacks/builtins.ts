import type { InstalledStylePack } from "./types";

export const OFFICIAL_PACK_ID = "official.resonare.default";

export const BUILTIN_STYLE_PACKS: InstalledStylePack[] = [
  {
    packId: OFFICIAL_PACK_ID,
    enabled: true,
    priority: 0,
    builtin: true,
    manifest: {
      id: OFFICIAL_PACK_ID,
      name: "Resonare Official (Pink + Blue)",
      version: "2.0.0",
      description: "Default low-density IM theme with #FA86C4 and #87CEEB restrained accents.",
      singular: {
        colors: {
          light: {
            "--rsr-brand-pink": "#fa86c4",
            "--rsr-brand-blue": "#87ceeb",
          },
          dark: {
            "--rsr-brand-pink": "#fa86c4",
            "--rsr-brand-blue": "#87ceeb",
          },
        },
        layout: {
          "--rsr-radius-bubble": "18px",
          "--rsr-radius-card": "16px",
        },
        typography: {
          "--rsr-font-sans": "-apple-system, BlinkMacSystemFont, \"Segoe UI\", \"PingFang SC\", \"Hiragino Sans GB\", \"Microsoft YaHei\", \"Noto Sans CJK SC\", sans-serif",
          "--rsr-font-mono": "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace",
        },
      },
      cards: [],
    },
  },
  {
    packId: "preset.mist.slate",
    enabled: false,
    priority: 10,
    builtin: true,
    manifest: {
      id: "preset.mist.slate",
      name: "Mist Slate",
      version: "1.0.0",
      description: "Optional cooler slate canvas preset demonstrating singular slot override.",
      singular: {
        colors: {
          light: {
            "--rsr-bg-canvas": "#f1f4f9",
            "--rsr-bg-sidebar": "#e6ecf5",
            "--rsr-bubble-self": "#e9f0fb",
          },
          dark: {
            "--rsr-bg-canvas": "#0b1019",
            "--rsr-bg-sidebar": "#101724",
            "--rsr-bubble-self": "#1c283d",
          },
        },
        layout: {
          "--rsr-radius-bubble": "12px",
          "--rsr-radius-card": "12px",
        },
      },
    },
  },
  {
    packId: "preset.ops.cards",
    enabled: true,
    priority: 20,
    builtin: true,
    manifest: {
      id: "preset.ops.cards",
      name: "Ops & Deploy Cards",
      version: "1.0.0",
      description: "Additive declarative templates for bot.deploy_status.v1 and bot.alert.v1.",
      cards: [
        {
          cardType: "bot.deploy_status.v1",
          title: "{{title}}",
          accent: "blue",
          blocks: [
            { type: "text", content: "{{summary}}" },
            {
              type: "kv",
              items: [
                { label: "Node", value: "{{node}}" },
                { label: "Version", value: "{{version}}" },
                { label: "Status", value: "{{status}}" },
              ],
            },
          ],
          actions: [
            { label: "Copy Version", kind: "copy", value: "{{version}}" },
          ],
        },
        {
          cardType: "bot.alert.v1",
          title: "{{title}}",
          accent: "danger",
          blocks: [
            { type: "markdown", content: "{{message}}" },
            { type: "kv", items: [{ label: "Severity", value: "{{severity}}" }] },
          ],
        },
      ],
    },
  },
];