import { useEffect, useMemo, useState } from "react";
import { IconChevronRight, IconClose } from "../components/Icons";
import { useLastValue, usePresence } from "../hooks/usePresence";
import type { Translator } from "../i18n";
import { chatStore, type ChannelView, type ChatSnapshot, type MemberView, type ServerView } from "../store/chatStore";
import { copyTextSafe } from "../utils/clipboard";

interface InspectorProps {
  snap: ChatSnapshot;
  server: ServerView | undefined;
  channel: ChannelView | undefined;
  members: MemberView[];
  t: Translator;
  onSelectMember: (leafPub: string) => void;
}

type ConfirmAction = null | { kind: "leave" } | { kind: "destroyDM" };
type InspectorTab = "overview" | "members";

const MEMBER_PAGE_SIZE = 30;
const MEMBER_PREVIEW_COUNT = 6;

function roleLabel(role: string, t: Translator): string {
  if (role === "owner") return t("inspector.roleOwner");
  if (role === "admin") return t("inspector.roleAdmin");
  return t("inspector.roleMember");
}

function roleOrder(role: string): number {
  if (role === "owner") return 0;
  if (role === "admin") return 1;
  return 2;
}

export function InspectorDrawer({ snap, server, channel, members, t, onSelectMember }: InspectorProps) {
  const open = Boolean(snap.inspectorOpen && channel);
  const { mounted, state } = usePresence(open, 210);
  const viewChannel = useLastValue(channel, mounted);
  const viewMembers = useLastValue(members, mounted) ?? [];
  const [confirm, setConfirm] = useState<ConfirmAction>(null);
  const [tab, setTab] = useState<InspectorTab>("overview");
  const [memberQuery, setMemberQuery] = useState("");
  const [visibleLimit, setVisibleLimit] = useState(MEMBER_PAGE_SIZE);

  useEffect(() => {
    if (!open) {
      setConfirm(null);
      setTab("overview");
      setMemberQuery("");
      setVisibleLimit(MEMBER_PAGE_SIZE);
      return;
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") chatStore.setInspectorOpen(false);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open]);

  const labelForLeaf = (pub: string) => {
    const local = snap.leaves.find((l) => l.leafPub === pub);
    if (local) return local.displayName;
    const contact = snap.contacts.find((c) => c.leafPub === pub);
    if (contact?.displayName) return contact.displayName;
    if (snap.peerNames[pub]) return snap.peerNames[pub];
    const mem = viewMembers.find((m) => m.leafPub === pub);
    if (mem?.displayName) return mem.displayName;
    return pub.slice(0, 12);
  };

  const myLeafSet = useMemo(() => new Set(snap.leaves.map((l) => l.leafPub)), [snap.leaves]);

  const sortedMembers = useMemo(() => {
    const q = memberQuery.trim().toLowerCase();
    return viewMembers
      .filter((m) => {
        if (!q) return true;
        return labelForLeaf(m.leafPub).toLowerCase().includes(q) || m.leafPub.toLowerCase().includes(q);
      })
      .sort((a, b) => roleOrder(a.role) - roleOrder(b.role) || labelForLeaf(a.leafPub).localeCompare(labelForLeaf(b.leafPub)));
  }, [viewMembers, memberQuery, snap.leaves, snap.contacts, snap.peerNames]);

  if (!mounted || !viewChannel) return null;

  const isDM = viewChannel.kind === "dm";
  const pol = server?.policy;
  const retentionHours = pol && pol.ret_sec > 0 ? Math.round(pol.ret_sec / 3600) : 0;
  const dmE2EEActive = isDM && (pol?.dm_e2ee ?? true);
  const previewMembers = viewMembers.slice(0, MEMBER_PREVIEW_COUNT);
  const shownMembers = sortedMembers.slice(0, visibleLimit);
  const remaining = Math.max(0, sortedMembers.length - shownMembers.length);

  return (
    <>
      <div
        className={`app-inspector-backdrop ${state === "exit" ? "app-inspector-backdrop-exit" : ""}`}
        aria-hidden="true"
        onClick={() => chatStore.setInspectorOpen(false)}
      />
      <aside
        role="dialog"
        aria-modal="true"
        aria-label={t("inspector.title")}
        className={`app-inspector ${state === "exit" ? "app-inspector-exit" : ""}`}
      >
        <div className="app-inspector-head">
          <strong style={{ fontSize: 14 }}>{t("inspector.title")}</strong>
          <button
            type="button"
            className="rsr-btn app-icon-round"
            onClick={() => chatStore.setInspectorOpen(false)}
            aria-label={t("common.close")}
          >
            <IconClose size={16} />
          </button>
        </div>

        {!isDM && (
          <div className="app-inspector-tabs">
            <div className="app-segmented">
              <button
                type="button"
                className={`app-seg-btn ${tab === "overview" ? "app-seg-btn-active" : ""}`}
                onClick={() => setTab("overview")}
              >
                {t("inspector.tabOverview")}
              </button>
              <button
                type="button"
                className={`app-seg-btn ${tab === "members" ? "app-seg-btn-active" : ""}`}
                onClick={() => setTab("members")}
              >
                {t("inspector.tabMembers", { count: String(viewMembers.length) })}
              </button>
            </div>
          </div>
        )}

        <div className="app-inspector-body">
          {isDM || tab === "overview" ? (
            <>
              <section className="app-inspector-section">
                <div className="app-inspector-label">{t("inspector.protection")}</div>
                <div className="app-inspector-val">
                  {isDM ? (
                    dmE2EEActive ? (
                      <span className="rsr-badge rsr-badge-ok">{t("inspector.e2eeActive")}</span>
                    ) : (
                      <span className="rsr-badge rsr-badge-warn">{t("inspector.e2eeDisabled")}</span>
                    )
                  ) : (
                    <span className="rsr-badge rsr-badge-warn">{t("inspector.plainGroup")}</span>
                  )}
                </div>

                <div className="app-inspector-label" style={{ marginTop: 4 }}>{t("inspector.visibility")}</div>
                <div className="app-inspector-val" style={{ color: "var(--rsr-text-secondary)", fontSize: 12.5 }}>
                  {dmE2EEActive ? t("inspector.visE2ee") : t("inspector.visPlain")}
                </div>
              </section>

              <section className="app-inspector-section">
                <div className="app-inspector-label">{t("inspector.serverPin")}</div>
                <div className="app-inspector-val rsr-mono" data-tooltip={server?.serverPub ?? ""}>
                  {server?.serverPub.slice(0, 28) ?? "—"}
                </div>

                <div className="app-inspector-label" style={{ marginTop: 4 }}>{t("inspector.retention")}</div>
                <div className="app-inspector-val">
                  {retentionHours > 0 ? t("inspector.retentionDays", { hours: String(retentionHours) }) : t("inspector.retentionUnknown")}
                </div>

                <div className="app-inspector-label" style={{ marginTop: 4 }}>{t("inspector.botPolicy")}</div>
                <div className="app-inspector-val">
                  {pol?.bot_decl ? t("inspector.botRequired") : t("inspector.botOptional")}
                </div>

                <div className="app-inspector-label" style={{ marginTop: 4 }}>{t("inspector.address")}</div>
                <button
                  type="button"
                  className="app-id-copy-box"
                  onClick={() => {
                    void copyTextSafe(`#${viewChannel.slug}@${viewChannel.hostServer}`).then((ok) =>
                      chatStore.showToast(ok ? t("common.copied") : t("common.copyFailed")),
                    );
                  }}
                >
                  <span className="rsr-mono">#{viewChannel.slug}@{viewChannel.hostServer}</span>
                  <span className="app-link-accent">{t("common.copy")}</span>
                </button>
              </section>

              {!isDM && (
                <section className="app-inspector-section">
                  <div className="app-between">
                    <span className="app-inspector-label">{t("inspector.members", { count: String(viewMembers.length) })}</span>
                    <button type="button" className="app-link-btn app-link-accent" onClick={() => setTab("members")}>
                      <span>{t("inspector.viewAllMembers", { count: String(viewMembers.length) })}</span>
                      <IconChevronRight size={13} />
                    </button>
                  </div>
                  <div className="app-member-preview-grid">
                    {previewMembers.map((m) => {
                      const name = labelForLeaf(m.leafPub);
                      return (
                        <button
                          key={m.leafPub}
                          type="button"
                          className="app-member-avatar-btn"
                          data-tooltip={name}
                          onClick={() => onSelectMember(m.leafPub)}
                        >
                          <span className={`app-avatar app-avatar-sm ${myLeafSet.has(m.leafPub) ? "app-avatar-self" : ""}`}>
                            {name.slice(0, 1).toUpperCase()}
                          </span>
                        </button>
                      );
                    })}
                  </div>
                </section>
              )}

              <section className="app-inspector-section">
                <div className="app-row">
                  <button
                    type="button"
                    className="rsr-btn app-btn-sm"
                    onClick={() =>
                      void chatStore
                        .syncChannel(viewChannel.serverId, viewChannel.channelId)
                        .then((r) => chatStore.showToast(t("toast.synced", { count: String(r.inserted) })))
                        .catch(chatStore.showError)
                    }
                  >
                    {t("inspector.syncBuffer")}
                  </button>
                  <button
                    type="button"
                    className="rsr-btn app-btn-sm"
                    onClick={() => void chatStore.exportChannelArchive(viewChannel.serverId, viewChannel.channelId, "json").catch(chatStore.showError)}
                  >
                    {t("inspector.exportJSON")}
                  </button>
                  <button
                    type="button"
                    className="rsr-btn app-btn-sm"
                    onClick={() => void chatStore.exportChannelArchive(viewChannel.serverId, viewChannel.channelId, "md").catch(chatStore.showError)}
                  >
                    {t("inspector.exportMD")}
                  </button>
                </div>
                {confirm?.kind === "destroyDM" || confirm?.kind === "leave" ? (
                  <div className="app-confirm-box">
                    <span>{confirm.kind === "destroyDM" ? t("inspector.destroyDMConfirm") : t("inspector.leaveConfirm")}</span>
                    <div className="app-row" style={{ justifyContent: "flex-end", gap: 6 }}>
                      <button type="button" className="rsr-btn app-btn-sm" onClick={() => setConfirm(null)}>
                        {t("common.cancel")}
                      </button>
                      <button
                        type="button"
                        className="rsr-btn app-btn-sm app-btn-danger"
                        onClick={() => {
                          const kind = confirm.kind;
                          setConfirm(null);
                          if (kind === "destroyDM") {
                            void chatStore.destroyDM(viewChannel.serverId, viewChannel.channelId, viewChannel.leafPub).catch(chatStore.showError);
                          } else {
                            void chatStore.leaveChannel(viewChannel.serverId, viewChannel.channelId, viewChannel.leafPub).catch(chatStore.showError);
                          }
                        }}
                      >
                        {t("common.confirm")}
                      </button>
                    </div>
                  </div>
                ) : isDM ? (
                  <button
                    type="button"
                    className="rsr-btn app-btn-sm app-btn-danger"
                    onClick={() => setConfirm({ kind: "destroyDM" })}
                  >
                    {t("inspector.destroyDM")}
                  </button>
                ) : (
                  <button
                    type="button"
                    className="rsr-btn app-btn-sm app-btn-danger"
                    onClick={() => setConfirm({ kind: "leave" })}
                  >
                    {t("inspector.leaveChannel")}
                  </button>
                )}
              </section>
            </>
          ) : (
            <section className="app-inspector-section">
              <input
                className="app-input"
                value={memberQuery}
                onChange={(e) => {
                  setMemberQuery(e.target.value);
                  setVisibleLimit(MEMBER_PAGE_SIZE);
                }}
                placeholder={t("inspector.memberSearch")}
              />
              {shownMembers.length === 0 ? (
                <div className="app-empty-compact">{t("inspector.membersEmpty")}</div>
              ) : (
                <div className="app-member-list">
                  {shownMembers.map((m) => {
                    const name = labelForLeaf(m.leafPub);
                    const isSelf = myLeafSet.has(m.leafPub);
                    const muted = snap.mutedLeaves.includes(m.leafPub);
                    return (
                      <button
                        key={m.leafPub}
                        type="button"
                        className="app-member-list-item"
                        onClick={() => onSelectMember(m.leafPub)}
                      >
                        <span className={`app-avatar app-avatar-sm ${isSelf ? "app-avatar-self" : ""}`}>
                          {name.slice(0, 1).toUpperCase()}
                        </span>
                        <span className="app-member-list-main">
                          <span className="app-member-list-name" data-tooltip-auto="">{name}</span>
                          <span className="rsr-mono app-member-list-id">
                            {roleLabel(m.role, t)} · {m.leafPub.slice(0, 8)}
                          </span>
                        </span>
                        {isSelf && <span className="rsr-badge rsr-badge-ok">{t("profileSheet.you")}</span>}
                        {!isSelf && muted && <span className="rsr-badge rsr-badge-warn">{t("inspector.muteLeaf")}</span>}
                        <IconChevronRight size={14} className="app-settings-chevron" />
                      </button>
                    );
                  })}
                </div>
              )}
              {remaining > 0 && (
                <button
                  type="button"
                  className="rsr-btn app-btn-sm"
                  onClick={() => setVisibleLimit((prev) => prev + MEMBER_PAGE_SIZE)}
                >
                  {t("inspector.loadMoreMembers", { count: String(remaining) })}
                </button>
              )}
            </section>
          )}
        </div>
      </aside>
    </>
  );
}
