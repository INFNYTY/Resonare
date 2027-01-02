import { useState } from "react";
import type { Translator } from "../i18n";
import { Logo } from "./Logo";

interface WindowTitleBarProps {
  t: Translator;
}

export function WindowTitleBar({ t }: WindowTitleBarProps) {
  const [maximized, setMaximized] = useState(false);

  const post = async (path: string) => {
    try {
      const res = await fetch(path, { method: "POST" });
      if (path.endsWith("toggle-maximize") && res.ok) {
        const data = (await res.json()) as { maximized?: boolean };
        if (typeof data.maximized === "boolean") {
          setMaximized(data.maximized);
        }
      }
    } catch {
      void 0;
    }
  };

  return (
    <header
      className="app-titlebar"
      onDoubleClick={(e) => {
        if ((e.target as HTMLElement).closest("button")) return;
        void post("/_shell/window/toggle-maximize");
      }}
    >
      <div className="app-titlebar-left">
        <Logo size={16} />
        <span className="app-titlebar-name">{t("brand.name")}</span>
      </div>
      <div className="app-titlebar-controls">
        <button
          type="button"
          className="app-win-btn"
          aria-label={t("window.minimize")}
          onClick={() => void post("/_shell/window/minimize")}
        >
          <svg width="11" height="11" viewBox="0 0 12 12" fill="none" aria-hidden="true">
            <line x1="2" y1="6" x2="10" y2="6" stroke="currentColor" strokeWidth="1.3" strokeLinecap="round" />
          </svg>
        </button>
        <button
          type="button"
          className="app-win-btn"
          aria-label={maximized ? t("window.restore") : t("window.maximize")}
          onClick={() => void post("/_shell/window/toggle-maximize")}
        >
          {maximized ? (
            <svg width="11" height="11" viewBox="0 0 12 12" fill="none" aria-hidden="true">
              <rect x="2" y="4" width="6" height="6" rx="1" stroke="currentColor" strokeWidth="1.2" />
              <path d="M4 4V2.8A.8.8 0 0 1 4.8 2H9.2A.8.8 0 0 1 10 2.8V7.2A.8.8 0 0 1 9.2 8H8" stroke="currentColor" strokeWidth="1.2" />
            </svg>
          ) : (
            <svg width="11" height="11" viewBox="0 0 12 12" fill="none" aria-hidden="true">
              <rect x="2.2" y="2.2" width="7.6" height="7.6" rx="1.1" stroke="currentColor" strokeWidth="1.2" />
            </svg>
          )}
        </button>
        <button
          type="button"
          className="app-win-btn app-win-btn-close"
          aria-label={t("window.close")}
          onClick={() => void post("/_shell/window/close")}
        >
          <svg width="11" height="11" viewBox="0 0 12 12" fill="none" aria-hidden="true">
            <path d="M2.5 2.5L9.5 9.5M9.5 2.5L2.5 9.5" stroke="currentColor" strokeWidth="1.3" strokeLinecap="round" />
          </svg>
        </button>
      </div>
    </header>
  );
}
