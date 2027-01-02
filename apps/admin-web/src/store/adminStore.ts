import type { Locale } from "../i18n";

export type ThemeMode = "light" | "dark";
export type AdminTab = "overview" | "invites" | "identities" | "policy" | "channels";

export interface AdminPolicy {
  version: number;
  allowDME2EE: boolean;
  requireBotDeclaration: boolean;
  allowPublicCreate: boolean;
  allowPrivateCreate: boolean;
  bufferRetentionSec: number;
  mediaRetentionSec: number;
  maxLeavesPerRoot: number;
  maxChannelsPerRoot: number;
  maxPersonalPerLeaf: number;
  maxMediaBytes: number;
  maxChannelCreatePerHour: number;
  updatedAtMs: number;
}

export interface AdminStatus {
  host: string;
  serverPub: string;
  onlineRoots: number;
  onlineConns: number;
  mediaMode: string;
  atRestEncrypted: boolean;
  serverTimeMs: number;
  policy: AdminPolicy;
  stats: {
    activeRoots: number;
    revokedRoots: number;
    activeLeaves: number;
    channels: number;
    bufferedDeltas: number;
    mediaObjects: number;
    mediaBytes: number;
    activeInvites: number;
  };
}

export interface AdminInvite {
  inviteId: string;
  maxUses: number;
  usedCount: number;
  expiresAtMs: number;
  revoked: boolean;
  createdAtMs: number;
}

export interface AdminIdentityRoot {
  rootPub: string;
  status: string;
  botDeclared: boolean;
  online: boolean;
  createdAtMs: number;
  leaves: Array<{
    leafPub: string;
    agreementPub: string;
    status: string;
    createdAtMs: number;
  }>;
}

export interface AdminChannel {
  channelId: string;
  hostServer: string;
  slug: string;
  kind: string;
  title: string;
  nextSeq: number;
  createdAtMs: number;
}

export interface AdminAuditLog {
  auditId: string;
  action: string;
  actor: string;
  target: string;
  detailJson: string;
  createdAtMs: number;
}

export interface AdminSnapshot {
  token: string;
  authenticated: boolean;
  loading: boolean;
  theme: ThemeMode;
  locale: Locale;
  tab: AdminTab;
  status: AdminStatus | null;
  invites: AdminInvite[];
  identities: AdminIdentityRoot[];
  channels: AdminChannel[];
  logs: AdminAuditLog[];
  lastInviteCode: string;
  toast: string | null;
}

type Listener = () => void;

const TOKEN_KEY = "resonare_admin_token";
const ADMIN_THEME_KEY = "resonare_admin_theme";
const ADMIN_LOCALE_KEY = "resonare_admin_locale";

class AdminStore {
  private listeners = new Set<Listener>();
  private toastTimer: number | null = null;
  private started = false;
  private state: AdminSnapshot;

  constructor() {
    let saved = "";
    let theme: ThemeMode = "light";
    let locale: Locale = "zh-CN";
    try {
      saved = sessionStorage.getItem(TOKEN_KEY) ?? "";
    } catch {
      void 0;
    }
    try {
      if (localStorage.getItem(ADMIN_THEME_KEY) === "dark") theme = "dark";
      if (localStorage.getItem(ADMIN_LOCALE_KEY) === "en") locale = "en";
    } catch {
      void 0;
    }
    document.documentElement.dataset.theme = theme;
    document.documentElement.lang = locale;
    this.state = {
      token: saved,
      authenticated: false,
      loading: false,
      theme,
      locale,
      tab: "overview",
      status: null,
      invites: [],
      identities: [],
      channels: [],
      logs: [],
      lastInviteCode: "",
      toast: null,
    };
  }

  subscribe = (listener: Listener): (() => void) => {
    this.listeners.add(listener);
    if (!this.started && this.state.token && !this.state.authenticated && !this.state.loading) {
      this.started = true;
      void this.refreshAll();
    }
    return () => {
      this.listeners.delete(listener);
    };
  };

  getSnapshot = (): AdminSnapshot => this.state;

  private emit(patch: Partial<AdminSnapshot>) {
    this.state = { ...this.state, ...patch };
    for (const fn of this.listeners) fn();
  }

