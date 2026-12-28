import { useEffect, useState } from "react";
import { useLastValue, usePresence } from "../hooks/usePresence";
import type { Translator } from "../i18n";
import { chatStore, type ChannelView, type ChatSnapshot, type MemberView, type ServerView } from "../store/chatStore";

interface InspectorProps {
  snap: ChatSnapshot;
  server: ServerView | undefined;
  channel: ChannelView | undefined;
  members: MemberView[];
  t: Translator;
}

type ConfirmAction = null | { kind: "leave" } | { kind: "destroyDM" } | { kind: "ban"; leafPub: string };

function roleRank(role: string): number {
  if (role === "owner") return 3;
  if (role === "admin") return 2;
  return 1;
}

function resolveActorRole(
  snap: ChatSnapshot,
  viewChannel: ChannelView,
  members: MemberView[],
): { actorLeaf: string; myRole: string } {
  const myLeafSet = new Set(snap.leaves.map((l) => l.leafPub));
  let bestLeaf = viewChannel.leafPub;
  let bestRole = members.find((m) => m.leafPub === viewChannel.leafPub)?.role ?? "member";
  let bestRank = roleRank(bestRole);
  for (const m of members) {
    if (!myLeafSet.has(m.leafPub)) continue;
    const rank = roleRank(m.role);
    if (
      rank > bestRank ||
      (rank === bestRank && m.leafPub === viewChannel.leafPub)
    ) {
      bestRank = rank;
      bestLeaf = m.leafPub;
      bestRole = m.role;
    }
  }
  return { actorLeaf: bestLeaf, myRole: bestRole };
}

function roleLabel(role: string, t: Translator): string {
  if (role === "owner") return t("inspector.roleOwner");
  if (role === "admin") return t("inspector.roleAdmin");
  return t("inspector.roleMember");
}

export function InspectorDrawer({ snap, server, channel, members, t }: InspectorProps) {
  const open = Boolean(snap.inspectorOpen && channel);
  const { mounted, state } = usePresence(open, 210);
  const viewChannel = useLastValue(channel, mounted);
  const viewMembers = useLastValue(members, mounted) ?? [];
  const [confirm, setConfirm] = useState<ConfirmAction>(null);

  useEffect(() => {
    if (!open) {
      setConfirm(null);
      return;
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") chatStore.setInspectorOpen(false);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open]);

  if (!mounted || !viewChannel) return null;

  const isDM = viewChannel.kind === "dm";
  const pol = server?.policy;
  const retentionHours = pol && pol.ret_sec > 0 ? Math.round(pol.ret_sec / 3600) : 0;
  const dmE2EEActive = isDM && (pol?.dm_e2ee ?? true);
  const myLeafSet = new Set(snap.leaves.map((l) => l.leafPub));
  const { actorLeaf, myRole } = resolveActorRole(snap, viewChannel, viewMembers);
  const isOwner = myRole === "owner";
  const canBan = isOwner || myRole === "admin";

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

  return (
    <aside
      role="dialog"
      aria-modal="true"
      aria-label={t("inspector.title")}
      className={`app-inspector ${state === "exit" ? "app-inspector-exit" : ""}`}
    >
      <div className="app-inspector-head">
        <strong style={{ fontSize: 14 }}>{t("inspector.title")}</strong>
        <button type="button" className="rsr-btn app-btn-sm" onClick={() => chatStore.setInspectorOpen(false)}>
          {t("common.close")}
        </button>
      </div>

      <div className="app-inspector-body">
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
          <div className="app-inspector-val rsr-mono">{server?.serverPub.slice(0, 28) ?? "—"}</div>

          <div className="app-inspector-label" style={{ marginTop: 4 }}>{t("inspector.retention")}</div>
          <div className="app-inspector-val">
            {retentionHours > 0 ? t("inspector.retentionDays", { hours: String(retentionHours) }) : t("inspector.retentionUnknown")}
          </div>

          <div className="app-inspector-label" style={{ marginTop: 4 }}>{t("inspector.botPolicy")}</div>
          <div className="app-inspector-val">
            {pol?.bot_decl ? t("inspector.botRequired") : t("inspector.botOptional")}
          </div>

          <div className="app-inspector-label" style={{ marginTop: 4 }}>{t("inspector.address")}</div>
          <div className="app-inspector-val rsr-mono">#{viewChannel.slug}@{viewChannel.hostServer}</div>
        </section>

        {!isDM && (
          <section className="app-inspector-section">
            <div className="app-inspector-label">{t("inspector.members", { count: String(viewMembers.length) })}</div>
            {viewMembers.map((m) => {
              const muted = snap.mutedLeaves.includes(m.leafPub);
              const isSelf = myLeafSet.has(m.leafPub);
              return (
                <div key={m.leafPub} className="app-member-row">
                  <div style={{ minWidth: 0 }}>
                    <div
                      data-tooltip-auto=""
                      style={{ fontSize: 12.5, fontWeight: 600, whiteSpace: "nowrap", overflow: "hidden", textOverflow: "ellipsis" }}
                    >
                      {labelForLeaf(m.leafPub)}
                    </div>
                    <div className="rsr-mono" data-tooltip={m.leafPub} style={{ fontSize: 11, color: "var(--rsr-text-muted)" }}>
                      {roleLabel(m.role, t)} · {m.leafPub.slice(0, 8)}
                    </div>
                  </div>
                  {!isSelf && (
                    <div className="app-row" style={{ gap: 4 }}>
                      <button
                        type="button"
                        className="rsr-btn app-btn-sm"
                        onClick={() => void chatStore.setMuteLeaf(m.leafPub, !muted)}
                      >
                        {muted ? t("inspector.unmuteLeaf") : t("inspector.muteLeaf")}
                      </button>
                      {isOwner && m.role !== "owner" && (
                        <button
                          type="button"
                          className="rsr-btn app-btn-sm"
                          onClick={() => void chatStore.setRole(m.leafPub, m.role === "admin" ? "member" : "admin", actorLeaf).catch(chatStore.showError)}
                        >
                          {m.role === "admin" ? t("inspector.setMember") : t("inspector.setAdmin")}
                        </button>
                      )}
                      {canBan && m.role !== "owner" && (
                        <button
                          type="button"
                          className="rsr-btn app-btn-sm app-btn-danger"
                          onClick={() => setConfirm({ kind: "ban", leafPub: m.leafPub })}
                        >
                          {t("inspector.ban")}
                        </button>
                      )}
                    </div>
                  )}
                  {confirm?.kind === "ban" && confirm.leafPub === m.leafPub && (
                    <div className="app-confirm-box" style={{ width: "100%" }}>
                      <span>{t("inspector.banConfirm")}</span>
                      <div className="app-row" style={{ justifyContent: "flex-end", gap: 6 }}>
                        <button type="button" className="rsr-btn app-btn-sm" onClick={() => setConfirm(null)}>
                          {t("common.cancel")}
                        </button>
                        <button
                          type="button"
                          className="rsr-btn app-btn-sm app-btn-danger"
                          onClick={() => {
                            const target = confirm.leafPub;
                            setConfirm(null);
                            void chatStore.banLeaf(target, actorLeaf).catch(chatStore.showError);
                          }}
                        >
                          {t("common.confirm")}
                        </button>
                      </div>
                    </div>
                  )}
                </div>
              );
            })}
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
              {t("chat.sync")}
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
      </div>
    </aside>
  );
}