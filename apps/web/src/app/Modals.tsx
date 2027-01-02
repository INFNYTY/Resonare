import { useEffect, useState } from "react";
import { copyTextSafe } from "../utils/clipboard";
import { ContactCardShareBox } from "../components/ContactCardShareBox";
import { CustomSelect } from "../components/CustomSelect";
import {
  IconBack,
  IconCheck,
  IconChevronRight,
  IconClose,
  IconHash,
  IconLock,
  IconShield,
} from "../components/Icons";
import { StepDeck } from "../components/StepDeck";
import { useLastValue, usePresence } from "../hooks/usePresence";
import type { Translator } from "../i18n";
import {
  chatStore,
  isOwnPersonalChannel,
  resolveChannelOwner,
  type ChatSnapshot,
} from "../store/chatStore";
import { OFFICIAL_PACK_ID } from "../stylepacks/builtins";
import { isValidCardTemplate } from "../stylepacks/resolver";
import { SINGULAR_SLOTS, type SingularSlotName, type StylePackManifest } from "../stylepacks/types";

import { CardComposerModal } from "./CardComposerModal";
import { StationAuthModal } from "./StationAuthModal";

interface ModalsProps {
  snap: ChatSnapshot;
  t: Translator;
}

function slugifyTitle(input: string): string {
  return input
    .toLowerCase()
    .trim()
    .replace(/[^a-z0-9._-]+/g, ".")
    .replace(/^\.+|\.+$/g, "")
    .slice(0, 48);
}

export function Modals({ snap, t }: ModalsProps) {
  const open = Boolean(snap.activeModal);
  const { mounted, state } = usePresence(open, 210);
  const activeModal = useLastValue(snap.activeModal, mounted);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") chatStore.setModal(null);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open]);

  if (!mounted || !activeModal) return null;

  return (
    <div
      className={`app-modal-backdrop ${state === "exit" ? "app-modal-backdrop-exit" : ""}`}
      onClick={(e) => {
        if (state !== "exit" && e.target === e.currentTarget) chatStore.setModal(null);
      }}
    >
      <div
        role="dialog"
        aria-modal="true"
        className={`app-modal ${state === "exit" ? "app-modal-exit" : ""}`}
      >
        <div className="app-sheet-handle" aria-hidden="true" />
        {activeModal === "channel" && <ChannelModal snap={snap} t={t} />}
        {activeModal === "broadcast" && <BroadcastModal snap={snap} t={t} />}
        {activeModal === "cards" && <CardComposerModal snap={snap} t={t} />}
        {activeModal === "station" && <StationAuthModal snap={snap} t={t} />}
        {activeModal === "server" && <ServerModal snap={snap} t={t} />}
        {activeModal === "identity" && <IdentityModal snap={snap} t={t} />}
        {activeModal === "styles" && <StylePackModal snap={snap} t={t} />}
        {activeModal === "backup" && <BackupModal snap={snap} t={t} />}
      </div>
    </div>
  );
}

function ModalHeader({ title, t }: { title: string; t: Translator }) {
  return (
    <div className="app-modal-head">
      <h2 className="app-modal-title">{title}</h2>
      <button type="button" className="rsr-btn app-icon-round" onClick={() => chatStore.setModal(null)} aria-label={t("common.close")}>
        <IconClose size={16} />
      </button>
    </div>
  );
}

