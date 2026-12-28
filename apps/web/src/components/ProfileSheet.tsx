import { IconChat, IconClose, IconShield, IconWhisper } from "./Icons";
import type { Translator } from "../i18n";
import { chatStore, type ChannelView, type ChatSnapshot, type MemberView } from "../store/chatStore";

interface ProfileSheetProps {
  leafPub: string | null;
  snap: ChatSnapshot;
  channel: ChannelView | undefined;
  members: MemberView[];
  t: Translator;
  onClose: () => void;
}

export function ProfileSheet({ leafPub, snap, channel, members, t, onClose }: ProfileSheetProps) {
  if (!leafPub) return null;

  const isSelf = snap.leaves.some((l) => l.leafPub === leafPub);
  const localLeaf = snap.leaves.find((l) => l.leafPub === leafPub);
  const contact = snap.contacts.find((c) => c.leafPub === leafPub);
  const displayName = localLeaf?.displayName || contact?.displayName || leafPub.slice(0, 10);
  const targetRole = members.find((m) => m.leafPub === leafPub)?.role ?? "member";
  const myRole = channel ? members.find((m) => m.leafPub === channel.leafPub)?.role ?? "member" : "member";
  const isOwner = myRole === "owner";
  const canBan = isOwner || myRole === "admin";
  const isDM = channel?.kind === "dm";
  const muted = snap.mutedLeaves.includes(leafPub);

  const handleCopyId = () => {
    void navigator.clipboard?.writeText(leafPub);
    chatStore.showToast(t("common.copied"));
  };

  return (
    <div
      className="app-modal-backdrop"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="app-modal app-profile-sheet">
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
              <span className="rsr-badge rsr-mono">{targetRole}</span>
              {isSelf && <span className="rsr-badge rsr-badge-ok">{t("profileSheet.you")}</span>}
            </div>
          </div>
        </div>

        <button type="button" className="app-id-copy-box" onClick={handleCopyId}>
          <span className="rsr-mono">{leafPub.slice(0, 28)}…</span>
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
                    void chatStore.requestDM(snap.activeServerId, leafPub).catch(chatStore.showError);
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
                    chatStore.setDirectedTarget(leafPub);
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
                void chatStore.setMuteLeaf(leafPub, !muted);
                onClose();
              }}
            >
              <span>{muted ? t("inspector.unmuteLeaf") : t("inspector.muteLeaf")}</span>
            </button>

            {channel && !isDM && isOwner && targetRole !== "owner" && (
              <button
                type="button"
                className="rsr-btn app-btn-lg"
                onClick={() => {
                  void chatStore.setRole(leafPub, targetRole === "admin" ? "member" : "admin");
                  onClose();
                }}
              >
                <IconShield size={16} />
                <span>{targetRole === "admin" ? t("inspector.setMember") : t("inspector.setAdmin")}</span>
              </button>
            )}

            {channel && !isDM && canBan && targetRole !== "owner" && (
              <button
                type="button"
                className="rsr-btn app-btn-danger app-btn-lg"
                onClick={() => {
                  void chatStore.banLeaf(leafPub);
                  onClose();
                }}
              >
                <span>{t("inspector.ban")}</span>
              </button>
            )}
          </div>
        )}
      </div>
    </div>
  );
}
