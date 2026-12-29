import { CustomSelect } from "../components/CustomSelect";
import {
  IconChevronRight,
  IconDownload,
  IconGlobe,
  IconMoon,
  IconPlus,
  IconServer,
  IconShield,
  IconSparkles,
  IconSun,
} from "../components/Icons";
import type { Translator } from "../i18n";
import { chatStore, type ChatSnapshot } from "../store/chatStore";

interface MePaneProps {
  snap: ChatSnapshot;
  t: Translator;
}

export function MePane({ snap, t }: MePaneProps) {
  const activeLeaf = snap.leaves.find((l) => l.leafPub === snap.activeLeafPub) ?? snap.leaves[0];
  const activeServer = snap.servers.find((s) => s.serverId === snap.activeServerId);

  const handlePresence = async (mode: "online" | "invisible" | "offline") => {
    if (!snap.activeServerId) return;
    try {
      await chatStore.setPresence(snap.activeServerId, mode);
    } catch (err) {
      chatStore.showError(err);
    }
  };

  return (
    <div className="app-stream app-pane-enter">
      <div className="app-pane-wrap">
        <section className="app-profile-hero">
          <div className="app-avatar app-avatar-lg app-avatar-self">
            {(activeLeaf?.displayName ?? "R").slice(0, 1).toUpperCase()}
          </div>
          <div className="app-profile-hero-meta">
            <div className="app-profile-hero-name">{activeLeaf?.displayName ?? t("chat.noLeaf")}</div>
            <div className="app-profile-hero-sub">
              <span className={`app-status-dot ${activeServer?.connected ? "app-status-dot-on" : "app-status-dot-off"}`} />
              <span>{activeServer?.hostServer ?? t("nav.offline")}</span>
              {activeLeaf && <span className="rsr-mono">· {activeLeaf.leafPub.slice(0, 10)}</span>}
            </div>
          </div>
          {snap.leaves.length > 1 && (
            <CustomSelect
              variant="pill"
              value={snap.activeLeafPub}
              options={snap.leaves.map((l) => ({ value: l.leafPub, label: l.displayName, meta: l.label }))}
              onChange={chatStore.setActiveLeaf}
              title={t("wb.composer.switchTitle")}
            />
          )}
        </section>

        <section className="app-settings-group">
          <div className="app-group-heading">{t("mePane.appearance")}</div>
          <div className="app-list-card">
            <button type="button" className="app-settings-row" onClick={chatStore.toggleTheme}>
              <span className="app-settings-icon">{snap.theme === "light" ? <IconMoon size={18} /> : <IconSun size={18} />}</span>
              <span className="app-settings-label">{t("mePane.theme")}</span>
              <span className="app-settings-value">{snap.theme === "light" ? t("mePane.themeLight") : t("mePane.themeDark")}</span>
              <IconChevronRight size={16} className="app-settings-chevron" />
            </button>
            <button type="button" className="app-settings-row" onClick={chatStore.toggleLocale}>
              <span className="app-settings-icon"><IconGlobe size={18} /></span>
              <span className="app-settings-label">{t("mePane.language")}</span>
              <span className="app-settings-value">{snap.locale === "zh-CN" ? "中文" : "English"}</span>
              <IconChevronRight size={16} className="app-settings-chevron" />
            </button>
            <button type="button" className="app-settings-row" onClick={() => chatStore.setModal("styles")}>
              <span className="app-settings-icon"><IconSparkles size={18} /></span>
              <span className="app-settings-label">{t("nav.styles")}</span>
              <span className="app-settings-value">{snap.stylePacks.filter((p) => p.enabled).length}</span>
              <IconChevronRight size={16} className="app-settings-chevron" />
            </button>
          </div>
        </section>

        <section className="app-settings-group">
          <div className="app-group-heading">{t("mePane.identity")}</div>
          <div className="app-list-card">
            <button type="button" className="app-settings-row" onClick={() => chatStore.setModal("identity")}>
              <span className="app-settings-icon"><IconShield size={18} /></span>
              <span className="app-settings-label">{t("nav.identities")}</span>
              <span className="app-settings-value">
                {t("mePane.leavesCount", { count: String(snap.leaves.length) })}
              </span>
              <IconChevronRight size={16} className="app-settings-chevron" />
            </button>
            <div className="app-settings-row app-settings-row-static">
              <span className="app-settings-label">{t("identityModal.presence")}</span>
              <div className="app-segmented app-segmented-compact">
                {(["online", "invisible", "offline"] as const).map((mode) => (
                  <button
                    key={mode}
                    type="button"
                    className={`app-seg-btn ${snap.presenceMode === mode ? "app-seg-btn-active" : ""}`}
                    onClick={() => void handlePresence(mode)}
                  >
                    {mode === "online" ? t("identityModal.presenceOnline") : mode === "invisible" ? t("identityModal.presenceInvisible") : t("identityModal.presenceOffline")}
                  </button>
                ))}
              </div>
            </div>
            {snap.mutedLeaves.length > 0 && (
              <button type="button" className="app-settings-row" onClick={() => chatStore.setModal("identity")}>
                <span className="app-settings-label">{t("identityModal.mutes", { count: String(snap.mutedLeaves.length) })}</span>
                <IconChevronRight size={16} className="app-settings-chevron" />
              </button>
            )}
          </div>
        </section>

        <section className="app-settings-group">
          <div className="app-group-heading-row">
            <span className="app-group-heading">{t("mePane.servers")}</span>
            <button type="button" className="app-link-btn app-link-accent" onClick={() => chatStore.setModal("server")}>
              <IconPlus size={13} />
              <span>{t("nav.addServer")}</span>
            </button>
          </div>
          <div className="app-list-card">
            {snap.servers.map((srv) => {
              const active = srv.serverId === snap.activeServerId;
              return (
                <div key={srv.serverId} className={`app-settings-row ${active ? "app-settings-row-active" : ""}`}>
                  <button
                    type="button"
                    className="app-settings-row-btn"
                    onClick={() => void chatStore.selectServer(srv.serverId)}
                  >
                    <span className="app-settings-icon"><IconServer size={18} /></span>
                    <span className="app-settings-label">{srv.hostServer}</span>
                    <span className={`app-status-dot ${srv.connected ? "app-status-dot-on" : "app-status-dot-off"}`} />
                  </button>
                  {!srv.connected && (
                    <button
                      type="button"
                      className="rsr-btn app-btn-sm"
                      onClick={() => void chatStore.reconnectServer(srv.serverId).catch(chatStore.showError)}
                    >
                      {t("poc.reconnect")}
                    </button>
                  )}
                </div>
              );
            })}
          </div>
        </section>

        <section className="app-settings-group">
          <div className="app-group-heading">{t("mePane.data")}</div>
          {!snap.coreEmbedded && !snap.authEnabled && snap.roots.length > 1 && (
            <div className="app-hint-banner">
              <span>{t("station.multiRootHint")}</span>
              <button
                type="button"
                className="rsr-btn app-btn-sm"
                onClick={() => chatStore.setModal("station")}
              >
                {t("station.setupTitle")}
              </button>
            </div>
          )}
          <div className="app-list-card">
            <button type="button" className="app-settings-row" onClick={() => chatStore.setModal("station")}>
              <span className="app-settings-icon"><IconShield size={18} /></span>
              <span className="app-settings-label">{t("station.title")}</span>
              <span className="app-settings-value">
                {snap.coreEmbedded ? t("station.modeEmbedded") : t("station.modeStandalone")}
                {" · "}
                {snap.authEnabled && snap.currentUser ? snap.currentUser.username : t("station.accessUnprotected")}
              </span>
              <IconChevronRight size={16} className="app-settings-chevron" />
            </button>
            <button type="button" className="app-settings-row" onClick={() => chatStore.setModal("backup")}>
              <span className="app-settings-icon"><IconDownload size={18} /></span>
              <span className="app-settings-label">{t("nav.backup")}</span>
              <IconChevronRight size={16} className="app-settings-chevron" />
            </button>
          </div>
        </section>

        {snap.authEnabled && (
          <button
            type="button"
            className="rsr-btn app-btn-danger app-btn-lg"
            onClick={() => void chatStore.logout().catch(chatStore.showError)}
          >
            {t("auth.logout")}
          </button>
        )}
      </div>
    </div>
  );
}