function BroadcastModal({ snap, t }: ModalsProps) {
  const initialTab =
    snap.modalIntent === "create"
      ? "create"
      : snap.modalIntent === "subscribe"
        ? "subscribe"
        : "manage";
  const [tab, setTab] = useState<"manage" | "subscribe" | "create">(initialTab);
  const [title, setTitle] = useState("");
  const [address, setAddress] = useState("");
  const [leafPub, setLeafPub] = useState(snap.activeLeafPub || snap.leaves[0]?.leafPub || "");
  const [busy, setBusy] = useState(false);

  const activeSrv = snap.servers.find((s) => s.serverId === snap.activeServerId);
  const availableLeaves = activeSrv
    ? snap.leaves.filter((l) => l.rootPub === activeSrv.rootPub)
    : snap.leaves;
  const effectiveLeaf = availableLeaves.some((l) => l.leafPub === leafPub)
    ? leafPub
    : (availableLeaves[0]?.leafPub ?? "");

  const myLeafSet = new Set(snap.leaves.map((l) => l.leafPub));
  const personalChannels = snap.channels.filter((c) => c.serverId === snap.activeServerId && c.kind === "personal");
  const ownFeeds = personalChannels.filter((c) => isOwnPersonalChannel(c, myLeafSet, snap.membersByChannel));
  const subscribedFeeds = personalChannels.filter((c) => !isOwnPersonalChannel(c, myLeafSet, snap.membersByChannel));
  const existingBroadcastLeaves = new Set(
    ownFeeds.map((c) => resolveChannelOwner(c, snap.membersByChannel) || c.leafPub),
  );

  const leafName = (pub: string) => {
    if (!pub) return "";
    const local = snap.leaves.find((l) => l.leafPub === pub);
    if (local) return local.displayName;
    const contact = snap.contacts.find((c) => c.leafPub === pub);
    if (contact?.displayName) return contact.displayName;
    if (snap.peerNames[pub]) return snap.peerNames[pub];
    return pub.slice(0, 8);
  };

  const handleCreate = async () => {
    const cleanTitle = title.trim();
    if (!cleanTitle || !snap.activeServerId || !effectiveLeaf) return;
    setBusy(true);
    try {
      await chatStore.createChannel(snap.activeServerId, effectiveLeaf, "", "personal", cleanTitle);
      chatStore.setModal(null);
    } catch (err) {
      chatStore.showError(err);
    } finally {
      setBusy(false);
    }
  };

  const handleSubscribe = async () => {
    if (!address.trim() || !snap.activeServerId || !effectiveLeaf) return;
    setBusy(true);
    try {
      await chatStore.resolveAndJoinChannel(snap.activeServerId, effectiveLeaf, address.trim(), "", true);
      chatStore.setModal(null);
    } catch (err) {
      if (err instanceof Error && err.message === "NOT_PERSONAL_BROADCAST") {
        chatStore.showError(t("moments.onlyPersonalAllowed"));
      } else {
        chatStore.showError(err);
      }
    } finally {
      setBusy(false);
    }
  };

  const handleSync = async (serverId: string, channelId: string) => {
    setBusy(true);
    try {
      await chatStore.syncChannel(serverId, channelId);
      chatStore.showToast(t("moments.synced"));
    } catch (err) {
      chatStore.showError(err);
    } finally {
      setBusy(false);
    }
  };

  const handleUnsubscribe = async (serverId: string, channelId: string, subLeaf: string) => {
    setBusy(true);
    try {
      await chatStore.leaveChannel(serverId, channelId, subLeaf);
      chatStore.showToast(t("moments.unsubscribed"));
    } catch (err) {
      chatStore.showError(err);
    } finally {
      setBusy(false);
    }
  };

  const modalTitle =
    tab === "subscribe"
      ? t("moments.subscribeTitle")
      : tab === "create"
        ? t("moments.createTitle")
        : t("moments.manageTitle");

  return (
    <>
      <ModalHeader title={modalTitle} t={t} />
      <div className="app-segmented">
        <button
          type="button"
          className={`app-seg-btn ${tab === "manage" ? "app-seg-btn-active" : ""}`}
          onClick={() => setTab("manage")}
        >
          {t("moments.tabManage")}
        </button>
        <button
          type="button"
          className={`app-seg-btn ${tab === "subscribe" ? "app-seg-btn-active" : ""}`}
          onClick={() => setTab("subscribe")}
        >
          {t("moments.tabSubscribe")}
        </button>
        <button
          type="button"
          className={`app-seg-btn ${tab === "create" ? "app-seg-btn-active" : ""}`}
          onClick={() => setTab("create")}
        >
          {t("moments.tabCreate")}
        </button>
      </div>

      {tab === "manage" && (
        <div className="app-wizard-slide">
          <div className="app-field">
            <label className="app-label">{t("moments.myBroadcasts")} ({ownFeeds.length})</label>
            {ownFeeds.length === 0 ? (
              <div className="app-empty-card" style={{ margin: 0, textAlign: "left" }}>
                {t("moments.noOwnBroadcasts")}
              </div>
            ) : (
              <div className="moments-manage-list">
                {ownFeeds.map((ch) => {
                  const freq = `#${ch.slug}@${ch.hostServer}`;
                  const ownerPub = resolveChannelOwner(ch, snap.membersByChannel) || ch.leafPub;
                  return (
                    <div key={ch.channelId} className="moments-manage-row">
                      <div className="moments-manage-meta">
                        <div className="moments-manage-title">{ch.title || ch.slug}</div>
                        <div className="moments-manage-sub">
                          <span className="rsr-badge">{t("moments.callsignBadge", { name: leafName(ownerPub) })}</span>
                          <span className="rsr-mono">{freq}</span>
                        </div>
                      </div>
                      <div className="app-row" style={{ gap: 6, flexShrink: 0 }}>
                        <button
                          type="button"
                          className="rsr-btn app-btn-sm"
                          onClick={() => {
                            void copyTextSafe(freq).then((ok) =>
                              chatStore.showToast(ok ? t("common.copied") : t("common.copyFailed")),
                            );
                          }}
                        >
                          {t("common.copy")}
                        </button>
                        <button
                          type="button"
                          className="rsr-btn app-btn-sm"
                          disabled={busy}
                          onClick={() => void handleSync(ch.serverId, ch.channelId)}
                        >
                          {t("common.refresh")}
                        </button>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>

          <div className="app-field">
            <label className="app-label">{t("moments.subscribedBroadcasts")} ({subscribedFeeds.length})</label>
            {subscribedFeeds.length === 0 ? (
              <div className="app-empty-card" style={{ margin: 0, textAlign: "left" }}>
                {t("moments.noSubscribedBroadcasts")}
              </div>
            ) : (
              <div className="moments-manage-list">
                {subscribedFeeds.map((ch) => {
                  const freq = `#${ch.slug}@${ch.hostServer}`;
                  const ownerPub = resolveChannelOwner(ch, snap.membersByChannel);
                  return (
                    <div key={ch.channelId} className="moments-manage-row">
                      <div className="moments-manage-meta">
                        <div className="moments-manage-title">{ch.title || ch.slug}</div>
                        <div className="moments-manage-sub">
                          {ownerPub && (
                            <span className="rsr-badge">{t("moments.ownerLabel", { name: leafName(ownerPub) })}</span>
                          )}
                          <span>{t("moments.subLeafLabel", { name: leafName(ch.leafPub) })}</span>
                          <span className="rsr-mono">{freq}</span>
                        </div>
                      </div>
                      <div className="app-row" style={{ gap: 6, flexShrink: 0 }}>
                        <button
                          type="button"
                          className="rsr-btn app-btn-sm"
                          onClick={() => {
                            void copyTextSafe(freq).then((ok) =>
                              chatStore.showToast(ok ? t("common.copied") : t("common.copyFailed")),
                            );
                          }}
                        >
                          {t("common.copy")}
                        </button>
                        <button
                          type="button"
                          className="rsr-btn app-btn-sm"
                          disabled={busy}
                          onClick={() => void handleSync(ch.serverId, ch.channelId)}
                        >
                          {t("common.refresh")}
                        </button>
                        <button
                          type="button"
                          className="rsr-btn app-btn-danger app-btn-sm"
                          disabled={busy}
                          onClick={() => void handleUnsubscribe(ch.serverId, ch.channelId, ch.leafPub)}
                        >
                          {t("moments.unsubscribe")}
                        </button>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        </div>
      )}

      {tab === "subscribe" && (
        <div className="app-wizard-slide">
          <p style={{ margin: 0, fontSize: 13, color: "var(--rsr-text-secondary)" }}>{t("moments.subscribeHint")}</p>
          <div className="app-field">
            <label className="app-label">{t("channelModal.joinAddress")}</label>
            <input
              className="app-input rsr-mono"
              value={address}
              onChange={(e) => setAddress(e.target.value)}
              placeholder="#bc-xxxxxxxx"
            />
          </div>
          {availableLeaves.length > 1 && (
            <div className="app-field">
              <label className="app-label">{t("channelModal.bindCallsign")}</label>
              <CustomSelect
                value={effectiveLeaf}
                options={availableLeaves.map((l) => ({ value: l.leafPub, label: l.displayName, meta: l.label }))}
                onChange={setLeafPub}
              />
            </div>
          )}
          <button
            type="button"
            className="rsr-btn rsr-btn-accent app-btn-lg"
            disabled={!address.trim() || !effectiveLeaf || busy}
            onClick={() => void handleSubscribe()}
          >
            {t("moments.subscribeBtn")}
          </button>
        </div>
      )}

      {tab === "create" && (
        <div className="app-wizard-slide">
          <div className="app-field">
            <label className="app-label">{t("channelModal.bindCallsign")}</label>
            <CustomSelect
              value={effectiveLeaf}
              options={availableLeaves.map((l) => ({
                value: l.leafPub,
                label: l.displayName,
                meta: existingBroadcastLeaves.has(l.leafPub) ? t("channelModal.hasBroadcastBadge") : l.label,
              }))}
              onChange={setLeafPub}
            />
          </div>
          <div className="app-field">
            <label className="app-label">{t("channelModal.titleLabel")}</label>
            <input
              className="app-input"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder={t("channelModal.titlePlaceholderPersonal")}
            />
          </div>
          <button
            type="button"
            className="rsr-btn rsr-btn-accent app-btn-lg"
            disabled={!title.trim() || !effectiveLeaf || busy}
            onClick={() => void handleCreate()}
          >
            {t("common.create")}
          </button>
        </div>
      )}
    </>
  );
}

function ChannelModal({ snap, t }: ModalsProps) {
  const [tab, setTab] = useState<"create" | "join">("create");
  const [step, setStep] = useState(0);
  const [dir, setDir] = useState<"forward" | "backward">("forward");
  const [slug, setSlug] = useState("");
  const [slugEdited, setSlugEdited] = useState(false);
  const [showCustomSlug, setShowCustomSlug] = useState(false);
  const [title, setTitle] = useState("");
  const [kind, setKind] = useState("public");
  const [joinPolicy, setJoinPolicy] = useState<"token" | "invite_only">("token");
  const [customToken, setCustomToken] = useState("");
  const [allowSameRoot, setAllowSameRoot] = useState(true);
  const [bindLeaf, setBindLeaf] = useState(snap.activeLeafPub || snap.leaves[0]?.leafPub || "");
  const [address, setAddress] = useState("");
  const [token, setToken] = useState("");
  const [createdToken, setCreatedToken] = useState("");
  const [createdSlug, setCreatedSlug] = useState("");
  const [createdHost, setCreatedHost] = useState("");
  const [busy, setBusy] = useState(false);
  const customSlugPresence = usePresence(showCustomSlug, 160);

  const activeSrv = snap.servers.find((s) => s.serverId === snap.activeServerId);
  const availableLeaves = activeSrv
    ? snap.leaves.filter((l) => l.rootPub === activeSrv.rootPub)
    : snap.leaves;
  const effectiveLeaf = availableLeaves.some((l) => l.leafPub === bindLeaf)
    ? bindLeaf
    : (availableLeaves[0]?.leafPub ?? snap.activeLeafPub);

  const titlePlaceholder =
    kind === "private"
      ? t("channelModal.titlePlaceholderPrivate")
      : t("channelModal.titlePlaceholderPublic");

  const goStep = (next: number) => {
    setDir(next > step ? "forward" : "backward");
    setStep(next);
  };

  const handleTitleChange = (val: string) => {
    setTitle(val);
    if (!slugEdited) {
      setSlug(slugifyTitle(val));
    }
  };

  const handleCreate = async () => {
    const cleanTitle = title.trim();
    if (!cleanTitle || !snap.activeServerId || !effectiveLeaf) return;
    const finalSlug = slugEdited ? slug.trim() : (kind === "public" ? slugifyTitle(cleanTitle) : "");
    setBusy(true);
    try {
      const res = await chatStore.createChannel(
        snap.activeServerId,
        effectiveLeaf,
        finalSlug,
        kind,
        cleanTitle,
        kind === "private"
          ? {
              joinPolicy,
              allowSameRoot,
              joinToken: joinPolicy === "token" ? customToken.trim() : "",
            }
          : undefined,
      );
      if (res.joinToken) {
        setCreatedToken(res.joinToken);
        setCreatedSlug(res.slug);
        setCreatedHost(res.hostServer);
        goStep(2);
      } else {
        chatStore.setModal(null);
      }
    } catch (err) {
      chatStore.showError(err);
    } finally {
      setBusy(false);
    }
  };

  const handleJoin = async () => {
    setBusy(true);
    try {
      await chatStore.resolveAndJoinChannel(snap.activeServerId, snap.activeLeafPub, address.trim(), token.trim());
      chatStore.setModal(null);
    } catch (err) {
      chatStore.showError(err);
    } finally {
      setBusy(false);
    }
  };

  const typeCards = [
    {
      value: "public",
      title: t("channelModal.kindPublic"),
      desc: t("channelModal.kindPublicDesc"),
      icon: <IconHash size={18} />,
    },
    {
      value: "private",
      title: t("channelModal.kindPrivate"),
      desc: t("channelModal.kindPrivateDesc"),
      icon: <IconLock size={18} />,
    },
  ];

  const totalSteps = createdToken ? 3 : 2;

  return (
    <>
      <ModalHeader title={t("channelModal.title")} t={t} />
      <div className="app-segmented">
        <button
          type="button"
          className={`app-seg-btn ${tab === "create" ? "app-seg-btn-active" : ""}`}
          onClick={() => setTab("create")}
        >
          {t("channelModal.tabCreate")}
        </button>
        <button
          type="button"
          className={`app-seg-btn ${tab === "join" ? "app-seg-btn-active" : ""}`}
          onClick={() => setTab("join")}
        >
          {t("channelModal.tabJoin")}
        </button>
      </div>

      {tab === "create" ? (
        <StepDeck
          stepIndex={step}
          direction={dir}
          totalSteps={totalSteps}
          stepLabels={[t("channelModal.stepType"), t("channelModal.stepDetails"), t("channelModal.stepDone")]}
        >
          {step === 0 && (
            <div className="app-wizard-slide">
              <div className="app-choice-grid">
                {typeCards.map((card) => {
                  const selected = kind === card.value;
                  return (
                    <button
                      key={card.value}
                      type="button"
                      className={`app-choice-card ${selected ? "app-choice-card-active" : ""}`}
                      onClick={() => setKind(card.value)}
                    >
                      <span className="app-choice-icon">{card.icon}</span>
                      <span className="app-choice-body">
                        <span className="app-choice-title">{card.title}</span>
                        <span className="app-choice-desc">{card.desc}</span>
                      </span>
                      <span className="app-choice-check">{selected && <IconCheck size={16} />}</span>
                    </button>
                  );
                })}
              </div>
              <button type="button" className="rsr-btn rsr-btn-accent app-btn-lg" onClick={() => goStep(1)}>
                {t("common.next")}
              </button>
            </div>
          )}

          {step === 1 && (
            <div className="app-wizard-slide">
              {availableLeaves.length > 1 && (
                <div className="app-field">
                  <label className="app-label">{t("channelModal.bindCallsign")}</label>
                  <CustomSelect
                    value={effectiveLeaf}
                    options={availableLeaves.map((l) => ({ value: l.leafPub, label: l.displayName, meta: l.label }))}
                    onChange={setBindLeaf}
                  />
                </div>
              )}
              <div className="app-field">
                <label className="app-label">{t("channelModal.titleLabel")}</label>
                <input
                  className="app-input"
                  value={title}
                  onChange={(e) => handleTitleChange(e.target.value)}
                  placeholder={titlePlaceholder}
                />
              </div>
              <button type="button" className="app-disclosure-btn" onClick={() => setShowCustomSlug((v) => !v)}>
                <IconChevronRight size={14} className={showCustomSlug ? "app-chevron-down" : ""} />
                <span>{t("channelModal.customSlugToggle")}</span>
              </button>
              {customSlugPresence.mounted && (
                <div className={`app-disclosure-panel ${customSlugPresence.state === "exit" ? "app-reveal-exit" : ""}`}>
                  <div className="app-field">
                    <label className="app-label">{t("channelModal.slug")}</label>
                    <input
                      className="app-input rsr-mono"
                      value={slug}
                      onChange={(e) => {
                        setSlugEdited(true);
                        setSlug(e.target.value);
                      }}
                      placeholder="core-team"
                    />
                    <span className="app-muted" style={{ fontSize: 11.5 }}>{t("channelModal.slugHint")}</span>
                  </div>
                </div>
              )}
              {kind === "private" && (
                <section className="app-inspector-section">
                  <div className="app-field">
                    <label className="app-label">{t("channelModal.joinPolicyLabel")}</label>
                    <div className="app-segmented">
                      <button
                        type="button"
                        className={`app-seg-btn ${joinPolicy === "token" ? "app-seg-btn-active" : ""}`}
                        onClick={() => setJoinPolicy("token")}
                      >
                        {t("channelPolicy.token")}
                      </button>
                      <button
                        type="button"
                        className={`app-seg-btn ${joinPolicy === "invite_only" ? "app-seg-btn-active" : ""}`}
                        onClick={() => setJoinPolicy("invite_only")}
                      >
                        {t("channelPolicy.inviteOnly")}
                      </button>
                    </div>
                  </div>
                  {joinPolicy === "token" && (
                    <div className="app-field">
                      <label className="app-label">{t("channelModal.customTokenLabel")}</label>
                      <input
                        className="app-input rsr-mono"
                        value={customToken}
                        onChange={(e) => setCustomToken(e.target.value)}
                        placeholder={t("channelModal.customTokenPlaceholder")}
                      />
                      <span className="app-muted" style={{ fontSize: 11.5 }}>{t("channelPolicy.tokenHashNote")}</span>
                    </div>
                  )}
                  <label className="app-check-row">
                    <input
                      type="checkbox"
                      checked={allowSameRoot}
                      onChange={(e) => setAllowSameRoot(e.target.checked)}
                    />
                    <span>{t("channelPolicy.allowSameRoot")}</span>
                  </label>
                </section>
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
                  disabled={!title.trim() || !snap.activeServerId || !snap.activeLeafPub || busy}
                  onClick={() => void handleCreate()}
                >
                  {t("common.create")}
                </button>
              </div>
            </div>
          )}

          {step === 2 && (() => {
            const fullLink = createdSlug && createdHost
              ? `rson://ch/${createdSlug}@${createdHost}?k=${encodeURIComponent(createdToken)}`
              : createdToken;
            return (
              <div className="app-wizard-slide">
                {createdSlug && (
                  <div className="app-inspector-section">
                    <div className="app-inspector-label">{t("channelModal.createdFreq")}</div>
                    <code className="rsr-mono" style={{ wordBreak: "break-all" }}>#{createdSlug}{createdHost ? `@${createdHost}` : ""}</code>
                  </div>
                )}
                <div className="app-inspector-section">
                  <div className="app-inspector-label">{t("channelModal.createdToken")}</div>
                  <code className="rsr-mono" style={{ wordBreak: "break-all" }}>{createdToken}</code>
                  <span className="app-muted" style={{ fontSize: 11.5 }}>{t("channelPolicy.tokenHashNote")}</span>
                </div>
                {createdSlug && createdHost && (
                  <div className="app-inspector-section">
                    <div className="app-inspector-label">{t("channelModal.createdLink")}</div>
                    <code className="rsr-mono" style={{ wordBreak: "break-all" }}>{fullLink}</code>
                  </div>
                )}
                <div className="app-wizard-actions">
                  <button
                    type="button"
                    className="rsr-btn app-btn-lg"
                    onClick={() => {
                      void copyTextSafe(createdToken).then((ok) =>
                        chatStore.showToast(ok ? t("common.copied") : t("common.copyFailed")),
                      );
                    }}
                  >
                    {t("channelModal.copyToken")}
                  </button>
                  {createdSlug && createdHost && (
                    <button
                      type="button"
                      className="rsr-btn app-btn-lg"
                      onClick={() => {
                        void copyTextSafe(fullLink).then((ok) =>
                          chatStore.showToast(ok ? t("common.copied") : t("common.copyFailed")),
                        );
                      }}
                    >
                      {t("channelModal.copyLink")}
                    </button>
                  )}
                  <button
                    type="button"
                    className="rsr-btn rsr-btn-accent app-btn-lg"
                    style={{ flex: 1 }}
                    onClick={() => chatStore.setModal(null)}
                  >
                    {t("common.done")}
                  </button>
                </div>
              </div>
            );
          })()}
        </StepDeck>
      ) : (
        <div className="app-wizard-slide">
          <div className="app-field">
            <label className="app-label">{t("channelModal.joinAddress")}</label>
            <input className="app-input" value={address} onChange={(e) => setAddress(e.target.value)} placeholder={t("channelModal.joinAddressPlaceholder")} />
          </div>
          <div className="app-field">
            <label className="app-label">{t("channelModal.joinToken")}</label>
            <input className="app-input rsr-mono" value={token} onChange={(e) => setToken(e.target.value)} placeholder={t("channelModal.joinTokenPlaceholder")} />
          </div>
          <button
            type="button"
            className="rsr-btn rsr-btn-accent app-btn-lg"
            disabled={!address.trim() || busy}
            onClick={() => void handleJoin()}
          >
            {t("channelModal.resolveJoin")}
          </button>
        </div>
      )}
    </>
  );
}

function ServerModal({ snap, t }: ModalsProps) {
  const multiRoot = snap.roots.length > 1;
  const [step, setStep] = useState(multiRoot ? 0 : 1);
  const [dir, setDir] = useState<"forward" | "backward">("forward");
  const [rootPub, setRootPub] = useState(snap.roots[0]?.rootPub ?? "");
  const [inviteCode, setInviteCode] = useState("");
  const [wsUrl, setWsUrl] = useState("");
  const [showAdv, setShowAdv] = useState(false);
  const [busy, setBusy] = useState(false);
  const advPresence = usePresence(showAdv, 160);

  const goStep = (next: number) => {
    setDir(next > step ? "forward" : "backward");
    setStep(next);
  };

  const handleConnect = async () => {
    setBusy(true);
    try {
      await chatStore.connectWithInvite(rootPub, inviteCode.trim(), wsUrl.trim());
    } catch (err) {
      chatStore.showError(err);
    } finally {
      setBusy(false);
    }
  };

  const inviteForm = (
    <div className="app-wizard-slide">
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
      <button type="button" className="app-disclosure-btn" onClick={() => setShowAdv((v) => !v)}>
        <IconChevronRight size={14} className={showAdv ? "app-chevron-down" : ""} />
        <span>{t("onboarding.advancedServer")}</span>
      </button>
      {advPresence.mounted && (
        <div className={`app-disclosure-panel ${advPresence.state === "exit" ? "app-reveal-exit" : ""}`}>
          <div className="app-field">
            <label className="app-label">{t("onboarding.wsUrl")}</label>
            <input className="app-input" value={wsUrl} onChange={(e) => setWsUrl(e.target.value)} placeholder={t("onboarding.wsPlaceholder")} />
          </div>
        </div>
      )}
      <div className="app-wizard-actions">
        {multiRoot && (
          <button type="button" className="rsr-btn app-btn-lg" onClick={() => goStep(0)}>
            <IconBack size={16} />
            <span>{t("common.back")}</span>
          </button>
        )}
        <button
          type="button"
          className="rsr-btn rsr-btn-accent app-btn-lg"
          style={{ flex: 1 }}
          disabled={!rootPub || !inviteCode.trim() || busy}
          onClick={() => void handleConnect()}
        >
          {t("onboarding.connect")}
        </button>
      </div>
    </div>
  );

  return (
    <>
      <ModalHeader title={t("serverModal.title")} t={t} />
      {multiRoot ? (
        <StepDeck
          stepIndex={step}
          direction={dir}
          totalSteps={2}
          stepLabels={[t("serverModal.selectRoot"), t("onboarding.stepLabelServer")]}
        >
          {step === 0 ? (
            <div className="app-wizard-slide">
              <div className="app-choice-grid">
                {snap.roots.map((r) => {
                  const selected = rootPub === r.rootPub;
                  return (
                    <button
                      key={r.rootPub}
                      type="button"
                      className={`app-choice-card ${selected ? "app-choice-card-active" : ""}`}
                      onClick={() => setRootPub(r.rootPub)}
                    >
                      <span className="app-choice-icon"><IconShield size={18} /></span>
                      <span className="app-choice-body">
                        <span className="app-choice-title">{r.label}</span>
                        <span className="app-choice-desc rsr-mono">{r.rootPub.slice(0, 16)}</span>
                      </span>
                      <span className="app-choice-check">{selected && <IconCheck size={16} />}</span>
                    </button>
                  );
                })}
              </div>
              <button type="button" className="rsr-btn rsr-btn-accent app-btn-lg" onClick={() => goStep(1)}>
                {t("common.next")}
              </button>
            </div>
          ) : (
            inviteForm
          )}
        </StepDeck>
      ) : (
        inviteForm
      )}
    </>
  );
}

function IdentityModal({ snap, t }: ModalsProps) {
  const [rootLabel, setRootLabel] = useState("");
  const [addingForRoot, setAddingForRoot] = useState<string | null>(null);
  const [leafLabel, setLeafLabel] = useState("");
  const [leafName, setLeafName] = useState("");
  const [autoReg, setAutoReg] = useState(true);
  const [cardOut, setCardOut] = useState<{ card: string; displayName: string; leafPub: string; hostServer: string } | null>(null);
  const [editingLeaf, setEditingLeaf] = useState<string | null>(null);
  const [editName, setEditName] = useState("");

  const canCreateRoot = !snap.authEnabled || snap.currentUser?.role === "admin";
  const activeSrv = snap.servers.find((s) => s.serverId === snap.activeServerId);

  const handleExportCard = async (leafPub: string, displayName: string) => {
    try {
      const card = await chatStore.exportContactCard(snap.activeServerId, leafPub, "");
      setCardOut({
        card,
        displayName,
        leafPub,
        hostServer: activeSrv?.hostServer ?? "",
      });
    } catch (err) {
      chatStore.showError(err);
    }
  };

  const handleRename = async (leafPub: string) => {
    const clean = editName.trim();
    if (!clean || !snap.activeServerId) return;
    try {
      await chatStore.updateProfile(snap.activeServerId, leafPub, clean);
      setEditingLeaf(null);
      setEditName("");
      chatStore.showToast(t("identityModal.renamed"));
    } catch (err) {
      chatStore.showError(err);
    }
  };

  return (
    <>
      <ModalHeader title={t("identityModal.title")} t={t} />

      {snap.roots.map((r) => {
        const childLeaves = snap.leaves.filter((l) => l.rootPub === r.rootPub);
        const isAdding = addingForRoot === r.rootPub;
        const canAutoRegHere = Boolean(activeSrv && activeSrv.connected && activeSrv.rootPub === r.rootPub);
        return (
          <section key={r.rootPub} className="app-inspector-section">
            <div className="app-between" style={{ flexWrap: "wrap", gap: 6 }}>
              <div className="app-row" style={{ gap: 8 }}>
                <IconShield size={16} />
                <strong style={{ fontSize: 13.5 }}>{r.label}</strong>
                <code className="rsr-mono" data-tooltip={r.rootPub} style={{ fontSize: 11, color: "var(--rsr-text-muted)" }}>
                  {r.rootPub.slice(0, 12)}
                </code>
              </div>
              <button
                type="button"
                className="rsr-btn app-btn-sm"
                onClick={() => {
                  setAddingForRoot(isAdding ? null : r.rootPub);
                  setLeafLabel("");
                  setLeafName("");
                  setAutoReg(true);
                }}
              >
                {isAdding ? t("common.cancel") : t("onboarding.createLeaf")}
              </button>
            </div>

            {childLeaves.map((l) => {
              const isRegistered = Boolean(snap.activeServerId && (l.registeredServers ?? []).includes(snap.activeServerId));
              return (
                <div key={l.leafPub} className="app-member-row" style={{ flexDirection: "column", alignItems: "stretch" }}>
                  <div className="app-between" style={{ fontSize: 13, gap: 8, flexWrap: "wrap" }}>
                    <div style={{ minWidth: 0 }}>
                      <div className="app-row" style={{ gap: 6, flexWrap: "wrap" }}>
                        <strong>{l.displayName}</strong>
                        <span style={{ color: "var(--rsr-text-muted)" }}>({l.label})</span>
                        {!activeSrv ? (
                          <span className="rsr-badge">{t("identityModal.statusNoRelay")}</span>
                        ) : isRegistered ? (
                          <span className="rsr-badge rsr-badge-ok">{t("identityModal.statusRegistered")}</span>
                        ) : (
                          <span className="rsr-badge rsr-badge-warn">{t("identityModal.statusUnregistered")}</span>
                        )}
                      </div>
                      <div className="rsr-mono" data-tooltip={l.leafPub} style={{ fontSize: 11, color: "var(--rsr-text-muted)" }}>
                        {l.leafPub.slice(0, 18)}
                      </div>
                    </div>
                    <div className="app-row" style={{ gap: 4 }}>
                      {snap.activeServerId && (
                        <>
                          <button
                            type="button"
                            className="rsr-btn app-btn-sm"
                            onClick={() => {
                              if (editingLeaf === l.leafPub) {
                                setEditingLeaf(null);
                              } else {
                                setEditingLeaf(l.leafPub);
                                setEditName(l.displayName);
                              }
                            }}
                          >
                            {t("identityModal.rename")}
                          </button>
                          {!isRegistered && (
                            <button
                              type="button"
                              className="rsr-btn rsr-btn-accent app-btn-sm"
                              onClick={() => void chatStore.registerLeaf(snap.activeServerId, l.leafPub).then(() => chatStore.showToast(t("toast.registered"))).catch(chatStore.showError)}
                            >
                              {t("identityModal.register")}
                            </button>
                          )}
                          <button type="button" className="rsr-btn app-btn-sm" onClick={() => void handleExportCard(l.leafPub, l.displayName)}>
                            {t("identityModal.exportCard")}
                          </button>
                        </>
                      )}
                    </div>
                  </div>
                  {editingLeaf === l.leafPub && (
                    <div className="app-rename-row">
                      <input
                        className="app-input"
                        style={{ flex: 1 }}
                        value={editName}
                        onChange={(e) => setEditName(e.target.value)}
                        onKeyDown={(e) => {
                          if (e.key === "Enter" && editName.trim()) void handleRename(l.leafPub);
                        }}
                      />
                      <button type="button" className="rsr-btn rsr-btn-accent app-btn-sm" disabled={!editName.trim()} onClick={() => void handleRename(l.leafPub)}>
                        {t("common.save")}
                      </button>
                      <button type="button" className="rsr-btn app-btn-sm" onClick={() => setEditingLeaf(null)}>
                        {t("common.cancel")}
                      </button>
                    </div>
                  )}
                </div>
              );
            })}

            {isAdding && (
              <div className="app-disclosure-panel">
                <div className="app-row app-backup-lan-row" style={{ alignItems: "flex-start" }}>
                  <div className="app-field" style={{ flex: 1 }}>
                    <label className="app-label">{t("identityModal.leafNoteLabel")}</label>
                    <input className="app-input" value={leafLabel} onChange={(e) => setLeafLabel(e.target.value)} placeholder={t("onboarding.leafLabelPlaceholder")} />
                    <span className="app-muted" style={{ fontSize: 11.5 }}>{t("identityModal.leafNoteHint")}</span>
                  </div>
                  <div className="app-field" style={{ flex: 1 }}>
                    <label className="app-label">{t("identityModal.leafDisplayLabel")}</label>
                    <input className="app-input" value={leafName} onChange={(e) => setLeafName(e.target.value)} placeholder={t("onboarding.leafDisplayPlaceholder")} />
                    <span className="app-muted" style={{ fontSize: 11.5 }}>{t("identityModal.leafDisplayHint")}</span>
                  </div>
                </div>
                {canAutoRegHere && (
                  <label className="app-check-row">
                    <input type="checkbox" checked={autoReg} onChange={(e) => setAutoReg(e.target.checked)} />
                    <span>{t("identityModal.autoRegister", { host: activeSrv?.hostServer ?? "" })}</span>
                  </label>
                )}
                <button
                  type="button"
                  className="rsr-btn rsr-btn-accent app-btn-sm"
                  disabled={!leafName.trim()}
                  onClick={() => {
                    const targetSrv = canAutoRegHere && autoReg ? snap.activeServerId : "";
                    void chatStore.createLeaf(r.rootPub, leafLabel.trim() || t("identityModal.defaultLeafLabel"), leafName.trim(), targetSrv).then((created) => {
                      setLeafLabel("");
                      setLeafName("");
                      setAddingForRoot(null);
                      if (targetSrv && (created.registeredServers ?? []).includes(targetSrv)) {
                        chatStore.showToast(t("toast.registered"));
                      }
                    }).catch(chatStore.showError);
                  }}
                >
                  {t("common.create")}
                </button>
              </div>
            )}
          </section>
        );
      })}

      {canCreateRoot && (
        <section className="app-inspector-section">
          <div className="app-inspector-label">{t("identityModal.roots")}</div>
          <div className="app-row">
            <input className="app-input" style={{ flex: 1 }} value={rootLabel} onChange={(e) => setRootLabel(e.target.value)} placeholder={t("onboarding.rootPlaceholder")} />
            <button
              type="button"
              className="rsr-btn app-btn-sm"
              onClick={() => {
                void chatStore.createRoot(rootLabel.trim() || t("identityModal.defaultRootLabel")).then(() => setRootLabel("")).catch(chatStore.showError);
              }}
            >
              {t("onboarding.createRoot")}
            </button>
          </div>
        </section>
      )}

      {cardOut && (
        <ContactCardShareBox
          card={cardOut.card}
          displayName={cardOut.displayName}
          leafPub={cardOut.leafPub}
          hostServer={cardOut.hostServer}
          t={t}
          onClose={() => setCardOut(null)}
        />
      )}

      {snap.mutedLeaves.length > 0 && (
        <section className="app-inspector-section">
          <div className="app-inspector-label">{t("identityModal.mutes", { count: String(snap.mutedLeaves.length) })}</div>
          {snap.mutedLeaves.map((pub) => (
            <div key={pub} className="app-between">
              <code className="rsr-mono" data-tooltip={pub}>{pub.slice(0, 20)}</code>
              <button type="button" className="rsr-btn app-btn-sm" onClick={() => void chatStore.setMuteLeaf(pub, false)}>
                {t("inspector.unmuteLeaf")}
              </button>
            </div>
          ))}
        </section>
      )}
    </>
  );
}

function StylePackModal({ snap, t }: ModalsProps) {
  const [rawJSON, setRawJSON] = useState("");

  const slotLabel = (slot: SingularSlotName) => {
    if (slot === "colors") return t("styleModal.slotColors");
    if (slot === "typography") return t("styleModal.slotTypography");
    return t("styleModal.slotLayout");
  };

  const handleImport = async () => {
    try {
      const manifest = JSON.parse(rawJSON) as StylePackManifest;
      if (!manifest || typeof manifest !== "object" || typeof manifest.id !== "string" || !manifest.id.trim() || typeof manifest.name !== "string" || !manifest.name.trim()) {
        throw new Error(t("styleModal.invalidManifest"));
      }
      if (snap.stylePacks.some((p) => p.builtin && p.packId === manifest.id)) {
        throw new Error(t("styleModal.cannotOverwriteBuiltin"));
      }
      if (manifest.cards !== undefined) {
        if (!Array.isArray(manifest.cards) || !manifest.cards.every((c) => isValidCardTemplate(c))) {
          throw new Error(t("styleModal.invalidCards"));
        }
      }
      await chatStore.saveStylePack({
        packId: manifest.id.trim(),
        enabled: true,
        priority: 30,
        builtin: false,
        manifest: { ...manifest, id: manifest.id.trim(), name: manifest.name.trim() },
      });
      setRawJSON("");
      chatStore.showToast(t("toast.styleSaved"));
    } catch (err) {
      chatStore.showError(err);
    }
  };

  return (
    <>
      <ModalHeader title={t("styleModal.title")} t={t} />
      <p style={{ margin: 0, fontSize: 12.5, color: "var(--rsr-text-secondary)" }}>{t("styleModal.subtitle")}</p>

      <section className="app-inspector-section">
        <div className="app-inspector-label">{t("styleModal.singularSlots")}</div>
        {SINGULAR_SLOTS.map((slot) => (
          <div key={slot} className="app-between" style={{ gap: 10, flexWrap: "wrap" }}>
            <span style={{ fontSize: 12.5 }}>{slotLabel(slot)}</span>
            <CustomSelect
              style={{ width: 200 }}
              value={snap.resolvedStyle.slotWinners[slot]}
              options={snap.stylePacks
                .filter((p) => {
                  if (!p.enabled) return false;
                  if (slot === "colors") return Boolean(p.manifest.singular?.colors?.[snap.theme]);
                  return Boolean(p.manifest.singular?.[slot]);
                })
                .map((p) => ({ value: p.packId, label: p.manifest.name }))}
              onChange={(val) => void chatStore.setSlotPref(slot, val).catch(chatStore.showError)}
            />
          </div>
        ))}
      </section>

      <section className="app-inspector-section">
        <div className="app-inspector-label">{t("styleModal.packs")}</div>
        {snap.stylePacks.map((pack) => (
          <div key={pack.packId} className="app-between" style={{ padding: "6px 0", borderTop: "1px solid var(--rsr-border-subtle)" }}>
            <div style={{ minWidth: 0 }}>
              <div style={{ fontSize: 13, fontWeight: 600 }}>
                {pack.manifest.name}{" "}
                {pack.builtin && <span className="rsr-badge" style={{ marginLeft: 4 }}>{t("styleModal.builtin")}</span>}
              </div>
              <div style={{ fontSize: 11.5, color: "var(--rsr-text-muted)" }}>
                {t("styleModal.priority", { n: String(pack.priority) })} ·{" "}
                {t("styleModal.cardCount", { n: String(pack.manifest.cards?.length ?? 0) })}
              </div>
            </div>
            <div className="app-row" style={{ gap: 4 }}>
              <button
                type="button"
                className={`rsr-btn app-btn-sm ${pack.enabled ? "rsr-btn-accent" : ""}`}
                disabled={pack.packId === OFFICIAL_PACK_ID}
                onClick={() => void chatStore.saveStylePack({ ...pack, enabled: !pack.enabled }).catch(chatStore.showError)}
              >
                {pack.enabled ? t("styleModal.enabled") : t("styleModal.disabled")}
              </button>
              {!pack.builtin && (
                <button
                  type="button"
                  className="rsr-btn app-btn-sm app-btn-danger"
                  onClick={() => void chatStore.deleteStylePack(pack.packId).catch(chatStore.showError)}
                >
                  {t("common.delete")}
                </button>
              )}
            </div>
          </div>
        ))}
      </section>

      <section className="app-inspector-section">
        <div className="app-inspector-label">{t("styleModal.importTitle")}</div>
        <textarea className="app-textarea rsr-mono" rows={4} value={rawJSON} onChange={(e) => setRawJSON(e.target.value)} placeholder='{"id":"custom.pack","name":"My Pack","version":"1.0.0","cards":[]}' />
        <button type="button" className="rsr-btn rsr-btn-accent app-btn-sm" disabled={!rawJSON.trim()} onClick={() => void handleImport()}>
          {t("styleModal.importBtn")}
        </button>
      </section>
    </>
  );
}

function BackupModal({ snap, t }: ModalsProps) {
  const [passphrase, setPassphrase] = useState("");
  const [rootScope, setRootScope] = useState("");
  const [importPass, setImportPass] = useState("");
  const [file, setFile] = useState<File | null>(null);
  const [peerAddr, setPeerAddr] = useState("");
  const [pairCode, setPairCode] = useState("");
  const [pairNonce, setPairNonce] = useState("");
  const [pairRespId, setPairRespId] = useState("");

  const handleExport = async () => {
    try {
      await chatStore.exportBackup(passphrase, rootScope);
    } catch (err) {
      chatStore.showError(err);
    }
  };

  const handleImport = async () => {
    if (!file) return;
    try {
      const sum = await chatStore.importBackup(file, importPass);
      chatStore.showToast(
        t("backupModal.importDone", {
          roots: String(sum.roots),
          leaves: String(sum.leaves),
          channels: String(sum.channels),
          messages: String(sum.messages),
        }),
      );
      setFile(null);
      setImportPass("");
    } catch (err) {
      chatStore.showError(err);
    }
  };

  return (
    <>
      <ModalHeader title={t("backupModal.title")} t={t} />
      <p style={{ margin: 0, fontSize: 12.5, color: "var(--rsr-text-secondary)" }}>{t("backupModal.subtitle")}</p>

      <section className="app-inspector-section">
        <input className="app-input" type="password" value={passphrase} onChange={(e) => setPassphrase(e.target.value)} placeholder={t("backupModal.passphrase")} />
        <CustomSelect
          value={rootScope}
          options={[
            { value: "", label: t("backupModal.scopeAll") },
            ...snap.roots.map((r) => ({ value: r.rootPub, label: r.label })),
          ]}
          onChange={setRootScope}
        />
        <button type="button" className="rsr-btn rsr-btn-accent app-btn-sm" disabled={!passphrase} onClick={() => void handleExport()}>
          {t("backupModal.exportBtn")}
        </button>
      </section>

      <section className="app-inspector-section">
        <div className="app-inspector-label">{t("backupModal.importTitle")}</div>
        <input className="app-input" type="file" onChange={(e) => setFile(e.target.files?.[0] ?? null)} />
        <input className="app-input" type="password" value={importPass} onChange={(e) => setImportPass(e.target.value)} placeholder={t("backupModal.passphrase")} />
        <button type="button" className="rsr-btn rsr-btn-accent app-btn-sm" disabled={!file || !importPass} onClick={() => void handleImport()}>
          {t("backupModal.importBtn")}
        </button>
      </section>

      <section className="app-inspector-section">
        <div className="app-between">
          <span className="app-inspector-label">{t("lan.title")}</span>
          <button type="button" className="rsr-btn app-btn-sm" onClick={() => void chatStore.startLANPairing().catch(chatStore.showError)}>
            {t("lan.startPair")}
          </button>
        </div>
        {snap.lanPairing && (
          <div className="rsr-mono" style={{ fontSize: 11.5, color: "var(--rsr-text-secondary)", wordBreak: "break-all" }}>
            {t("lan.pairCode", { code: snap.lanPairing.code })} · id={snap.lanPairing.instanceId} · nonce={snap.lanPairing.nonce}
          </div>
        )}
        <input className="app-input" value={peerAddr} onChange={(e) => setPeerAddr(e.target.value)} placeholder={t("lan.peerAddr")} />
        <div className="app-row app-backup-lan-row">
          <input className="app-input" style={{ flex: 1 }} value={pairCode} onChange={(e) => setPairCode(e.target.value)} placeholder={t("lan.codeInput")} />
          <input className="app-input" style={{ flex: 1 }} value={pairRespId} onChange={(e) => setPairRespId(e.target.value)} placeholder={t("lan.responderId")} />
          <input className="app-input" style={{ flex: 1 }} value={pairNonce} onChange={(e) => setPairNonce(e.target.value)} placeholder={t("lan.nonceInput")} />
        </div>
        <button
          type="button"
          className="rsr-btn app-btn-sm"
          disabled={!peerAddr.trim() || !pairCode.trim() || !pairRespId.trim() || !pairNonce.trim()}
          onClick={() => void chatStore.completeLANPairing(peerAddr.trim(), pairCode.trim(), pairNonce.trim(), pairRespId.trim()).catch(chatStore.showError)}
        >
          {t("lan.pairBtn")}
        </button>
        {snap.lanPeers.length === 0 ? (
          <div style={{ fontSize: 12, color: "var(--rsr-text-muted)" }}>{t("lan.noPeers")}</div>
        ) : (
          snap.lanPeers.map((p) => (
            <div key={p.peerId} className="app-between">
              <code className="rsr-mono">{p.label} · {p.addr}</code>
              <button
                type="button"
                className="rsr-btn rsr-btn-accent app-btn-sm"
                onClick={() =>
                  void chatStore
                    .syncLANPeer(p.peerId)
                    .then((r) => chatStore.showToast(t("lan.syncDone", { roots: String(r.matchedRoots), messages: String(r.messages) })))
                    .catch(chatStore.showError)
                }
              >
                {t("lan.syncBtn")}
              </button>
            </div>
          ))
        )}
      </section>
    </>
  );
}
