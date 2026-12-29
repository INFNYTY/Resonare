import { useState } from "react";
import { IconClose } from "./Icons";
import type { Translator } from "../i18n";
import { chatStore, type AppNotice } from "../store/chatStore";

interface NoticeStackProps {
  notices: AppNotice[];
  t: Translator;
}

export function NoticeStack({ notices, t }: NoticeStackProps) {
  const [expanded, setExpanded] = useState<Record<number, boolean>>({});

  if (notices.length === 0) return null;

  return (
    <div className="app-notice-stack" aria-live="polite">
      {notices.map((n) => {
        const isOpen = Boolean(expanded[n.id]);
        return (
          <div
            key={n.id}
            role={n.kind === "error" ? "alert" : "status"}
            className={`app-notice app-notice-${n.kind}`}
            onMouseEnter={() => chatStore.pauseNoticeTimer(n.id)}
            onMouseLeave={() => chatStore.resumeNoticeTimer(n.id)}
          >
            <span className="app-notice-dot" aria-hidden="true" />
            <div className="app-notice-body">
              <div className="app-notice-msg">{n.message}</div>
              {(n.detail || n.onRetry) && (
                <div className="app-notice-actions">
                  {n.onRetry && (
                    <button
                      type="button"
                      className="rsr-btn app-btn-sm"
                      onClick={() => {
                        chatStore.dismissNotice(n.id);
                        n.onRetry?.();
                      }}
                    >
                      {t("notice.retry")}
                    </button>
                  )}
                  {n.detail && (
                    <button
                      type="button"
                      className="app-link-btn app-link-accent"
                      onClick={() =>
                        setExpanded((prev) => ({ ...prev, [n.id]: !prev[n.id] }))
                      }
                    >
                      {isOpen ? t("notice.hideDetails") : t("notice.details")}
                    </button>
                  )}
                </div>
              )}
              {n.detail && isOpen && (
                <pre className="app-notice-detail rsr-mono">{n.detail}</pre>
              )}
            </div>
            <button
              type="button"
              className="app-notice-close"
              aria-label={t("common.close")}
              onClick={() => chatStore.dismissNotice(n.id)}
            >
              <IconClose size={14} />
            </button>
          </div>
        );
      })}
    </div>
  );
}
