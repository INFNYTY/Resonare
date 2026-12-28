export type SingularSlotName = "colors" | "typography" | "layout";

export const SINGULAR_SLOTS: readonly SingularSlotName[] = ["colors", "typography", "layout"];

export const ALLOWED_COLOR_TOKENS = [
  "--rsr-bg-canvas",
  "--rsr-bg-rail",
  "--rsr-bg-sidebar",
  "--rsr-bg-surface",
  "--rsr-bg-elevated",
  "--rsr-bubble-peer",
  "--rsr-bubble-self",
  "--rsr-border-subtle",
  "--rsr-border-strong",
  "--rsr-text-primary",
  "--rsr-text-secondary",
  "--rsr-text-muted",
  "--rsr-brand-pink",
  "--rsr-brand-blue",
  "--rsr-brand-ink",
  "--rsr-brand-soft-pink",
  "--rsr-brand-soft-blue",
  "--rsr-brand-grad",
] as const;

export const ALLOWED_TYPOGRAPHY_TOKENS = [
  "--rsr-font-sans",
  "--rsr-font-mono",
] as const;

export const ALLOWED_LAYOUT_TOKENS = [
  "--rsr-radius-bubble",
  "--rsr-radius-bubble-tail",
  "--rsr-radius-card",
  "--rsr-radius-panel",
  "--rsr-radius-ctrl",
  "--rsr-radius-pill",
] as const;

export type DeclarativeBlock =
  | { type: "text"; content: string }
  | { type: "markdown"; content: string }
  | { type: "kv"; items: Array<{ label: string; value: string }> }
  | { type: "tags"; items: string[] }
  | { type: "divider" };

export interface DeclarativeAction {
  label: string;
  kind: "copy" | "send_command";
  value: string;
}

export interface DeclarativeCardTemplate {
  cardType: string;
  title: string;
  accent?: "brand" | "pink" | "blue" | "danger";
  blocks: DeclarativeBlock[];
  actions?: DeclarativeAction[];
}

export interface StylePackManifest {
  id: string;
  name: string;
  version: string;
  description?: string;
  singular?: {
    colors?: {
      light?: Record<string, string>;
      dark?: Record<string, string>;
    };
    typography?: Record<string, string>;
    layout?: Record<string, string>;
  };
  cards?: DeclarativeCardTemplate[];
}

export interface InstalledStylePack {
  packId: string;
  enabled: boolean;
  priority: number;
  builtin?: boolean;
  manifest: StylePackManifest;
}