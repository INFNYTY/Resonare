import { useEffect, useState } from "react";
import { useLastValue, usePresence } from "../hooks/usePresence";
import { IconChat, IconClose, IconShield, IconWhisper } from "./Icons";
import type { Translator } from "../i18n";
import { chatStore, type ChannelView, type ChatSnapshot, type MemberView } from "../store/chatStore";
import { copyTextSafe } from "../utils/clipboard";

interface ProfileSheetProps {
  leafPub: string | null;
  snap: ChatSnapshot;
  channel: ChannelView | undefined;
  members: MemberView[];
  t: Translator;
  onClose: () => void;
}

function roleRank(role: string): number {
  if (role === "owner") return 3;
  if (role === "admin") return 2;
  return 1;
}

function roleLabel(role: string, t: Translator): string {
  if (role === "owner") return t("inspector.roleOwner");
  if (role === "admin") return t("inspector.roleAdmin");
  return t("inspector.roleMember");
}

export function ProfileSheet({ leafPub, snap, channel, members, t, onClose }: ProfileSheetProps) {
  const { mounted, state } = usePresence(Boolean(leafPub), 210);
  const activeLeafPub = useLastValue(leafPub, mounted);
  const [confirmKind, setConfirmKind] = useState<null | "ban" | "block">(null);

  useEffect(() => {
    if (!leafPub) {
      setConfirmKind(null);
      return;
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [leafPub, onClose]);

  if (!mounted || !activeLeafPub) return null;

  const isSelf = snap.leaves.some((l) => l.leafPub === activeLeafPub);
  const myLeafSet = new Set(snap.leaves.map((l) => l.leafPub));
  const localLeaf = snap.leaves.find((l) => l.leafPub === activeLeafPub);
  const contact = snap.contacts.find((c) => c.leafPub === activeLeafPub);
  const memMatch = members.find((m) => m.leafPub === activeLeafPub);
  const displayName = localLeaf?.displayName || contact?.displayName || snap.peerNames[activeLeafPub] || memMatch?.displayName || activeLeafPub.slice(0, 10);
  const targetRole = memMatch?.role ?? "member";
  let actorLeaf = channel?.leafPub ?? "";
  let myRole = channel ? members.find((m) => m.leafPub === channel.leafPub)?.role ?? "member" : "member";
  let bestRank = roleRank(myRole);
  for (const m of members) {
    if (!myLeafSet.has(m.leafPub)) continue;
    const rank = roleRank(m.role);
    if (rank > bestRank || (rank === bestRank && channel && m.leafPub === channel.leafPub)) {
      bestRank = rank;
      actorLeaf = m.leafPub;
      myRole = m.role;
    }
  }
  const isOwner = myRole === "owner";
  const canBan = isOwner || myRole === "admin";
  const isDM = channel?.kind === "dm";
  const muted = snap.mutedLeaves.includes(activeLeafPub);

  const handleCopyId = () => {
    void copyTextSafe(activeLeafPub).then((ok) =>
      chatStore.showToast(ok ? t("common.copied") : t("common.copyFailed")),
    );
  };

  return (
    <div
      className={`app-modal-backdrop ${state === "exit" ? "app-modal-backdrop-exit" : ""}`}
      onClick={(e) => {
        if (state !== "exit" && e.target === e.currentTarget) onClose();
      }}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label={t("profileSheet.title")}
        className={`app-modal app-profile-sheet ${state === "exit" ? "app-modal-exit" : ""}`}
      >
        <div className="app-sheet-handle" aria-hidden="true" />
        <div className="app-modal-head">
          <strong style={{ fontSize: 15 }}>{t("profileSheet.title")}</strong>
          <button type="button" className="rsr-btn app-icon-round" onClick={onClose} aria-label={t("common.close")}>
            <IconClose size={16} />
          </button>
        </div>

        <div className="app-profile-sheet-head">
          <div className={`app-avatar app-avatar-lg ${isSelf ? "app-avatar-self" : ""}`}>
            {displayName.slice(0, 1).toUpperCase()}
          </div>
          <div className="app-profile-sheet-info">
            <div className="app-profile-hero-name">{displayName}</div>
            <div className="app-row" style={{ gap: 6 }}>
              <span className="rsr-badge rsr-mono">{roleLabel(targetRole, t)}</span>
              {isSelf && <span className="rsr-badge rsr-badge-ok">{t("profileSheet.you")}</span>}
            </div>
          </div>
        </div>

        <button type="button" className="app-id-copy-box" onClick={handleCopyId}>
          <span className="rsr-mono">{activeLeafPub.slice(0, 28)}…</span>
          <span className="app-link-accent">{t("common.copy")}</span>
        </button>

        {!isSelf && (
          <div className="app-profile-sheet-actions">
            {!isDM && (
              <>
                <button
                  type="button"
                  className="rsr-btn rsr-btn-accent app-btn-lg"
                  onClick={() => {
                    void chatStore.requestDM(snap.activeServerId, activeLeafPub).catch(chatStore.showError);
                    onClose();
                  }}
                >
                  <IconChat size={16} />
                  <span>{t("contactsModal.startDM")}</span>
                </button>
                <button
                  type="button"
                  className="rsr-btn app-btn-lg"
                  onClick={() => {
                    chatStore.setDirectedTarget(activeLeafPub);
                    onClose();
                  }}
                >
                  <IconWhisper size={16} />
                  <span>{t("profileSheet.whisper")}</span>
                </button>
              </>
            )}

            <button
              type="button"
              className="rsr-btn app-btn-lg"
              onClick={() => {
                void chatStore.setMuteLeaf(activeLeafPub, !muted).catch(chatStore.showError);
                onClose();
              }}
            >
              <span>{muted ? t("inspector.unmuteLeaf") : t("inspector.muteLeaf")}</span>
            </button>

            {snap.activeServerId && (
              confirmKind === "block" ? (
                <div className="app-confirm-box">
                  <span>{t("inspector.blockRootConfirm")}</span>
                  <div className="app-row" style={{ justifyContent: "flex-end", gap: 6 }}>
                    <button type="button" className="rsr-btn app-btn-sm" onClick={() => setConfirmKind(null)}>
                      {t("common.cancel")}
                    </button>
                    <button
                      type="button"
                      className="rsr-btn app-btn-sm app-btn-danger"
                      onClick={() => {
                        setConfirmKind(null);
                        void chatStore
                          .blockRootByLeaf(snap.activeServerId, activeLeafPub, true)
                          .then(() => chatStore.showToast(t("inspector.blocked")))
                          .catch(chatStore.showError);
                        onClose();
                      }}
                    >
                      {t("common.confirm")}
                    </button>
                  </div>
                </div>
              ) : (
                <button
                  type="button"
                  className="rsr-btn app-btn-danger app-btn-lg"
                  onClick={() => setConfirmKind("block")}
                >
                  <span>{t("inspector.blockRoot")}</span>
                </button>
              )
            )}

            {channel && !isDM && isOwner && targetRole !== "owner" && (
              <button
                type="button"
                className="rsr-btn app-btn-lg"
                onClick={() => {
                  void chatStore
                    .setRole(activeLeafPub, targetRole === "admin" ? "member" : "admin", actorLeaf)
                    .catch(chatStore.showError);
                  onClose();
                }}
              >
                <IconShield size={16} />
                <span>{targetRole === "admin" ? t("inspector.setMember") : t("inspector.setAdmin")}</span>
              </button>
            )}

            {channel && !isDM && canBan && targetRole !== "owner" && (
              confirmKind === "ban" ? (
                <div className="app-confirm-box">
                  <span>{t("inspector.banConfirm")}</span>
                  <div className="app-row" style={{ justifyContent: "flex-end", gap: 6 }}>
                    <button type="button" className="rsr-btn app-btn-sm" onClick={() => setConfirmKind(null)}>
                      {t("common.cancel")}
                    </button>
                    <button
                      type="button"
                      className="rsr-btn app-btn-sm app-btn-danger"
                      onClick={() => {
                        setConfirmKind(null);
                        void chatStore.banLeaf(activeLeafPub, actorLeaf).catch(chatStore.showError);
                        onClose();
                      }}
                    >
                      {t("common.confirm")}
                    </button>
                  </div>
                </div>
              ) : (
                <button
                  type="button"
                  className="rsr-btn app-btn-danger app-btn-lg"
                  onClick={() => setConfirmKind("ban")}
                >
                  <span>{t("inspector.ban")}</span>
                </button>
              )
            )}
          </div>
        )}
      </div>
    </div>
  );
}
