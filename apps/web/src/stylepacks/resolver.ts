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

export interface ResolvedStyleState {
  cssVars: Record<string, string>;
  slotWinners: Record<SingularSlotName, string>;
  cardTemplates: Record<string, DeclarativeCardTemplate>;
}

let lastAppliedKeys: string[] = [];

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
      if (COLOR_SET.has(k) && typeof v === "string") {
        cssVars[k] = v;
      }
    }
  }

  const typeWinner = pickWinner(enabled, slotPrefs.typography, (p) => Boolean(p.manifest.singular?.typography));
  if (typeWinner) {
    slotWinners.typography = typeWinner.packId;
    for (const [k, v] of Object.entries(typeWinner.manifest.singular?.typography ?? {})) {
      if (TYPE_SET.has(k) && typeof v === "string") {
        cssVars[k] = v;
      }
    }
  }

  const layoutWinner = pickWinner(enabled, slotPrefs.layout, (p) => Boolean(p.manifest.singular?.layout));
  if (layoutWinner) {
    slotWinners.layout = layoutWinner.packId;
    for (const [k, v] of Object.entries(layoutWinner.manifest.singular?.layout ?? {})) {
      if (LAYOUT_SET.has(k) && typeof v === "string") {
        cssVars[k] = v;
      }
    }
  }

  const cardTemplates: Record<string, DeclarativeCardTemplate> = {};
  const asc = [...enabled].sort((a, b) => a.priority - b.priority || a.packId.localeCompare(b.packId));
  for (const pack of asc) {
    for (const tpl of pack.manifest.cards ?? []) {
      if (tpl.cardType && !tpl.cardType.startsWith("sys.")) {
        cardTemplates[tpl.cardType] = tpl;
      }
    }
  }

  return { cssVars, slotWinners, cardTemplates };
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