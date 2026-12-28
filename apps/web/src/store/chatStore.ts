import type { ThemeMode } from "../client/leafClient";
import type { Locale } from "../i18n";
import { BUILTIN_STYLE_PACKS, OFFICIAL_PACK_ID } from "../stylepacks/builtins";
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
  lastSeq: number;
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
  | "server"
  | "identity"
  | "contacts"
  | "styles"
  | "backup";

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

export interface ChatSnapshot {
  initialized: boolean;
  loading: boolean;
  wsOpen: boolean;
  authEnabled: boolean;
  authenticated: boolean;
  authToken: string;
  theme: ThemeMode;
  locale: Locale;
  roots: RootView[];
  leaves: LeafView[];
  servers: ServerView[];
  channels: ChannelView[];
  messagesByChannel: Record<string, MessageView[]>;
  membersByChannel: Record<string, MemberView[]>;
  peerNames: Record<string, string>;
  unreadByChannel: Record<string, number>;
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
  replyTo: MessageView | null;
  directedTargetLeaf: string;
  allowPlaintextDM: boolean;
  presenceMode: string;
  bannedNotice: boolean;
  toast: string | null;
  toastKind: "info" | "error";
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

function getStoredLeafToken(): string {
  try {
    return sessionStorage.getItem(LEAF_TOKEN_KEY) ?? "";
  } catch {
    return "";
  }
}

function getStoredTheme(): ThemeMode {
  try {
    return localStorage.getItem(LEAF_THEME_KEY) === "dark" ? "dark" : "light";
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

async function apiJSON<T>(url: string, init?: RequestInit): Promise<T> {
  const token = getStoredLeafToken();
  const res = await fetch(url, {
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
  if (res.status === 401 && url !== "/api/auth/login" && url !== "/api/auth/status") {
    onUnauthorizedHandler?.();
  }
  if (!res.ok) {
    throw new Error(data?.error || `HTTP ${res.status}`);
  }
  return (data ?? ({} as T)) as T;
}

class ChatStore {
  private listeners = new Set<Listener>();
  private started = false;
  private ws: WebSocket | null = null;
  private reconnectTimer: number | null = null;
  private reconnectDelay = 800;
  private toastTimer: number | null = null;
  private refreshEpoch = 0;
  private channelScrollMap = new Map<string, number>();

  private state: ChatSnapshot;

  constructor() {
    onUnauthorizedHandler = () => {
      if (this.state.authEnabled && this.state.authenticated) {
        void this.logout();
      }
    };
    const theme = getStoredTheme();
    const locale = getStoredLocale();
    document.documentElement.dataset.theme = theme;
    document.documentElement.lang = locale;
    const initialResolved = resolveStylePacks(BUILTIN_STYLE_PACKS, {}, theme);
    this.state = {
      initialized: false,
      loading: false,
      wsOpen: false,
      authEnabled: false,
      authenticated: true,
      authToken: getStoredLeafToken(),
      theme,
      locale,
      roots: [],
      leaves: [],
      servers: [],
      channels: [],
      messagesByChannel: {},
      membersByChannel: {},
      peerNames: {},
      unreadByChannel: {},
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
      replyTo: null,
      directedTargetLeaf: "",
      allowPlaintextDM: false,
      presenceMode: "online",
      bannedNotice: false,
      toast: null,
      toastKind: "info",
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

  private emit(patch: Partial<ChatSnapshot>) {
    this.state = { ...this.state, ...patch };
    for (const fn of this.listeners) {
      fn();
    }
  }

  private applyStyles(packs: InstalledStylePack[], slotPrefs: Record<string, string>, theme: ThemeMode) {
    const resolved = resolveStylePacks(packs, slotPrefs, theme);
    applyResolvedVars(resolved.cssVars);
    return resolved;
  }

  showToast = (message: string) => {
    if (this.toastTimer !== null) window.clearTimeout(this.toastTimer);
    this.emit({ toast: message, toastKind: "info", error: null });
    this.toastTimer = window.setTimeout(() => {
      this.toastTimer = null;
      this.emit({ toast: null });
    }, 3200);
  };

  showError = (err: unknown) => {
    const msg = err instanceof Error ? err.message : String(err);
    this.emit({ error: msg, toast: msg, toastKind: "error" });
    if (this.toastTimer !== null) window.clearTimeout(this.toastTimer);
    this.toastTimer = window.setTimeout(() => {
      this.toastTimer = null;
      this.emit({ toast: null });
    }, 4500);
  };

  toggleTheme = () => {
    const next: ThemeMode = this.state.theme === "light" ? "dark" : "light";
    document.documentElement.dataset.theme = next;
    try {
      localStorage.setItem(LEAF_THEME_KEY, next);
    } catch {
      void 0;
    }
    const resolved = this.applyStyles(this.state.stylePacks, this.state.styleSlotPrefs, next);
    this.emit({ theme: next, resolvedStyle: resolved });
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

  setModal = (modal: ModalName) => this.emit({ activeModal: modal });
  setInspectorOpen = (open: boolean) => this.emit({ inspectorOpen: open });
  setActiveTab = (tab: AppTab) => {
    const patch: Partial<ChatSnapshot> = {
      activeTab: tab,
      mobileInDetail: false,
      inspectorOpen: false,
      replyTo: null,
      directedTargetLeaf: "",
    };
    if (tab === "chats" && this.state.activeServerId && this.state.activeChannelId && !isNarrowViewport()) {
      const ch = this.state.channels.find((c) => c.serverId === this.state.activeServerId && c.channelId === this.state.activeChannelId);
      if (ch && ch.kind !== "personal") {
        const key = channelKey(this.state.activeServerId, this.state.activeChannelId);
        if (this.state.unreadByChannel[key]) {
          patch.unreadByChannel = { ...this.state.unreadByChannel, [key]: 0 };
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

  bootstrap = async () => {
    this.emit({ loading: true });
    try {
      const auth = await apiJSON<{ enabled: boolean; authenticated: boolean }>("/api/auth/status").catch(() => ({
        enabled: false,
        authenticated: true,
      }));
      this.emit({ authEnabled: auth.enabled, authenticated: auth.authenticated });
      if (auth.enabled && !auth.authenticated) {
        return;
      }
      await this.refreshAll();
    } catch (err) {
      this.showError(err);
    } finally {
      this.emit({ initialized: true, loading: false });
      if (this.state.authenticated) {
        this.connectWS();
      }
    }
  };

  login = async (username: string, password: string) => {
    const sess = await apiJSON<{ token: string }>("/api/auth/login", {
      method: "POST",
      body: JSON.stringify({ username, password }),
    });
    sessionStorage.setItem(LEAF_TOKEN_KEY, sess.token);
    this.emit({ authToken: sess.token, authenticated: true });
    await this.refreshAll();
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
    this.emit({
      authToken: "",
      authenticated: false,
      wsOpen: false,
      roots: [],
      leaves: [],
      servers: [],
      channels: [],
      messagesByChannel: {},
      membersByChannel: {},
      peerNames: {},
      unreadByChannel: {},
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
      replyTo: null,
      directedTargetLeaf: "",
      allowPlaintextDM: false,
      bannedNotice: false,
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
    if (!this.state.authenticated) return;
    if (this.ws && (this.ws.readyState === WebSocket.OPEN || this.ws.readyState === WebSocket.CONNECTING)) {
      return;
    }
    const proto = window.location.protocol === "https:" ? "wss:" : "ws:";
    const tok = getStoredLeafToken();
    const q = tok ? `?token=${encodeURIComponent(tok)}` : "";
    const ws = new WebSocket(`${proto}//${window.location.host}/api/ws${q}`);
    this.ws = ws;

    ws.onopen = () => {
      if (this.ws !== ws) return;
      this.reconnectDelay = 800;
      this.emit({ wsOpen: true });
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
      this.emit({ wsOpen: false });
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
    const nextUnread =
      !isSelf && !isViewing && !isPersonal
        ? { ...this.state.unreadByChannel, [key]: (this.state.unreadByChannel[key] ?? 0) + 1 }
        : this.state.unreadByChannel;
    this.emit({
      messagesByChannel: {
        ...this.state.messagesByChannel,
        [key]: nextList,
      },
      unreadByChannel: nextUnread,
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
    this.emit({
      activeServerId: serverId,
      activeChannelId: channelId,
      activeLeafPub: ch?.leafPub || this.state.activeLeafPub,
      activeTab: "chats",
      mobileInDetail: true,
      unreadByChannel: { ...this.state.unreadByChannel, [key]: 0 },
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
    return `/api/media/download?${params.toString()}`;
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
    return `/api/stickers/blob?${params.toString()}`;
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

  createLeaf = async (rootPub: string, label: string, displayName: string) => {
    const leaf = await apiJSON<LeafView>("/api/leaves", {
      method: "POST",
      body: JSON.stringify({ rootPub, label, displayName }),
    });
    this.emit({
      leaves: [...this.state.leaves, leaf],
      activeLeafPub: this.state.activeLeafPub || leaf.leafPub,
    });
    return leaf;
  };

  registerLeaf = async (serverId: string, leafPub: string) => {
    await apiJSON("/api/leaves/register", {
      method: "POST",
      body: JSON.stringify({ serverId, leafPub }),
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

  createChannel = async (serverId: string, leafPub: string, slug: string, kind: string, title: string) => {
    const res = await apiJSON<{ channelId: string; hostServer: string; slug: string; joinToken?: string }>("/api/channels", {
      method: "POST",
      body: JSON.stringify({ serverId, leafPub, slug, kind, title }),
    });
    await this.refreshAll();
    await this.selectChannel(serverId, res.channelId);
    await this.syncChannel(serverId, res.channelId).catch(() => undefined);
    return res;
  };

  resolveAndJoinChannel = async (serverId: string, leafPub: string, address: string, token: string) => {
    let cleanAddr = address.trim();
    let cleanToken = token.trim();
    if (!cleanToken && cleanAddr.startsWith("rson://")) {
      try {
        cleanToken = new URL(cleanAddr).searchParams.get("t")?.trim() ?? "";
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
    }>("/api/channels/resolve", {
      method: "POST",
      body: JSON.stringify({ serverId, address: cleanAddr, token: cleanToken }),
    });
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
        token: cleanToken,
      }),
    });
    await this.refreshAll();
    await this.selectChannel(serverId, info.channelId);
    await this.syncChannel(serverId, info.channelId).catch(() => undefined);
  };

  leaveChannel = async (serverId: string, channelId: string, leafPub: string) => {
    await apiJSON("/api/channels/leave", {
      method: "POST",
      body: JSON.stringify({ serverId, channelId, leafPub }),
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
    const res = await fetch("/api/export/backup", {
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
      `/api/export/archive?serverId=${encodeURIComponent(serverId)}&channelId=${encodeURIComponent(channelId)}&format=${format}`,
      { headers: tok ? { Authorization: `Bearer ${tok}` } : undefined },
    );
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const blob = await res.blob();
    triggerBlobDownload(blob, `channel-archive.${format}`);
  };
}

export const chatStore = new ChatStore();