import { useMemo, useState, useSyncExternalStore } from "react";
import { leafClient, type WsStatus } from "./client/leafClient";
import { Logo } from "./components/Logo";
import { createTranslator } from "./i18n";
import { Workbench } from "./workbench/Workbench";

function wsBadgeClass(status: WsStatus): string {
  if (status === "open") return "rsr-badge rsr-badge-ok";
  if (status === "error") return "rsr-badge rsr-badge-err";
  return "rsr-badge rsr-badge-warn";
}

function initialView(): "workbench" | "poc" {
  return window.location.pathname === "/__poc" ? "poc" : "workbench";
}

export function App() {
  const snap = useSyncExternalStore(leafClient.subscribe, leafClient.getSnapshot);
  const t = useMemo(() => createTranslator(snap.locale), [snap.locale]);
  const [view, setView] = useState<"workbench" | "poc">(initialView);

  if (view === "workbench") {
    return (
      <Workbench
        theme={snap.theme}
        t={t}
        onToggleTheme={leafClient.toggleTheme}
        onToggleLocale={leafClient.toggleLocale}
        onOpenPoc={() => setView("poc")}
      />
    );
  }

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
          <button type="button" className="rsr-btn rsr-btn-accent" onClick={() => setView("workbench")}>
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
