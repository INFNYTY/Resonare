import { useMemo, useState, useSyncExternalStore } from "react";
import { ChatWorkspace } from "./app/ChatWorkspace";
import { Modals } from "./app/Modals";
import { OnboardingView } from "./app/OnboardingView";
import { leafClient, type WsStatus } from "./client/leafClient";
import { Logo } from "./components/Logo";
import { TooltipLayer } from "./components/TooltipLayer";
import { useLastValue, usePresence } from "./hooks/usePresence";
import { createTranslator } from "./i18n";
import { chatStore } from "./store/chatStore";
import { Workbench } from "./workbench/Workbench";

function wsBadgeClass(status: WsStatus): string {
  if (status === "open") return "rsr-badge rsr-badge-ok";
  if (status === "error") return "rsr-badge rsr-badge-err";
  return "rsr-badge rsr-badge-warn";
}

function initialView(): "chat" | "workbench" | "poc" {
  if (window.location.pathname === "/__workbench") return "workbench";
  if (window.location.pathname === "/__poc") return "poc";
  return "chat";
}

export function App() {
  const [view, setView] = useState<"chat" | "workbench" | "poc">(initialView);

  if (view === "workbench") {
    return (
      <>
        <WorkbenchHost onOpenPoc={() => setView("poc")} />
        <TooltipLayer />
      </>
    );
  }
  if (view === "poc") {
    return (
      <>
        <PocHost onBack={() => setView("workbench")} />
        <TooltipLayer />
      </>
    );
  }
  return (
    <>
      <ChatHost />
      <TooltipLayer />
    </>
  );
}

function ChatHost() {
  const snap = useSyncExternalStore(chatStore.subscribe, chatStore.getSnapshot);
  const t = useMemo(() => createTranslator(snap.locale), [snap.locale]);
  const toastPresence = usePresence(Boolean(snap.toast), 170);
  const lastToast = useLastValue(snap.toast, toastPresence.mounted);
  const lastKind = useLastValue(snap.toastKind, toastPresence.mounted) ?? "info";

  const toastEl = toastPresence.mounted && lastToast ? (
    <div
      role="status"
      aria-live={lastKind === "error" ? "assertive" : "polite"}
      className={`app-toast ${lastKind === "error" ? "app-toast-error" : ""} ${toastPresence.state === "exit" ? "app-toast-exit" : ""}`}
    >
      {lastToast}
    </div>
  ) : null;

  if (!snap.initialized) {
    return (
      <div className="app-onboarding">
        <div className="app-empty">
          <Logo size={42} />
          <span>{t("common.loading")}</span>
        </div>
      </div>
    );
  }

  if (snap.authEnabled && !snap.authenticated) {
    return (
      <>
        <LeafLoginView t={t} />
        {toastEl}
      </>
    );
  }

  if (snap.servers.length === 0) {
    return (
      <>
        <OnboardingView snap={snap} t={t} />
        <Modals snap={snap} t={t} />
        {toastEl}
      </>
    );
  }

  return (
    <>
      <ChatWorkspace snap={snap} t={t} />
      {toastEl}
    </>
  );
}

function LeafLoginView({ t }: { t: ReturnType<typeof createTranslator> }) {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);

  const handleSubmit = async () => {
    setBusy(true);
    try {
      await chatStore.login(username.trim(), password);
    } catch (err) {
      chatStore.showError(err);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="app-onboarding">
      <div className="app-onboarding-card">
        <div className="app-row">
          <Logo size={36} />
          <h1 className="app-modal-title">{t("auth.title")}</h1>
        </div>
        <p style={{ margin: 0, fontSize: 13, color: "var(--rsr-text-secondary)" }}>{t("auth.subtitle")}</p>
        <input className="app-input" value={username} onChange={(e) => setUsername(e.target.value)} placeholder={t("auth.username")} />
        <input
          className="app-input"
          type="password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          placeholder={t("auth.password")}
          onKeyDown={(e) => {
            if (e.key === "Enter" && username.trim() && password) void handleSubmit();
          }}
        />
        <button type="button" className="rsr-btn rsr-btn-accent" disabled={!username.trim() || !password || busy} onClick={() => void handleSubmit()}>
          {t("auth.login")}
        </button>
      </div>
    </div>
  );
}

