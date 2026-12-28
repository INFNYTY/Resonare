import { useState } from "react";
import type { Translator } from "../i18n";
import { chatStore, type ChatSnapshot } from "../store/chatStore";
import { OFFICIAL_PACK_ID } from "../stylepacks/builtins";
import { SINGULAR_SLOTS, type SingularSlotName, type StylePackManifest } from "../stylepacks/types";

interface ModalsProps {
  snap: ChatSnapshot;
  t: Translator;
}

export function Modals({ snap, t }: ModalsProps) {
  if (!snap.activeModal) return null;

  return (
    <div
      className="app-modal-backdrop"
      onClick={(e) => {
        if (e.target === e.currentTarget) chatStore.setModal(null);
      }}
    >
      <div className="app-modal">
        {snap.activeModal === "channel" && <ChannelModal snap={snap} t={t} />}
        {snap.activeModal === "server" && <ServerModal snap={snap} t={t} />}
        {snap.activeModal === "identity" && <IdentityModal snap={snap} t={t} />}
        {snap.activeModal === "contacts" && <ContactsModal snap={snap} t={t} />}
        {snap.activeModal === "styles" && <StylePackModal snap={snap} t={t} />}
        {snap.activeModal === "backup" && <BackupModal snap={snap} t={t} />}
      </div>
    </div>
  );
}

function ModalHeader({ title, t }: { title: string; t: Translator }) {
  return (
    <div className="app-modal-head">
      <h2 className="app-modal-title">{title}</h2>
      <button type="button" className="rsr-btn app-btn-sm" onClick={() => chatStore.setModal(null)}>
        {t("common.close")}
      </button>
    </div>
  );
}

function ChannelModal({ snap, t }: ModalsProps) {
  const [tab, setTab] = useState<"create" | "join">("create");
  const [slug, setSlug] = useState("");
  const [title, setTitle] = useState("");
  const [kind, setKind] = useState("public");
  const [address, setAddress] = useState("");
  const [token, setToken] = useState("");
  const [createdToken, setCreatedToken] = useState("");

  const handleCreate = async () => {
    try {
      const res = await chatStore.createChannel(snap.activeServerId, snap.activeLeafPub, slug.trim(), kind, title.trim() || slug.trim());
      if (res.joinToken) {
        setCreatedToken(res.joinToken);
      } else {
        chatStore.setModal(null);
      }
    } catch (err) {
      chatStore.showError(err);
    }
  };

  const handleJoin = async () => {
    try {
      await chatStore.resolveAndJoinChannel(snap.activeServerId, snap.activeLeafPub, address.trim(), token.trim());
      chatStore.setModal(null);
    } catch (err) {
      chatStore.showError(err);
    }
  };

  return (
    <>
      <ModalHeader title={t("channelModal.title")} t={t} />
      <div className="app-tabs">
        <button type="button" className={`rsr-btn app-btn-sm ${tab === "create" ? "rsr-btn-accent" : ""}`} onClick={() => setTab("create")}>
          {t("channelModal.tabCreate")}
        </button>
        <button type="button" className={`rsr-btn app-btn-sm ${tab === "join" ? "rsr-btn-accent" : ""}`} onClick={() => setTab("join")}>
          {t("channelModal.tabJoin")}
        </button>
      </div>

      {tab === "create" ? (
        <>
          <div className="app-field">
            <label className="app-label">{t("channelModal.slug")}</label>
            <input className="app-input" value={slug} onChange={(e) => setSlug(e.target.value)} placeholder="ai.agents" />
          </div>
          <div className="app-field">
            <label className="app-label">{t("channelModal.titleLabel")}</label>
            <input className="app-input" value={title} onChange={(e) => setTitle(e.target.value)} placeholder="AI Agents" />
          </div>
          <div className="app-field">
            <label className="app-label">{t("channelModal.kind")}</label>
            <select className="app-select" value={kind} onChange={(e) => setKind(e.target.value)}>
              <option value="public">{t("channelModal.kindPublic")}</option>
              <option value="private">{t("channelModal.kindPrivate")}</option>
              <option value="personal">{t("channelModal.kindPersonal")}</option>
            </select>
          </div>
          {createdToken && (
            <div className="app-inspector-section">
              <div className="app-inspector-label">{t("channelModal.createdToken")}</div>
              <code className="rsr-mono" style={{ wordBreak: "break-all" }}>{createdToken}</code>
            </div>
          )}
          <div className="app-row">
            <button type="button" className="rsr-btn rsr-btn-accent" disabled={!slug.trim() || !snap.activeServerId || !snap.activeLeafPub} onClick={() => void handleCreate()}>
              {t("common.create")}
            </button>
          </div>
        </>
      ) : (
        <>
          <div className="app-field">
            <label className="app-label">{t("channelModal.joinAddress")}</label>
            <input className="app-input" value={address} onChange={(e) => setAddress(e.target.value)} placeholder="#ai.agents" />
          </div>
          <div className="app-field">
            <label className="app-label">{t("channelModal.joinToken")}</label>
            <input className="app-input rsr-mono" value={token} onChange={(e) => setToken(e.target.value)} />
          </div>
          <button type="button" className="rsr-btn rsr-btn-accent" disabled={!address.trim()} onClick={() => void handleJoin()}>
            {t("channelModal.resolveJoin")}
          </button>
        </>
      )}
    </>
  );
}

