import { useState } from "react";
import { Logo } from "../components/Logo";
import type { Translator } from "../i18n";
import { chatStore, type ChatSnapshot } from "../store/chatStore";

interface OnboardingProps {
  snap: ChatSnapshot;
  t: Translator;
}

export function OnboardingView({ snap, t }: OnboardingProps) {
  const [rootLabel, setRootLabel] = useState("");
  const [leafLabel, setLeafLabel] = useState("");
  const [leafDisplay, setLeafDisplay] = useState("");
  const [inviteCode, setInviteCode] = useState("");
  const [wsUrl, setWsUrl] = useState("");
  const [busy, setBusy] = useState(false);

  const firstRoot = snap.roots[0];
  const firstLeaf = snap.leaves[0];

  const handleCreateRoot = async () => {
    setBusy(true);
    try {
      await chatStore.createRoot(rootLabel.trim() || "Primary");
      setRootLabel("");
    } catch (err) {
      chatStore.showError(err);
    } finally {
      setBusy(false);
    }
  };

  const handleCreateLeaf = async () => {
    if (!firstRoot) return;
    setBusy(true);
    try {
      await chatStore.createLeaf(
        firstRoot.rootPub,
        leafLabel.trim() || "main",
        leafDisplay.trim() || "Resonare",
      );
      setLeafLabel("");
      setLeafDisplay("");
    } catch (err) {
      chatStore.showError(err);
    } finally {
      setBusy(false);
    }
  };

  const handleConnect = async () => {
    if (!firstRoot || !inviteCode.trim()) return;
    setBusy(true);
    try {
      await chatStore.connectWithInvite(firstRoot.rootPub, inviteCode.trim(), wsUrl.trim());
    } catch (err) {
      chatStore.showError(err);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="app-onboarding">
      <div className="app-onboarding-card">
        <div className="app-between">
          <div className="app-row">
            <Logo size={36} />
            <div>
              <h1 className="app-modal-title">{t("onboarding.title")}</h1>
              <div style={{ fontSize: 12.5, color: "var(--rsr-text-muted)" }}>{t("brand.name")}</div>
            </div>
          </div>
          <div className="app-row">
            <button type="button" className="rsr-btn app-btn-sm" onClick={chatStore.toggleLocale}>
              {t("wb.locale.switch")}
            </button>
            <button type="button" className="rsr-btn app-btn-sm" onClick={chatStore.toggleTheme}>
              {snap.theme === "light" ? t("wb.theme.toDark") : t("wb.theme.toLight")}
            </button>
          </div>
        </div>

        <p style={{ margin: 0, fontSize: 13.5, color: "var(--rsr-text-secondary)" }}>
          {t("onboarding.subtitle")}
        </p>

        <section className="app-inspector-section">
          <div className="app-inspector-label">{t("onboarding.stepRoot")}</div>
          {firstRoot ? (
            <div className="rsr-badge rsr-badge-ok">
              {firstRoot.label} · <span className="rsr-mono">{firstRoot.rootPub.slice(0, 12)}</span>
            </div>
          ) : (
            <div className="app-row">
              <input
                className="app-input"
                style={{ flex: 1 }}
                value={rootLabel}
                onChange={(e) => setRootLabel(e.target.value)}
                placeholder={t("onboarding.rootPlaceholder")}
              />
              <button type="button" className="rsr-btn rsr-btn-accent" disabled={busy} onClick={() => void handleCreateRoot()}>
                {t("onboarding.createRoot")}
              </button>
            </div>
          )}
        </section>

        <section className="app-inspector-section" style={{ opacity: firstRoot ? 1 : 0.55 }}>
          <div className="app-inspector-label">{t("onboarding.stepLeaf")}</div>
          {firstLeaf ? (
            <div className="rsr-badge rsr-badge-ok">
              {firstLeaf.displayName} · <span className="rsr-mono">{firstLeaf.leafPub.slice(0, 12)}</span>
            </div>
          ) : (
            <>
              <div className="app-row">
                <input
                  className="app-input"
                  style={{ flex: 1 }}
                  value={leafLabel}
                  onChange={(e) => setLeafLabel(e.target.value)}
                  placeholder={t("onboarding.leafLabelPlaceholder")}
                  disabled={!firstRoot}
                />
                <input
                  className="app-input"
                  style={{ flex: 1 }}
                  value={leafDisplay}
                  onChange={(e) => setLeafDisplay(e.target.value)}
                  placeholder={t("onboarding.leafDisplayPlaceholder")}
                  disabled={!firstRoot}
                />
              </div>
              <button
                type="button"
                className="rsr-btn rsr-btn-accent"
                disabled={!firstRoot || busy}
                onClick={() => void handleCreateLeaf()}
              >
                {t("onboarding.createLeaf")}
              </button>
            </>
          )}
        </section>

        <section className="app-inspector-section" style={{ opacity: firstRoot && firstLeaf ? 1 : 0.55 }}>
          <div className="app-inspector-label">{t("onboarding.stepInvite")}</div>
          <textarea
            className="app-textarea rsr-mono"
            rows={2}
            value={inviteCode}
            onChange={(e) => setInviteCode(e.target.value)}
            placeholder={t("onboarding.inviteCode")}
            disabled={!firstRoot || !firstLeaf}
          />
          <input
            className="app-input"
            value={wsUrl}
            onChange={(e) => setWsUrl(e.target.value)}
            placeholder={t("onboarding.wsPlaceholder")}
            disabled={!firstRoot || !firstLeaf}
          />
          <button
            type="button"
            className="rsr-btn rsr-btn-accent"
            disabled={!firstRoot || !firstLeaf || !inviteCode.trim() || busy}
            onClick={() => void handleConnect()}
          >
            {t("onboarding.connect")}
          </button>
        </section>

        <div className="app-between" style={{ fontSize: 12.5, color: "var(--rsr-text-muted)" }}>
          <span>{t("onboarding.restoreHint")}</span>
          <button type="button" className="rsr-btn app-btn-sm" onClick={() => chatStore.setModal("backup")}>
            {t("onboarding.restoreAction")}
          </button>
        </div>
      </div>
    </div>
  );
}