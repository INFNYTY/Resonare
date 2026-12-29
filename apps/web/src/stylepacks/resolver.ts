import type { ThemeMode } from "../client/leafClient";
import { OFFICIAL_PACK_ID } from "./builtins";
import {
  ALLOWED_COLOR_TOKENS,
  ALLOWED_LAYOUT_TOKENS,
  ALLOWED_TYPOGRAPHY_TOKENS,
  type DeclarativeCardTemplate,
  type InstalledStylePack,
  type SingularSlotName,
} from "./types";

const COLOR_SET = new Set<string>(ALLOWED_COLOR_TOKENS);
const TYPE_SET = new Set<string>(ALLOWED_TYPOGRAPHY_TOKENS);
const LAYOUT_SET = new Set<string>(ALLOWED_LAYOUT_TOKENS);

const MAX_CSS_VAR_LEN = 256;
const UNSAFE_CSS_RE = /url\s*\(|image-set\s*\(|expression\s*\(|@|;|\{|\}|\\/i;
const SAFE_COLOR_RE =
  /^(#[0-9a-f]{3,8}|(rgb|rgba|hsl|hsla)\([0-9.,\s%/-]+\)|linear-gradient\([0-9a-zA-Z#.,\s%()/-]+\)|transparent|currentColor|none)$/i;
const SAFE_LENGTH_RE = /^\d+(\.\d+)?(px|rem|em|%)$/;
const SAFE_FONT_RE = /^[a-zA-Z0-9\s,"'_-]+$/;

export interface ResolvedStyleState {
  cssVars: Record<string, string>;
  slotWinners: Record<SingularSlotName, string>;
  cardTemplates: Record<string, DeclarativeCardTemplate>;
  cardSources: Record<string, { packId: string; packName: string }>;
}

let lastAppliedKeys: string[] = [];

export function sanitizeCSSVarValue(kind: "color" | "typography" | "layout", value: unknown): string | null {
  if (typeof value !== "string") return null;
  const trimmed = value.trim();
  if (!trimmed || trimmed.length > MAX_CSS_VAR_LEN || UNSAFE_CSS_RE.test(trimmed)) {
    return null;
  }
  if (kind === "color") {
    return SAFE_COLOR_RE.test(trimmed) ? trimmed : null;
  }
  if (kind === "layout") {
    return SAFE_LENGTH_RE.test(trimmed) ? trimmed : null;
  }
  return SAFE_FONT_RE.test(trimmed) ? trimmed : null;
}

export function isValidCardTemplate(tpl: unknown): tpl is DeclarativeCardTemplate {
  if (!tpl || typeof tpl !== "object") return false;
  const c = tpl as Partial<DeclarativeCardTemplate>;
  if (typeof c.cardType !== "string" || !c.cardType || c.cardType.startsWith("sys.")) return false;
  if (typeof c.title !== "string") return false;
  if (!Array.isArray(c.blocks)) return false;
  for (const b of c.blocks) {
    if (!b || typeof b !== "object") return false;
    const block = b as Record<string, unknown>;
    if (block.type === "divider") continue;
    if (block.type === "text" || block.type === "markdown") {
      if (typeof block.content !== "string") return false;
      continue;
    }
    if (block.type === "kv") {
      if (!Array.isArray(block.items)) return false;
      for (const item of block.items) {
        if (!item || typeof item !== "object") return false;
        const kv = item as Record<string, unknown>;
        if (typeof kv.label !== "string" || typeof kv.value !== "string") return false;
      }
      continue;
    }
    if (block.type === "tags") {
      if (!Array.isArray(block.items) || !block.items.every((x) => typeof x === "string")) return false;
      continue;
    }
    return false;
  }
  if (c.actions !== undefined) {
    if (!Array.isArray(c.actions)) return false;
    for (const a of c.actions) {
      if (!a || typeof a !== "object") return false;
      const act = a as unknown as Record<string, unknown>;
      if (typeof act.label !== "string" || typeof act.value !== "string") return false;
      if (act.kind !== "copy" && act.kind !== "send_command") return false;
    }
  }
  return true;
}

function pickWinner(
  enabled: InstalledStylePack[],
  prefPackId: string | undefined,
  hasSlot: (p: InstalledStylePack) => boolean,
): InstalledStylePack | undefined {
  const candidates = enabled.filter(hasSlot);
  if (candidates.length === 0) return undefined;
  if (prefPackId) {
    const preferred = candidates.find((p) => p.packId === prefPackId);
    if (preferred) return preferred;
  }
  const sorted = [...candidates].sort((a, b) => b.priority - a.priority || a.packId.localeCompare(b.packId));
  return sorted[0];
}

export function resolveStylePacks(
  packs: InstalledStylePack[],
  slotPrefs: Record<string, string>,
  theme: ThemeMode,
): ResolvedStyleState {
  const enabled = packs.filter((p) => p.enabled);
  const cssVars: Record<string, string> = {};
  const slotWinners: Record<SingularSlotName, string> = {
    colors: OFFICIAL_PACK_ID,
    typography: OFFICIAL_PACK_ID,
    layout: OFFICIAL_PACK_ID,
  };

  const colorWinner = pickWinner(enabled, slotPrefs.colors, (p) => Boolean(p.manifest.singular?.colors?.[theme]));
  if (colorWinner) {
    slotWinners.colors = colorWinner.packId;
    const entries = colorWinner.manifest.singular?.colors?.[theme] ?? {};
    for (const [k, v] of Object.entries(entries)) {
      if (!COLOR_SET.has(k)) continue;
      const safe = sanitizeCSSVarValue("color", v);
      if (safe) cssVars[k] = safe;
    }
  }

  const typeWinner = pickWinner(enabled, slotPrefs.typography, (p) => Boolean(p.manifest.singular?.typography));
  if (typeWinner) {
    slotWinners.typography = typeWinner.packId;
    for (const [k, v] of Object.entries(typeWinner.manifest.singular?.typography ?? {})) {
      if (!TYPE_SET.has(k)) continue;
      const safe = sanitizeCSSVarValue("typography", v);
      if (safe) cssVars[k] = safe;
    }
  }

  const layoutWinner = pickWinner(enabled, slotPrefs.layout, (p) => Boolean(p.manifest.singular?.layout));
  if (layoutWinner) {
    slotWinners.layout = layoutWinner.packId;
    for (const [k, v] of Object.entries(layoutWinner.manifest.singular?.layout ?? {})) {
      if (!LAYOUT_SET.has(k)) continue;
      const safe = sanitizeCSSVarValue("layout", v);
      if (safe) cssVars[k] = safe;
    }
  }

  const cardTemplates: Record<string, DeclarativeCardTemplate> = {};
  const cardSources: Record<string, { packId: string; packName: string }> = {};
  const asc = [...enabled].sort((a, b) => a.priority - b.priority || b.packId.localeCompare(a.packId));
  for (const pack of asc) {
    const cards = Array.isArray(pack.manifest.cards) ? pack.manifest.cards : [];
    for (const tpl of cards) {
      if (isValidCardTemplate(tpl)) {
        cardTemplates[tpl.cardType] = tpl;
        cardSources[tpl.cardType] = { packId: pack.packId, packName: pack.manifest.name };
      }
    }
  }

  return { cssVars, slotWinners, cardTemplates, cardSources };
}

export function applyResolvedVars(cssVars: Record<string, string>) {
  const root = document.documentElement;
  for (const key of lastAppliedKeys) {
    if (!(key in cssVars)) {
      root.style.removeProperty(key);
    }
  }
  const nextKeys = Object.keys(cssVars);
  for (const key of nextKeys) {
    root.style.setProperty(key, cssVars[key]);
  }
  lastAppliedKeys = nextKeys;
}