  showToast = (msg: string) => {
    if (this.toastTimer !== null) window.clearTimeout(this.toastTimer);
    this.emit({ toast: msg });
    this.toastTimer = window.setTimeout(() => {
      this.toastTimer = null;
      this.emit({ toast: null });
    }, 3600);
  };

  toggleTheme = () => {
    const next: ThemeMode = this.state.theme === "light" ? "dark" : "light";
    document.documentElement.dataset.theme = next;
    try {
      localStorage.setItem(ADMIN_THEME_KEY, next);
    } catch {
      void 0;
    }
    this.emit({ theme: next });
  };

  toggleLocale = () => {
    const next: Locale = this.state.locale === "zh-CN" ? "en" : "zh-CN";
    document.documentElement.lang = next;
    try {
      localStorage.setItem(ADMIN_LOCALE_KEY, next);
    } catch {
      void 0;
    }
    this.emit({ locale: next });
  };

  setTab = (tab: AdminTab) => this.emit({ tab });

  private async req<T>(url: string, init?: RequestInit): Promise<T> {
    const res = await fetch(url, {
      ...init,
      headers: {
        Authorization: `Bearer ${this.state.token}`,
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
    if (res.status === 401) {
      this.logout();
      throw new Error(data?.error || text || "unauthorized");
    }
    if (res.status === 429) {
      throw new Error(data?.error || "too many attempts, try again later");
    }
    if (!res.ok) {
      throw new Error(data?.error || text || `HTTP ${res.status}`);
    }
    return (data ?? ({} as T)) as T;
  }

  signIn = async (token: string) => {
    const trimmed = token.trim();
    try {
      sessionStorage.setItem(TOKEN_KEY, trimmed);
    } catch {
      void 0;
    }
    this.started = true;
    this.emit({ token: trimmed });
    await this.refreshAll();
  };

  logout = () => {
    try {
      sessionStorage.removeItem(TOKEN_KEY);
    } catch {
      void 0;
    }
    this.emit({
      token: "",
      authenticated: false,
      tab: "overview",
      status: null,
      invites: [],
      identities: [],
      channels: [],
      logs: [],
      lastInviteCode: "",
    });
  };

  refreshAll = async () => {
    this.emit({ loading: true });
    try {
      const status = await this.req<AdminStatus>("/admin/api/status");
      const [inv, id, ch, audit] = await Promise.all([
        this.req<{ invites: AdminInvite[] }>("/admin/api/invites"),
        this.req<{ roots: AdminIdentityRoot[] }>("/admin/api/identities"),
        this.req<{ channels: AdminChannel[] }>("/admin/api/channels"),
        this.req<{ logs: AdminAuditLog[] }>("/admin/api/audit?limit=100"),
      ]);
      this.emit({
        authenticated: true,
        status,
        invites: inv.invites ?? [],
        identities: id.roots ?? [],
        channels: ch.channels ?? [],
        logs: audit.logs ?? [],
      });
    } catch (err) {
      this.showToast(err instanceof Error ? err.message : String(err));
    } finally {
      this.emit({ loading: false });
    }
  };

  createInvite = async (maxUses: number, ttlHours: number, addressHint: string) => {
    const res = await this.req<{ code: string }>("/admin/api/invites", {
      method: "POST",
      body: JSON.stringify({ maxUses, ttlHours, addressHint }),
    });
    this.emit({ lastInviteCode: res.code });
    await this.refreshAll();
  };

  revokeInvite = async (inviteId: string) => {
    await this.req("/admin/api/invites/revoke", {
      method: "POST",
      body: JSON.stringify({ inviteId }),
    });
    await this.refreshAll();
  };

  revokeRoot = async (rootPub: string) => {
    await this.req("/admin/api/roots/revoke", {
      method: "POST",
      body: JSON.stringify({ rootPub }),
    });
    await this.refreshAll();
  };

  updatePolicy = async (policy: Omit<AdminPolicy, "version" | "updatedAtMs">) => {
    const out = await this.req<AdminPolicy>("/admin/api/policy", {
      method: "PUT",
      body: JSON.stringify(policy),
    });
    await this.refreshAll();
    return out;
  };

  runSweep = async () => {
    const out = await this.req<{ deletedDeltas: number; deletedMedia: number }>("/admin/api/sweep", {
      method: "POST",
    });
    await this.refreshAll();
    return out;
  };
}

export const adminStore = new AdminStore();