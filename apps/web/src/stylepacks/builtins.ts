import type { InstalledStylePack } from "./types";

export const OFFICIAL_PACK_ID = "official.resonare.default";

export const RETIRED_BUILTIN_PACK_IDS = new Set([
  "preset.mist.slate",
  "preset.ops.cards",
]);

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
];
