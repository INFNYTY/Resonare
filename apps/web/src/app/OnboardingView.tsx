import { useState } from "react";
import { IconBack, IconChevronRight, IconGlobe, IconMoon, IconSun } from "../components/Icons";
import { Logo } from "../components/Logo";
import { StepDeck } from "../components/StepDeck";
import { usePresence } from "../hooks/usePresence";
import type { Translator } from "../i18n";
import { chatStore, type ChatSnapshot } from "../store/chatStore";

interface OnboardingProps {
  snap: ChatSnapshot;
  t: Translator;
}

export function OnboardingView({ snap, t }: OnboardingProps) {
  const hasIdentity = snap.roots.length > 0 && snap.leaves.length > 0;
  const [step, setStep] = useState<number>(hasIdentity ? 1 : 0);
  const [dir, setDir] = useState<"forward" | "backward">("forward");
  const [displayName, setDisplayName] = useState(snap.leaves[0]?.displayName ?? "");
  const [rootLabel, setRootLabel] = useState(snap.roots[0]?.label ?? "");
  const [leafLabel, setLeafLabel] = useState(snap.leaves[0]?.label ?? "");
  const [showAdvId, setShowAdvId] = useState(false);
  const [inviteCode, setInviteCode] = useState("");
  const [wsUrl, setWsUrl] = useState("");
  const [showAdvServer, setShowAdvServer] = useState(false);
  const [busy, setBusy] = useState(false);
  const advIdPresence = usePresence(showAdvId, 160);
  const advServerPresence = usePresence(showAdvServer, 160);

  const firstRoot = snap.roots[0];
  const firstLeaf = snap.leaves[0];
  const noAssignedLicense = Boolean(
    snap.authEnabled && snap.currentUser && snap.currentUser.role !== "admin" && snap.roots.length === 0,
  );

  const goStep = (next: number) => {
    setDir(next > step ? "forward" : "backward");
    setStep(next);
  };

  const handleContinueProfile = async () => {
    if (noAssignedLicense) return;
    const cleanName = displayName.trim() || "Resonare";
    setBusy(true);
    try {
      let root = firstRoot;
      if (!root) {
        root = await chatStore.createRoot(rootLabel.trim() || t("identityModal.defaultRootLabel"));
      }
      if (!firstLeaf) {
        await chatStore.createLeaf(root.rootPub, leafLabel.trim() || t("identityModal.defaultLeafLabel"), cleanName);
      } else if (cleanName !== firstLeaf.displayName && snap.activeServerId) {
        await chatStore.updateProfile(snap.activeServerId, firstLeaf.leafPub, cleanName);
      }
      goStep(1);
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
          <div className="app-row" style={{ gap: 10 }}>
            <Logo size={34} />
            <span className="app-onboarding-brand">{t("brand.name")}</span>
          </div>
          <div className="app-row" style={{ gap: 6, flexWrap: "wrap", justifyContent: "flex-end" }}>
            {snap.authEnabled && snap.authenticated && (
              <>
                {snap.currentUser?.username && (
                  <span className="rsr-mono" style={{ fontSize: 12, color: "var(--rsr-text-secondary)", padding: "0 6px" }}>
                    {snap.currentUser.username}
                  </span>
                )}
                <button type="button" className="rsr-btn app-btn-sm" onClick={() => void chatStore.logout()}>
                  {t("auth.logout")}
                </button>
              </>
            )}
            <button type="button" className="rsr-btn app-btn-sm" onClick={chatStore.toggleLocale}>
              <IconGlobe size={14} />
              <span>{t("wb.locale.switch")}</span>
            </button>
            {(!snap.shellSettings?.shell || snap.shellSettings.mode === "remote") && (
              <button
                type="button"
                className="rsr-btn app-btn-sm"
                onClick={() => chatStore.setShowStationConnect(true)}
              >
                {t("stationConnect.switchBtn")}
              </button>
            )}
            <button
              type="button"
              className="rsr-btn app-btn-sm"
              onClick={chatStore.toggleTheme}
              data-tooltip={snap.theme === "light" ? t("wb.theme.toDark") : t("wb.theme.toLight")}
            >
              {snap.theme === "light" ? <IconMoon size={14} /> : <IconSun size={14} />}
            </button>
          </div>
        </div>

        <StepDeck
          stepIndex={step}
          direction={dir}
          totalSteps={2}
          stepLabels={[t("onboarding.stepLabelProfile"), t("onboarding.stepLabelServer")]}
        >
          {step === 0 ? (
            <div className="app-wizard-slide">
              <div className="app-wizard-head">
                <h1 className="app-wizard-title">{t("onboarding.slide1Title")}</h1>
                <p className="app-wizard-desc">{t("onboarding.slide1Desc")}</p>
              </div>

              <div className="app-field">
                <label className="app-label">{t("onboarding.leafDisplay")}</label>
                <input
                  className="app-input app-input-lg"
                  value={displayName}
                  onChange={(e) => setDisplayName(e.target.value)}
                  placeholder={t("onboarding.leafDisplayPlaceholder")}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" && !busy) void handleContinueProfile();
                  }}
                />
              </div>

              <button
                type="button"
                className="app-disclosure-btn"
                onClick={() => setShowAdvId((prev) => !prev)}
              >
                <IconChevronRight size={14} className={showAdvId ? "app-chevron-down" : ""} />
                <span>{t("onboarding.advancedIdentity")}</span>
              </button>

              {advIdPresence.mounted && (
                <div className={`app-disclosure-panel ${advIdPresence.state === "exit" ? "app-reveal-exit" : ""}`}>
                  <div className="app-field">
                    <label className="app-label">{t("onboarding.rootLabel")}</label>
                    <input
                      className="app-input"
                      value={rootLabel}
                      onChange={(e) => setRootLabel(e.target.value)}
                      placeholder={t("onboarding.rootPlaceholder")}
                      disabled={Boolean(firstRoot)}
                    />
                  </div>
                  <div className="app-field">
                    <label className="app-label">{t("onboarding.leafLabel")}</label>
                    <input
                      className="app-input"
                      value={leafLabel}
                      onChange={(e) => setLeafLabel(e.target.value)}
                      placeholder={t("onboarding.leafLabelPlaceholder")}
                      disabled={Boolean(firstLeaf)}
                    />
                  </div>
                </div>
              )}

              {noAssignedLicense && (
                <div className="app-empty-card" style={{ margin: 0, textAlign: "left" }}>
                  {t("onboarding.noLicenseAssigned")}
                </div>
              )}

              <button
                type="button"
                className="rsr-btn rsr-btn-accent app-btn-lg"
                disabled={busy || noAssignedLicense}
                onClick={() => void handleContinueProfile()}
              >
                {t("onboarding.continueBtn")}
              </button>

              <div className="app-wizard-foot">
                <span>{t("onboarding.restoreHint")}</span>
                <button type="button" className="app-link-btn app-link-accent" onClick={() => chatStore.setModal("backup")}>
                  {t("onboarding.restoreAction")}
                </button>
              </div>
            </div>
          ) : (
            <div className="app-wizard-slide">
              <div className="app-wizard-head">
                <h1 className="app-wizard-title">{t("onboarding.slide2Title")}</h1>
                <p className="app-wizard-desc">{t("onboarding.slide2Desc")}</p>
              </div>

              {firstLeaf && (
                <div className="app-identity-pill">
                  <span className="app-avatar app-avatar-sm app-avatar-self">
                    {(displayName.trim() || firstLeaf.displayName).slice(0, 1).toUpperCase()}
                  </span>
                  <span className="app-identity-pill-name">{displayName.trim() || firstLeaf.displayName}</span>
                  <span className="rsr-mono app-identity-pill-id">{firstLeaf.leafPub.slice(0, 10)}</span>
                </div>
              )}

              <div className="app-field">
                <label className="app-label">{t("onboarding.inviteCode")}</label>
                <textarea
                  className="app-textarea rsr-mono"
                  rows={3}
                  value={inviteCode}
                  onChange={(e) => setInviteCode(e.target.value)}
                  placeholder="RSON-INVITE-2:..."
                />
              </div>

              <button
                type="button"
                className="app-disclosure-btn"
                onClick={() => setShowAdvServer((prev) => !prev)}
              >
                <IconChevronRight size={14} className={showAdvServer ? "app-chevron-down" : ""} />
                <span>{t("onboarding.advancedServer")}</span>
              </button>

              {advServerPresence.mounted && (
                <div className={`app-disclosure-panel ${advServerPresence.state === "exit" ? "app-reveal-exit" : ""}`}>
                  <div className="app-field">
                    <label className="app-label">{t("onboarding.wsUrl")}</label>
                    <input
                      className="app-input"
                      value={wsUrl}
                      onChange={(e) => setWsUrl(e.target.value)}
                      placeholder={t("onboarding.wsPlaceholder")}
                    />
                  </div>
                </div>
              )}

              <div className="app-wizard-actions">
                <button type="button" className="rsr-btn app-btn-lg" onClick={() => goStep(0)}>
                  <IconBack size={16} />
                  <span>{t("common.back")}</span>
                </button>
                <button
                  type="button"
                  className="rsr-btn rsr-btn-accent app-btn-lg"
                  style={{ flex: 1 }}
                  disabled={!firstRoot || !inviteCode.trim() || busy}
                  onClick={() => void handleConnect()}
                >
                  {t("onboarding.connect")}
                </button>
              </div>
            </div>
          )}
        </StepDeck>
      </div>
    </div>
  );
}