function ServerModal({ snap, t }: ModalsProps) {
  const [rootPub, setRootPub] = useState(snap.roots[0]?.rootPub ?? "");
  const [inviteCode, setInviteCode] = useState("");
  const [wsUrl, setWsUrl] = useState("");

  const handleConnect = async () => {
    try {
      await chatStore.connectWithInvite(rootPub, inviteCode.trim(), wsUrl.trim());
    } catch (err) {
      chatStore.showError(err);
    }
  };

  return (
    <>
      <ModalHeader title={t("serverModal.title")} t={t} />
      <div className="app-field">
        <label className="app-label">{t("serverModal.selectRoot")}</label>
        <select className="app-select" value={rootPub} onChange={(e) => setRootPub(e.target.value)}>
          {snap.roots.map((r) => (
            <option key={r.rootPub} value={r.rootPub}>
              {r.label} ({r.rootPub.slice(0, 10)})
            </option>
          ))}
        </select>
      </div>
      <div className="app-field">
        <label className="app-label">{t("onboarding.inviteCode")}</label>
        <textarea className="app-textarea rsr-mono" rows={3} value={inviteCode} onChange={(e) => setInviteCode(e.target.value)} />
      </div>
      <div className="app-field">
        <label className="app-label">{t("onboarding.wsUrl")}</label>
        <input className="app-input" value={wsUrl} onChange={(e) => setWsUrl(e.target.value)} placeholder={t("onboarding.wsPlaceholder")} />
      </div>
      <button type="button" className="rsr-btn rsr-btn-accent" disabled={!rootPub || !inviteCode.trim()} onClick={() => void handleConnect()}>
        {t("onboarding.connect")}
      </button>
    </>
  );
}

