import { useRef, useState } from "react";
import { CustomSelect } from "../components/CustomSelect";
import { IconClose, IconComment, IconEdit, IconImage, IconPlus, IconTrash } from "../components/Icons";
import { Lightbox } from "../components/Lightbox";
import { MarkdownText } from "../components/MarkdownText";
import { useLastValue, usePresence } from "../hooks/usePresence";
import type { Translator } from "../i18n";
import { copyTextSafe } from "../utils/clipboard";
import {
  channelKey,
  chatStore,
  isOwnPersonalChannel,
  resolveChannelOwner,
  type ChannelView,
  type ChatSnapshot,
  type MessageView,
} from "../store/chatStore";

interface MomentsFeedProps {
  snap: ChatSnapshot;
  singleChannel: ChannelView | undefined;
  t: Translator;
}

function formatMomentTime(ms: number): string {
  if (!ms) return "";
  const d = new Date(ms);
  const mm = String(d.getMonth() + 1).padStart(2, "0");
  const dd = String(d.getDate()).padStart(2, "0");
  const hh = String(d.getHours()).padStart(2, "0");
  const mi = String(d.getMinutes()).padStart(2, "0");
  return `${mm}-${dd} ${hh}:${mi}`;
}

export function MomentsFeed({ snap, singleChannel, t }: MomentsFeedProps) {
  const [composerOpen, setComposerOpen] = useState(false);
  const [draft, setDraft] = useState("");
  const [openCommentId, setOpenCommentId] = useState<string | null>(null);
  const [commentDrafts, setCommentDrafts] = useState<Record<string, string>>({});
  const [lightboxSrc, setLightboxSrc] = useState<string | null>(null);
  const [uploading, setUploading] = useState(false);
  const fileRef = useRef<HTMLInputElement | null>(null);

  const myLeafSet = new Set(snap.leaves.map((l) => l.leafPub));
  const personalChannels = singleChannel
    ? [singleChannel]
    : snap.channels.filter((c) => c.serverId === snap.activeServerId && c.kind === "personal");

  const ownFeeds = personalChannels.filter((c) => isOwnPersonalChannel(c, myLeafSet, snap.membersByChannel));
  const subscribedFeeds = personalChannels.filter((c) => !isOwnPersonalChannel(c, myLeafSet, snap.membersByChannel));
  const [filterId, setFilterId] = useState<string>("all");
  const effectiveFilter =
    filterId === "all" ||
    (filterId === "mine" && ownFeeds.length > 0) ||
    personalChannels.some((c) => c.channelId === filterId)
      ? filterId
      : "all";
  const visibleChannels =
    effectiveFilter === "all"
      ? personalChannels
      : effectiveFilter === "mine"
        ? ownFeeds
        : personalChannels.filter((c) => c.channelId === effectiveFilter);
  const selectedSubscribed =
    effectiveFilter !== "all" && effectiveFilter !== "mine"
      ? subscribedFeeds.find((c) => c.channelId === effectiveFilter)
      : undefined;

  const [postFeedId, setPostFeedId] = useState(ownFeeds[0]?.channelId ?? "");
  const effectivePostFeed = ownFeeds.find((c) => c.channelId === postFeedId) ?? ownFeeds[0];
  const composerPresence = usePresence(composerOpen && Boolean(effectivePostFeed), 170);
  const commentPresence = usePresence(Boolean(openCommentId), 150);
  const renderedCommentId = useLastValue(openCommentId, commentPresence.mounted);

  const leafName = (pub: string) => {
    const local = snap.leaves.find((l) => l.leafPub === pub);
    if (local) return local.displayName;
    const contact = snap.contacts.find((c) => c.leafPub === pub);
    if (contact?.displayName) return contact.displayName;
    if (snap.peerNames[pub]) return snap.peerNames[pub];
    return pub.slice(0, 8);
  };

  interface MomentEntry {
    channel: ChannelView;
    post: MessageView;
    comments: MessageView[];
  }

  const entries: MomentEntry[] = [];
  for (const ch of visibleChannels) {
    const list = snap.messagesByChannel[channelKey(ch.serverId, ch.channelId)] ?? [];
    const byReply = new Map<string, MessageView[]>();
    const roots: MessageView[] = [];
    for (const msg of list) {
      if (msg.retracted) continue;
      if (msg.replyTo) {
        const arr = byReply.get(msg.replyTo) ?? [];
        arr.push(msg);
        byReply.set(msg.replyTo, arr);
      } else {
        roots.push(msg);
      }
    }
    for (const post of roots) {
      entries.push({
        channel: ch,
        post,
        comments: byReply.get(post.messageId) ?? [],
      });
    }
  }
  entries.sort((a, b) => b.post.serverTimeMs - a.post.serverTimeMs || b.post.channelSeq - a.post.channelSeq);

  const staged = effectivePostFeed
    ? snap.pendingAttachments.filter((a) => a.channelId === effectivePostFeed.channelId)
    : [];

  const handlePublish = async () => {
    if (!effectivePostFeed) return;
    if (!draft.trim() && staged.length === 0) return;
    const text = draft;
    setDraft("");
    try {
      await chatStore.sendBroadcastPost(
        effectivePostFeed.serverId,
        effectivePostFeed.channelId,
        effectivePostFeed.leafPub,
        text,
      );
      setComposerOpen(false);
    } catch (err) {
      setDraft(text);
      chatStore.showError(err);
    }
  };

  const handleUpload = async (file: File | undefined) => {
    if (!file || !effectivePostFeed) return;
    setUploading(true);
    try {
      await chatStore.stageAttachment(file, effectivePostFeed.channelId);
    } catch (err) {
      chatStore.showError(err);
    } finally {
      setUploading(false);
      if (fileRef.current) fileRef.current.value = "";
    }
  };

  const handleComment = async (entry: MomentEntry) => {
    const text = (commentDrafts[entry.post.messageId] ?? "").trim();
    if (!text) return;
    setCommentDrafts((prev) => ({ ...prev, [entry.post.messageId]: "" }));
    try {
      await chatStore.sendComment(
        entry.channel.serverId,
        entry.channel.channelId,
        entry.post.messageId,
        text,
        entry.channel.leafPub || effectivePostFeed?.leafPub || snap.activeLeafPub,
      );
    } catch (err) {
      setCommentDrafts((prev) => ({ ...prev, [entry.post.messageId]: text }));
      chatStore.showError(err);
    }
  };

  return (
    <div className="app-stream app-pane-enter">
      <div className="moments-wrap">
        <div className="moments-intro">
          <div>
            <h2 className="moments-heading">{singleChannel ? singleChannel.title || singleChannel.slug : t("moments.title")}</h2>
            <p className="moments-sub">{t("moments.subtitle")}</p>
          </div>
          <div className="app-row" style={{ gap: 6, flexWrap: "wrap", justifyContent: "flex-end" }}>
            {!singleChannel && personalChannels.length > 0 && (
              <button
                type="button"
                className="rsr-btn app-btn-sm"
                onClick={() => chatStore.setModal("broadcast", "manage")}
              >
                {t("moments.manageBtn")} ({personalChannels.length})
              </button>
            )}
            {!singleChannel && (
              <>
                <button
                  type="button"
                  className="rsr-btn app-btn-sm"
                  onClick={() => chatStore.setModal("broadcast", "subscribe")}
                >
                  <span>{t("moments.subscribeBtn")}</span>
                </button>
                <button
                  type="button"
                  className="rsr-btn app-btn-sm"
                  onClick={() => chatStore.setModal("broadcast", "create")}
                >
                  <IconPlus size={14} />
                  <span>{t("moments.createOwn")}</span>
                </button>
              </>
            )}
            {effectivePostFeed && (
              <button
                type="button"
                className="rsr-btn rsr-btn-accent app-btn-sm"
                onClick={() => setComposerOpen((prev) => !prev)}
              >
                {composerOpen ? <IconClose size={14} /> : <IconEdit size={14} />}
                <span>{composerOpen ? t("common.cancel") : t("moments.newPost")}</span>
              </button>
            )}
          </div>
        </div>

        {!singleChannel && personalChannels.length > 0 && (
          <div className="moments-filter-row">
            <button
              type="button"
              className={`app-filter-pill ${effectiveFilter === "all" ? "app-filter-pill-active" : ""}`}
              onClick={() => setFilterId("all")}
            >
              {t("moments.filterAll")} ({personalChannels.length})
            </button>
            {ownFeeds.length > 0 && (
              <button
                type="button"
                className={`app-filter-pill ${effectiveFilter === "mine" ? "app-filter-pill-active" : ""}`}
                onClick={() => setFilterId("mine")}
              >
                {t("moments.filterMine")} ({ownFeeds.length})
              </button>
            )}
            {personalChannels.map((ch) => (
              <button
                key={ch.channelId}
                type="button"
                className={`app-filter-pill ${effectiveFilter === ch.channelId ? "app-filter-pill-active" : ""}`}
                onClick={() => setFilterId(ch.channelId)}
              >
                {ch.title || `#${ch.slug}`}
              </button>
            ))}
          </div>
        )}

        {selectedSubscribed && (
          <div className="moments-sub-bar">
            <div className="moments-manage-meta">
              <div className="moments-manage-title">{selectedSubscribed.title || selectedSubscribed.slug}</div>
              <div className="moments-manage-sub">
                {resolveChannelOwner(selectedSubscribed, snap.membersByChannel) && (
                  <span className="rsr-badge">
                    {t("moments.ownerLabel", { name: leafName(resolveChannelOwner(selectedSubscribed, snap.membersByChannel)) })}
                  </span>
                )}
                <span className="rsr-mono">#{selectedSubscribed.slug}@{selectedSubscribed.hostServer}</span>
              </div>
            </div>
            <div className="app-row" style={{ gap: 6, flexShrink: 0 }}>
              <button
                type="button"
                className="rsr-btn app-btn-sm"
                onClick={() => {
                  const freq = `#${selectedSubscribed.slug}@${selectedSubscribed.hostServer}`;
                  void copyTextSafe(freq).then((ok) =>
                    chatStore.showToast(ok ? t("common.copied") : t("common.copyFailed")),
                  );
                }}
              >
                {t("moments.copyFreq")}
              </button>
              <button
                type="button"
                className="rsr-btn app-btn-sm"
                onClick={() =>
                  void chatStore
                    .syncChannel(selectedSubscribed.serverId, selectedSubscribed.channelId)
                    .then(() => chatStore.showToast(t("moments.synced")))
                    .catch(chatStore.showError)
                }
              >
                {t("common.refresh")}
              </button>
              <button
                type="button"
                className="rsr-btn app-btn-danger app-btn-sm"
                onClick={() =>
                  void chatStore
                    .leaveChannel(selectedSubscribed.serverId, selectedSubscribed.channelId, selectedSubscribed.leafPub)
                    .then(() => {
                      setFilterId("all");
                      chatStore.showToast(t("moments.unsubscribed"));
                    })
                    .catch(chatStore.showError)
                }
              >
                {t("moments.unsubscribe")}
              </button>
            </div>
          </div>
        )}

        {composerPresence.mounted && effectivePostFeed && (
          <section className={`moments-composer app-reveal ${composerPresence.state === "exit" ? "app-reveal-exit" : ""}`}>
            <div className="app-between" style={{ gap: 8 }}>
              <span className="rsr-badge">
                {t("moments.callsignBadge", {
                  name: leafName(resolveChannelOwner(effectivePostFeed, snap.membersByChannel) || effectivePostFeed.leafPub),
                })}
              </span>
            </div>
            <textarea
              className="app-composer-input"
              rows={3}
              autoFocus
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              placeholder={t("moments.placeholder")}
            />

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

            <div className="app-composer-bar">
              <div className="app-composer-tools">
                {ownFeeds.length > 1 && (
                  <CustomSelect
                    variant="pill"
                    value={effectivePostFeed.channelId}
                    options={ownFeeds.map((f) => ({ value: f.channelId, label: f.title || f.slug }))}
                    onChange={setPostFeedId}
                    title={t("moments.selectFeed")}
                  />
                )}
                <input
                  ref={fileRef}
                  type="file"
                  accept="image/*"
                  style={{ display: "none" }}
                  onChange={(e) => void handleUpload(e.target.files?.[0])}
                />
                <button type="button" className="rsr-btn app-btn-sm" disabled={uploading} onClick={() => fileRef.current?.click()}>
                  <IconImage size={14} />
                  <span>{uploading ? t("chat.uploading") : t("chat.attach")}</span>
                </button>
              </div>
              <button
                type="button"
                className="rsr-btn rsr-btn-accent app-btn-sm"
                disabled={!draft.trim() && staged.length === 0}
                onClick={() => void handlePublish()}
              >
                {t("moments.publish")}
              </button>
            </div>
          </section>
        )}

        {entries.length === 0 ? (
          <div className="app-card-panel app-empty-compact">
            <span>{t("moments.empty")}</span>
          </div>
        ) : (
          entries.map((entry) => {
            const { channel, post, comments } = entry;
            const author = leafName(post.senderLeaf);
            const isSelf = myLeafSet.has(post.senderLeaf);
            const imgs = post.attachmentIds ?? [];
            const commentVal = commentDrafts[post.messageId] ?? "";
            const commentOpen = openCommentId === post.messageId;
            const commentMounted = commentPresence.mounted && renderedCommentId === post.messageId;
            const commentExiting = commentMounted && (!commentOpen || commentPresence.state === "exit");
            const galleryClass = imgs.length === 1 ? "moments-gallery moments-gallery-1" : "moments-gallery moments-gallery-grid";

            return (
              <article key={post.messageId} className="moments-card">
                <div className="moments-card-head">
                  <div className={`app-avatar ${isSelf ? "app-avatar-self" : ""}`}>
                    {author.slice(0, 1).toUpperCase()}
                  </div>
                  <div className="moments-author-col">
                    <div className="app-between">
                      <span className="moments-author-name">{author}</span>
                      <span className="rsr-badge rsr-mono">#{channel.slug}</span>
                    </div>
                    <span className="moments-time">{formatMomentTime(post.serverTimeMs)}</span>
                  </div>
                </div>

                {post.text && (
                  <div className="moments-body">
                    <MarkdownText text={post.text} />
                  </div>
                )}

                {imgs.length > 0 && (
                  <div className={galleryClass}>
                    {imgs.map((oid) => {
                      const url = chatStore.mediaDownloadURL(post.serverId, post.channelId, oid, channel.leafPub);
                      return (
                        <img
                          key={oid}
                          src={url}
                          alt={t("chat.imageAlt")}
                          className="moments-photo"
                          loading="lazy"
                          onClick={() => setLightboxSrc(url)}
                        />
                      );
                    })}
                  </div>
                )}

                <div className="moments-actions">
                  <button
                    type="button"
                    className={`app-action-chip ${commentOpen ? "app-action-chip-active" : ""}`}
                    onClick={() => setOpenCommentId(commentOpen ? null : post.messageId)}
                  >
                    <IconComment size={14} />
                    <span>{comments.length > 0 ? t("moments.commentsCount", { count: String(comments.length) }) : t("moments.commentSend")}</span>
                  </button>
                  {isSelf && (
                    <button
                      type="button"
                      className="app-action-chip"
                      onClick={() => void chatStore.retractMessage(post).catch(chatStore.showError)}
                    >
                      <IconTrash size={14} />
                      <span>{t("chat.retract")}</span>
                    </button>
                  )}
                </div>

                {(comments.length > 0 || commentMounted) && (
                  <div className="moments-comments">
                    {comments.map((cm) => (
                      <div key={cm.messageId} className="moments-comment-row">
                        <strong className="moments-comment-author">{leafName(cm.senderLeaf)}</strong>
                        <span className="moments-comment-text">{cm.text}</span>
                      </div>
                    ))}
                    {commentMounted && (
                      <div className={`moments-comment-input-row app-reveal ${commentExiting ? "app-reveal-exit" : ""}`}>
                        <input
                          className="app-input moments-comment-input"
                          autoFocus
                          value={commentVal}
                          onChange={(e) => setCommentDrafts((prev) => ({ ...prev, [post.messageId]: e.target.value }))}
                          onKeyDown={(e) => {
                            if (e.key === "Enter") {
                              e.preventDefault();
                              void handleComment(entry);
                            }
                          }}
                          placeholder={t("moments.commentPlaceholder")}
                        />
                        <button
                          type="button"
                          className="rsr-btn rsr-btn-accent app-btn-sm"
                          disabled={!commentVal.trim()}
                          onClick={() => void handleComment(entry)}
                        >
                          {t("moments.commentSend")}
                        </button>
                      </div>
                    )}
                  </div>
                )}
              </article>
            );
          })
        )}
      </div>

      <Lightbox
        src={lightboxSrc}
        alt={t("chat.imageAlt")}
        closeLabel={t("common.close")}
        onClose={() => setLightboxSrc(null)}
      />
    </div>
  );
}
