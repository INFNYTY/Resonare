import { useState } from "react";
import { CustomSelect } from "../components/CustomSelect";
import { IconChat, IconClose, IconDownload, IconPlus, IconUser } from "../components/Icons";
import type { Translator } from "../i18n";
import { chatStore, type ChatSnapshot } from "../store/chatStore";
import { copyTextSafe } from "../utils/clipboard";

interface ContactsPaneProps {
  snap: ChatSnapshot;
  t: Translator;
}

export function ContactsPane({ snap, t }: ContactsPaneProps) {
  const [showImport, setShowImport] = useState(false);
  const [cardText, setCardText] = useState("");
  const [myCard, setMyCard] = useState("");
  const [busy, setBusy] = useState(false);

  const peerLabel = (pub: string) => {
    const contact = snap.contacts.find((c) => c.leafPub === pub);
    if (contact?.displayName) return contact.displayName;
    const local = snap.leaves.find((l) => l.leafPub === pub);
    if (local?.displayName) return local.displayName;
    if (snap.peerNames[pub]) return snap.peerNames[pub];
    return pub.slice(0, 14);
  };

  const serverLabel = (serverId: string | undefined) => {
    if (!serverId) return "";
    const srv = snap.servers.find((s) => s.serverId === serverId);
    return srv?.hostServer ?? serverId.slice(0, 8);
  };

  const handleImport = async () => {
    if (!cardText.trim() || !snap.activeServerId) return;
    setBusy(true);
    try {
      await chatStore.importContactCard(snap.activeServerId, cardText.trim());
      setCardText("");
      setShowImport(false);
      chatStore.showToast(t("toast.contactSaved"));
    } catch (err) {
      chatStore.showError(err);
    } finally {
      setBusy(false);
    }
  };

  const handleShareMyCard = async () => {
    if (!snap.activeServerId || !snap.activeLeafPub) return;
    try {
      const card = await chatStore.exportContactCard(snap.activeServerId, snap.activeLeafPub, "");
      setMyCard(card);
      const ok = await copyTextSafe(card);
      chatStore.showToast(ok ? t("common.copied") : t("common.copyFailed"));
    } catch (err) {
      chatStore.showError(err);
    }
  };

  return (
    <div className="app-stream app-pane-enter">
      <div className="app-pane-wrap">
        <div className="app-pane-intro">
          <div>
            <h2 className="app-pane-heading">{t("tabs.contacts")}</h2>
            <p className="app-pane-sub">{t("contactsPane.subtitle")}</p>
          </div>
          <div className="app-row" style={{ gap: 6 }}>
            {snap.leaves.length > 1 && (
              <CustomSelect
                variant="pill"
                value={snap.activeLeafPub}
                options={snap.leaves.map((l) => ({ value: l.leafPub, label: l.displayName, meta: l.label }))}
                onChange={chatStore.setActiveLeaf}
                title={t("contactsPane.callsign")}
              />
            )}
            <button type="button" className="rsr-btn app-btn-sm" onClick={() => void handleShareMyCard()} disabled={!snap.activeServerId || !snap.activeLeafPub}>
              <IconDownload size={14} />
              <span>{t("contactsPane.shareMyCard")}</span>
            </button>
            <button type="button" className="rsr-btn rsr-btn-accent app-btn-sm" onClick={() => setShowImport((v) => !v)}>
              {showImport ? <IconClose size={14} /> : <IconPlus size={14} />}
              <span>{t("contactsModal.importCard")}</span>
            </button>
          </div>
        </div>

        {showImport && (
          <section className="app-card-panel app-reveal">
            <div className="app-inspector-label">{t("contactsModal.importCard")}</div>
            <textarea
              className="app-textarea rsr-mono"
              rows={3}
              value={cardText}
              onChange={(e) => setCardText(e.target.value)}
              placeholder={t("contactsModal.cardPlaceholder")}
            />
            <div className="app-row" style={{ justifyContent: "flex-end" }}>
              <button type="button" className="rsr-btn app-btn-sm" onClick={() => setShowImport(false)}>
                {t("common.cancel")}
              </button>
              <button
                type="button"
                className="rsr-btn rsr-btn-accent app-btn-sm"
                disabled={!cardText.trim() || !snap.activeServerId || busy}
                onClick={() => void handleImport()}
              >
                {t("contactsModal.importCard")}
              </button>
            </div>
          </section>
        )}

        {myCard && (
          <section className="app-card-panel app-reveal">
            <div className="app-between">
              <span className="app-inspector-label">{t("identityModal.cardResult")}</span>
              <div className="app-row" style={{ gap: 6 }}>
                <button
                  type="button"
                  className="rsr-btn app-btn-sm"
                  onClick={() => {
                    void copyTextSafe(myCard).then((ok) =>
                      chatStore.showToast(ok ? t("common.copied") : t("common.copyFailed")),
                    );
                  }}
                >
                  {t("common.copy")}
                </button>
                <button type="button" className="rsr-btn app-icon-round" onClick={() => setMyCard("")} aria-label={t("common.close")}>
                  <IconClose size={14} />
                </button>
              </div>
            </div>
            <textarea className="app-textarea rsr-mono" rows={2} readOnly value={myCard} />
          </section>
        )}

        {snap.pendingDMRequests.length > 0 && (
          <section className="app-settings-group">
            <div className="app-group-heading">{t("contactsModal.pending")}</div>
            <div className="app-list-card">
              {snap.pendingDMRequests.map((req) => {
                const name = req.initiatorName || peerLabel(req.initiatorLeaf);
                const host = serverLabel(req.serverId);
                return (
                  <div key={`${req.serverId ?? ""}:${req.channelId}`} className="app-list-row">
                    <div className="app-avatar app-avatar-sm">{name.slice(0, 1).toUpperCase()}</div>
                    <div className="app-list-row-main">
                      <div className="app-list-row-title">{name}</div>
                      <div className="app-list-row-sub">
                        {t("contactsPane.dmRequest")}
                        {host ? ` · ${t("contactsPane.serverHost", { host })}` : ""}
                      </div>
                    </div>
                    <div className="app-row" style={{ gap: 4 }}>
                      <button type="button" className="rsr-btn rsr-btn-accent app-btn-sm" onClick={() => void chatStore.acceptDM(req).catch(chatStore.showError)}>
                        {t("contactsModal.accept")}
                      </button>
                      <button type="button" className="rsr-btn app-btn-sm" onClick={() => void chatStore.rejectDM(req, false).catch(chatStore.showError)}>
                        {t("contactsModal.reject")}
                      </button>
                      <button type="button" className="rsr-btn app-btn-sm" onClick={() => void chatStore.rejectDM(req, true).catch(chatStore.showError)}>
                        {t("contactsModal.silentReject")}
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          </section>
        )}

        <section className="app-settings-group">
          <div className="app-group-heading">{t("contactsModal.list")}</div>
          {snap.contacts.length === 0 ? (
            <div className="app-card-panel app-empty-compact">
              <IconUser size={28} />
              <span>{t("contactsPane.empty")}</span>
            </div>
          ) : (
            <div className="app-list-card">
              {snap.contacts.map((c) => {
                const name = c.displayName || c.leafPub.slice(0, 10);
                return (
                  <div key={c.leafPub} className="app-list-row">
                    <div className="app-avatar">{name.slice(0, 1).toUpperCase()}</div>
                    <div className="app-list-row-main">
                      <div className="app-list-row-title">{name}</div>
                      <div className="app-list-row-sub rsr-mono">{c.leafPub.slice(0, 18)}</div>
                    </div>
                    <button
                      type="button"
                      className="rsr-btn rsr-btn-accent app-btn-sm"
                      onClick={() => void chatStore.requestDM(snap.activeServerId, c.leafPub).catch(chatStore.showError)}
                    >
                      <IconChat size={14} />
                      <span>{t("contactsModal.startDM")}</span>
                    </button>
                  </div>
                );
              })}
            </div>
          )}
        </section>
      </div>
    </div>
  );
}
