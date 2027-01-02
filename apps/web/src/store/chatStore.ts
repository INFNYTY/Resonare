import type { ThemeMode } from "../client/leafClient";
import type { Locale } from "../i18n";
import { BUILTIN_STYLE_PACKS, OFFICIAL_PACK_ID, RETIRED_BUILTIN_PACK_IDS } from "../stylepacks/builtins";
import { applyResolvedVars, resolveStylePacks, type ResolvedStyleState } from "../stylepacks/resolver";
import type { InstalledStylePack, SingularSlotName, StylePackManifest } from "../stylepacks/types";

export interface ServerPolicy {
  v: number;
  dm_e2ee: boolean;
  bot_decl: boolean;
  pub_create: boolean;
  priv_create?: boolean;
  ret_sec: number;
  media_ret_sec?: number;
  max_leaves?: number;
  max_ch_root?: number;
  max_pers_leaf?: number;
  max_media_bytes?: number;
  ch_rate_hr?: number;
  ts: number;
}

export interface StickerView {
  sha256: string;
  objectId?: string;
  contentType: string;
  width?: number;
  height?: number;
  alt?: string;
  favorite?: boolean;
  sizeBytes?: number;
  cached?: boolean;
}

export interface RootView {
  rootPub: string;
  label: string;
  createdMs: number;
}

export interface LeafView {
  leafPub: string;
  rootPub: string;
  agreementPub: string;
  label: string;
  displayName: string;
  revision: number;
  createdMs: number;
  registeredServers: string[];
}

export interface ServerView {
  serverId: string;
  serverPub: string;
  hostServer: string;
  wsUrl: string;
  rootPub: string;
  connected: boolean;
  policy?: ServerPolicy;
}

export interface ChannelView {
  serverId: string;
  channelId: string;
  hostServer: string;
  slug: string;
  kind: string;
  title: string;
  leafPub: string;
  ownerLeaf?: string;
  joinPolicy?: string;
  allowSameRoot?: boolean;
  hasJoinToken?: boolean;
  savedJoinToken?: string;
  lastSeq: number;
}

export function resolveChannelOwner(
  ch: ChannelView,
  membersByChannel: Record<string, MemberView[]>,
): string {
  if (ch.ownerLeaf) return ch.ownerLeaf;
  const members = membersByChannel[channelKey(ch.serverId, ch.channelId)] ?? [];
  return members.find((m) => m.role === "owner")?.leafPub ?? "";
}

export function isOwnPersonalChannel(
  ch: ChannelView,
  myLeafSet: Set<string>,
  membersByChannel: Record<string, MemberView[]>,
): boolean {
  const owner = resolveChannelOwner(ch, membersByChannel);
  return owner ? myLeafSet.has(owner) : false;
}

export interface CardView {
  cardType: string;
  version: number;
  data?: Record<string, unknown>;
  fallbackText: string;
}

export interface MessageView {
  serverId: string;
  channelId: string;
  messageId: string;
  channelSeq: number;
  serverTimeMs: number;
  senderLeaf: string;
  targetLeaf?: string;
  kind: string;
  text: string;
  retracted?: boolean;
  encrypted?: boolean;
  replyTo?: string;
  mentions?: string[];
  attachmentIds?: string[];
  sticker?: StickerView;
  card?: CardView;
}

export interface MemberView {
  leafPub: string;
  role: string;
  displayName?: string;
}

export interface ContactView {
  leafPub: string;
  serverPub: string;
  displayName: string;
  note: string;
}

export interface DMView {
  serverId: string;
  channelId: string;
  peerLeaf: string;
  peerName?: string;
  peerAgreePub?: string;
  state: string;
  hasKey: boolean;
}

export interface PendingDMRequest {
  serverId?: string;
  channelId: string;
  initiatorLeaf: string;
  initiatorName?: string;
  targetLeaf: string;
  expiresAtMs: number;
}

export type ModalName =
  | null
  | "channel"
  | "broadcast"
  | "cards"
  | "station"
  | "server"
  | "identity"
  | "contacts"
  | "styles"
  | "backup";

export interface LocalUserView {
  username: string;
  role: string;
  allowedRoots: string[];
  createdMs?: number;
}

export interface AppNotice {
  id: number;
  kind: "info" | "warn" | "error";
  message: string;
  detail?: string;
  onRetry?: () => void;
}

export interface BackupSummary {
  roots: number;
  leaves: number;
  servers: number;
  channels: number;
  messages: number;
  contacts: number;
  stylePacks: number;
}

export interface PairedPeerView {
  peerId: string;
  peerPub: string;
  addr: string;
  label: string;
  autoSync: boolean;
  lastSyncMs: number;
  createdMs: number;
}

export interface LANPairingSession {
  code: string;
  instanceId: string;
  nonce: string;
  expiresAtMs: number;
}

export interface PendingAttachment {
  objectId: string;
  previewUrl: string;
  contentType: string;
  channelId: string;
  fileKey?: string;
}

export type AppTab = "chats" | "moments" | "contacts" | "me";

export type ThemePreference = "system" | "light" | "dark";

export interface ShellSettings {
  shell: boolean;
  mode: "embedded" | "remote";
  portable: boolean;
  dataDir: string;
  remoteUrl: string;
  openAtLogin: boolean;
  closeToTray: boolean;
  supportsTray: boolean;
  supportsAutostart: boolean;
  customTitleBar?: boolean;
}

export interface StationRuntimeConfig {
  dataDir: string;
  embedded: boolean;
  allowedOrigins: string[];
  trustProxy: boolean;
  allowedMediaHosts: string[];
  lanDiscovery: boolean;
}

export interface ChatSnapshot {
  initialized: boolean;
  loading: boolean;
  wsOpen: boolean;
  stationBaseUrl: string;
  stationOffline: boolean;
  stationError: string | null;
  showStationConnect: boolean;
  shellSettings: ShellSettings | null;
  stationConfig: StationRuntimeConfig | null;
  authEnabled: boolean;
  authenticated: boolean;
  authToken: string;
  coreEmbedded: boolean;
  currentUser: LocalUserView | null;
  localUsers: LocalUserView[];
  theme: ThemeMode;
  themePreference: ThemePreference;
  locale: Locale;
  roots: RootView[];
  leaves: LeafView[];
  servers: ServerView[];
  channels: ChannelView[];
  messagesByChannel: Record<string, MessageView[]>;
  membersByChannel: Record<string, MemberView[]>;
  peerNames: Record<string, string>;
  unreadByChannel: Record<string, number>;
  unreadMentionsByChannel: Record<string, "whisper" | "mention">;
  unreadBroadcasts: number;
  dms: DMView[];
  contacts: ContactView[];
  mutedLeaves: string[];
  lanPeers: PairedPeerView[];
  lanPairing: LANPairingSession | null;
  pendingDMRequests: PendingDMRequest[];
  pendingAttachments: PendingAttachment[];
  stickers: StickerView[];
  stylePacks: InstalledStylePack[];
  styleSlotPrefs: Record<string, string>;
  resolvedStyle: ResolvedStyleState;
  activeServerId: string;
  activeChannelId: string;
  activeLeafPub: string;
  activeTab: AppTab;
  mobileInDetail: boolean;
  inspectorOpen: boolean;
  activeModal: ModalName;
  modalIntent: string;
  replyTo: MessageView | null;
  directedTargetLeaf: string;
  allowPlaintextDM: boolean;
  presenceMode: string;
  bannedNotice: boolean;
  notices: AppNotice[];
  error: string | null;
}

type Listener = () => void;

export function channelKey(serverId: string, channelId: string): string {
  return `${serverId}:${channelId}`;
}

function isNarrowViewport(): boolean {
  return typeof window !== "undefined" && window.matchMedia("(max-width: 959px)").matches;
}

function bytesToHex(raw: unknown): string {
  if (typeof raw === "string") {
    const trimmed = raw.trim();
    if (/^[0-9a-f]+$/i.test(trimmed)) return trimmed.toLowerCase();
    try {
      const bin = atob(trimmed);
      let hex = "";
      for (let i = 0; i < bin.length; i++) {
        hex += bin.charCodeAt(i).toString(16).padStart(2, "0");
      }
      return hex;
    } catch {
      return trimmed;
    }
  }
  if (Array.isArray(raw)) {
    return raw.map((n) => Number(n).toString(16).padStart(2, "0")).join("");
  }
  return "";
}

function bytesToBase64(bytes: Uint8Array): string {
  const chunk = 0x8000;
  let bin = "";
  for (let i = 0; i < bytes.length; i += chunk) {
    bin += String.fromCharCode(...bytes.subarray(i, i + chunk));
  }
  return btoa(bin);
}

