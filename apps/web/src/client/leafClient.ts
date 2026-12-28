import type { Locale } from "../i18n";

export type ThemeMode = "light" | "dark";
export type WsStatus = "idle" | "connecting" | "open" | "closed" | "error";

export interface HealthInfo {
  ok: boolean;
  runtime: string;
  timeMs?: number;
}

export interface EchoRecord {
  sentAtMs: number;
  rttMs: number;
  payload: string;
}

export interface LeafSnapshot {
  theme: ThemeMode;
  locale: Locale;
  health: HealthInfo | null;
  healthError: string | null;
  wsStatus: WsStatus;
  lastEcho: EchoRecord | null;
}

type Listener = () => void;

class LeafClientStore {
  private state: LeafSnapshot = {
    theme: "light",
    locale: "zh-CN",
    health: null,
    healthError: null,
    wsStatus: "idle",
    lastEcho: null,
  };
  private listeners = new Set<Listener>();
  private ws: WebSocket | null = null;
  private started = false;
  private pending = new Map<number, number>();
  private seq = 0;

  subscribe = (listener: Listener): (() => void) => {
    this.listeners.add(listener);
    if (!this.started) {
      this.started = true;
      void this.refresh();
    }
    return () => {
      this.listeners.delete(listener);
    };
  };

  getSnapshot = (): LeafSnapshot => this.state;

  private update(patch: Partial<LeafSnapshot>) {
    this.state = { ...this.state, ...patch };
    for (const listener of this.listeners) {
      listener();
    }
  }

  toggleTheme = () => {
    const next: ThemeMode = this.state.theme === "light" ? "dark" : "light";
    document.documentElement.dataset.theme = next;
    this.update({ theme: next });
  };

  toggleLocale = () => {
    const next: Locale = this.state.locale === "zh-CN" ? "en" : "zh-CN";
    document.documentElement.lang = next;
    this.update({ locale: next });
  };

  refresh = async () => {
    await this.checkHealth();
    this.connectWs();
  };

  checkHealth = async () => {
    try {
      const res = await fetch("/api/health", { cache: "no-store" });
      if (!res.ok) {
        throw new Error(`HTTP ${res.status}`);
      }
      const data = (await res.json()) as HealthInfo;
      this.update({ health: data, healthError: null });
    } catch (err) {
      this.update({
        health: null,
        healthError: err instanceof Error ? err.message : String(err),
      });
    }
  };

  connectWs = () => {
    if (this.ws && (this.ws.readyState === WebSocket.OPEN || this.ws.readyState === WebSocket.CONNECTING)) {
      return;
    }
    const proto = window.location.protocol === "https:" ? "wss:" : "ws:";
    const url = `${proto}//${window.location.host}/api/ws`;
    this.update({ wsStatus: "connecting" });

    const ws = new WebSocket(url);
    this.ws = ws;

    ws.onopen = () => {
      if (this.ws === ws) {
        this.update({ wsStatus: "open" });
      }
    };

    ws.onmessage = (event) => {
      const now = performance.now();
      try {
        const msg = JSON.parse(String(event.data)) as { id?: number; type?: string; ts?: number };
        const sent = msg.id !== undefined ? this.pending.get(msg.id) : undefined;
        if (msg.id !== undefined) {
          this.pending.delete(msg.id);
        }
        const rttMs = sent !== undefined ? Math.max(0, Math.round((now - sent) * 10) / 10) : 0;
        this.update({
          lastEcho: {
            sentAtMs: Date.now(),
            rttMs,
            payload: String(event.data),
          },
        });
      } catch {
        this.update({
          lastEcho: {
            sentAtMs: Date.now(),
            rttMs: 0,
            payload: String(event.data),
          },
        });
      }
    };

    ws.onerror = () => {
      if (this.ws === ws) {
        this.update({ wsStatus: "error" });
      }
    };

    ws.onclose = () => {
      if (this.ws === ws) {
        this.ws = null;
        this.pending.clear();
        this.update({ wsStatus: "closed" });
      }
    };
  };

  sendPing = () => {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) {
      this.connectWs();
      return;
    }
    const id = ++this.seq;
    this.pending.set(id, performance.now());
    this.ws.send(JSON.stringify({ type: "ping", id, ts: Date.now() }));
  };
}

export const leafClient = new LeafClientStore();