function WorkbenchHost({ onOpenPoc }: { onOpenPoc: () => void }) {
  const snap = useSyncExternalStore(leafClient.subscribe, leafClient.getSnapshot);
  const t = useMemo(() => createTranslator(snap.locale), [snap.locale]);
  return (
    <Workbench
      theme={snap.theme}
      t={t}
      onToggleTheme={leafClient.toggleTheme}
      onToggleLocale={leafClient.toggleLocale}
      onOpenPoc={onOpenPoc}
    />
  );
}

function PocHost({ onBack }: { onBack: () => void }) {
  const snap = useSyncExternalStore(leafClient.subscribe, leafClient.getSnapshot);
  const t = useMemo(() => createTranslator(snap.locale), [snap.locale]);

  return (
    <div className="wb-shell">
      <header className="wb-topbar">
        <div className="wb-brand">
          <Logo size={26} />
          <span className="wb-brand-name">{t("brand.name")}</span>
          <span className="wb-brand-tag">{t("poc.tag")}</span>
        </div>
        <div className="wb-controls">
          <button type="button" className="rsr-btn" onClick={leafClient.toggleLocale}>
            {t("wb.locale.switch")}
          </button>
          <button type="button" className="rsr-btn" onClick={leafClient.toggleTheme}>
            {snap.theme === "light" ? t("wb.theme.toDark") : t("wb.theme.toLight")}
          </button>
          <button type="button" className="rsr-btn rsr-btn-accent" onClick={onBack}>
            {t("wb.backToWorkbench")}
          </button>
        </div>
      </header>

      <main className="rsr-poc-wrap">
        <section className="rsr-poc-card">
          <div style={{ display: "flex", alignItems: "center", gap: 14 }}>
            <Logo size={44} />
            <div>
              <h1 style={{ margin: 0, fontSize: 20 }}>{t("poc.title")}</h1>
              <p style={{ margin: "2px 0 0", fontSize: 13, color: "var(--rsr-text-muted)" }}>
                {t("poc.subtitle")}
              </p>
            </div>
          </div>

          <div className="rsr-poc-panel">
            <div className="rsr-poc-row">
              <span>
                {t("poc.httpCheck")} (<code>/api/health</code>)
              </span>
              {snap.health ? (
                <span className="rsr-badge rsr-badge-ok">{snap.health.runtime}</span>
              ) : (
                <span className="rsr-badge rsr-badge-err">{snap.healthError ?? t("poc.disconnected")}</span>
              )}
            </div>

            <div className="rsr-poc-row">
              <span>
                {t("poc.wsStatus")} (<code>/api/ws</code>)
              </span>
              <span className={wsBadgeClass(snap.wsStatus)}>{snap.wsStatus}</span>
            </div>

            <div className="rsr-poc-row">
              <span>{t("poc.lastEcho")}</span>
              <code className="rsr-mono">
                {snap.lastEcho ? `${snap.lastEcho.rttMs} ms · ${snap.lastEcho.payload}` : "—"}
              </code>
            </div>
          </div>

          <div style={{ display: "flex", gap: 10, flexWrap: "wrap" }}>
            <button
              type="button"
              className="rsr-btn rsr-btn-accent"
              onClick={leafClient.sendPing}
              disabled={snap.wsStatus !== "open"}
            >
              {t("poc.sendPing")}
            </button>
            <button type="button" className="rsr-btn" onClick={() => void leafClient.refresh()}>
              {t("poc.reconnect")}
            </button>
          </div>
        </section>
      </main>
    </div>
  );
}