function triggerBlobDownload(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.click();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

function mergeStylePacks(
  persisted: Array<{ packId: string; enabled: boolean; priority: number; manifestJson: string }>,
): InstalledStylePack[] {
  const builtinIds = new Set(BUILTIN_STYLE_PACKS.map((b) => b.packId));
  const byId = new Map<string, InstalledStylePack>();
  for (const bp of BUILTIN_STYLE_PACKS) {
    byId.set(bp.packId, { ...bp, manifest: bp.manifest });
  }
  for (const row of persisted) {
    if (RETIRED_BUILTIN_PACK_IDS.has(row.packId)) {
      continue;
    }
    try {
      const manifest = JSON.parse(row.manifestJson) as StylePackManifest;
      const existing = byId.get(row.packId);
      if (builtinIds.has(row.packId) && existing) {
        byId.set(row.packId, {
          ...existing,
          enabled: row.packId === OFFICIAL_PACK_ID ? true : row.enabled,
          priority: row.priority,
          builtin: true,
        });
        continue;
      }
      byId.set(row.packId, {
        packId: row.packId,
        enabled: row.enabled,
        priority: row.priority,
        builtin: false,
        manifest,
      });
    } catch {
      continue;
    }
  }
  return Array.from(byId.values()).sort((a, b) => b.priority - a.priority || a.packId.localeCompare(b.packId));
}

const LEAF_TOKEN_KEY = "resonare_leaf_token";
const LEAF_THEME_KEY = "resonare_theme";
const LEAF_LOCALE_KEY = "resonare_locale";
const STATION_URL_KEY = "resonare_station_url";

function getStoredStationURL(): string {
  try {
    return localStorage.getItem(STATION_URL_KEY) ?? "";
  } catch {
    return "";
  }
}

function setStoredStationURL(value: string) {
  try {
    if (value) {
      localStorage.setItem(STATION_URL_KEY, value);
    } else {
      localStorage.removeItem(STATION_URL_KEY);
    }
  } catch {
    void 0;
  }
}

export function normalizeStationInput(raw: string): string {
  const trimmed = raw.trim().replace(/\/+$/, "");
  if (!trimmed) return "";
  const candidate = trimmed.includes("://") ? trimmed : `http://${trimmed}`;
  const parsed = new URL(candidate);
  if (parsed.protocol !== "http:" && parsed.protocol !== "https:") {
    throw new Error("Unsupported scheme: use http:// or https://");
  }
  if (!parsed.host) {
    throw new Error("Invalid station server address");
  }
  return `${parsed.protocol}//${parsed.host}`;
}

function resolveStationAPIURL(path: string, baseURL: string): string {
  if (!baseURL || path.startsWith("http://") || path.startsWith("https://")) {
    return path;
  }
  return `${baseURL}${path.startsWith("/") ? "" : "/"}${path}`;
}

function resolveStationWSURL(baseURL: string, token: string): string {
  const q = token ? `?token=${encodeURIComponent(token)}` : "";
  if (baseURL) {
    const u = new URL(baseURL);
    const proto = u.protocol === "https:" ? "wss:" : "ws:";
    return `${proto}//${u.host}/api/ws${q}`;
  }
  const proto = window.location.protocol === "https:" ? "wss:" : "ws:";
  return `${proto}//${window.location.host}/api/ws${q}`;
}

async function probeStationHealth(baseURL: string): Promise<void> {
  const res = await fetch(resolveStationAPIURL("/api/health", baseURL), {
    cache: "no-store",
  });
  if (!res.ok) {
    throw new Error(`HTTP ${res.status}`);
  }
  const data = (await res.json()) as { ok?: boolean; runtime?: string };
  if (!data.ok || data.runtime !== "resonare-leaf") {
    throw new Error("Target is not a Resonare Station Server");
  }
}

function getStoredLeafToken(): string {
  try {
    return sessionStorage.getItem(LEAF_TOKEN_KEY) ?? "";
  } catch {
    return "";
  }
}

function getStoredThemePreference(): ThemePreference {
  try {
    const val = localStorage.getItem(LEAF_THEME_KEY);
    if (val === "light" || val === "dark" || val === "system") return val;
    return "system";
  } catch {
    return "system";
  }
}

function resolveThemeMode(pref: ThemePreference): ThemeMode {
  if (pref === "light" || pref === "dark") return pref;
  try {
    return window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
  } catch {
    return "light";
  }
}

function getStoredLocale(): Locale {
  try {
    return localStorage.getItem(LEAF_LOCALE_KEY) === "en" ? "en" : "zh-CN";
  } catch {
    return "zh-CN";
  }
}

let onUnauthorizedHandler: (() => void) | null = null;
let activeStationBaseURL = getStoredStationURL();

async function apiJSON<T>(url: string, init?: RequestInit): Promise<T> {
  const token = getStoredLeafToken();
  const fullURL = resolveStationAPIURL(url, activeStationBaseURL);
  const res = await fetch(fullURL, {
    ...init,
    headers: {
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...(init?.body ? { "Content-Type": "application/json" } : {}),
      ...(init?.headers ?? {}),
    },
  });
  const text = await res.text();
  let data: (T & { error?: string }) | null = null;
  if (text) {
    try {
      data = JSON.parse(text) as T & { error?: string };
    } catch {
      data = null;
    }
  }
  if (
    res.status === 401 &&
    url !== "/api/auth/login" &&
    url !== "/api/auth/status" &&
    url !== "/api/auth/password"
  ) {
    onUnauthorizedHandler?.();
  }
  if (!res.ok) {
    throw new Error(data?.error || `HTTP ${res.status}`);
  }
  return (data ?? ({} as T)) as T;
}

const MAX_VISIBLE_NOTICES = 3;
const NOTICE_AUTO_MS = 3500;
const STATE_SYNC_DEBOUNCE_MS = 300;

function classifyClientError(err: unknown, locale: Locale): { message: string; detail?: string } {
  const raw = err instanceof Error ? err.message : String(err);
  const lower = raw.toLowerCase();
  const isZh = locale === "zh-CN";
  if (lower.includes("failed to fetch") || lower.includes("networkerror") || lower.includes("load failed")) {
    return {
      message: isZh ? "无法连接到电台服务器，请确认服务正在运行或检查网络地址。" : "Cannot reach the Station Server. Check that it is running and reachable.",
      detail: raw,
    };
  }
  if (lower.includes("unauthorized") || lower.includes("http 401")) {
    return {
      message: isZh ? "未授权或会话已过期，请重新登录电台服务器。" : "Unauthorized or session expired. Please sign in to the Station Server again.",
      detail: raw,
    };
  }
  if (lower.includes("forbidden") || lower.includes("http 403")) {
    return {
      message: isZh ? "当前账号或呼号没有执行此操作的权限。" : "This account or callsign does not have permission for this action.",
      detail: raw,
    };
  }
  if (lower.includes("not found") || lower.includes("http 404")) {
    return {
      message: isZh ? "未找到目标频道、对象或记录。" : "Target channel, object, or record was not found.",
      detail: raw,
    };
  }
  if (lower.includes("conflict") || lower.includes("already") || lower.includes("http 409")) {
    return {
      message: isZh ? "操作冲突或对象已存在。" : "Action conflicts with existing state.",
      detail: raw,
    };
  }
  if (lower.includes("rate") || lower.includes("http 429")) {
    return {
      message: isZh ? "请求过于频繁，请稍后再试。" : "Too many requests. Please try again shortly.",
      detail: raw,
    };
  }
  return { message: raw };
}

class ChatStore {
  private listeners = new Set<Listener>();
  private started = false;
  private ws: WebSocket | null = null;
  private reconnectTimer: number | null = null;
  private stateSyncTimer: number | null = null;
  private reconnectDelay = 800;
  private hasConnectedWS = false;
  private wsFailures = 0;
  private noticeTimers = new Map<number, number>();
  private nextNoticeId = 1;
  private refreshEpoch = 0;
  private channelScrollMap = new Map<string, number>();

  private state: ChatSnapshot;

  constructor() {
    onUnauthorizedHandler = () => {
      if (this.state.authEnabled && this.state.authenticated) {
        void this.logout();
      }
    };
    const themePreference = getStoredThemePreference();
    const theme = resolveThemeMode(themePreference);
    const locale = getStoredLocale();
    document.documentElement.dataset.theme = theme;
    document.documentElement.lang = locale;
    try {
      const mq = window.matchMedia("(prefers-color-scheme: dark)");
      mq.addEventListener("change", () => {
        if (this.state.themePreference !== "system") return;
        const nextMode = resolveThemeMode("system");
        document.documentElement.dataset.theme = nextMode;
        const resolved = this.applyStyles(this.state.stylePacks, this.state.styleSlotPrefs, nextMode);
        this.emit({ theme: nextMode, resolvedStyle: resolved });
      });
    } catch {
      void 0;
    }
    const initialResolved = resolveStylePacks(BUILTIN_STYLE_PACKS, {}, theme);
    this.state = {
      initialized: false,
      loading: false,
      wsOpen: false,
      stationBaseUrl: activeStationBaseURL,
      stationOffline: false,
      stationError: null,
      showStationConnect: false,
      shellSettings: null,
      stationConfig: null,
      authEnabled: false,
      authenticated: true,
      authToken: getStoredLeafToken(),
      coreEmbedded: false,
      currentUser: null,
      localUsers: [],
      theme,
      themePreference,
      locale,
      roots: [],
      leaves: [],
      servers: [],
      channels: [],
      messagesByChannel: {},
      membersByChannel: {},
      peerNames: {},
      unreadByChannel: {},
      unreadMentionsByChannel: {},
      unreadBroadcasts: 0,
      dms: [],
      contacts: [],
      mutedLeaves: [],
      lanPeers: [],
      lanPairing: null,
      pendingDMRequests: [],
      pendingAttachments: [],
      stickers: [],
      stylePacks: BUILTIN_STYLE_PACKS,
      styleSlotPrefs: {},
      resolvedStyle: initialResolved,
      activeServerId: "",
      activeChannelId: "",
      activeLeafPub: "",
      activeTab: "chats",
      mobileInDetail: false,
      inspectorOpen: false,
      activeModal: null,
      modalIntent: "",
      replyTo: null,
      directedTargetLeaf: "",
      allowPlaintextDM: false,
      presenceMode: "online",
      bannedNotice: false,
      notices: [],
      error: null,
    };
  }

  saveChannelScroll = (key: string, scrollTop: number) => {
    this.channelScrollMap.set(key, scrollTop);
  };

  getChannelScroll = (key: string): number | undefined => {
    return this.channelScrollMap.get(key);
  };

  subscribe = (listener: Listener): (() => void) => {
    this.listeners.add(listener);
    if (!this.started) {
      this.started = true;
      void this.bootstrap();
    }
    return () => {
      this.listeners.delete(listener);
    };
  };

  getSnapshot = (): ChatSnapshot => this.state;

  private syncDocumentTitle() {
    if (typeof document === "undefined") return;
    const chatUnread = Object.values(this.state.unreadByChannel).reduce((s, n) => s + n, 0);
    const total = chatUnread + this.state.unreadBroadcasts + this.state.pendingDMRequests.length;
    document.title = total > 0 ? `(${total > 99 ? "99+" : total}) Resonare` : "Resonare";
  }

  private emit(patch: Partial<ChatSnapshot>) {
    this.state = { ...this.state, ...patch };
    if (
      "unreadByChannel" in patch ||
      "unreadBroadcasts" in patch ||
      "pendingDMRequests" in patch
    ) {
      this.syncDocumentTitle();
    }
    for (const fn of this.listeners) {
      fn();
    }
  }

  private applyStyles(packs: InstalledStylePack[], slotPrefs: Record<string, string>, theme: ThemeMode) {
    const resolved = resolveStylePacks(packs, slotPrefs, theme);
    applyResolvedVars(resolved.cssVars);
    return resolved;
  }

  dismissNotice = (id: number) => {
    const timer = this.noticeTimers.get(id);
    if (timer !== undefined) {
      window.clearTimeout(timer);
      this.noticeTimers.delete(id);
    }
    this.emit({ notices: this.state.notices.filter((n) => n.id !== id) });
  };

  pauseNoticeTimer = (id: number) => {
    const timer = this.noticeTimers.get(id);
    if (timer !== undefined) {
      window.clearTimeout(timer);
      this.noticeTimers.delete(id);
    }
  };

  resumeNoticeTimer = (id: number) => {
    const target = this.state.notices.find((n) => n.id === id);
    if (!target || target.kind === "error" || this.noticeTimers.has(id)) return;
    const timer = window.setTimeout(() => this.dismissNotice(id), NOTICE_AUTO_MS);
    this.noticeTimers.set(id, timer);
  };

  private pushNotice(kind: AppNotice["kind"], message: string, detail?: string, onRetry?: () => void) {
    const id = this.nextNoticeId++;
    const item: AppNotice = { id, kind, message, detail, onRetry };
    const trimmed = [...this.state.notices, item];
    while (trimmed.length > MAX_VISIBLE_NOTICES) {
      const removed = trimmed.shift();
      if (removed) {
        const t = this.noticeTimers.get(removed.id);
        if (t !== undefined) {
          window.clearTimeout(t);
          this.noticeTimers.delete(removed.id);
        }
      }
    }
    this.emit({
      notices: trimmed,
      error: kind === "error" ? message : this.state.error,
    });
    if (kind !== "error") {
      const timer = window.setTimeout(() => this.dismissNotice(id), NOTICE_AUTO_MS);
      this.noticeTimers.set(id, timer);
    }
  }

  showToast = (message: string) => {
    this.pushNotice("info", message);
  };

  showError = (err: unknown, onRetry?: () => void) => {
    const classified = classifyClientError(err, this.state.locale);
    this.pushNotice("error", classified.message, classified.detail, onRetry);
  };

  setThemePreference = (pref: ThemePreference) => {
    const next = resolveThemeMode(pref);
    document.documentElement.dataset.theme = next;
    try {
      localStorage.setItem(LEAF_THEME_KEY, pref);
    } catch {
      void 0;
    }
    const resolved = this.applyStyles(this.state.stylePacks, this.state.styleSlotPrefs, next);
    this.emit({ theme: next, themePreference: pref, resolvedStyle: resolved });
  };

  toggleTheme = () => {
    const next: ThemePreference = this.state.theme === "light" ? "dark" : "light";
    this.setThemePreference(next);
  };

  toggleLocale = () => {
    const next: Locale = this.state.locale === "zh-CN" ? "en" : "zh-CN";
    document.documentElement.lang = next;
    try {
      localStorage.setItem(LEAF_LOCALE_KEY, next);
    } catch {
      void 0;
    }
    this.emit({ locale: next });
  };

  setModal = (modal: ModalName, intent = "") => this.emit({ activeModal: modal, modalIntent: intent });
  setInspectorOpen = (open: boolean) => this.emit({ inspectorOpen: open });
  setActiveTab = (tab: AppTab) => {
    const patch: Partial<ChatSnapshot> = {
      activeTab: tab,
      mobileInDetail: false,
      inspectorOpen: false,
      replyTo: null,
      directedTargetLeaf: "",
    };
    if (tab === "moments" && this.state.unreadBroadcasts > 0) {
      patch.unreadBroadcasts = 0;
    }
    if (tab === "chats" && this.state.activeServerId && this.state.activeChannelId && !isNarrowViewport()) {
      const ch = this.state.channels.find((c) => c.serverId === this.state.activeServerId && c.channelId === this.state.activeChannelId);
      if (ch && ch.kind !== "personal") {
        const key = channelKey(this.state.activeServerId, this.state.activeChannelId);
        if (this.state.unreadByChannel[key]) {
          patch.unreadByChannel = { ...this.state.unreadByChannel, [key]: 0 };
        }
        if (this.state.unreadMentionsByChannel[key]) {
          const nextM = { ...this.state.unreadMentionsByChannel };
          delete nextM[key];
          patch.unreadMentionsByChannel = nextM;
        }
      }
    }
    this.emit(patch);
    if (tab === "moments") {
      const personal = this.state.channels.filter((c) => c.serverId === this.state.activeServerId && c.kind === "personal");
      void Promise.all(personal.map((ch) => this.loadChannelData(ch.serverId, ch.channelId)));
    }
  };
  exitMobileDetail = () => this.emit({ mobileInDetail: false, inspectorOpen: false });
  setActiveLeaf = (leafPub: string) => this.emit({ activeLeafPub: leafPub });
  setReplyTo = (msg: MessageView | null) => this.emit({ replyTo: msg });
  setDirectedTarget = (leafPub: string) => this.emit({ directedTargetLeaf: leafPub });
  setAllowPlaintextDM = (allow: boolean) => this.emit({ allowPlaintextDM: allow });
  dismissBannedNotice = () => this.emit({ bannedNotice: false });

  setShowStationConnect = (open: boolean) => this.emit({ showStationConnect: open });

  private async fetchShellSettings(): Promise<ShellSettings | null> {
    try {
      const res = await fetch("/_shell/settings", { cache: "no-store" });
      if (!res.ok) return null;
      const data = (await res.json()) as ShellSettings;
      if (data && data.shell) return data;
      return null;
    } catch {
      return null;
    }
  }

  connectStation = async (rawUrl: string) => {
    const shell = this.state.shellSettings;
    if (shell?.shell && shell.mode === "remote") {
      const res = await fetch("/_remote/connect", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ remoteUrl: rawUrl.trim() }),
      });
      const data = (await res.json().catch(() => ({}))) as { ok?: boolean; remoteUrl?: string; error?: string };
      if (!res.ok || !data.ok) {
        throw new Error(data.error || `HTTP ${res.status}`);
      }
      activeStationBaseURL = "";
      setStoredStationURL("");
      if (this.ws) {
        this.ws.close();
        this.ws = null;
      }
      this.hasConnectedWS = false;
      this.wsFailures = 0;
      this.emit({
        stationBaseUrl: "",
        stationOffline: false,
        stationError: null,
        showStationConnect: false,
      });
      await this.bootstrap();
      return;
    }

    const normalized = normalizeStationInput(rawUrl);
    await probeStationHealth(normalized);
    activeStationBaseURL = normalized;
    setStoredStationURL(normalized);
    if (this.ws) {
      this.ws.close();
      this.ws = null;
    }
    this.hasConnectedWS = false;
    this.wsFailures = 0;
    this.emit({
      stationBaseUrl: normalized,
      stationOffline: false,
      stationError: null,
      showStationConnect: false,
    });
    await this.bootstrap();
  };

  updateShellSettings = async (patch: { openAtLogin?: boolean; closeToTray?: boolean }) => {
    const res = await fetch("/_shell/settings", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(patch),
    });
    const data = (await res.json().catch(() => ({}))) as ShellSettings & { error?: string };
    if (!res.ok) {
      throw new Error(data.error || `HTTP ${res.status}`);
    }
    this.emit({ shellSettings: data });
    return data;
  };

  refreshStationConfig = async () => {
    try {
      const cfg = await apiJSON<StationRuntimeConfig>("/api/station/config");
      this.emit({ stationConfig: cfg });
    } catch {
      this.emit({ stationConfig: null });
    }
  };

  updateStationConfig = async (patch: {
    allowedOrigins: string[];
    trustProxy: boolean;
    allowedMediaHosts: string[];
  }) => {
    const cfg = await apiJSON<StationRuntimeConfig>("/api/station/config", {
      method: "PUT",
      body: JSON.stringify(patch),
    });
    this.emit({ stationConfig: cfg });
    return cfg;
  };

  bootstrap = async () => {
    this.emit({ loading: true });
    try {
      const shell = await this.fetchShellSettings();
      if (shell?.shell && shell.mode === "remote") {
        activeStationBaseURL = "";
        setStoredStationURL("");
      }
      this.emit({ shellSettings: shell, stationBaseUrl: activeStationBaseURL });

      try {
        await probeStationHealth(activeStationBaseURL);
      } catch (healthErr) {
        const msg = healthErr instanceof Error ? healthErr.message : String(healthErr);
        this.emit({
          stationOffline: true,
          stationError: msg,
          wsOpen: false,
        });
        return;
      }

      this.emit({ stationOffline: false, stationError: null });
      const auth = await apiJSON<{
        enabled: boolean;
        authenticated: boolean;
        embedded?: boolean;
        user?: LocalUserView | null;
      }>("/api/auth/status");
      this.emit({
        authEnabled: auth.enabled,
        authenticated: auth.authenticated,
        coreEmbedded: Boolean(auth.embedded),
        currentUser: auth.user ?? null,
      });
      if (auth.enabled && !auth.authenticated) {
        return;
      }
      await this.refreshAll();
      await this.refreshStationConfig();
      if (auth.enabled && auth.user?.role === "admin") {
        await this.refreshLocalUsers();
      }
    } catch (err) {
      this.showError(err);
    } finally {
      this.emit({ initialized: true, loading: false });
      if (this.state.authenticated && !this.state.stationOffline) {
        this.connectWS();
      }
    }
  };

  login = async (username: string, password: string) => {
    const sess = await apiJSON<{ token: string; user: LocalUserView }>("/api/auth/login", {
      method: "POST",
      body: JSON.stringify({ username, password }),
    });
    sessionStorage.setItem(LEAF_TOKEN_KEY, sess.token);
    this.emit({ authToken: sess.token, authenticated: true, currentUser: sess.user ?? null });
    await this.refreshAll();
    if (sess.user?.role === "admin") {
      await this.refreshLocalUsers();
    }
    this.connectWS();
  };

  setupStationAuth = async (username: string, password: string) => {
    const sess = await apiJSON<{ token: string; user: LocalUserView }>("/api/auth/setup", {
      method: "POST",
      body: JSON.stringify({ username, password }),
    });
    sessionStorage.setItem(LEAF_TOKEN_KEY, sess.token);
    this.emit({
      authEnabled: true,
      authenticated: true,
      authToken: sess.token,
      currentUser: sess.user ?? null,
    });
    await this.refreshAll();
    await this.refreshLocalUsers();
    this.connectWS();
  };

  refreshLocalUsers = async () => {
    if (!this.state.authEnabled || this.state.currentUser?.role !== "admin") return;
    const users = await apiJSON<LocalUserView[]>("/api/auth/users").catch(() => this.state.localUsers);
    this.emit({ localUsers: users ?? [] });
  };

  createLocalUser = async (username: string, password: string, role: string, allowedRoots: string[]) => {
    await apiJSON("/api/auth/users", {
      method: "POST",
      body: JSON.stringify({ username, password, role, allowedRoots }),
    });
    await this.refreshLocalUsers();
  };

  updateLocalUser = async (username: string, role: string, allowedRoots: string[]) => {
    await apiJSON(`/api/auth/users/${encodeURIComponent(username)}`, {
      method: "PUT",
      body: JSON.stringify({ role, allowedRoots }),
    });
    await this.refreshLocalUsers();
  };

  deleteLocalUser = async (username: string) => {
    await apiJSON(`/api/auth/users/${encodeURIComponent(username)}`, {
      method: "DELETE",
    });
    await this.refreshLocalUsers();
  };

  changeLocalPassword = async (oldPassword: string, newPassword: string) => {
    const sess = await apiJSON<{ token: string; user: LocalUserView }>("/api/auth/password", {
      method: "POST",
      body: JSON.stringify({ oldPassword, newPassword }),
    });
    sessionStorage.setItem(LEAF_TOKEN_KEY, sess.token);
    this.emit({ authToken: sess.token, currentUser: sess.user ?? this.state.currentUser });
    this.connectWS();
  };

  logout = async () => {
    await apiJSON("/api/auth/logout", { method: "POST" }).catch(() => undefined);
    try {
      sessionStorage.removeItem(LEAF_TOKEN_KEY);
    } catch {
      void 0;
    }
    if (this.reconnectTimer !== null) {
      window.clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }
    if (this.ws) {
      this.ws.close();
      this.ws = null;
    }
    this.clearPendingAttachments();
    this.channelScrollMap.clear();
    const resolvedStyle = this.applyStyles(BUILTIN_STYLE_PACKS, {}, this.state.theme);
    if (this.stateSyncTimer !== null) {
      window.clearTimeout(this.stateSyncTimer);
      this.stateSyncTimer = null;
    }
    for (const timer of this.noticeTimers.values()) {
      window.clearTimeout(timer);
    }
    this.noticeTimers.clear();
    this.emit({
      authToken: "",
      authenticated: false,
      currentUser: null,
      localUsers: [],
      wsOpen: false,
      roots: [],
      leaves: [],
      servers: [],
      channels: [],
      messagesByChannel: {},
      membersByChannel: {},
      peerNames: {},
      unreadByChannel: {},
      unreadMentionsByChannel: {},
      unreadBroadcasts: 0,
      dms: [],
      contacts: [],
      mutedLeaves: [],
      lanPeers: [],
      lanPairing: null,
      pendingDMRequests: [],
      pendingAttachments: [],
      stickers: [],
      stylePacks: BUILTIN_STYLE_PACKS,
      styleSlotPrefs: {},
      resolvedStyle,
      activeServerId: "",
      activeChannelId: "",
      activeLeafPub: "",
      activeTab: "chats",
      mobileInDetail: false,
      inspectorOpen: false,
      activeModal: null,
      modalIntent: "",
      replyTo: null,
      directedTargetLeaf: "",
      allowPlaintextDM: false,
      bannedNotice: false,
      notices: [],
    });
  };

  startLANPairing = async () => {
    const sess = await apiJSON<LANPairingSession>("/api/lan/pair/start", { method: "POST" });
    this.emit({ lanPairing: sess });
    return sess;
  };

  completeLANPairing = async (peerAddr: string, code: string, nonce: string, responderId: string) => {
    const peer = await apiJSON<PairedPeerView>("/api/lan/pair/complete", {
      method: "POST",
      body: JSON.stringify({ peerAddr, code, nonce, responderId, selfAddr: window.location.origin }),
    });
    await this.refreshAll();
    return peer;
  };

  syncLANPeer = async (peerId: string) => {
    const res = await apiJSON<{ matchedRoots: number; messages: number }>("/api/lan/sync", {
      method: "POST",
      body: JSON.stringify({ peerId }),
    });
    await this.refreshAll();
    return res;
  };

  refreshAll = async () => {
    const epoch = ++this.refreshEpoch;
    const prev = this.state;
    const [roots, leaves, servers, channels, contacts, dms, mutes, lanPeers, stickers, rawPacks, slotPrefs] = await Promise.all([
      apiJSON<RootView[]>("/api/roots").catch(() => prev.roots),
      apiJSON<LeafView[]>("/api/leaves").catch(() => prev.leaves),
      apiJSON<ServerView[]>("/api/servers").catch(() => prev.servers),
      apiJSON<ChannelView[]>("/api/channels").catch(() => prev.channels),
      apiJSON<ContactView[]>("/api/contacts").catch(() => prev.contacts),
      apiJSON<DMView[]>("/api/dm").catch(() => prev.dms),
      apiJSON<string[]>("/api/mutes").catch(() => prev.mutedLeaves),
      apiJSON<PairedPeerView[]>("/api/lan/peers").catch(() => prev.lanPeers),
      apiJSON<StickerView[]>("/api/stickers").catch(() => prev.stickers),
      apiJSON<Array<{ packId: string; enabled: boolean; priority: number; manifestJson: string }>>("/api/style-packs").catch(() => null),
      apiJSON<Record<string, string>>("/api/style-slots").catch(() => prev.styleSlotPrefs),
    ]);
    if (epoch !== this.refreshEpoch) return;

    const stylePacks = rawPacks !== null ? mergeStylePacks(rawPacks) : prev.stylePacks;
    const nextSlotPrefs = slotPrefs ?? prev.styleSlotPrefs;
    const resolvedStyle = this.applyStyles(stylePacks, nextSlotPrefs, this.state.theme);

    const activeServerId = this.state.activeServerId && servers.some((s) => s.serverId === this.state.activeServerId)
      ? this.state.activeServerId
      : servers[0]?.serverId ?? "";
    const activeSrv = servers.find((s) => s.serverId === activeServerId);
    const matchingLeaves = activeSrv ? leaves.filter((l) => l.rootPub === activeSrv.rootPub) : leaves;
    const activeLeafPub = this.state.activeLeafPub && matchingLeaves.some((l) => l.leafPub === this.state.activeLeafPub)
      ? this.state.activeLeafPub
      : matchingLeaves[0]?.leafPub ?? leaves[0]?.leafPub ?? "";

    const validKeys = new Set(channels.map((c) => channelKey(c.serverId, c.channelId)));
    const validChIds = new Set(channels.map((c) => c.channelId));
    const prunedMsgs: Record<string, MessageView[]> = {};
    for (const [k, v] of Object.entries(this.state.messagesByChannel)) {
      if (validKeys.has(k)) prunedMsgs[k] = v;
    }
    const prunedMems: Record<string, MemberView[]> = {};
    for (const [k, v] of Object.entries(this.state.membersByChannel)) {
      if (validKeys.has(k)) prunedMems[k] = v;
    }
    const prunedUnread: Record<string, number> = {};
    for (const [k, v] of Object.entries(this.state.unreadByChannel)) {
      if (validKeys.has(k) && v > 0) prunedUnread[k] = v;
    }
    const keptAttachments: PendingAttachment[] = [];
    for (const a of this.state.pendingAttachments) {
      if (validChIds.has(a.channelId)) {
        keptAttachments.push(a);
      } else {
        URL.revokeObjectURL(a.previewUrl);
      }
    }

    let activeChannelId = this.state.activeChannelId;
    const activeStillExists = Boolean(activeChannelId && channels.some((c) => c.serverId === activeServerId && c.channelId === activeChannelId));
    if (!activeStillExists) {
      activeChannelId = channels.find((c) => c.serverId === activeServerId && c.kind !== "personal")?.channelId
        ?? "";
    }
    const channelReset = !activeStillExists
      ? {
          inspectorOpen: false,
          mobileInDetail: false,
          replyTo: null,
          directedTargetLeaf: "",
          allowPlaintextDM: false,
        }
      : {};

    const nowMs = Date.now();
    const pendingDMRequests = this.state.pendingDMRequests.filter(
      (r) => r.expiresAtMs <= 0 || r.expiresAtMs > nowMs,
    );

    const nextPeerNames: Record<string, string> = { ...this.state.peerNames };
    for (const d of dms ?? []) {
      if (d.peerLeaf && d.peerName) {
        nextPeerNames[d.peerLeaf] = d.peerName;
      }
    }

    this.emit({
      roots: roots ?? [],
      leaves: leaves ?? [],
      servers: servers ?? [],
      channels: channels ?? [],
      messagesByChannel: prunedMsgs,
      membersByChannel: prunedMems,
      peerNames: nextPeerNames,
      unreadByChannel: prunedUnread,
      pendingAttachments: keptAttachments,
      pendingDMRequests,
      contacts: contacts ?? [],
      dms: dms ?? [],
      mutedLeaves: mutes ?? [],
      lanPeers: lanPeers ?? [],
      stickers: stickers ?? [],
      stylePacks,
      styleSlotPrefs: nextSlotPrefs,
      resolvedStyle,
      activeServerId,
      activeChannelId,
      activeLeafPub,
      ...channelReset,
    });

    if (activeServerId) {
      const serverChs = (channels ?? []).filter((c) => c.serverId === activeServerId);
      const priority = serverChs.find((c) => c.channelId === activeChannelId);
      if (priority) {
        await this.loadChannelData(priority.serverId, priority.channelId);
      }
      const rest = serverChs.filter((c) => c.channelId !== activeChannelId);
      const batchMsgs: Record<string, MessageView[]> = {};
      const batchMems: Record<string, MemberView[]> = {};
      await Promise.all(
        rest.map(async (c) => {
          const data = await this.fetchChannelData(c.serverId, c.channelId);
          if (data) {
            const k = channelKey(c.serverId, c.channelId);
            batchMsgs[k] = data.msgs;
            batchMems[k] = data.members;
          }
        }),
      );
      if (epoch === this.refreshEpoch && (Object.keys(batchMsgs).length > 0 || Object.keys(batchMems).length > 0)) {
        const mergedNames: Record<string, string> = { ...this.state.peerNames };
        for (const list of Object.values(batchMems)) {
          for (const m of list) {
            if (m.leafPub && m.displayName) mergedNames[m.leafPub] = m.displayName;
          }
        }
        this.emit({
          messagesByChannel: { ...this.state.messagesByChannel, ...batchMsgs },
          membersByChannel: { ...this.state.membersByChannel, ...batchMems },
          peerNames: mergedNames,
        });
      }
    }
  };

  connectWS = () => {
    if (!this.state.authenticated || this.state.stationOffline) return;
    if (this.ws && (this.ws.readyState === WebSocket.OPEN || this.ws.readyState === WebSocket.CONNECTING)) {
      return;
    }
    const tok = getStoredLeafToken();
    const ws = new WebSocket(resolveStationWSURL(activeStationBaseURL, tok));
    this.ws = ws;

    ws.onopen = () => {
      if (this.ws !== ws) return;
      const isReconnect = this.hasConnectedWS;
      this.hasConnectedWS = true;
      this.wsFailures = 0;
      this.reconnectDelay = 800;
      this.emit({ wsOpen: true });
      if (isReconnect) {
        void this.refreshAll();
      }
    };

    ws.onmessage = (event) => {
      try {
        const ev = JSON.parse(String(event.data)) as { type?: string; data?: Record<string, unknown> };
        this.handleWSEvent(ev.type ?? "", ev.data ?? {});
      } catch {
        return;
      }
    };

    ws.onclose = () => {
      if (this.ws !== ws) return;
      this.ws = null;
      this.wsFailures += 1;
      this.emit({ wsOpen: false });
      if (this.wsFailures >= 2 && this.state.authEnabled) {
        void apiJSON<{ enabled: boolean; authenticated: boolean }>("/api/auth/status")
          .then((auth) => {
            if (auth.enabled && !auth.authenticated) {
              void this.logout();
            } else {
              this.scheduleReconnect();
            }
          })
          .catch(() => {
            this.scheduleReconnect();
          });
        return;
      }
      this.scheduleReconnect();
    };

    ws.onerror = () => {
      ws.close();
    };
  };

  private scheduleReconnect() {
    if (!this.state.authenticated) return;
    if (this.reconnectTimer !== null) return;
    const delay = this.reconnectDelay;
    this.reconnectDelay = Math.min(this.reconnectDelay * 1.8, 15000);
    this.reconnectTimer = window.setTimeout(() => {
      this.reconnectTimer = null;
      this.connectWS();
    }, delay);
  }

  private handleWSEvent(type: string, data: Record<string, unknown>) {
    if (type === "server.connected" || type === "server.disconnected") {
      void this.refreshServers();
      return;
    }
    if (type === "channel.delta") {
      const msg = data as unknown as MessageView;
      if (!msg.serverId || !msg.channelId || msg.kind === "retract_notice") return;
      this.appendMessage(msg);
      return;
    }
    if (type === "channel.synced") {
      const sid = String(data.serverId ?? "");
      const cid = String(data.channelId ?? "");
      if (sid && cid) void this.loadChannelData(sid, cid);
      return;
    }
    if (type === "channel.member_removed") {
      const sid = String(data.serverId ?? "");
      const cid = String(data.channelId ?? "");
      if (sid && cid) void this.loadChannelData(sid, cid);
      return;
    }
    if (type === "channel.updated" || type === "channel.invited") {
      void this.refreshAll();
      return;
    }
    if (type === "channel.deleted") {
      const sid = String(data.serverId ?? "");
      const cid = String(data.channelId ?? "");
      if (sid && cid) {
        const key = channelKey(sid, cid);
        const nextMsgs = { ...this.state.messagesByChannel };
        const nextMembers = { ...this.state.membersByChannel };
        const nextUnread = { ...this.state.unreadByChannel };
        const nextMentions = { ...this.state.unreadMentionsByChannel };
        delete nextMsgs[key];
        delete nextMembers[key];
        delete nextUnread[key];
        delete nextMentions[key];
        this.emit({
          channels: this.state.channels.filter((c) => !(c.serverId === sid && c.channelId === cid)),
          messagesByChannel: nextMsgs,
          membersByChannel: nextMembers,
          unreadByChannel: nextUnread,
          unreadMentionsByChannel: nextMentions,
          activeChannelId: this.state.activeChannelId === cid ? "" : this.state.activeChannelId,
          inspectorOpen: this.state.activeChannelId === cid ? false : this.state.inspectorOpen,
        });
      }
      return;
    }
    if (type === "message.retracted") {
      const sid = String(data.serverId ?? "");
      const cid = String(data.channelId ?? "");
      const targetId = String(data.targetMessageId ?? "");
      const next: Record<string, MessageView[]> = { ...this.state.messagesByChannel };
      for (const [key, list] of Object.entries(next)) {
        if ((sid && key === channelKey(sid, cid)) || (!sid && key.endsWith(`:${cid}`))) {
          next[key] = list.map((m) =>
            m.messageId === targetId
              ? { ...m, retracted: true, text: "", attachmentIds: undefined, sticker: undefined, card: undefined }
              : m,
          );
        }
      }
      const nextReply = this.state.replyTo?.messageId === targetId ? null : this.state.replyTo;
      this.emit({ messagesByChannel: next, replyTo: nextReply });
      return;
    }
    if (type === "dm.request") {
      const initName = typeof data.initiatorName === "string" ? data.initiatorName.trim() : "";
      const req: PendingDMRequest = {
        channelId: bytesToHex(data.channelId ?? data.ChannelID),
        initiatorLeaf: bytesToHex(data.initiatorLeaf ?? data.InitiatorLeaf),
        initiatorName: initName || undefined,
        targetLeaf: bytesToHex(data.targetLeaf ?? data.TargetLeaf),
        expiresAtMs: Number(data.expiresAtMs ?? data.ExpiresAtMs ?? 0),
        serverId: String(data.serverId ?? "") || this.state.activeServerId,
      };
      const dup = this.state.pendingDMRequests.some(
        (r) => r.channelId === req.channelId && (r.serverId ?? "") === (req.serverId ?? ""),
      );
      if (req.channelId && !dup) {
        const nextPeerNames = initName && req.initiatorLeaf
          ? { ...this.state.peerNames, [req.initiatorLeaf]: initName }
          : this.state.peerNames;
        this.emit({
          pendingDMRequests: [...this.state.pendingDMRequests, req],
          peerNames: nextPeerNames,
        });
      }
      return;
    }
    if (type === "dm.state") {
      void this.refreshAll();
      return;
    }
    if (type === "station.state_changed") {
      if (this.stateSyncTimer !== null) {
        window.clearTimeout(this.stateSyncTimer);
      }
      this.stateSyncTimer = window.setTimeout(() => {
        this.stateSyncTimer = null;
        void this.refreshAll();
      }, STATE_SYNC_DEBOUNCE_MS);
      return;
    }
    if (type === "channel.banned") {
      this.emit({ bannedNotice: true });
      void this.refreshAll();
    }
  }

  private appendMessage(msg: MessageView) {
    if (msg.kind === "retract_notice") return;
    const key = channelKey(msg.serverId, msg.channelId);
    const cur = this.state.messagesByChannel[key] ?? [];
    if (cur.some((m) => m.messageId === msg.messageId)) return;
    const nextList = [...cur, msg].sort((a, b) => a.channelSeq - b.channelSeq);
    const ch = this.state.channels.find((c) => c.serverId === msg.serverId && c.channelId === msg.channelId);
    const isPersonal = ch?.kind === "personal";
    const isSelf = this.state.leaves.some((l) => l.leafPub === msg.senderLeaf);
    const visiblyOpen = !isNarrowViewport() || this.state.mobileInDetail;
    const isViewing =
      visiblyOpen &&
      this.state.activeTab === "chats" &&
      this.state.activeServerId === msg.serverId &&
      this.state.activeChannelId === msg.channelId;
    let nextBroadcasts = this.state.unreadBroadcasts;
    let nextUnread = this.state.unreadByChannel;
    let nextMentions = this.state.unreadMentionsByChannel;
    if (!isSelf && isPersonal && this.state.activeTab !== "moments") {
      nextBroadcasts = this.state.unreadBroadcasts + 1;
    } else if (!isSelf && !isViewing && !isPersonal) {
      nextUnread = { ...this.state.unreadByChannel, [key]: (this.state.unreadByChannel[key] ?? 0) + 1 };
      const isWhisperToMe = Boolean(msg.targetLeaf && this.state.leaves.some((l) => l.leafPub === msg.targetLeaf));
      const isMention = !isWhisperToMe && Boolean(
        msg.text && this.state.leaves.some((l) => l.displayName && msg.text.includes(`@${l.displayName}`)),
      );
      if (isWhisperToMe) {
        nextMentions = { ...this.state.unreadMentionsByChannel, [key]: "whisper" };
      } else if (isMention && this.state.unreadMentionsByChannel[key] !== "whisper") {
        nextMentions = { ...this.state.unreadMentionsByChannel, [key]: "mention" };
      }
    }
    this.emit({
      messagesByChannel: {
        ...this.state.messagesByChannel,
        [key]: nextList,
      },
      unreadByChannel: nextUnread,
      unreadMentionsByChannel: nextMentions,
      unreadBroadcasts: nextBroadcasts,
      channels: this.state.channels.map((c) =>
        c.serverId === msg.serverId && c.channelId === msg.channelId
          ? { ...c, lastSeq: Math.max(c.lastSeq, msg.channelSeq) }
          : c,
      ),
    });
  }

  refreshServers = async () => {
    const servers = await apiJSON<ServerView[]>("/api/servers").catch(() => this.state.servers);
    this.emit({ servers });
  };

  selectServer = async (serverId: string) => {
    const serverChs = this.state.channels.filter((c) => c.serverId === serverId);
    const firstCh = serverChs.find((c) => c.kind !== "personal");
    const nextChId = firstCh?.channelId ?? "";
    const srv = this.state.servers.find((s) => s.serverId === serverId);
    const srvLeaves = srv ? this.state.leaves.filter((l) => l.rootPub === srv.rootPub) : this.state.leaves;
    const nextLeaf = firstCh?.leafPub || (srvLeaves.some((l) => l.leafPub === this.state.activeLeafPub) ? this.state.activeLeafPub : srvLeaves[0]?.leafPub ?? "");
    const nextUnread =
      nextChId && !isNarrowViewport()
        ? { ...this.state.unreadByChannel, [channelKey(serverId, nextChId)]: 0 }
        : this.state.unreadByChannel;
    this.emit({
      activeServerId: serverId,
      activeChannelId: nextChId,
      activeLeafPub: nextLeaf,
      unreadByChannel: nextUnread,
      mobileInDetail: false,
      inspectorOpen: false,
      replyTo: null,
      directedTargetLeaf: "",
      allowPlaintextDM: false,
    });
    if (serverChs.length > 0) {
      const batchMsgs: Record<string, MessageView[]> = {};
      const batchMems: Record<string, MemberView[]> = {};
      await Promise.all(
        serverChs.map(async (c) => {
          const data = await this.fetchChannelData(c.serverId, c.channelId);
          if (data) {
            const k = channelKey(c.serverId, c.channelId);
            batchMsgs[k] = data.msgs;
            batchMems[k] = data.members;
          }
        }),
      );
      if (this.state.activeServerId === serverId && Object.keys(batchMsgs).length > 0) {
        const mergedNames: Record<string, string> = { ...this.state.peerNames };
        for (const list of Object.values(batchMems)) {
          for (const m of list) {
            if (m.leafPub && m.displayName) mergedNames[m.leafPub] = m.displayName;
          }
        }
        this.emit({
          messagesByChannel: { ...this.state.messagesByChannel, ...batchMsgs },
          membersByChannel: { ...this.state.membersByChannel, ...batchMems },
          peerNames: mergedNames,
        });
      }
    }
  };

  selectChannel = async (serverId: string, channelId: string) => {
    const ch = this.state.channels.find((c) => c.serverId === serverId && c.channelId === channelId);
    const key = channelKey(serverId, channelId);
    if (ch?.kind === "personal") {
      this.emit({
        activeServerId: serverId,
        activeTab: "moments",
        mobileInDetail: false,
        inspectorOpen: false,
        replyTo: null,
        directedTargetLeaf: "",
      });
      await this.loadChannelData(serverId, channelId);
      return;
    }
    const nextMentions = { ...this.state.unreadMentionsByChannel };
    delete nextMentions[key];
    this.emit({
      activeServerId: serverId,
      activeChannelId: channelId,
      activeLeafPub: ch?.leafPub || this.state.activeLeafPub,
      activeTab: "chats",
      mobileInDetail: true,
      unreadByChannel: { ...this.state.unreadByChannel, [key]: 0 },
      unreadMentionsByChannel: nextMentions,
      replyTo: null,
      directedTargetLeaf: "",
      allowPlaintextDM: false,
    });
    await this.loadChannelData(serverId, channelId);
  };

  openMoments = async () => {
    this.setActiveTab("moments");
  };

  mediaDownloadURL = (serverId: string, channelId: string, objectId: string, viewerLeaf: string) => {
    const tok = getStoredLeafToken();
    const params = new URLSearchParams({
      serverId,
      channelId,
      objectId,
      viewerLeaf,
    });
    if (tok) params.set("token", tok);
    return resolveStationAPIURL(`/api/media/download?${params.toString()}`, activeStationBaseURL);
  };

  stickerBlobURL = (sticker: StickerView, msg?: MessageView, viewerLeaf?: string) => {
    const tok = getStoredLeafToken();
    const params = new URLSearchParams({ sha256: sticker.sha256 });
    if (msg) {
      params.set("serverId", msg.serverId);
      params.set("channelId", msg.channelId);
    }
    if (sticker.objectId) params.set("objectId", sticker.objectId);
    if (viewerLeaf) params.set("viewerLeaf", viewerLeaf);
    if (tok) params.set("token", tok);
    return resolveStationAPIURL(`/api/stickers/blob?${params.toString()}`, activeStationBaseURL);
  };

  importSticker = async (file: File) => {
    const buf = await file.arrayBuffer();
    const view = await apiJSON<StickerView>("/api/stickers/import", {
      method: "POST",
      body: JSON.stringify({
        contentType: file.type || "image/png",
        dataBase64: bytesToBase64(new Uint8Array(buf)),
        alt: file.name.replace(/\.[^.]+$/, "").slice(0, 32),
      }),
    });
    const list = await apiJSON<StickerView[]>("/api/stickers").catch(() => this.state.stickers);
    this.emit({ stickers: list ?? [view, ...this.state.stickers] });
    return view;
  };

  setStickerFavorite = async (sha256: string, favorite: boolean) => {
    await apiJSON("/api/stickers/favorite", {
      method: "POST",
      body: JSON.stringify({ sha256, favorite }),
    });
    const list = await apiJSON<StickerView[]>("/api/stickers").catch(() => this.state.stickers);
    this.emit({ stickers: list ?? this.state.stickers });
  };

  sendSticker = async (sha256: string) => {
    const { activeServerId, activeChannelId, activeLeafPub, channels, directedTargetLeaf } = this.state;
    if (!activeServerId || !activeChannelId || !activeLeafPub) return;
    const ch = channels.find((c) => c.serverId === activeServerId && c.channelId === activeChannelId);
    if (ch && ch.kind === "public") {
      await this.ensurePublicMember(ch, activeLeafPub);
    }
    const sent = await apiJSON<MessageView>("/api/stickers/send", {
      method: "POST",
      body: JSON.stringify({
        serverId: activeServerId,
        channelId: activeChannelId,
        senderLeaf: activeLeafPub,
        targetLeaf: directedTargetLeaf,
        sha256,
      }),
    });
    this.appendMessage(sent);
    if (this.state.activeChannelId === activeChannelId && this.state.directedTargetLeaf === directedTargetLeaf) {
      this.emit({ directedTargetLeaf: "" });
    }
  };

  stageAttachment = async (file: File, targetChannelId?: string) => {
    const chId = targetChannelId || this.state.activeChannelId;
    const { activeServerId, activeLeafPub, channels } = this.state;
    if (!activeServerId || !chId || !activeLeafPub) return null;
    const ch = channels.find((c) => c.serverId === activeServerId && c.channelId === chId);
    const buf = await file.arrayBuffer();
    const ct = file.type || "application/octet-stream";
    const res = await apiJSON<{ objectId: string; sizeBytes: number; fileKey?: string }>("/api/media/upload", {
      method: "POST",
      body: JSON.stringify({
        serverId: activeServerId,
        channelId: chId,
        uploaderLeaf: activeLeafPub,
        contentType: ct,
        dataBase64: bytesToBase64(new Uint8Array(buf)),
        encrypt: ch?.kind === "dm",
      }),
    });
    const previewUrl = URL.createObjectURL(file);
    const item: PendingAttachment = {
      objectId: res.objectId,
      previewUrl,
      contentType: ct,
      channelId: chId,
      fileKey: res.fileKey,
    };
    this.emit({ pendingAttachments: [...this.state.pendingAttachments, item] });
    return item;
  };

  removePendingAttachment = (objectId: string) => {
    const target = this.state.pendingAttachments.find((a) => a.objectId === objectId);
    if (target) URL.revokeObjectURL(target.previewUrl);
    this.emit({
      pendingAttachments: this.state.pendingAttachments.filter((a) => a.objectId !== objectId),
    });
  };

  clearPendingAttachments = (channelId?: string) => {
    const keep: PendingAttachment[] = [];
    for (const a of this.state.pendingAttachments) {
      if (!channelId || a.channelId === channelId) {
        URL.revokeObjectURL(a.previewUrl);
      } else {
        keep.push(a);
      }
    }
    this.emit({ pendingAttachments: keep });
  };

  private ensurePublicMember = async (ch: ChannelView, leafPub: string) => {
    if (ch.kind !== "public") return;
    const key = channelKey(ch.serverId, ch.channelId);
    const members = this.state.membersByChannel[key] ?? [];
    if (members.some((m) => m.leafPub === leafPub)) return;
    await apiJSON("/api/channels/join", {
      method: "POST",
      body: JSON.stringify({
        serverId: ch.serverId,
        leafPub,
        channelId: ch.channelId,
        hostServer: ch.hostServer,
        slug: ch.slug,
        kind: ch.kind,
        title: ch.title,
      }),
    }).catch(() => undefined);
    await this.loadChannelData(ch.serverId, ch.channelId);
  };

  private fetchChannelData = async (serverId: string, channelId: string): Promise<{ msgs: MessageView[]; members: MemberView[] } | null> => {
    try {
      const [msgs, members] = await Promise.all([
        apiJSON<MessageView[]>(`/api/channels/messages?serverId=${encodeURIComponent(serverId)}&channelId=${encodeURIComponent(channelId)}`),
        apiJSON<MemberView[]>(`/api/channels/members?serverId=${encodeURIComponent(serverId)}&channelId=${encodeURIComponent(channelId)}`),
      ]);
      return {
        msgs: (msgs ?? []).filter((m) => m.kind !== "retract_notice"),
        members: members ?? [],
      };
    } catch {
      return null;
    }
  };

  loadChannelData = async (serverId: string, channelId: string) => {
    const data = await this.fetchChannelData(serverId, channelId);
    if (!data) return;
    const key = channelKey(serverId, channelId);
    const mergedNames: Record<string, string> = { ...this.state.peerNames };
    for (const m of data.members) {
      if (m.leafPub && m.displayName) mergedNames[m.leafPub] = m.displayName;
    }
    this.emit({
      messagesByChannel: { ...this.state.messagesByChannel, [key]: data.msgs },
      membersByChannel: { ...this.state.membersByChannel, [key]: data.members },
      peerNames: mergedNames,
    });
  };

  createRoot = async (label: string) => {
    const root = await apiJSON<RootView>("/api/roots", {
      method: "POST",
      body: JSON.stringify({ label }),
    });
    this.emit({ roots: [...this.state.roots, root] });
    return root;
  };

  createLeaf = async (rootPub: string, label: string, displayName: string, autoRegisterServerId?: string) => {
    const leaf = await apiJSON<LeafView>("/api/leaves", {
      method: "POST",
      body: JSON.stringify({
        rootPub,
        label,
        displayName,
        autoRegisterServerId: autoRegisterServerId || "",
      }),
    });
    const normalized: LeafView = {
      ...leaf,
      registeredServers: leaf.registeredServers ?? [],
    };
    this.emit({
      leaves: [...this.state.leaves, normalized],
      activeLeafPub: this.state.activeLeafPub || normalized.leafPub,
    });
    return normalized;
  };

  registerLeaf = async (serverId: string, leafPub: string) => {
    await apiJSON("/api/leaves/register", {
      method: "POST",
      body: JSON.stringify({ serverId, leafPub }),
    });
    this.emit({
      leaves: this.state.leaves.map((l) => {
        if (l.leafPub !== leafPub) return l;
        const regs = l.registeredServers ?? [];
        if (regs.includes(serverId)) return l;
        return { ...l, registeredServers: [...regs, serverId] };
      }),
    });
  };

  updateProfile = async (serverId: string, leafPub: string, displayName: string) => {
    await apiJSON("/api/leaves/profile", {
      method: "POST",
      body: JSON.stringify({ serverId, leafPub, displayName }),
    });
    this.emit({
      leaves: this.state.leaves.map((l) => (l.leafPub === leafPub ? { ...l, displayName, revision: l.revision + 1 } : l)),
    });
  };

  connectWithInvite = async (rootPub: string, inviteCode: string, wsUrl: string) => {
    const srv = await apiJSON<ServerView>("/api/servers/invite", {
      method: "POST",
      body: JSON.stringify({ rootPub, inviteCode, wsUrl }),
    });
    for (const l of this.state.leaves.filter((x) => x.rootPub === rootPub)) {
      await this.registerLeaf(srv.serverId, l.leafPub).catch(() => undefined);
    }
    this.emit({ activeServerId: srv.serverId, activeChannelId: "", activeTab: "chats", mobileInDetail: false, activeModal: null });
    await this.refreshAll();
    return srv;
  };

  reconnectServer = async (serverId: string) => {
    await apiJSON("/api/servers/connect", {
      method: "POST",
      body: JSON.stringify({ serverId }),
    });
    await this.refreshServers();
  };

  createChannel = async (
    serverId: string,
    leafPub: string,
    slug: string,
    kind: string,
    title: string,
    opts?: { joinPolicy?: string; allowSameRoot?: boolean; joinToken?: string },
  ) => {
    const res = await apiJSON<{
      channelId: string;
      hostServer: string;
      slug: string;
      ownerLeaf?: string;
      joinToken?: string;
      joinPolicy?: string;
      allowSameRoot?: boolean;
      hasJoinToken?: boolean;
    }>("/api/channels", {
      method: "POST",
      body: JSON.stringify({
        serverId,
        leafPub,
        slug,
        kind,
        title,
        joinPolicy: opts?.joinPolicy ?? "",
        allowSameRoot: Boolean(opts?.allowSameRoot),
        joinToken: opts?.joinToken ?? "",
      }),
    });
    await this.refreshAll();
    if (kind === "personal") {
      this.emit({ activeTab: "moments", mobileInDetail: false });
      await this.syncChannel(serverId, res.channelId).catch(() => undefined);
    } else {
      await this.selectChannel(serverId, res.channelId);
      await this.syncChannel(serverId, res.channelId).catch(() => undefined);
    }
    return res;
  };

  updateChannel = async (
    serverId: string,
    channelId: string,
    actorLeaf: string,
    opts: { title?: string; joinPolicy?: string; allowSameRoot?: boolean; rotateToken?: boolean; joinToken?: string },
  ) => {
    const res = await apiJSON<{
      channelId: string;
      title: string;
      joinPolicy: string;
      allowSameRoot: boolean;
      hasJoinToken: boolean;
      joinToken?: string;
    }>("/api/channels/update", {
      method: "POST",
      body: JSON.stringify({ serverId, channelId, actorLeaf, ...opts }),
    });
    await this.refreshAll();
    return res;
  };

  inviteToChannel = async (serverId: string, channelId: string, actorLeaf: string, targetLeaf: string) => {
    await apiJSON("/api/channels/invite", {
      method: "POST",
      body: JSON.stringify({ serverId, channelId, actorLeaf, targetLeaf }),
    });
    await this.loadChannelData(serverId, channelId);
    await this.refreshAll();
  };

  deleteChannel = async (serverId: string, channelId: string, actorLeaf: string) => {
    await apiJSON("/api/channels/delete", {
      method: "POST",
      body: JSON.stringify({ serverId, channelId, actorLeaf }),
    });
    const key = channelKey(serverId, channelId);
    const nextMsgs = { ...this.state.messagesByChannel };
    const nextMembers = { ...this.state.membersByChannel };
    const nextUnread = { ...this.state.unreadByChannel };
    const nextMentions = { ...this.state.unreadMentionsByChannel };
    delete nextMsgs[key];
    delete nextMembers[key];
    delete nextUnread[key];
    delete nextMentions[key];
    this.emit({
      channels: this.state.channels.filter((c) => !(c.serverId === serverId && c.channelId === channelId)),
      messagesByChannel: nextMsgs,
      membersByChannel: nextMembers,
      unreadByChannel: nextUnread,
      unreadMentionsByChannel: nextMentions,
      activeChannelId: this.state.activeChannelId === channelId ? "" : this.state.activeChannelId,
      inspectorOpen: false,
    });
    await this.refreshAll();
  };

  joinChannelWithLeaf = async (ch: ChannelView, leafPub: string, token = "") => {
    await apiJSON("/api/channels/join", {
      method: "POST",
      body: JSON.stringify({
        serverId: ch.serverId,
        leafPub,
        channelId: ch.channelId,
        hostServer: ch.hostServer,
        slug: ch.slug,
        kind: ch.kind,
        title: ch.title,
        ownerLeaf: ch.ownerLeaf ?? "",
        joinPolicy: ch.joinPolicy ?? "",
        allowSameRoot: Boolean(ch.allowSameRoot),
        hasJoinToken: Boolean(ch.hasJoinToken),
        token: token.trim(),
      }),
    });
    await this.loadChannelData(ch.serverId, ch.channelId);
    await this.refreshAll();
  };

  resolveAndJoinChannel = async (
    serverId: string,
    leafPub: string,
    address: string,
    token: string,
    expectPersonal = false,
  ) => {
    let cleanAddr = address.trim();
    let cleanToken = token.trim();
    if (!cleanToken && cleanAddr.startsWith("rson://")) {
      try {
        const params = new URL(cleanAddr).searchParams;
        cleanToken = (params.get("k") ?? params.get("t") ?? "").trim();
      } catch {
        cleanToken = "";
      }
    }
    if (cleanAddr && !cleanAddr.startsWith("#") && !cleanAddr.includes("://")) {
      cleanAddr = `#${cleanAddr}`;
    }
    const info = await apiJSON<{
      channelId: string;
      hostServer: string;
      slug: string;
      kind: string;
      title: string;
      ownerLeaf?: string;
      joinPolicy?: string;
      allowSameRoot?: boolean;
      hasJoinToken?: boolean;
    }>("/api/channels/resolve", {
      method: "POST",
      body: JSON.stringify({ serverId, address: cleanAddr, token: cleanToken }),
    });
    if (expectPersonal && info.kind !== "personal") {
      throw new Error("NOT_PERSONAL_BROADCAST");
    }
    await apiJSON("/api/channels/join", {
      method: "POST",
      body: JSON.stringify({
        serverId,
        leafPub,
        channelId: info.channelId,
        hostServer: info.hostServer,
        slug: info.slug,
        kind: info.kind,
        title: info.title,
        ownerLeaf: info.ownerLeaf ?? "",
        joinPolicy: info.joinPolicy ?? "",
        allowSameRoot: Boolean(info.allowSameRoot),
        hasJoinToken: Boolean(info.hasJoinToken),
        token: cleanToken,
      }),
    });
    await this.refreshAll();
    if (info.kind === "personal") {
      this.emit({ activeTab: "moments", mobileInDetail: false });
      await this.syncChannel(serverId, info.channelId).catch(() => undefined);
    } else {
      await this.selectChannel(serverId, info.channelId);
      await this.syncChannel(serverId, info.channelId).catch(() => undefined);
    }
  };

  leaveChannel = async (serverId: string, channelId: string, leafPub: string) => {
    await apiJSON("/api/channels/leave", {
      method: "POST",
      body: JSON.stringify({ serverId, channelId, leafPub }),
    });
    const key = channelKey(serverId, channelId);
    const nextMsgs = { ...this.state.messagesByChannel };
    const nextMembers = { ...this.state.membersByChannel };
    const nextUnread = { ...this.state.unreadByChannel };
    const nextMentions = { ...this.state.unreadMentionsByChannel };
    delete nextMsgs[key];
    delete nextMembers[key];
    delete nextUnread[key];
    delete nextMentions[key];
    this.emit({
      messagesByChannel: nextMsgs,
      membersByChannel: nextMembers,
      unreadByChannel: nextUnread,
      unreadMentionsByChannel: nextMentions,
    });
    await this.refreshAll();
  };

  syncChannel = async (serverId: string, channelId: string) => {
    const res = await apiJSON<{ inserted: number; atSeq: number }>("/api/channels/sync", {
      method: "POST",
      body: JSON.stringify({ serverId, channelId }),
    });
    await this.loadChannelData(serverId, channelId);
    return res;
  };

  sendMessage = async (text: string, targetChannelId?: string) => {
    const { activeServerId, activeLeafPub, channels, replyTo, directedTargetLeaf, allowPlaintextDM, pendingAttachments } = this.state;
    const channelId = targetChannelId || this.state.activeChannelId;
    if (!activeServerId || !channelId || !activeLeafPub) return;
    const staged = pendingAttachments.filter((a) => a.channelId === channelId);
    if (!text.trim() && staged.length === 0) return;
    const ch = channels.find((c) => c.serverId === activeServerId && c.channelId === channelId);
    if (ch && ch.kind === "public") {
      await this.ensurePublicMember(ch, activeLeafPub);
    }
    let sent: MessageView;
    if (ch?.kind === "dm") {
      const dmAtts = staged
        .filter((a) => Boolean(a.fileKey))
        .map((a) => ({ objectId: a.objectId, fileKey: a.fileKey!, contentType: a.contentType }));
      sent = await apiJSON<MessageView>("/api/dm/send", {
        method: "POST",
        body: JSON.stringify({
          serverId: activeServerId,
          channelId,
          senderLeaf: ch.leafPub || activeLeafPub,
          text,
          replyTo: replyTo?.messageId ?? "",
          attachments: dmAtts,
          allowPlaintextIfForbidden: allowPlaintextDM,
        }),
      });
    } else {
      sent = await apiJSON<MessageView>("/api/channels/messages", {
        method: "POST",
        body: JSON.stringify({
          serverId: activeServerId,
          channelId,
          senderLeaf: activeLeafPub,
          targetLeaf: directedTargetLeaf,
          text,
          replyTo: replyTo?.messageId ?? "",
          attachmentIds: staged.map((a) => a.objectId),
        }),
      });
    }
    this.appendMessage(sent);
    this.clearPendingAttachments(channelId);
    const patch: Partial<ChatSnapshot> = {};
    if (this.state.activeChannelId === channelId) {
      if (this.state.replyTo?.messageId === replyTo?.messageId) patch.replyTo = null;
      if (this.state.directedTargetLeaf === directedTargetLeaf) patch.directedTargetLeaf = "";
    }
    if (Object.keys(patch).length > 0) this.emit(patch);
  };

  sendCardCommand = async (serverId: string, channelId: string, text: string) => {
    const { activeLeafPub, channels } = this.state;
    if (!serverId || !channelId || !activeLeafPub || !text.trim()) return;
    const ch = channels.find((c) => c.serverId === serverId && c.channelId === channelId);
    if (ch && ch.kind === "public") {
      await this.ensurePublicMember(ch, activeLeafPub);
    }
    const sent = await apiJSON<MessageView>("/api/channels/messages", {
      method: "POST",
      body: JSON.stringify({
        serverId,
        channelId,
        senderLeaf: activeLeafPub,
        text: text.trim(),
      }),
    });
    this.appendMessage(sent);
  };

  sendComment = async (serverId: string, channelId: string, replyToMessageId: string, text: string, senderLeafOverride?: string) => {
    const { activeLeafPub, channels } = this.state;
    const senderLeaf = senderLeafOverride || activeLeafPub;
    if (!senderLeaf || !text.trim()) return;
    const ch = channels.find((c) => c.serverId === serverId && c.channelId === channelId);
    if (ch && ch.kind === "public") {
      await this.ensurePublicMember(ch, senderLeaf);
    }
    const sent = await apiJSON<MessageView>("/api/channels/messages", {
      method: "POST",
      body: JSON.stringify({
        serverId,
        channelId,
        senderLeaf,
        text: text.trim(),
        replyTo: replyToMessageId,
      }),
    });
    this.appendMessage(sent);
  };

  sendBroadcastPost = async (serverId: string, channelId: string, senderLeaf: string, text: string) => {
    const staged = this.state.pendingAttachments.filter((a) => a.channelId === channelId);
    if (!serverId || !channelId || !senderLeaf || (!text.trim() && staged.length === 0)) return;
    const sent = await apiJSON<MessageView>("/api/channels/messages", {
      method: "POST",
      body: JSON.stringify({
        serverId,
        channelId,
        senderLeaf,
        text: text.trim(),
        attachmentIds: staged.map((a) => a.objectId),
      }),
    });
    this.appendMessage(sent);
    this.clearPendingAttachments(channelId);
  };

  retractMessage = async (msg: MessageView) => {
    await apiJSON("/api/messages/retract", {
      method: "POST",
      body: JSON.stringify({
        serverId: msg.serverId,
        channelId: msg.channelId,
        messageId: msg.messageId,
        senderLeaf: msg.senderLeaf,
      }),
    });
    const key = channelKey(msg.serverId, msg.channelId);
    const list = this.state.messagesByChannel[key] ?? [];
    const nextReply = this.state.replyTo?.messageId === msg.messageId ? null : this.state.replyTo;
    this.emit({
      messagesByChannel: {
        ...this.state.messagesByChannel,
        [key]: list.map((m) =>
          m.messageId === msg.messageId
            ? { ...m, retracted: true, text: "", attachmentIds: undefined, sticker: undefined, card: undefined }
            : m,
        ),
      },
      replyTo: nextReply,
    });
  };

  issueSyncOffer = async (targetLeaf: string) => {
    const { activeServerId, activeChannelId, activeLeafPub } = this.state;
    if (!activeServerId || !activeChannelId || !activeLeafPub) return;
    await apiJSON("/api/channels/sync/offer", {
      method: "POST",
      body: JSON.stringify({
        serverId: activeServerId,
        channelId: activeChannelId,
        providerLeaf: activeLeafPub,
        targetLeaf,
        ttlMinutes: 15,
      }),
    });
    await this.loadChannelData(activeServerId, activeChannelId);
  };

  sendCustomCard = async (cardType: string, data: Record<string, unknown>, fallbackText: string) => {
    const { activeServerId, activeChannelId, activeLeafPub, channels, directedTargetLeaf } = this.state;
    if (!activeServerId || !activeChannelId || !activeLeafPub) return;
    const ch = channels.find((c) => c.serverId === activeServerId && c.channelId === activeChannelId);
    if (ch && ch.kind === "public") {
      await this.ensurePublicMember(ch, activeLeafPub);
    }
    const sent = await apiJSON<MessageView>("/api/channels/cards", {
      method: "POST",
      body: JSON.stringify({
        serverId: activeServerId,
        channelId: activeChannelId,
        senderLeaf: activeLeafPub,
        targetLeaf: directedTargetLeaf,
        cardType,
        data,
        fallbackText: fallbackText.trim() || cardType,
      }),
    });
    this.appendMessage(sent);
    if (this.state.activeChannelId === activeChannelId && this.state.directedTargetLeaf === directedTargetLeaf) {
      this.emit({ directedTargetLeaf: "" });
    }
  };

  sendMyContactCard = async () => {
    const { activeServerId, activeLeafPub, leaves } = this.state;
    if (!activeServerId || !activeLeafPub) return;
    const leaf = leaves.find((l) => l.leafPub === activeLeafPub);
    const card = await this.exportContactCard(activeServerId, activeLeafPub, "");
    const displayName = leaf?.displayName || activeLeafPub.slice(0, 8);
    await this.sendCustomCard(
      "sys.contact_card",
      { card, displayName, leafPub: activeLeafPub },
      `${displayName} QSL Card`,
    );
  };

  acceptSyncOffer = async (offerHex: string) => {
    const { activeServerId, activeChannelId, activeLeafPub } = this.state;
    const res = await apiJSON<{ inserted: number }>("/api/channels/sync/accept", {
      method: "POST",
      body: JSON.stringify({
        serverId: activeServerId,
        receiverLeaf: activeLeafPub,
        offerHex,
      }),
    });
    if (activeServerId && activeChannelId) {
      await this.loadChannelData(activeServerId, activeChannelId);
    }
    return res.inserted;
  };

  setRole = async (targetLeaf: string, role: string, actorLeafOverride?: string) => {
    const { activeServerId, activeChannelId, activeLeafPub } = this.state;
    await apiJSON("/api/channels/role", {
      method: "POST",
      body: JSON.stringify({
        serverId: activeServerId,
        channelId: activeChannelId,
        actorLeaf: actorLeafOverride || activeLeafPub,
        targetLeaf,
        role,
      }),
    });
    await this.syncChannel(activeServerId, activeChannelId);
  };

  banLeaf = async (targetLeaf: string, actorLeafOverride?: string) => {
    const { activeServerId, activeChannelId, activeLeafPub } = this.state;
    await apiJSON("/api/channels/ban", {
      method: "POST",
      body: JSON.stringify({
        serverId: activeServerId,
        channelId: activeChannelId,
        actorLeaf: actorLeafOverride || activeLeafPub,
        targetLeaf,
      }),
    });
    await this.syncChannel(activeServerId, activeChannelId);
  };

  setMuteLeaf = async (leafPub: string, muted: boolean) => {
    await apiJSON("/api/mutes", {
      method: "POST",
      body: JSON.stringify({ leafPub, muted }),
    });
    const next = muted
      ? Array.from(new Set([...this.state.mutedLeaves, leafPub]))
      : this.state.mutedLeaves.filter((x) => x !== leafPub);
    this.emit({ mutedLeaves: next });
  };

  blockRootByLeaf = async (serverId: string, targetLeaf: string, blocked: boolean) => {
    await apiJSON("/api/blocks", {
      method: "POST",
      body: JSON.stringify({ serverId, targetLeaf, blocked }),
    });
  };

  setPresence = async (serverId: string, mode: string) => {
    await apiJSON("/api/presence", {
      method: "POST",
      body: JSON.stringify({ serverId, mode }),
    });
    this.emit({ presenceMode: mode });
  };

  exportContactCard = async (serverId: string, leafPub: string, note: string) => {
    const res = await apiJSON<{ card: string }>("/api/contacts/export", {
      method: "POST",
      body: JSON.stringify({ serverId, leafPub, note }),
    });
    return res.card;
  };

  importContactCard = async (serverId: string, card: string) => {
    const view = await apiJSON<ContactView>("/api/contacts/import", {
      method: "POST",
      body: JSON.stringify({ serverId, card }),
    });
    await this.refreshAll();
    return view;
  };

  requestDM = async (serverId: string, targetLeaf: string) => {
    const res = await apiJSON<{ channelId: string; state: string }>("/api/dm/request", {
      method: "POST",
      body: JSON.stringify({
        serverId,
        initiatorLeaf: this.state.activeLeafPub,
        targetLeaf,
      }),
    });
    await this.refreshAll();
    await this.selectChannel(serverId, res.channelId);
    return res;
  };

  acceptDM = async (req: PendingDMRequest) => {
    const serverId = req.serverId || this.state.activeServerId;
    await apiJSON("/api/dm/accept", {
      method: "POST",
      body: JSON.stringify({
        serverId,
        channelId: req.channelId,
        receiverLeaf: req.targetLeaf,
        peerLeaf: req.initiatorLeaf,
      }),
    });
    this.emit({
      pendingDMRequests: this.state.pendingDMRequests.filter(
        (r) => !(r.channelId === req.channelId && (r.serverId || this.state.activeServerId) === serverId),
      ),
    });
    await this.refreshAll();
    await this.selectChannel(serverId, req.channelId);
  };

  rejectDM = async (req: PendingDMRequest, silent: boolean) => {
    const serverId = req.serverId || this.state.activeServerId;
    await apiJSON("/api/dm/reject", {
      method: "POST",
      body: JSON.stringify({
        serverId,
        channelId: req.channelId,
        receiverLeaf: req.targetLeaf,
        silent,
      }),
    });
    this.emit({
      pendingDMRequests: this.state.pendingDMRequests.filter(
        (r) => !(r.channelId === req.channelId && (r.serverId || this.state.activeServerId) === serverId),
      ),
    });
  };

  destroyDM = async (serverId: string, channelId: string, actorLeaf: string) => {
    await apiJSON("/api/dm/destroy", {
      method: "POST",
      body: JSON.stringify({ serverId, channelId, actorLeaf }),
    });
    await this.refreshAll();
  };

  saveStylePack = async (pack: InstalledStylePack) => {
    if (BUILTIN_STYLE_PACKS.some((b) => b.packId === pack.packId) && !pack.builtin) {
      throw new Error("cannot overwrite builtin style pack");
    }
    await apiJSON("/api/style-packs", {
      method: "POST",
      body: JSON.stringify({
        packId: pack.packId,
        enabled: pack.packId === OFFICIAL_PACK_ID ? true : pack.enabled,
        priority: pack.priority,
        manifestJson: JSON.stringify(pack.manifest),
      }),
    });
    const exists = this.state.stylePacks.some((p) => p.packId === pack.packId);
    const next = exists
      ? this.state.stylePacks.map((p) => (p.packId === pack.packId ? pack : p))
      : [...this.state.stylePacks, pack];
    const sorted = [...next].sort((a, b) => b.priority - a.priority || a.packId.localeCompare(b.packId));
    const resolved = this.applyStyles(sorted, this.state.styleSlotPrefs, this.state.theme);
    this.emit({ stylePacks: sorted, resolvedStyle: resolved });
  };

  deleteStylePack = async (packId: string) => {
    if (BUILTIN_STYLE_PACKS.some((b) => b.packId === packId)) return;
    await apiJSON(`/api/style-packs?packId=${encodeURIComponent(packId)}`, { method: "DELETE" });
    const next = this.state.stylePacks.filter((p) => p.packId !== packId);
    const nextPrefs: Record<string, string> = {};
    for (const [k, v] of Object.entries(this.state.styleSlotPrefs)) {
      if (v !== packId) nextPrefs[k] = v;
    }
    const resolved = this.applyStyles(next, nextPrefs, this.state.theme);
    this.emit({ stylePacks: next, styleSlotPrefs: nextPrefs, resolvedStyle: resolved });
  };

  setSlotPref = async (slot: SingularSlotName, packId: string) => {
    await apiJSON("/api/style-slots", {
      method: "POST",
      body: JSON.stringify({ slot, packId }),
    });
    const nextPrefs = { ...this.state.styleSlotPrefs, [slot]: packId };
    const resolved = this.applyStyles(this.state.stylePacks, nextPrefs, this.state.theme);
    this.emit({ styleSlotPrefs: nextPrefs, resolvedStyle: resolved });
  };

  exportBackup = async (passphrase: string, rootPub: string) => {
    const tok = getStoredLeafToken();
    const res = await fetch(resolveStationAPIURL("/api/export/backup", activeStationBaseURL), {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        ...(tok ? { Authorization: `Bearer ${tok}` } : {}),
      },
      body: JSON.stringify({ passphrase, rootPub }),
    });
    if (!res.ok) {
      const err = (await res.json().catch(() => ({}))) as { error?: string };
      throw new Error(err.error || `HTTP ${res.status}`);
    }
    const blob = await res.blob();
    triggerBlobDownload(blob, "resonare-backup.rsonexp2");
  };

  importBackup = async (file: File, passphrase: string) => {
    const buf = await file.arrayBuffer();
    const summary = await apiJSON<BackupSummary>("/api/import/backup", {
      method: "POST",
      body: JSON.stringify({ passphrase, dataBase64: bytesToBase64(new Uint8Array(buf)) }),
    });
    await this.refreshAll();
    return summary;
  };

  exportChannelArchive = async (serverId: string, channelId: string, format: "json" | "md") => {
    const tok = getStoredLeafToken();
    const res = await fetch(
      resolveStationAPIURL(
        `/api/export/archive?serverId=${encodeURIComponent(serverId)}&channelId=${encodeURIComponent(channelId)}&format=${format}`,
        activeStationBaseURL,
      ),
      { headers: tok ? { Authorization: `Bearer ${tok}` } : undefined },
    );
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const blob = await res.blob();
    triggerBlobDownload(blob, `channel-archive.${format}`);
  };
}

export const chatStore = new ChatStore();