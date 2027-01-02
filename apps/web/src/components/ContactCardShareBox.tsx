import type { Translator } from "../i18n";
import { chatStore } from "../store/chatStore";
import { copyTextSafe } from "../utils/clipboard";
import { IconClose } from "./Icons";

interface ContactCardShareBoxProps {
  card: string;
  displayName?: string;
  leafPub?: string;
  hostServer?: string;
  t: Translator;
  onClose?: () => void;
}

export function ContactCardShareBox({
  card,
  displayName,
  leafPub,
  hostServer,
  t,
  onClose,
}: ContactCardShareBoxProps) {
  return (
    <section className="app-card-panel app-qsl-share-box app-reveal">
      <div className="app-between">
        <span className="app-inspector-label">{t("qslCard.title")}</span>
        <div className="app-row" style={{ gap: 6 }}>
          <button
            type="button"
            className="rsr-btn rsr-btn-accent app-btn-sm"
            onClick={() => {
              void copyTextSafe(card).then((ok) =>
                chatStore.showToast(ok ? t("common.copied") : t("common.copyFailed")),
              );
            }}
          >
            {t("common.copy")}
          </button>
          {onClose && (
            <button type="button" className="rsr-btn app-icon-round" onClick={onClose} aria-label={t("common.close")}>
              <IconClose size={14} />
            </button>
          )}
        </div>
      </div>

      {(displayName || hostServer || leafPub) && (
        <div className="app-qsl-meta">
          {displayName && <span className="rsr-badge">{displayName}</span>}
          {hostServer && <span className="rsr-badge">{hostServer}</span>}
          {leafPub && <span className="rsr-mono app-muted" style={{ fontSize: 11 }}>{leafPub.slice(0, 14)}</span>}
        </div>
      )}

      <div className="app-muted" style={{ fontSize: 12, lineHeight: 1.55 }}>
        {t("qslCard.whatItIs")}
      </div>

      <textarea className="app-textarea rsr-mono" rows={3} readOnly value={card} />

      <div className="app-qsl-steps">
        <div className="app-qsl-steps-title">{t("qslCard.howToUseTitle")}</div>
        <div>1. {t("qslCard.step1")}</div>
        <div>2. {t("qslCard.step2")}</div>
        <div>3. {t("qslCard.step3")}</div>
        <div className="app-muted" style={{ marginTop: 4 }}>{t("qslCard.selfTestTip")}</div>
      </div>
    </section>
  );
}
