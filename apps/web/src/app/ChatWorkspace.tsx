import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { copyTextSafe } from "../utils/clipboard";
import { CustomSelect } from "../components/CustomSelect";
import {
  IconBack,
  IconChat,
  IconContacts,
  IconGlobe,
  IconHash,
  IconImage,
  IconInfo,
  IconLock,
  IconMe,
  IconMoments,
  IconMoon,
  IconPlus,
  IconReply,
  IconSend,
  IconSparkles,
  IconSticker,
  IconSun,
  IconTrash,
  IconUser,
  IconWhisper,
} from "../components/Icons";
import { Lightbox } from "../components/Lightbox";
import { Logo } from "../components/Logo";
import { MarkdownText } from "../components/MarkdownText";
import { ProfileSheet } from "../components/ProfileSheet";
import { usePresence } from "../hooks/usePresence";
import type { Translator } from "../i18n";
import { channelKey, chatStore, type AppTab, type ChannelView, type ChatSnapshot, type MessageView } from "../store/chatStore";
import { CardRenderer } from "../stylepacks/CardRenderer";
import { ContactsPane } from "./ContactsPane";
import { InspectorDrawer } from "./InspectorDrawer";
import { MePane } from "./MePane";
import { Modals } from "./Modals";
import { MomentsFeed } from "./MomentsFeed";

interface ChatWorkspaceProps {
  snap: ChatSnapshot;
  t: Translator;
}

type InboxFilter = "all" | "groups" | "dm";

const ADD_SERVER_VALUE = "__add_server__";
const GROUP_WINDOW_MS = 5 * 60 * 1000;

function formatTime(ms: number): string {
  if (!ms) return "";
  const d = new Date(ms);
  return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
}

function dayKey(ms: number): string {
  const d = new Date(ms);
  return `${d.getFullYear()}-${d.getMonth() + 1}-${d.getDate()}`;
}

function formatDateDivider(ms: number, t: Translator): string {
  if (!ms) return "";
  const now = new Date();
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  const target = new Date(ms);
  const targetDay = new Date(target.getFullYear(), target.getMonth(), target.getDate()).getTime();
  if (targetDay === today) return t("chat.today");
  if (targetDay === today - 86400000) return t("chat.yesterday");
  return `${String(target.getMonth() + 1).padStart(2, "0")}-${String(target.getDate()).padStart(2, "0")}`;
}

function formatInboxTime(ms: number): string {
  if (!ms) return "";
  const now = new Date();
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  const d = new Date(ms);
  const dDay = new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
  if (dDay === today) return formatTime(ms);
  return `${String(d.getMonth() + 1).padStart(2, "0")}/${String(d.getDate()).padStart(2, "0")}`;
}

function previewText(msg: MessageView | undefined, t: Translator): string {
  if (!msg) return t("inbox.noMessagesYet");
  if (msg.retracted) return t("chat.retracted");
  if (msg.sticker) return t("chat.quoteSticker");
  if (msg.card) return t("chat.quoteCard");
  if (msg.text) return msg.text.replace(/\s+/g, " ").trim();
  if (msg.attachmentIds && msg.attachmentIds.length > 0) return t("chat.quoteImage");
  return t("inbox.noMessagesYet");
}

function quoteSummary(msg: MessageView, t: Translator): string {
  if (msg.retracted) return t("chat.retracted");
  if (msg.sticker) return t("chat.quoteSticker");
  if (msg.card) return msg.card.fallbackText || t("chat.quoteCard");
  if (msg.text) return msg.text.slice(0, 60);
  if (msg.attachmentIds && msg.attachmentIds.length > 0) return t("chat.quoteImage");
  return "";
}

function isNarrowScreen(): boolean {
  try {
    return window.matchMedia("(max-width: 959px)").matches;
  } catch {
    return false;
  }
}

function isCoarsePointer(): boolean {
  try {
    return window.matchMedia("(pointer: coarse)").matches;
  } catch {
    return false;
  }
}

