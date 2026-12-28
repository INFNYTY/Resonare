import { useRef, useState } from "react";
import { CustomSelect } from "../components/CustomSelect";
import { Lightbox } from "../components/Lightbox";
import { Logo } from "../components/Logo";
import { MarkdownText } from "../components/MarkdownText";
import type { Translator } from "../i18n";
import { channelKey, chatStore, type ChannelView, type ChatSnapshot } from "../store/chatStore";
import { CardRenderer } from "../stylepacks/CardRenderer";
import { InspectorDrawer } from "./InspectorDrawer";
import { Modals } from "./Modals";
import { MomentsFeed } from "./MomentsFeed";

interface ChatWorkspaceProps {
  snap: ChatSnapshot;
  t: Translator;
  onOpenWorkbench: () => void;
}

function formatTime(ms: number): string {
  if (!ms) return "";
  const d = new Date(ms);
  return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
}

export function ChatWorkspace({ snap, t, onOpenWorkbench }: ChatWorkspaceProps) {
  const [draft, setDraft] = useState("");
  const [lightboxSrc, setLightboxSrc] = useState<string | null>(null);
  const [uploading, setUploading] = useState(false);
  const fileRef = useRef<HTMLInputElement | null>(null);

  const activeServer = snap.servers.find((s) => s.serverId === snap.activeServerId);
  const serverChannels = snap.channels.filter((c) => c.serverId === snap.activeServerId);
  const activeChannel = snap.activeView === "moments" ? undefined : serverChannels.find((c) => c.channelId === snap.activeChannelId);
  const activeKey = activeChannel ? channelKey(activeChannel.serverId, activeChannel.channelId) : "";
  const messages = activeKey ? snap.messagesByChannel[activeKey] ?? [] : [];
  const members = activeKey ? snap.membersByChannel[activeKey] ?? [] : [];
  const staged = activeChannel ? snap.pendingAttachments.filter((a) => a.channelId === activeChannel.channelId) : [];

  const isDM = activeChannel?.kind === "dm";
  const isPersonal = activeChannel?.kind === "personal";
  const dmDowngraded = Boolean(isDM && activeServer?.policy && !activeServer.policy.dm_e2ee);
  const dmE2EE = Boolean(isDM && !dmDowngraded);

  const leafName = (pub: string) => {
    const local = snap.leaves.find((l) => l.leafPub === pub);
    if (local) return local.displayName;
    const contact = snap.contacts.find((c) => c.leafPub === pub);
    if (contact?.displayName) return contact.displayName;
    return pub.slice(0, 8);
  };

  const myLeafSet = new Set(snap.leaves.map((l) => l.leafPub));
  const activeLeaf = snap.leaves.find((l) => l.leafPub === snap.activeLeafPub);

  const grouped: Array<{ label: string; items: ChannelView[] }> = [
    { label: t("nav.sectionPublic"), items: serverChannels.filter((c) => c.kind === "public") },
    { label: t("nav.sectionPrivate"), items: serverChannels.filter((c) => c.kind === "private") },
    { label: t("nav.sectionDM"), items: serverChannels.filter((c) => c.kind === "dm") },
    { label: t("nav.sectionPersonal"), items: serverChannels.filter((c) => c.kind === "personal") },
  ].filter((g) => g.items.length > 0);

  const handleSend = async () => {
    const text = draft.trim();
    if (!text && staged.length === 0) return;
    setDraft("");
    try {
      await chatStore.sendMessage(text);
    } catch (err) {
      setDraft(text);
      chatStore.showError(err);
    }
  };

  const handleUpload = async (file: File | undefined) => {
    if (!file) return;
    setUploading(true);
    try {
      await chatStore.stageAttachment(file);
    } catch (err) {
      chatStore.showError(err);
    } finally {
      setUploading(false);
      if (fileRef.current) fileRef.current.value = "";
    }
  };

  const shellClasses = [
    "app-shell",
    snap.inspectorOpen && activeChannel ? "app-shell-inspector" : "",
    snap.mobileView === "chat" ? "app-shell-chat" : "",
  ]
    .filter(Boolean)
    .join(" ");

  return (
    <div className={shellClasses}>
      <nav className="app-rail">
        <button type="button" className="app-rail-btn" onClick={onOpenWorkbench} title={t("nav.workbench")}>
          <Logo size={26} />
        </button>

        {snap.servers.map((srv) => (
          <button
            key={srv.serverId}
            type="button"
            className={`app-rail-btn ${srv.serverId === snap.activeServerId ? "app-rail-btn-active" : ""}`}
            onClick={() => void chatStore.selectServer(srv.serverId)}
            title={srv.hostServer}
          >
            {(srv.hostServer || "S").slice(0, 2).toUpperCase()}
            <span className={`app-rail-dot ${srv.connected ? "app-rail-dot-on" : "app-rail-dot-off"}`} />
          </button>
        ))}

        <button type="button" className="app-rail-btn" onClick={() => chatStore.setModal("server")} title={t("nav.addServer")}>
          +
        </button>

        <div className="app-rail-spacer" />

        <button type="button" className="app-rail-btn" onClick={chatStore.toggleLocale} title={t("wb.locale.switch")}>
          {t("wb.locale.switch")}
        </button>
        <button type="button" className="app-rail-btn" onClick={chatStore.toggleTheme} title={snap.theme === "light" ? t("wb.theme.toDark") : t("wb.theme.toLight")}>
          {snap.theme === "light" ? "☾" : "☀"}
        </button>
      </nav>

      <aside className="app-sidebar">
        <div className="app-sidebar-head">
          <div className="app-sidebar-title">
            <span className="app-sidebar-host">{activeServer?.hostServer ?? t("brand.name")}</span>
            <span className="app-sidebar-status">
              {activeServer?.connected ? t("nav.connected") : t("nav.offline")}
            </span>
          </div>
          <button type="button" className="rsr-btn app-icon-btn" onClick={() => chatStore.setModal("channel")} title={t("nav.newChannel")}>
            +
          </button>
        </div>

        <div className="app-sidebar-scroll">
          <div>
            <button
              type="button"
              className={`app-nav-item ${snap.activeView === "moments" ? "app-nav-item-active" : ""}`}
              onClick={() => void chatStore.openMoments()}
            >
              <span className="app-nav-name">{t("nav.moments")}</span>
            </button>
          </div>
          {grouped.length === 0 ? (
            <div style={{ padding: "20px 10px", fontSize: 12.5, color: "var(--rsr-text-muted)" }}>
              {t("nav.noChannels")}
            </div>
          ) : (
            grouped.map((group) => (
              <div key={group.label}>
                <div className="app-nav-group-label">{group.label}</div>
                {group.items.map((ch) => (
                  <button
                    key={ch.channelId}
                    type="button"
                    className={`app-nav-item ${snap.activeView === "channel" && ch.channelId === snap.activeChannelId ? "app-nav-item-active" : ""}`}
                    onClick={() => void chatStore.selectChannel(ch.serverId, ch.channelId)}
                  >
                    <span className="app-nav-name">
                      {ch.kind === "dm" ? "" : "# "}
                      {ch.title || ch.slug}
                    </span>
                    {ch.kind === "private" && <span className="app-nav-badge">{t("wb.nav.privateBadge")}</span>}
                  </button>
                ))}
              </div>
            ))
          )}
        </div>

        <div className="app-sidebar-foot">
          <button type="button" className="rsr-btn app-btn-sm" onClick={() => chatStore.setModal("identity")}>
            {t("nav.identities")}
          </button>
          <button type="button" className="rsr-btn app-btn-sm" onClick={() => chatStore.setModal("contacts")}>
            {t("nav.contacts")}
          </button>
          <button type="button" className="rsr-btn app-btn-sm" onClick={() => chatStore.setModal("styles")}>
            {t("nav.styles")}
          </button>
          <button type="button" className="rsr-btn app-btn-sm" onClick={() => chatStore.setModal("backup")}>
            {t("nav.backup")}
          </button>
        </div>
      </aside>

      <main className="app-stage">
        <header className="app-header">
          <div className="app-header-left">
            <button type="button" className="rsr-btn app-btn-sm app-mobile-only" onClick={() => chatStore.setMobileView("list")}>
              {t("common.back")}
            </button>
            <h1 className="app-header-title">
              {snap.activeView === "moments"
                ? t("moments.title")
                : activeChannel
                  ? `${activeChannel.kind === "dm" ? "" : "# "}${activeChannel.title || activeChannel.slug}`
                  : t("brand.name")}
            </h1>
            {dmE2EE && <span className="app-header-lock">E2EE</span>}
          </div>

          {activeChannel && (
            <div className="app-header-actions">
              <button
                type="button"
                className="rsr-btn app-icon-btn"
                onClick={() =>
                  void chatStore
                    .syncChannel(activeChannel.serverId, activeChannel.channelId)
                    .then((r) => chatStore.showToast(t("toast.synced", { count: String(r.inserted) })))
                    .catch(chatStore.showError)
                }
              >
                {t("chat.sync")}
              </button>
              <button
                type="button"
                className={`rsr-btn app-icon-btn ${snap.inspectorOpen ? "rsr-btn-accent" : ""}`}
                onClick={() => chatStore.setInspectorOpen(!snap.inspectorOpen)}
                title={t("wb.header.details")}
              >
                ⓘ
              </button>
            </div>
          )}
        </header>

        {activeServer && !activeServer.connected && (
          <div className="app-alert-bar app-alert-danger">
            <span>{t("alert.disconnected")}</span>
            <button type="button" className="rsr-btn app-btn-sm" onClick={() => void chatStore.reconnectServer(activeServer.serverId).catch(chatStore.showError)}>
              {t("poc.reconnect")}
            </button>
          </div>
        )}

        {dmDowngraded && (
          <div className="app-alert-bar">
            <span>{t("alert.dmPolicyDowngrade")}</span>
            <button type="button" className="rsr-btn app-btn-sm" onClick={() => chatStore.setAllowPlaintextDM(!snap.allowPlaintextDM)}>
              {t("alert.allowPlaintextOnce")}
            </button>
          </div>
        )}

        {snap.bannedNotice && (
          <div className="app-alert-bar app-alert-danger">
            <span>{t("alert.banned")}</span>
            <button type="button" className="rsr-btn app-btn-sm" onClick={chatStore.dismissBannedNotice}>
              {t("common.close")}
            </button>
          </div>
        )}

        {snap.activeView === "moments" || isPersonal ? (
          <MomentsFeed snap={snap} singleChannel={isPersonal ? activeChannel : undefined} t={t} />
        ) : !activeChannel ? (
          <div className="app-empty">
            <Logo size={48} />
            <strong style={{ color: "var(--rsr-text-primary)" }}>{t("chat.emptyTitle")}</strong>
            <span style={{ fontSize: 13 }}>{t("chat.emptySubtitle")}</span>
          </div>
        ) : (
          <>
            <div className="app-stream">
              <div className="app-stream-inner">
                {messages.length === 0 ? (
                  <div className="app-empty">{t("chat.noMessages")}</div>
                ) : (
                  messages.map((msg) => {
                    const isSelf = myLeafSet.has(msg.senderLeaf);
                    const senderName = leafName(msg.senderLeaf);
                    const replyTarget = msg.replyTo ? messages.find((m) => m.messageId === msg.replyTo) : undefined;
                    return (
                      <div key={msg.messageId || String(msg.channelSeq)} className={`app-msg-row ${isSelf ? "app-msg-row-self" : ""}`}>
                        <div className={`app-avatar ${isSelf ? "app-avatar-self" : ""}`}>
                          {senderName.slice(0, 1).toUpperCase()}
                        </div>
                        <div className={`app-msg-col ${isSelf ? "app-msg-col-self" : ""}`}>
                          <div className="app-msg-meta">
                            <span className="app-msg-sender">{senderName}</span>
                            <span>{formatTime(msg.serverTimeMs)}</span>
                          </div>

                          {msg.retracted ? (
                            <div className={`app-bubble ${isSelf ? "app-bubble-self" : ""}`}>
                              <span className="app-retracted">{t("chat.retracted")}</span>
                            </div>
                          ) : msg.card ? (
                            <CardRenderer
                              card={msg.card}
                              templates={snap.resolvedStyle.cardTemplates}
                              t={t}
                              onAcceptSync={(offerHex) =>
                                void chatStore
                                  .acceptSyncOffer(offerHex)
                                  .then((n) => chatStore.showToast(t("chat.syncDone", { count: String(n) })))
                                  .catch(chatStore.showError)
                              }
                              onSaveContact={(cardText) =>
                                void chatStore
                                  .importContactCard(msg.serverId, cardText)
                                  .then(() => chatStore.showToast(t("toast.contactSaved")))
                                  .catch(chatStore.showError)
                              }
                              onStartDM={(leafPub) => void chatStore.requestDM(msg.serverId, leafPub).catch(chatStore.showError)}
                              onCopy={(val) => {
                                void navigator.clipboard?.writeText(val);
                                chatStore.showToast(t("common.copied"));
                              }}
                              onSendCommand={(val) => void chatStore.sendMessage(val).catch(chatStore.showError)}
                            />
                          ) : (
                            <div className={`app-bubble ${isSelf ? "app-bubble-self" : ""} ${msg.targetLeaf ? "app-bubble-directed" : ""}`}>
                              {msg.targetLeaf && <span className="app-directed-pill">{t("chat.directedLabel")}</span>}
                              {replyTarget && (
                                <div className="app-reply-ref">
                                  {leafName(replyTarget.senderLeaf)}: {replyTarget.text.slice(0, 60)}
                                </div>
                              )}
                              {msg.text && <MarkdownText text={msg.text} />}
                              {msg.attachmentIds && msg.attachmentIds.length > 0 && (
                                <div className="app-bubble-media">
                                  {msg.attachmentIds.map((oid) => {
                                    const url = chatStore.mediaDownloadURL(msg.serverId, msg.channelId, oid, activeChannel.leafPub);
                                    return (
                                      <img
                                        key={oid}
                                        src={url}
                                        alt={t("chat.imageAlt")}
                                        className="app-bubble-img"
                                        loading="lazy"
                                        onClick={() => setLightboxSrc(url)}
                                      />
                                    );
                                  })}
                                </div>
                              )}
                            </div>
                          )}

                          {!msg.retracted && (
                            <div className="app-msg-actions">
                              <button type="button" className="app-link-btn" onClick={() => chatStore.setReplyTo(msg)}>
                                {t("chat.reply")}
                              </button>
                              {!isSelf && !isDM && (
                                <button type="button" className="app-link-btn" onClick={() => chatStore.setDirectedTarget(msg.senderLeaf)}>
                                  {t("chat.directed")}
                                </button>
                              )}
                              {isSelf && (
                                <button type="button" className="app-link-btn" onClick={() => void chatStore.retractMessage(msg).catch(chatStore.showError)}>
                                  {t("chat.retract")}
                                </button>
                              )}
                            </div>
                          )}
                        </div>
                      </div>
                    );
                  })
                )}
              </div>
            </div>

            <div className="app-composer-wrap">
              <div className="app-composer">
                {(snap.replyTo || snap.directedTargetLeaf) && (
                  <div className="app-composer-chips">
                    {snap.replyTo && (
                      <span className="app-chip">
                        {t("chat.replyingTo", { text: snap.replyTo.text.slice(0, 32) })}
                        <button type="button" className="app-link-btn" onClick={() => chatStore.setReplyTo(null)}>×</button>
                      </span>
                    )}
                    {snap.directedTargetLeaf && (
                      <span className="app-chip">
                        {t("chat.directedTo", { leaf: leafName(snap.directedTargetLeaf) })}
                        <button type="button" className="app-link-btn" onClick={() => chatStore.setDirectedTarget("")}>×</button>
                      </span>
                    )}
                  </div>
                )}

                {staged.length > 0 && (
                  <div className="app-staged-grid">
                    {staged.map((att) => (
                      <div key={att.objectId} className="app-staged-item">
                        <img src={att.previewUrl} alt={t("chat.imageAlt")} className="app-staged-img" />
                        <button
                          type="button"
                          className="app-staged-remove"
                          onClick={() => chatStore.removePendingAttachment(att.objectId)}
                        >
                          ×
                        </button>
                      </div>
                    ))}
                  </div>
                )}

                <textarea
                  className="app-composer-input"
                  value={draft}
                  onChange={(e) => setDraft(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" && !e.shiftKey) {
                      e.preventDefault();
                      void handleSend();
                    }
                  }}
                  placeholder={t("chat.composerPlaceholder", { leaf: activeLeaf?.displayName ?? t("chat.noLeaf") })}
                />

                <div className="app-composer-bar">
                  <div className="app-composer-tools">
                    <CustomSelect
                      variant="pill"
                      placement="up"
                      value={snap.activeLeafPub}
                      options={snap.leaves.map((l) => {
                        const joined = members.some((m) => m.leafPub === l.leafPub);
                        return {
                          value: l.leafPub,
                          label: l.displayName,
                          meta: activeChannel?.kind === "public" && !joined ? t("chat.personaUnjoined") : undefined,
                        };
                      })}
                      onChange={chatStore.setActiveLeaf}
                      title={t("wb.composer.switchTitle")}
                    />
                    <input
                      ref={fileRef}
                      type="file"
                      accept="image/*"
                      style={{ display: "none" }}
                      onChange={(e) => void handleUpload(e.target.files?.[0])}
                    />
                    <button type="button" className="rsr-btn app-btn-sm" disabled={uploading} onClick={() => fileRef.current?.click()}>
                      {uploading ? t("chat.uploading") : t("chat.attach")}
                    </button>
                    {!isDM && (
                      <button
                        type="button"
                        className="rsr-btn app-btn-sm"
                        onClick={() => void chatStore.issueSyncOffer(snap.directedTargetLeaf).catch(chatStore.showError)}
                      >
                        {t("chat.syncOfferBtn")}
                      </button>
                    )}
                  </div>
                  <button type="button" className="rsr-btn rsr-btn-accent app-btn-sm" disabled={!draft.trim() && staged.length === 0} onClick={() => void handleSend()}>
                    {t("chat.send")}
                  </button>
                </div>
              </div>
            </div>
          </>
        )}
      </main>

      <InspectorDrawer snap={snap} server={activeServer} channel={activeChannel} members={members} t={t} />
      <Modals snap={snap} t={t} />
      <Lightbox
        src={lightboxSrc}
        alt={t("chat.imageAlt")}
        closeLabel={t("common.close")}
        onClose={() => setLightboxSrc(null)}
      />
      {snap.toast && <div className="app-toast">{snap.toast}</div>}
    </div>
  );
}