function IdentityModal({ snap, t }: ModalsProps) {
  const [rootLabel, setRootLabel] = useState("");
  const [leafLabel, setLeafLabel] = useState("");
  const [leafName, setLeafName] = useState("");
  const [leafRoot, setLeafRoot] = useState(snap.roots[0]?.rootPub ?? "");
  const [cardOut, setCardOut] = useState("");

  const handleExportCard = async (leafPub: string) => {
    try {
      const card = await chatStore.exportContactCard(snap.activeServerId, leafPub, "");
      setCardOut(card);
    } catch (err) {
      chatStore.showError(err);
    }
  };

  return (
    <>
      <ModalHeader title={t("identityModal.title")} t={t} />

      <section className="app-inspector-section">
        <div className="app-inspector-label">{t("identityModal.roots")}</div>
        {snap.roots.map((r) => (
          <div key={r.rootPub} className="app-between" style={{ fontSize: 13 }}>
            <span>{r.label}</span>
            <code className="rsr-mono" style={{ color: "var(--rsr-text-muted)" }}>{r.rootPub.slice(0, 16)}</code>
          </div>
        ))}
        <div className="app-row">
          <input className="app-input" style={{ flex: 1 }} value={rootLabel} onChange={(e) => setRootLabel(e.target.value)} placeholder={t("onboarding.rootPlaceholder")} />
          <button
            type="button"
            className="rsr-btn app-btn-sm"
            onClick={() => {
              void chatStore.createRoot(rootLabel.trim() || "Root").then(() => setRootLabel("")).catch(chatStore.showError);
            }}
          >
            {t("onboarding.createRoot")}
          </button>
        </div>
      </section>

      <section className="app-inspector-section">
        <div className="app-inspector-label">{t("identityModal.leaves")}</div>
        {snap.leaves.map((l) => (
          <div key={l.leafPub} className="app-between" style={{ fontSize: 13, gap: 8 }}>
            <div style={{ minWidth: 0 }}>
              <strong>{l.displayName}</strong> <span style={{ color: "var(--rsr-text-muted)" }}>({l.label})</span>
              <div className="rsr-mono" style={{ fontSize: 11, color: "var(--rsr-text-muted)" }}>{l.leafPub.slice(0, 18)}</div>
            </div>
            <div className="app-row" style={{ gap: 4 }}>
              {snap.activeServerId && (
                <>
                  <button
                    type="button"
                    className="rsr-btn app-btn-sm"
                    onClick={() => void chatStore.registerLeaf(snap.activeServerId, l.leafPub).then(() => chatStore.showToast(t("toast.registered"))).catch(chatStore.showError)}
                  >
                    {t("identityModal.register")}
                  </button>
                  <button type="button" className="rsr-btn app-btn-sm" onClick={() => void handleExportCard(l.leafPub)}>
                    {t("identityModal.exportCard")}
                  </button>
                </>
              )}
            </div>
          </div>
        ))}
        <div className="app-row">
          <select className="app-select" style={{ flex: 1 }} value={leafRoot} onChange={(e) => setLeafRoot(e.target.value)}>
            {snap.roots.map((r) => (
              <option key={r.rootPub} value={r.rootPub}>{r.label}</option>
            ))}
          </select>
          <input className="app-input" style={{ flex: 1 }} value={leafLabel} onChange={(e) => setLeafLabel(e.target.value)} placeholder={t("onboarding.leafLabelPlaceholder")} />
          <input className="app-input" style={{ flex: 1 }} value={leafName} onChange={(e) => setLeafName(e.target.value)} placeholder={t("onboarding.leafDisplayPlaceholder")} />
          <button
            type="button"
            className="rsr-btn rsr-btn-accent app-btn-sm"
            disabled={!leafRoot || !leafName.trim()}
            onClick={() => {
              void chatStore.createLeaf(leafRoot, leafLabel.trim() || "persona", leafName.trim()).then(() => {
                setLeafLabel("");
                setLeafName("");
              }).catch(chatStore.showError);
            }}
          >
            {t("common.create")}
          </button>
        </div>
      </section>

      {cardOut && (
        <section className="app-inspector-section">
          <div className="app-between">
            <span className="app-inspector-label">{t("identityModal.cardResult")}</span>
            <button type="button" className="rsr-btn app-btn-sm" onClick={() => { void navigator.clipboard?.writeText(cardOut); chatStore.showToast(t("common.copied")); }}>
              {t("common.copy")}
            </button>
          </div>
          <textarea className="app-textarea rsr-mono" rows={3} readOnly value={cardOut} />
        </section>
      )}

      {snap.activeServerId && (
        <section className="app-inspector-section">
          <div className="app-inspector-label">{t("identityModal.presence")}</div>
          <div className="app-row">
            {(["online", "invisible", "offline"] as const).map((mode) => (
              <button
                key={mode}
                type="button"
                className="rsr-btn app-btn-sm"
                onClick={() => void chatStore.setPresence(snap.activeServerId, mode).catch(chatStore.showError)}
              >
                {mode === "online" ? t("identityModal.presenceOnline") : mode === "invisible" ? t("identityModal.presenceInvisible") : t("identityModal.presenceOffline")}
              </button>
            ))}
          </div>
        </section>
      )}

      <section className="app-inspector-section">
        <div className="app-inspector-label">{t("identityModal.mutes", { count: String(snap.mutedLeaves.length) })}</div>
        {snap.mutedLeaves.map((pub) => (
          <div key={pub} className="app-between">
            <code className="rsr-mono">{pub.slice(0, 20)}</code>
            <button type="button" className="rsr-btn app-btn-sm" onClick={() => void chatStore.setMuteLeaf(pub, false)}>
              {t("inspector.unmuteLeaf")}
            </button>
          </div>
        ))}
      </section>
    </>
  );
}