export function ChatWorkspace({ snap, t }: ChatWorkspaceProps) {
  const [draft, setDraft] = useState("");
  const [filter, setFilter] = useState<InboxFilter>("all");
  const [lightboxSrc, setLightboxSrc] = useState<string | null>(null);
  const [uploading, setUploading] = useState(false);
  const [plusOpen, setPlusOpen] = useState(false);
  const [stickerOpen, setStickerOpen] = useState(false);
  const [selectedMsgId, setSelectedMsgId] = useState<string | null>(null);
  const [profileLeaf, setProfileLeaf] = useState<string | null>(null);
  const [unreadBelow, setUnreadBelow] = useState(0);
  const [narrow, setNarrow] = useState(isNarrowScreen);
  const [inlineJoinToken, setInlineJoinToken] = useState("");
  const [joinBusy, setJoinBusy] = useState(false);
  const plusPresence = usePresence(plusOpen, 140);
  const stickerPresence = usePresence(stickerOpen, 140);

  const fileRef = useRef<HTMLInputElement | null>(null);
  const stickerFileRef = useRef<HTMLInputElement | null>(null);
  const streamRef = useRef<HTMLDivElement | null>(null);
  const composerRef = useRef<HTMLTextAreaElement | null>(null);
  const plusRef = useRef<HTMLDivElement | null>(null);
  const stickerRef = useRef<HTMLDivElement | null>(null);
  const lastKeyRef = useRef<string>("");
  const lastCountRef = useRef<number>(0);

  const activeServer = snap.servers.find((s) => s.serverId === snap.activeServerId);
  const serverChannels = snap.channels.filter((c) => c.serverId === snap.activeServerId);
  const chatChannels = serverChannels.filter((c) => c.kind !== "personal");
  const activeChannel =
    snap.activeTab === "chats" ? chatChannels.find((c) => c.channelId === snap.activeChannelId) : undefined;
  const activeKey = activeChannel ? channelKey(activeChannel.serverId, activeChannel.channelId) : "";
  const messages = activeKey ? snap.messagesByChannel[activeKey] ?? [] : [];
  const members = activeKey ? snap.membersByChannel[activeKey] ?? [] : [];
  const staged = activeChannel ? snap.pendingAttachments.filter((a) => a.channelId === activeChannel.channelId) : [];

  const isDM = activeChannel?.kind === "dm";
  const dmDowngraded = Boolean(isDM && activeServer?.policy && !activeServer.policy.dm_e2ee);
  const dmE2EE = Boolean(isDM && !dmDowngraded);
  const activeLeafObj = snap.leaves.find((l) => l.leafPub === snap.activeLeafPub);
  const activeLeafRegistered = Boolean(
    activeLeafObj && activeServer && (activeLeafObj.registeredServers ?? []).includes(activeServer.serverId),
  );
  const activeLeafJoined = Boolean(
    isDM || !activeChannel || members.some((m) => m.leafPub === snap.activeLeafPub),
  );
  const ownerOrAdminLeaf = useMemo(() => {
    for (const m of members) {
      if ((m.role === "owner" || m.role === "admin") && snap.leaves.some((l) => l.leafPub === m.leafPub)) {
        return m.leafPub;
      }
    }
    return "";
  }, [members, snap.leaves]);
  const canAutoJoinCurrentPrivate = Boolean(
    activeChannel?.kind === "private" &&
      (ownerOrAdminLeaf || activeChannel.allowSameRoot || activeChannel.savedJoinToken),
  );
  const needsInlineToken = Boolean(
    activeChannel?.kind === "private" && !activeLeafJoined && !canAutoJoinCurrentPrivate,
  );
  const composerBlocked = Boolean(activeChannel && !isDM && !activeLeafJoined);

  const handleJoinCurrentWithActiveLeaf = async (tokenOverride = "") => {
    if (!activeChannel || !activeServer || !activeLeafObj) return;
    setJoinBusy(true);
    try {
      if (!activeLeafRegistered) {
        await chatStore.registerLeaf(activeServer.serverId, activeLeafObj.leafPub);
      }
      if (activeChannel.kind === "private" && ownerOrAdminLeaf) {
        await chatStore.inviteToChannel(activeServer.serverId, activeChannel.channelId, ownerOrAdminLeaf, activeLeafObj.leafPub);
      } else {
        const useTok =
          tokenOverride.trim() ||
          (activeChannel.kind === "private" ? activeChannel.savedJoinToken ?? "" : "");
        await chatStore.joinChannelWithLeaf(activeChannel, activeLeafObj.leafPub, useTok);
      }
      setInlineJoinToken("");
      chatStore.showToast(t("chat.joinWithCallsignDone", { name: activeLeafObj.displayName }));
    } catch (err) {
      chatStore.showError(err);
    } finally {
      setJoinBusy(false);
    }
  };

  const totalUnread = useMemo(
    () => Object.values(snap.unreadByChannel).reduce((sum, n) => sum + n, 0),
    [snap.unreadByChannel],
  );
  const serverUnread = useMemo(() => {
    const out: Record<string, number> = {};
    for (const [k, n] of Object.entries(snap.unreadByChannel)) {
      if (n <= 0) continue;
      const idx = k.indexOf(":");
      if (idx <= 0) continue;
      const sid = k.slice(0, idx);
      out[sid] = (out[sid] ?? 0) + n;
    }
    return out;
  }, [snap.unreadByChannel]);
  const filterUnread = useMemo(() => {
    let groups = 0;
    let dm = 0;
    for (const ch of chatChannels) {
      const n = snap.unreadByChannel[channelKey(ch.serverId, ch.channelId)] ?? 0;
      if (n <= 0) continue;
      if (ch.kind === "dm") dm += n;
      else groups += n;
    }
    return { groups, dm };
  }, [chatChannels, snap.unreadByChannel]);
  const pendingCount = snap.pendingDMRequests.length;

  useEffect(() => {
    const mq = window.matchMedia("(max-width: 959px)");
    const onChange = () => setNarrow(mq.matches);
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  }, []);

  useEffect(() => {
    const el = streamRef.current;
    if (!el || snap.activeTab !== "chats" || !activeChannel) return;
    const channelChanged = lastKeyRef.current !== activeKey;
    if (channelChanged) {
      const saved = chatStore.getChannelScroll(activeKey);
      el.scrollTo({
        top: saved !== undefined ? saved : el.scrollHeight,
        behavior: "auto",
      });
      setUnreadBelow(0);
    } else if (messages.length > lastCountRef.current) {
      const nearBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 140;
      if (nearBottom) {
        el.scrollTo({ top: el.scrollHeight, behavior: "smooth" });
        setUnreadBelow(0);
      } else {
        setUnreadBelow((prev) => prev + (messages.length - lastCountRef.current));
      }
    }
    lastKeyRef.current = activeKey;
    lastCountRef.current = messages.length;
  }, [activeKey, messages.length, snap.activeTab, activeChannel]);

  useEffect(() => {
    const ta = composerRef.current;
    if (!ta) return;
    ta.style.height = "auto";
    ta.style.height = `${Math.min(ta.scrollHeight, 120)}px`;
  }, [draft]);

  const handleStreamScroll = useCallback(() => {
    const el = streamRef.current;
    if (!activeKey || !el) return;
    chatStore.saveChannelScroll(activeKey, el.scrollTop);
    if (el.scrollHeight - el.scrollTop - el.clientHeight < 80) {
      setUnreadBelow(0);
    }
  }, [activeKey]);

  const jumpToBottom = () => {
    const el = streamRef.current;
    if (!el) return;
    el.scrollTo({ top: el.scrollHeight, behavior: "smooth" });
    setUnreadBelow(0);
  };

  useEffect(() => {
    if (!plusOpen && !stickerOpen) return;
    const onDocDown = (e: MouseEvent) => {
      const target = e.target as Node;
      if (plusOpen && plusRef.current && !plusRef.current.contains(target)) {
        setPlusOpen(false);
      }
      if (stickerOpen && stickerRef.current && !stickerRef.current.contains(target)) {
        setStickerOpen(false);
      }
    };
    document.addEventListener("mousedown", onDocDown);
    return () => document.removeEventListener("mousedown", onDocDown);
  }, [plusOpen, stickerOpen]);

  const leafName = useCallback(
    (pub: string) => {
      const local = snap.leaves.find((l) => l.leafPub === pub);
      if (local) return local.displayName;
      const contact = snap.contacts.find((c) => c.leafPub === pub);
      if (contact?.displayName) return contact.displayName;
      if (snap.peerNames[pub]) return snap.peerNames[pub];
      return pub.slice(0, 8);
    },
    [snap.leaves, snap.contacts, snap.peerNames],
  );

  const channelDisplayTitle = useCallback(
    (ch: ChannelView): string => {
      if (ch.kind === "dm") {
        const dm = snap.dms.find((d) => d.serverId === ch.serverId && d.channelId === ch.channelId);
        if (dm?.peerLeaf) {
          return leafName(dm.peerLeaf);
        }
        const key = channelKey(ch.serverId, ch.channelId);
        const chMembers = snap.membersByChannel[key] ?? [];
        const peer = chMembers.find((m) => m.leafPub !== ch.leafPub);
        if (peer) return leafName(peer.leafPub);
        if (ch.title && ch.title !== "dm" && ch.title !== "DM") return ch.title;
        return t("chat.dmPeerFallback");
      }
      return ch.title || ch.slug;
    },
    [snap.dms, snap.membersByChannel, leafName, t],
  );

  const myLeafSet = useMemo(() => new Set(snap.leaves.map((l) => l.leafPub)), [snap.leaves]);

  const filteredConversations = useMemo(() => {
    const base = chatChannels.filter((ch) => {
      if (filter === "groups") return ch.kind === "public" || ch.kind === "private";
      if (filter === "dm") return ch.kind === "dm";
      return true;
    });
    return base
      .map((ch) => {
        const key = channelKey(ch.serverId, ch.channelId);
        const list = snap.messagesByChannel[key] ?? [];
        const last = list.length > 0 ? list[list.length - 1] : undefined;
        return {
          channel: ch,
          key,
          last,
          lastTime: last?.serverTimeMs ?? 0,
          unread: snap.unreadByChannel[key] ?? 0,
        };
      })
      .sort((a, b) => b.lastTime - a.lastTime || channelDisplayTitle(a.channel).localeCompare(channelDisplayTitle(b.channel)));
  }, [chatChannels, filter, snap.messagesByChannel, snap.unreadByChannel, channelDisplayTitle]);

  const handleSend = async () => {
    if (composerBlocked) return;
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

  const handleServerPick = (val: string) => {
    if (val === ADD_SERVER_VALUE) {
      chatStore.setModal("server");
      return;
    }
    void chatStore.selectServer(val);
  };

  const renderChannelAvatar = (ch: ChannelView) => {
    if (ch.kind === "private") {
      return (
        <div className="app-conv-avatar app-conv-avatar-private">
          <IconLock size={17} />
        </div>
      );
    }
    if (ch.kind === "dm") {
      const label = channelDisplayTitle(ch);
      return (
        <div className="app-conv-avatar app-conv-avatar-dm">
          {(label || t("chat.dmPeerFallback")).slice(0, 1).toUpperCase()}
        </div>
      );
    }
    return (
      <div className="app-conv-avatar">
        <IconHash size={17} />
      </div>
    );
  };

  const navTabs: Array<{ id: AppTab; label: string; icon: React.ReactNode; badge: number }> = [
    { id: "chats", label: t("tabs.chats"), icon: <IconChat size={20} />, badge: totalUnread },
    { id: "moments", label: t("tabs.moments"), icon: <IconMoments size={20} />, badge: snap.unreadBroadcasts },
    { id: "contacts", label: t("tabs.contacts"), icon: <IconContacts size={20} />, badge: pendingCount },
    { id: "me", label: t("tabs.me"), icon: <IconMe size={20} />, badge: 0 },
  ];

  const shellClasses = [
    "app-shell",
    snap.activeTab !== "chats" ? "app-shell-single" : "",
    snap.activeTab === "chats" && snap.mobileInDetail ? "app-shell-chat" : "",
  ]
    .filter(Boolean)
    .join(" ");

  const rootLabelByPub = useMemo(() => {
    const map: Record<string, string> = {};
    for (const r of snap.roots) {
      map[r.rootPub] = r.label;
    }
    return map;
  }, [snap.roots]);

  const showRootInServer = snap.roots.length > 1;
  const serverOptions = [
    ...snap.servers.map((srv) => {
      const status = srv.connected ? t("nav.connected") : t("nav.offline");
      const rootLabel = showRootInServer ? rootLabelByPub[srv.rootPub] : "";
      return {
        value: srv.serverId,
        label: srv.hostServer,
        meta: rootLabel ? `${rootLabel} · ${status}` : status,
      };
    }),
    { value: ADD_SERVER_VALUE, label: `+ ${t("nav.addServer")}` },
  ];

  const mobileTabbarHidden = snap.activeTab === "chats" && snap.mobileInDetail;

  return (
    <div className={shellClasses}>
      <nav className="app-rail">
        <div className="app-rail-logo" data-tooltip={t("brand.name")}>
          <Logo size={26} />
        </div>

        {navTabs.map((tab) => (
          <button
            key={tab.id}
            type="button"
            className={`app-rail-btn ${snap.activeTab === tab.id ? "app-rail-btn-active" : ""}`}
            onClick={() => chatStore.setActiveTab(tab.id)}
            data-tooltip={tab.label}
          >
            {tab.icon}
            {tab.badge > 0 && <span className="app-rail-badge">{tab.badge > 99 ? "99+" : tab.badge}</span>}
          </button>
        ))}

        <div className="app-rail-divider" />

        {snap.servers.map((srv) => {
          const sUnread = serverUnread[srv.serverId] ?? 0;
          const rootLabel = showRootInServer ? rootLabelByPub[srv.rootPub] : "";
          const tip = rootLabel ? `${srv.hostServer} (${rootLabel})` : srv.hostServer;
          return (
            <button
              key={srv.serverId}
              type="button"
              className={`app-rail-btn app-rail-server ${srv.serverId === snap.activeServerId ? "app-rail-server-active" : ""}`}
              onClick={() => void chatStore.selectServer(srv.serverId)}
              data-tooltip={tip}
            >
              {(srv.hostServer || "S").slice(0, 2).toUpperCase()}
              {sUnread > 0 && <span className="app-rail-badge">{sUnread > 99 ? "99+" : sUnread}</span>}
              <span className={`app-rail-dot ${srv.connected ? "app-rail-dot-on" : "app-rail-dot-off"}`} />
            </button>
          );
        })}

        <button type="button" className="app-rail-btn" onClick={() => chatStore.setModal("server")} data-tooltip={t("nav.addServer")}>
          <IconPlus size={18} />
        </button>

        <div className="app-rail-spacer" />

        <button type="button" className="app-rail-btn" onClick={chatStore.toggleLocale} data-tooltip={t("wb.locale.switch")}>
          <IconGlobe size={18} />
        </button>
        <button
          type="button"
          className="app-rail-btn"
          onClick={chatStore.toggleTheme}
          data-tooltip={snap.theme === "light" ? t("wb.theme.toDark") : t("wb.theme.toLight")}
        >
          {snap.theme === "light" ? <IconMoon size={18} /> : <IconSun size={18} />}
        </button>
      </nav>

      {snap.activeTab === "chats" && (
        <aside className="app-sidebar" inert={narrow && snap.mobileInDetail ? true : undefined}>
          <div className="app-sidebar-head">
            <div className="app-server-picker">
              <CustomSelect
                variant="pill"
                value={snap.activeServerId}
                options={serverOptions}
                onChange={handleServerPick}
                title={activeServer?.hostServer}
              />
              <span className={`app-status-dot ${activeServer?.connected ? "app-status-dot-on" : "app-status-dot-off"}`} />
            </div>
            <button
              type="button"
              className="rsr-btn app-icon-round"
              onClick={() => chatStore.setModal("channel")}
              data-tooltip={t("nav.newChannel")}
              aria-label={t("nav.newChannel")}
            >
              <IconPlus size={17} />
            </button>
          </div>

          <div className="app-filter-bar">
            {(["all", "groups", "dm"] as const).map((f) => {
              const count = f === "groups" ? filterUnread.groups : f === "dm" ? filterUnread.dm : 0;
              return (
                <button
                  key={f}
                  type="button"
                  className={`app-filter-pill ${filter === f ? "app-filter-pill-active" : ""}`}
                  onClick={() => setFilter(f)}
                >
                  <span>{f === "all" ? t("inbox.filterAll") : f === "groups" ? t("inbox.filterGroups") : t("inbox.filterDM")}</span>
                  {count > 0 && <span className="app-filter-count">{count > 99 ? "99+" : count}</span>}
                </button>
              );
            })}
          </div>

          <div className="app-sidebar-scroll">
            {filteredConversations.length === 0 ? (
              <div className="app-inbox-empty">
                <span>{t("nav.noChannels")}</span>
                {filter !== "dm" && (
                  <button type="button" className="rsr-btn rsr-btn-accent app-btn-sm" onClick={() => chatStore.setModal("channel")}>
                    <IconPlus size={14} />
                    <span>{t("nav.newChannel")}</span>
                  </button>
                )}
              </div>
            ) : (
              filteredConversations.map(({ channel: ch, key, last, lastTime, unread }) => {
                const isActive = ch.channelId === snap.activeChannelId;
                const mentionKind = snap.unreadMentionsByChannel[key];
                return (
                  <button
                    key={ch.channelId}
                    type="button"
                    className={`app-conv-item ${isActive ? "app-conv-item-active" : ""} ${unread > 0 ? "app-conv-item-unread" : ""}`}
                    onClick={() => void chatStore.selectChannel(ch.serverId, ch.channelId)}
                  >
                    {renderChannelAvatar(ch)}
                    <div className="app-conv-body">
                      <div className="app-conv-top">
                        <span className="app-conv-title">{channelDisplayTitle(ch)}</span>
                        <span className="app-conv-time">{formatInboxTime(lastTime)}</span>
                      </div>
                      <div className="app-conv-bottom">
                        <span className="app-conv-preview">
                          {mentionKind && (
                            <span className="app-conv-mention-tag">
                              {mentionKind === "whisper" ? t("chat.badgeWhisper") : t("chat.badgeMention")}
                            </span>
                          )}
                          {previewText(last, t)}
                        </span>
                        {unread > 0 && <span className="app-unread-badge">{unread > 99 ? "99+" : unread}</span>}
                      </div>
                    </div>
                  </button>
                );
              })
            )}
          </div>
        </aside>
      )}

      <main
        className="app-stage"
        inert={narrow && snap.activeTab === "chats" && !snap.mobileInDetail ? true : undefined}
      >
        {snap.activeTab === "moments" ? (
          <>
            <header className="app-header">
              <div className="app-header-left">
                <h1 className="app-header-title">{t("tabs.moments")}</h1>
              </div>
            </header>
            {activeServer && !activeServer.connected && (
              <div className="app-alert-bar app-alert-danger">
                <span>{t("alert.disconnected")}</span>
                <button type="button" className="rsr-btn app-btn-sm" onClick={() => void chatStore.reconnectServer(activeServer.serverId).catch(chatStore.showError)}>
                  {t("poc.reconnect")}
                </button>
              </div>
            )}
            <MomentsFeed snap={snap} singleChannel={undefined} t={t} />
          </>
        ) : snap.activeTab === "contacts" ? (
          <>
            <header className="app-header">
              <div className="app-header-left">
                <h1 className="app-header-title">{t("tabs.contacts")}</h1>
              </div>
            </header>
            {activeServer && !activeServer.connected && (
              <div className="app-alert-bar app-alert-danger">
                <span>{t("alert.disconnected")}</span>
                <button type="button" className="rsr-btn app-btn-sm" onClick={() => void chatStore.reconnectServer(activeServer.serverId).catch(chatStore.showError)}>
                  {t("poc.reconnect")}
                </button>
              </div>
            )}
            <ContactsPane snap={snap} t={t} />
          </>
        ) : snap.activeTab === "me" ? (
          <>
            <header className="app-header">
              <div className="app-header-left">
                <h1 className="app-header-title">{t("tabs.me")}</h1>
              </div>
            </header>
            {activeServer && !activeServer.connected && (
              <div className="app-alert-bar app-alert-danger">
                <span>{t("alert.disconnected")}</span>
                <button type="button" className="rsr-btn app-btn-sm" onClick={() => void chatStore.reconnectServer(activeServer.serverId).catch(chatStore.showError)}>
                  {t("poc.reconnect")}
                </button>
              </div>
            )}
            <MePane snap={snap} t={t} />
          </>
        ) : (
          <>
            <header className="app-header">
              <div className="app-header-left">
                <button
                  type="button"
                  className="rsr-btn app-icon-round app-mobile-only"
                  onClick={chatStore.exitMobileDetail}
                  aria-label={t("common.back")}
                >
                  <IconBack size={18} />
                </button>
                <h1 className="app-header-title">
                  {activeChannel
                    ? channelDisplayTitle(activeChannel)
                    : t("brand.name")}
                </h1>
                {dmE2EE && <span className="app-header-lock">E2EE</span>}
              </div>

              {activeChannel && (
                <div className="app-header-actions">
                  <button
                    type="button"
                    className={`rsr-btn app-icon-round ${snap.inspectorOpen ? "rsr-btn-accent" : ""}`}
                    onClick={() => chatStore.setInspectorOpen(!snap.inspectorOpen)}
                    data-tooltip={t("wb.header.details")}
                    aria-label={t("wb.header.details")}
                  >
                    <IconInfo size={18} />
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
            {snap.bannedNotice && (
              <div className="app-alert-bar app-alert-danger">
                <span>{t("alert.banned")}</span>
                <button type="button" className="rsr-btn app-btn-sm" onClick={chatStore.dismissBannedNotice}>
                  {t("common.close")}
                </button>
              </div>
            )}

            {dmDowngraded && (
              <div className="app-alert-bar">
                <span>{t("alert.dmPolicyDowngrade")}</span>
                <button
                  type="button"
                  className={`rsr-btn app-btn-sm ${snap.allowPlaintextDM ? "app-pill-active" : ""}`}
                  aria-pressed={snap.allowPlaintextDM}
                  onClick={() => chatStore.setAllowPlaintextDM(!snap.allowPlaintextDM)}
                >
                  {snap.allowPlaintextDM ? t("chat.dmPlainActive") : t("alert.allowPlaintextOnce")}
                </button>
              </div>
            )}

            {!activeChannel ? (
              <div className="app-empty">
                <Logo size={48} />
                <strong style={{ color: "var(--rsr-text-primary)" }}>{t("chat.emptyTitle")}</strong>
                <span style={{ fontSize: 13 }}>{t("chat.emptySubtitle")}</span>
              </div>
            ) : (
              <>
                <div ref={streamRef} className="app-stream" onScroll={handleStreamScroll} onClick={() => setSelectedMsgId(null)}>
                  <div className="app-stream-inner">
                    {messages.length === 0 ? (
                      <div className="app-empty">{t("chat.noMessages")}</div>
                    ) : (
                      messages.map((msg, idx) => {
                        const prev = idx > 0 ? messages[idx - 1] : undefined;
                        const showDate = !prev || dayKey(prev.serverTimeMs) !== dayKey(msg.serverTimeMs);
                        const isSelf = myLeafSet.has(msg.senderLeaf);
                        const senderName = leafName(msg.senderLeaf);
                        const replyTarget = msg.replyTo ? messages.find((m) => m.messageId === msg.replyTo) : undefined;
                        const grouped =
                          !showDate &&
                          Boolean(prev) &&
                          prev!.senderLeaf === msg.senderLeaf &&
                          !prev!.retracted &&
                          !msg.retracted &&
                          !prev!.card &&
                          !msg.card &&
                          !msg.targetLeaf &&
                          !prev!.targetLeaf &&
                          msg.serverTimeMs - prev!.serverTimeMs < GROUP_WINDOW_MS;
                        const actionsOpen = selectedMsgId === msg.messageId;

                        return (
                          <div key={msg.messageId || String(msg.channelSeq)}>
                            {showDate && (
                              <div className="app-date-divider">
                                <span>{formatDateDivider(msg.serverTimeMs, t)}</span>
                              </div>
                            )}
                            <div
                              className={`app-msg-row ${isSelf ? "app-msg-row-self" : ""} ${grouped ? "app-msg-row-grouped" : ""} ${actionsOpen ? "app-msg-row-selected" : ""}`}
                            >
                              {grouped ? (
                                <div className="app-avatar-spacer" />
                              ) : (
                                <button
                                  type="button"
                                  className={`app-avatar app-avatar-btn ${isSelf ? "app-avatar-self" : ""}`}
                                  onClick={(e) => {
                                    e.stopPropagation();
                                    setProfileLeaf(msg.senderLeaf);
                                  }}
                                >
                                  {senderName.slice(0, 1).toUpperCase()}
                                </button>
                              )}

                              <div className={`app-msg-col ${isSelf ? "app-msg-col-self" : ""}`}>
                                {!grouped && (
                                  <div className="app-msg-meta">
                                    <button
                                      type="button"
                                      className="app-msg-sender app-msg-sender-btn"
                                      onClick={(e) => {
                                        e.stopPropagation();
                                        setProfileLeaf(msg.senderLeaf);
                                      }}
                                    >
                                      {senderName}
                                    </button>
                                    <span>{formatTime(msg.serverTimeMs)}</span>
                                  </div>
                                )}

                                {msg.retracted ? (
                                  <div className={`app-bubble ${isSelf ? "app-bubble-self" : ""}`}>
                                    <span className="app-retracted">{t("chat.retracted")}</span>
                                  </div>
                                ) : msg.sticker ? (
                                  <div
                                    className="app-sticker-wrap"
                                    onClick={(e) => {
                                      e.stopPropagation();
                                      setSelectedMsgId(actionsOpen ? null : msg.messageId);
                                    }}
                                  >
                                    <img
                                      src={chatStore.stickerBlobURL(msg.sticker, msg, activeChannel.leafPub)}
                                      alt={msg.sticker.alt || t("sticker.alt")}
                                      className="app-sticker-img"
                                      loading="lazy"
                                    />
                                  </div>
                                ) : msg.card ? (
                                  <div
                                    onClick={(e) => {
                                      if ((e.target as HTMLElement).closest("a, button")) return;
                                      e.stopPropagation();
                                      setSelectedMsgId(actionsOpen ? null : msg.messageId);
                                    }}
                                  >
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
                                        void copyTextSafe(val).then((ok) =>
                                          chatStore.showToast(ok ? t("common.copied") : t("common.copyFailed")),
                                        );
                                      }}
                                      onSendCommand={(val) =>
                                        void chatStore
                                          .sendCardCommand(msg.serverId, msg.channelId, val)
                                          .catch(chatStore.showError)
                                      }
                                    />
                                  </div>
                                ) : (
                                  <div
                                    className={`app-bubble ${isSelf ? "app-bubble-self" : ""} ${msg.targetLeaf ? "app-bubble-directed" : ""}`}
                                    onClick={(e) => {
                                      if ((e.target as HTMLElement).closest("a, button")) return;
                                      if (window.getSelection()?.toString()) return;
                                      e.stopPropagation();
                                      setSelectedMsgId(actionsOpen ? null : msg.messageId);
                                    }}
                                  >
                                    {msg.targetLeaf && <span className="app-directed-pill">{t("chat.directedLabel")}</span>}
                                    {replyTarget && (
                                      <div className="app-reply-ref">
                                        {leafName(replyTarget.senderLeaf)}: {quoteSummary(replyTarget, t)}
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
                                              onClick={(e) => {
                                                e.stopPropagation();
                                                setLightboxSrc(url);
                                              }}
                                            />
                                          );
                                        })}
                                      </div>
                                    )}
                                  </div>
                                )}

                                {!msg.retracted && (
                                  <div className={`app-msg-actions ${actionsOpen ? "app-msg-actions-open" : ""}`} onClick={(e) => e.stopPropagation()}>
                                    <button
                                      type="button"
                                      className="app-action-chip"
                                      onClick={() => {
                                        chatStore.setReplyTo(msg);
                                        setSelectedMsgId(null);
                                      }}
                                    >
                                      <IconReply size={12} />
                                      <span>{t("chat.reply")}</span>
                                    </button>
                                    {!isSelf && !isDM && (
                                      <button
                                        type="button"
                                        className="app-action-chip"
                                        onClick={() => {
                                          chatStore.setDirectedTarget(msg.senderLeaf);
                                          setSelectedMsgId(null);
                                        }}
                                      >
                                        <IconWhisper size={12} />
                                        <span>{t("chat.directed")}</span>
                                      </button>
                                    )}
                                    {msg.sticker && (
                                      <button
                                        type="button"
                                        className="app-action-chip"
                                        onClick={() => {
                                          setLightboxSrc(chatStore.stickerBlobURL(msg.sticker!, msg, activeChannel.leafPub));
                                          setSelectedMsgId(null);
                                        }}
                                      >
                                        <IconImage size={12} />
                                        <span>{t("sticker.preview")}</span>
                                      </button>
                                    )}
                                    {msg.sticker && !snap.stickers.some((s) => s.sha256 === msg.sticker!.sha256) && (
                                      <button
                                        type="button"
                                        className="app-action-chip"
                                        onClick={() => {
                                          void chatStore
                                            .setStickerFavorite(msg.sticker!.sha256, true)
                                            .then(() => chatStore.showToast(t("sticker.saved")))
                                            .catch(chatStore.showError);
                                          setSelectedMsgId(null);
                                        }}
                                      >
                                        <IconSticker size={12} />
                                        <span>{t("sticker.save")}</span>
                                      </button>
                                    )}
                                    {isSelf && (
                                      <button
                                        type="button"
                                        className="app-action-chip"
                                        onClick={() => {
                                          void chatStore.retractMessage(msg).catch(chatStore.showError);
                                          setSelectedMsgId(null);
                                        }}
                                      >
                                        <IconTrash size={12} />
                                        <span>{t("chat.retract")}</span>
                                      </button>
                                    )}
                                  </div>
                                )}
                              </div>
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
                            {t("chat.replyingTo", { text: quoteSummary(snap.replyTo, t).slice(0, 32) })}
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

                    {composerBlocked && activeChannel && activeLeafObj && (
                      <div className="app-unjoined-banner">
                        <div className="app-unjoined-text">
                          {!activeLeafRegistered
                            ? t("chat.callsignUnregisteredHint", { name: activeLeafObj.displayName })
                            : activeChannel.kind === "private"
                              ? t("chat.callsignUnjoinedPrivateHint", { name: activeLeafObj.displayName })
                              : t("chat.callsignUnjoinedHint", { name: activeLeafObj.displayName })}
                        </div>
                        <div className="app-unjoined-actions">
                          {needsInlineToken && (
                            <input
                              className="app-input app-unjoined-token rsr-mono"
                              value={inlineJoinToken}
                              onChange={(e) => setInlineJoinToken(e.target.value)}
                              placeholder={t("channelModal.joinTokenPlaceholder")}
                            />
                          )}
                          <button
                            type="button"
                            className="rsr-btn rsr-btn-accent app-btn-sm"
                            disabled={joinBusy || (needsInlineToken && !inlineJoinToken.trim())}
                            onClick={() => void handleJoinCurrentWithActiveLeaf(inlineJoinToken)}
                          >
                            {!activeLeafRegistered
                              ? t("chat.registerAndJoinBtn")
                              : needsInlineToken
                                ? t("chat.joinWithTokenBtn")
                                : t("chat.joinWithCallsignBtn")}
                          </button>
                        </div>
                      </div>
                    )}

                    <div className="app-composer-row">
                      {isDM ? (
                        <span className="app-composer-dm-leaf" data-tooltip={leafName(activeChannel.leafPub)}>
                          {leafName(activeChannel.leafPub)}
                        </span>
                      ) : (
                        <CustomSelect
                          variant="pill"
                          placement="up"
                          value={snap.activeLeafPub}
                          options={snap.leaves.map((l) => {
                            const reg = Boolean(activeServer && (l.registeredServers ?? []).includes(activeServer.serverId));
                            const joined = members.some((m) => m.leafPub === l.leafPub);
                            return {
                              value: l.leafPub,
                              label: l.displayName,
                              meta: !reg
                                ? t("chat.personaUnregistered")
                                : joined
                                  ? t("chat.personaJoined")
                                  : t("chat.personaUnjoined"),
                            };
                          })}
                          onChange={chatStore.setActiveLeaf}
                          title={t("wb.composer.switchTitle")}
                        />
                      )}

                      {!isDM && (
                      <div ref={stickerRef} className="app-plus-wrap">
                        <input
                          ref={stickerFileRef}
                          type="file"
                          accept="image/*"
                          style={{ display: "none" }}
                          onChange={(e) => {
                            const f = e.target.files?.[0];
                            if (!f) return;
                            void chatStore
                              .importSticker(f)
                              .then(() => chatStore.showToast(t("sticker.saved")))
                              .catch(chatStore.showError)
                              .finally(() => {
                                if (stickerFileRef.current) stickerFileRef.current.value = "";
                              });
                          }}
                        />
                        <button
                          type="button"
                          className={`rsr-btn app-icon-round ${stickerOpen ? "rsr-btn-accent" : ""}`}
                          onClick={() => {
                            setPlusOpen(false);
                            setStickerOpen((v) => !v);
                          }}
                          aria-label={t("sticker.title")}
                          data-tooltip={t("sticker.title")}
                        >
                          <IconSticker size={17} />
                        </button>
                        {stickerPresence.mounted && (
                          <div className={`app-sticker-tray ${stickerPresence.state === "exit" ? "app-plus-menu-exit" : ""}`}>
                            <div className="app-between" style={{ padding: "2px 4px 6px" }}>
                              <strong style={{ fontSize: 12.5 }}>{t("sticker.title")}</strong>
                              <button
                                type="button"
                                className="rsr-btn app-btn-sm"
                                onClick={() => stickerFileRef.current?.click()}
                              >
                                {t("sticker.add")}
                              </button>
                            </div>
                            {snap.stickers.length === 0 ? (
                              <div className="app-sticker-empty">{t("sticker.empty")}</div>
                            ) : (
                              <div className="app-sticker-grid">
                                {snap.stickers.map((stk) => (
                                  <div key={stk.sha256} className="app-sticker-cell-wrap">
                                    <button
                                      type="button"
                                      className="app-sticker-cell"
                                      data-tooltip={stk.alt || t("sticker.alt")}
                                      onClick={() => {
                                        setStickerOpen(false);
                                        void chatStore.sendSticker(stk.sha256).catch(chatStore.showError);
                                      }}
                                    >
                                      <img src={chatStore.stickerBlobURL(stk)} alt={stk.alt || t("sticker.alt")} />
                                    </button>
                                    <button
                                      type="button"
                                      className="app-sticker-unfav"
                                      aria-label={t("sticker.remove")}
                                      data-tooltip={t("sticker.remove")}
                                      onClick={(e) => {
                                        e.stopPropagation();
                                        void chatStore.setStickerFavorite(stk.sha256, false).catch(chatStore.showError);
                                      }}
                                    >
                                      ×
                                    </button>
                                  </div>
                                ))}
                              </div>
                            )}
                          </div>
                        )}
                      </div>
                      )}

                      <div ref={plusRef} className="app-plus-wrap">
                        <input
                          ref={fileRef}
                          type="file"
                          accept="image/*"
                          style={{ display: "none" }}
                          onChange={(e) => void handleUpload(e.target.files?.[0])}
                        />
                        <button
                          type="button"
                          className={`rsr-btn app-icon-round ${plusOpen ? "rsr-btn-accent" : ""}`}
                          onClick={() => setPlusOpen((v) => !v)}
                          aria-label={t("composer.moreTools")}
                        >
                          <IconPlus size={17} />
                        </button>
                        {plusPresence.mounted && (
                          <div className={`app-plus-menu ${plusPresence.state === "exit" ? "app-plus-menu-exit" : ""}`}>
                            <button
                              type="button"
                              className="app-plus-item"
                              disabled={uploading}
                              onClick={() => {
                                setPlusOpen(false);
                                fileRef.current?.click();
                              }}
                            >
                              <IconImage size={16} />
                              <span>{uploading ? t("chat.uploading") : t("composer.attachImage")}</span>
                            </button>
                            {!isDM && (
                              <>
                                <button
                                  type="button"
                                  className="app-plus-item"
                                  onClick={() => {
                                    setPlusOpen(false);
                                    void chatStore.sendMyContactCard().catch(chatStore.showError);
                                  }}
                                >
                                  <IconUser size={16} />
                                  <span>{t("composer.sendMyCard")}</span>
                                </button>
                                <button
                                  type="button"
                                  className="app-plus-item"
                                  onClick={() => {
                                    setPlusOpen(false);
                                    chatStore.setModal("cards");
                                  }}
                                >
                                  <IconSparkles size={16} />
                                  <span>{t("composer.sendCard")}</span>
                                </button>
                              </>
                            )}
                          </div>
                        )}
                      </div>

                      <textarea
                        ref={composerRef}
                        className="app-composer-input app-composer-inline"
                        rows={1}
                        disabled={composerBlocked}
                        value={draft}
                        onChange={(e) => setDraft(e.target.value)}
                        onKeyDown={(e) => {
                          if (e.key === "Enter" && !e.shiftKey && !isCoarsePointer()) {
                            e.preventDefault();
                            void handleSend();
                          }
                        }}
                        placeholder={composerBlocked ? t("chat.composerJoinFirstPlaceholder") : t("chat.composerPlaceholderCompact")}
                      />

                      <button
                        type="button"
                        className="rsr-btn rsr-btn-accent app-send-btn"
                        disabled={composerBlocked || (!draft.trim() && staged.length === 0)}
                        onClick={() => void handleSend()}
                        aria-label={t("chat.send")}
                      >
                        <IconSend size={16} />
                      </button>
                    </div>
                  </div>
                  {unreadBelow > 0 && (
                    <button type="button" className="app-jump-bottom" onClick={jumpToBottom}>
                      {t("chat.newMessagesJump", { count: String(unreadBelow) })}
                    </button>
                  )}
                </div>
              </>
            )}
          </>
        )}
      </main>

      <nav className={`app-tabbar ${mobileTabbarHidden ? "app-tabbar-hidden" : ""}`} aria-label={t("brand.name")}>
        {navTabs.map((tab) => {
          const active = snap.activeTab === tab.id;
          return (
            <button
              key={tab.id}
              type="button"
              className={`app-tab-btn ${active ? "app-tab-btn-active" : ""}`}
              onClick={() => chatStore.setActiveTab(tab.id)}
            >
              <span className="app-tab-icon-wrap">
                {tab.icon}
                {tab.badge > 0 && <span className="app-tab-badge">{tab.badge > 99 ? "99+" : tab.badge}</span>}
              </span>
              <span className="app-tab-label">{tab.label}</span>
            </button>
          );
        })}
      </nav>

      <InspectorDrawer
        snap={snap}
        server={activeServer}
        channel={activeChannel}
        members={members}
        t={t}
        onSelectMember={(leafPub) => setProfileLeaf(leafPub)}
      />
      <ProfileSheet
        leafPub={profileLeaf}
        snap={snap}
        channel={activeChannel}
        members={members}
        t={t}
        onClose={() => setProfileLeaf(null)}
      />
      <Modals snap={snap} t={t} />
      <Lightbox
        src={lightboxSrc}
        alt={t("chat.imageAlt")}
        closeLabel={t("common.close")}
        onClose={() => setLightboxSrc(null)}
      />
    </div>
  );
}