function ContactsModal({ snap, t }: ModalsProps) {
  const [cardText, setCardText] = useState("");

  const handleImport = async () => {
    try {
      await chatStore.importContactCard(snap.activeServerId, cardText.trim());
      setCardText("");
      chatStore.showToast(t("toast.contactSaved"));
    } catch (err) {
      chatStore.showError(err);
    }
  };

  return (
    <>
      <ModalHeader title={t("contactsModal.title")} t={t} />

      <section className="app-inspector-section">
        <div className="app-inspector-label">{t("contactsModal.importCard")}</div>
        <textarea className="app-textarea rsr-mono" rows={2} value={cardText} onChange={(e) => setCardText(e.target.value)} placeholder={t("contactsModal.cardPlaceholder")} />
        <button type="button" className="rsr-btn rsr-btn-accent app-btn-sm" disabled={!cardText.trim() || !snap.activeServerId} onClick={() => void handleImport()}>
          {t("contactsModal.importCard")}
        </button>
      </section>

      {snap.pendingDMRequests.length > 0 && (
        <section className="app-inspector-section">
          <div className="app-inspector-label">{t("contactsModal.pending")}</div>
          {snap.pendingDMRequests.map((req) => (
            <div key={req.channelId} className="app-between" style={{ gap: 8, flexWrap: "wrap" }}>
              <code className="rsr-mono">{req.initiatorLeaf.slice(0, 14)}</code>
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
          ))}
        </section>
      )}

      <section className="app-inspector-section">
        <div className="app-inspector-label">{t("contactsModal.list")}</div>
        {snap.contacts.length === 0 ? (
          <div style={{ fontSize: 12.5, color: "var(--rsr-text-muted)" }}>{t("common.empty")}</div>
        ) : (
          snap.contacts.map((c) => (
            <div key={c.leafPub} className="app-between">
              <div>
                <div style={{ fontSize: 13, fontWeight: 600 }}>{c.displayName || c.leafPub.slice(0, 10)}</div>
                <div className="rsr-mono" style={{ fontSize: 11, color: "var(--rsr-text-muted)" }}>{c.leafPub.slice(0, 18)}</div>
              </div>
              <button
                type="button"
                className="rsr-btn rsr-btn-accent app-btn-sm"
                onClick={() => void chatStore.requestDM(snap.activeServerId, c.leafPub).then(() => chatStore.setModal(null)).catch(chatStore.showError)}
              >
                {t("contactsModal.startDM")}
              </button>
            </div>
          ))
        )}
      </section>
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
      if (!manifest.id || !manifest.name) {
        throw new Error("manifest requires id and name");
      }
      await chatStore.saveStylePack({
        packId: manifest.id,
        enabled: true,
        priority: 30,
        builtin: false,
        manifest,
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
          <div key={slot} className="app-between" style={{ gap: 10 }}>
            <span style={{ fontSize: 12.5 }}>{slotLabel(slot)}</span>
            <select
              className="app-select"
              style={{ width: 220 }}
              value={snap.styleSlotPrefs[slot] || snap.resolvedStyle.slotWinners[slot]}
              onChange={(e) => void chatStore.setSlotPref(slot, e.target.value).catch(chatStore.showError)}
            >
              {snap.stylePacks
                .filter((p) => p.enabled && Boolean(p.manifest.singular?.[slot]))
                .map((p) => (
                  <option key={p.packId} value={p.packId}>
                    {p.manifest.name}
                  </option>
                ))}
            </select>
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
        <select className="app-select" value={rootScope} onChange={(e) => setRootScope(e.target.value)}>
          <option value="">{t("backupModal.scopeAll")}</option>
          {snap.roots.map((r) => (
            <option key={r.rootPub} value={r.rootPub}>{r.label}</option>
          ))}
        </select>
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
        <div className="app-row">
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