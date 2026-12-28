import { useState, type KeyboardEvent } from "react";
import { Logo } from "../components/Logo";
import type { ThemeMode } from "../client/leafClient";
import type { MessageKey, Translator } from "../i18n";

interface WorkbenchProps {
  theme: ThemeMode;
  t: Translator;
  onToggleTheme: () => void;
  onToggleLocale: () => void;
  onOpenPoc: () => void;
}

interface LeafPersona {
  id: string;
  labelKey: MessageKey;
  bg: string;
}

interface LiveNote {
  id: number;
  leaf: LeafPersona;
  time: string;
  text: string;
}

const LEAF_PERSONAS: LeafPersona[] = [
  { id: "aria", labelKey: "wb.persona.aria", bg: "linear-gradient(135deg, #ffd1ea, #fa86c4)" },
  { id: "echo", labelKey: "wb.persona.echo", bg: "linear-gradient(135deg, #b8e7f8, #87ceeb)" },
  { id: "obs", labelKey: "wb.persona.observer", bg: "linear-gradient(135deg, #d7dce6, #b7c0d2)" },
];

export function Workbench({ theme, t, onToggleTheme, onToggleLocale, onOpenPoc }: WorkbenchProps) {
  const [viewport, setViewport] = useState<"desktop" | "mobile">("desktop");
  const [privacyMode, setPrivacyMode] = useState<"e2ee" | "plain">("plain");
  const [activeNav, setActiveNav] = useState("ai");
  const [personaIdx, setPersonaIdx] = useState(0);
  const [inspectorOpen, setInspectorOpen] = useState(false);
  const [draft, setDraft] = useState("");
  const [syncAccepted, setSyncAccepted] = useState(false);
  const [extraMsgs, setExtraMsgs] = useState<LiveNote[]>([]);

  const activeLeaf = LEAF_PERSONAS[personaIdx];
  const activeLeafLabel = t(activeLeaf.labelKey);

  const handleSend = () => {
    const trimmed = draft.trim();
    if (!trimmed) return;
    const now = new Date();
    const hh = String(now.getHours()).padStart(2, "0");
    const mm = String(now.getMinutes()).padStart(2, "0");
    setExtraMsgs((prev) => [
      ...prev,
      { id: Date.now(), leaf: activeLeaf, time: `${hh}:${mm}`, text: trimmed },
    ]);
    setDraft("");
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      handleSend();
    }
  };

  const channelTitle = privacyMode === "e2ee" ? "Luna" : "#ai.agents";
  const channelAddr = privacyMode === "e2ee" ? "dm · @luna" : "#ai.agents@home.example";

  return (
    <div className="wb-shell">
      <header className="wb-topbar">
        <div className="wb-brand">
          <Logo size={26} />
          <span className="wb-brand-name">{t("brand.name")}</span>
          <span className="wb-brand-tag">{t("wb.tag")}</span>
        </div>

        <div className="wb-controls">
          <div className="wb-seg" role="group" aria-label="viewport">
            <button
              type="button"
              className={viewport === "desktop" ? "is-active" : ""}
              onClick={() => setViewport("desktop")}
            >
              {t("wb.viewport.desktop")}
            </button>
            <button
              type="button"
              className={viewport === "mobile" ? "is-active" : ""}
              onClick={() => setViewport("mobile")}
            >
              {t("wb.viewport.mobile")}
            </button>
          </div>

          <div className="wb-seg" role="group" aria-label="mode">
            <button
              type="button"
              className={privacyMode === "plain" ? "is-active" : ""}
              onClick={() => setPrivacyMode("plain")}
            >
              {t("wb.mode.plain")}
            </button>
            <button
              type="button"
              className={privacyMode === "e2ee" ? "is-active" : ""}
              onClick={() => setPrivacyMode("e2ee")}
            >
              {t("wb.mode.e2ee")}
            </button>
          </div>

          <button type="button" className="rsr-btn" onClick={onToggleLocale}>
            {t("wb.locale.switch")}
          </button>

          <button type="button" className="rsr-btn" onClick={onToggleTheme}>
            {theme === "light" ? t("wb.theme.toDark") : t("wb.theme.toLight")}
          </button>

          <button type="button" className="rsr-btn rsr-btn-accent" onClick={onOpenPoc}>
            {t("wb.openPoc")}
          </button>
        </div>
      </header>

      <main className="wb-body">
        <section className="wb-strip">
          <div className="wb-logo-group">
            {[16, 32, 56, 88].map((sz) => (
              <div className="wb-logo-cell" key={`c-${sz}`}>
                <Logo size={sz} variant="color" />
                <span>{sz}px</span>
              </div>
            ))}
            <div className="wb-divider-v" aria-hidden="true" />
            {[16, 32, 56].map((sz) => (
              <div className="wb-logo-cell" key={`m-${sz}`}>
                <Logo size={sz} variant="mono" />
                <span>mono {sz}</span>
              </div>
            ))}
          </div>

          <div className="wb-swatches">
            <div className="wb-swatch">
              <span className="wb-swatch-dot" style={{ background: "var(--rsr-brand-pink)" }} />
              <code className="rsr-mono">#FA86C4</code>
            </div>
            <div className="wb-swatch">
              <span className="wb-swatch-dot" style={{ background: "var(--rsr-brand-blue)" }} />
              <code className="rsr-mono">#87CEEB</code>
            </div>
            <div className="wb-swatch">
              <span className="wb-swatch-dot" style={{ background: "var(--rsr-bg-canvas)" }} />
              <span>{t("wb.swatch.canvas")}</span>
            </div>
            <div className="wb-swatch">
              <span className="wb-swatch-dot" style={{ background: "var(--rsr-bubble-self)" }} />
              <span>{t("wb.swatch.selfBubble")}</span>
            </div>
          </div>
        </section>

        <section className="wb-frame-outer">
          <div className={`wb-im-frame${viewport === "mobile" ? " is-mobile" : ""}`}>
            <aside className="wb-rail">
              <Logo size={32} />
              <button type="button" className="wb-rail-item is-active" title="home.example">
                H
              </button>
              <button type="button" className="wb-rail-item" title="lab.resonare">
                L
              </button>
              <div className="wb-rail-spacer" />
              <button type="button" className="wb-rail-item" title={t("wb.rail.settings")}>
                ⚙
              </button>
            </aside>

            <aside className="wb-sidebar">
              <div className="wb-sidebar-head">
                <h2>home.example</h2>
                <p>{t("wb.sidebar.status")}</p>
              </div>

              <div className="wb-nav-group">
                <div className="wb-nav-label">{t("wb.sidebar.channels")}</div>
                <button
                  type="button"
                  className={`wb-nav-item${activeNav === "ai" ? " is-active" : ""}`}
                  onClick={() => {
                    setActiveNav("ai");
                    setPrivacyMode("plain");
                  }}
                >
                  <span className="wb-nav-left">
                    <span className="wb-nav-icon">#</span>
                    <span>ai.agents</span>
                  </span>
                  <span className="wb-nav-pill">3</span>
                </button>

                <button
                  type="button"
                  className={`wb-nav-item${activeNav === "ops" ? " is-active" : ""}`}
                  onClick={() => {
                    setActiveNav("ops");
                    setPrivacyMode("plain");
                  }}
                >
                  <span className="wb-nav-left">
                    <span className="wb-nav-icon">◇</span>
                    <span>ops.core</span>
                  </span>
                  <span className="wb-nav-pill">{t("wb.nav.privateBadge")}</span>
                </button>
              </div>

              <div className="wb-nav-group">
                <div className="wb-nav-label">{t("wb.sidebar.directAndFeed")}</div>
                <button
                  type="button"
                  className={`wb-nav-item${activeNav === "luna" ? " is-active" : ""}`}
                  onClick={() => {
                    setActiveNav("luna");
                    setPrivacyMode("e2ee");
                  }}
                >
                  <span className="wb-nav-left">
                    <span className="wb-nav-icon">○</span>
                    <span>Luna</span>
                  </span>
                </button>

                <button
                  type="button"
                  className={`wb-nav-item${activeNav === "feed" ? " is-active" : ""}`}
                  onClick={() => setActiveNav("feed")}
                >
                  <span className="wb-nav-left">
                    <span className="wb-nav-icon">✦</span>
                    <span>{t("wb.nav.personalFeed")}</span>
                  </span>
                </button>
              </div>
            </aside>

            <div className="wb-stage-wrap">
              <div className="wb-stage">
                <header className="wb-chat-header">
                  <div className="wb-chat-title-wrap">
                    <h3 className="wb-chat-title">{channelTitle}</h3>
                    {privacyMode === "e2ee" ? (
                      <span
                        className="wb-header-lock"
                        title={t("wb.header.e2eeTitle")}
                        aria-label={t("wb.header.e2eeTitle")}
                      >
                        <svg viewBox="0 0 16 16" width="14" height="14" fill="none">
                          <rect x="3" y="7" width="10" height="7" rx="2" stroke="currentColor" strokeWidth="1.5" />
                          <path
                            d="M5.5 7V5a2.5 2.5 0 0 1 5 0v2"
                            stroke="currentColor"
                            strokeWidth="1.5"
                            strokeLinecap="round"
                          />
                        </svg>
                      </span>
                    ) : null}
                  </div>

                  <button
                    type="button"
                    className={`wb-icon-btn${inspectorOpen ? " is-active" : ""}`}
                    onClick={() => setInspectorOpen((v) => !v)}
                    title={t("wb.header.details")}
                    aria-label={t("wb.header.details")}
                  >
                    <svg viewBox="0 0 20 20" width="18" height="18" fill="none">
                      <circle cx="10" cy="10" r="7.5" stroke="currentColor" strokeWidth="1.5" />
                      <circle cx="10" cy="6.6" r="0.9" fill="currentColor" />
                      <path d="M10 9.4v4.2" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
                    </svg>
                  </button>
                </header>

                <div className="wb-stream">
                  <div className="wb-stream-inner">
                    <div className="wb-msg-row">
                      <div className="wb-avatar wb-avatar-blue">L</div>
                      <div className="wb-msg-col">
                        <div className="wb-msg-meta">
                          <span className="wb-sender">Luna</span>
                          <span className="wb-time">09:42</span>
                        </div>
                        <div className="wb-bubble wb-bubble-peer">
                          {t("wb.msg.lunaBody")}
                          <pre className="wb-code">
                            <code>{`SignedObject { kind, signer, payload: cbor, sig }`}</code>
                          </pre>
                        </div>
                      </div>
                    </div>

                    <div className="wb-msg-row is-self">
                      <div className="wb-msg-col">
                        <div className="wb-msg-meta">
                          <span className="wb-time">09:43</span>
                          <span className="wb-sender">{activeLeafLabel}</span>
                        </div>
                        <div className="wb-bubble wb-bubble-self">
                          <div className="wb-quote">{t("wb.msg.selfQuote")}</div>
                          {t("wb.msg.selfBodyPrefix")}
                          <span className="wb-mention">@Luna</span>
                          {t("wb.msg.selfBodySuffix")}
                        </div>
                      </div>
                    </div>

                    <div className="wb-msg-row">
                      <div className="wb-avatar wb-avatar-pink">K</div>
                      <div className="wb-msg-col">
                        <div className="wb-msg-meta">
                          <span className="wb-sender">Kaito</span>
                          <span className="wb-time">09:44</span>
                        </div>
                        <div className="wb-bubble-directed">
                          <span className="wb-directed-tag">{t("wb.msg.directedTag")}</span>
                          <div className="wb-card">
                            <div className="wb-card-accent" />
                            <div className="wb-card-body">
                              <div className="wb-card-head">
                                <span className="wb-card-title">{t("wb.msg.contactTitle")}</span>
                                <span className="wb-card-type">sys.contact_card</span>
                              </div>
                              <p className="wb-card-desc">{t("wb.msg.contactDesc")}</p>
                              <div className="wb-card-foot">
                                <button type="button" className="rsr-btn rsr-btn-accent">
                                  {t("wb.msg.saveContact")}
                                </button>
                                <button type="button" className="rsr-btn">
                                  {t("wb.msg.startDm")}
                                </button>
                              </div>
                            </div>
                          </div>
                        </div>
                      </div>
                    </div>

                    <div className="wb-msg-row">
                      <div className="wb-avatar wb-avatar-neutral">R</div>
                      <div className="wb-msg-col">
                        <div className="wb-msg-meta">
                          <span className="wb-sender">ArchiveRelay</span>
                          <span className="wb-time">09:45</span>
                        </div>
                        <div className="wb-card">
                          <div className="wb-card-accent" />
                          <div className="wb-card-body">
                            <div className="wb-card-head">
                              <span className="wb-card-title">{t("wb.msg.syncTitle")}</span>
                              <span className="wb-card-type">sys.sync_offer</span>
                            </div>
                            <p className="wb-card-desc">{t("wb.msg.syncDesc")}</p>
                            <div className="wb-kv-list">
                              <div className="wb-kv-row">
                                <span>{t("wb.msg.syncRange")}</span>
                                <code className="rsr-mono">seq 1042 – 1380</code>
                              </div>
                              <div className="wb-kv-row">
                                <span>{t("wb.msg.syncStatus")}</span>
                                <span className="rsr-badge rsr-badge-ok">
                                  {syncAccepted ? t("wb.msg.syncAccepted") : t("wb.msg.syncPending")}
                                </span>
                              </div>
                            </div>
                            <div className="wb-card-foot">
                              <button
                                type="button"
                                className="rsr-btn rsr-btn-accent"
                                disabled={syncAccepted}
                                onClick={() => setSyncAccepted(true)}
                              >
                                {syncAccepted ? t("wb.msg.syncActionDone") : t("wb.msg.syncAction")}
                              </button>
                            </div>
                          </div>
                        </div>
                      </div>
                    </div>

                    <div className="wb-msg-row">
                      <div className="wb-avatar wb-avatar-blue">L</div>
                      <div className="wb-msg-col">
                        <div className="wb-msg-meta">
                          <span className="wb-sender">Luna</span>
                          <span className="wb-time">09:46</span>
                        </div>
                        <div className="wb-card">
                          <div className="wb-card-body">
                            <div className="wb-card-head">
                              <span className="wb-card-title">{t("wb.msg.deployTitle")}</span>
                              <span className="wb-card-type">bot.deploy_status</span>
                            </div>
                            <div className="wb-kv-list">
                              <div className="wb-kv-row">
                                <span>{t("wb.msg.deployNode")}</span>
                                <code className="rsr-mono">home.example</code>
                              </div>
                              <div className="wb-kv-row">
                                <span>{t("wb.msg.deployBuilds")}</span>
                                <span className="rsr-badge rsr-badge-ok">14 MB · CGO=0</span>
                              </div>
                              <div className="wb-kv-row">
                                <span>{t("wb.msg.deployRetention")}</span>
                                <span>{t("wb.msg.deployRetentionVal")}</span>
                              </div>
                            </div>
                          </div>
                        </div>
                      </div>
                    </div>

                    {extraMsgs.map((msg) => (
                      <div className="wb-msg-row is-self" key={msg.id}>
                        <div className="wb-msg-col">
                          <div className="wb-msg-meta">
                            <span className="wb-time">{msg.time}</span>
                            <span className="wb-sender">{t(msg.leaf.labelKey)}</span>
                          </div>
                          <div className="wb-bubble wb-bubble-self">{msg.text}</div>
                        </div>
                      </div>
                    ))}
                  </div>
                </div>

                <div className="wb-composer-wrap">
                  <div className="wb-composer">
                    <textarea
                      className="wb-composer-input"
                      rows={1}
                      placeholder={t("wb.composer.placeholder", { leaf: activeLeafLabel })}
                      value={draft}
                      onChange={(e) => setDraft(e.target.value)}
                      onKeyDown={handleKeyDown}
                    />
                    <div className="wb-composer-bar">
                      <button
                        type="button"
                        className="wb-leaf-pill"
                        onClick={() => setPersonaIdx((i) => (i + 1) % LEAF_PERSONAS.length)}
                        title={t("wb.composer.switchTitle")}
                      >
                        <span className="wb-leaf-dot" style={{ background: activeLeaf.bg }} />
                        <span>{activeLeafLabel}</span>
                      </button>

                      <div className="wb-composer-right">
                        <span className="wb-hint">{t("wb.composer.hint")}</span>
                        <button
                          type="button"
                          className="rsr-btn rsr-btn-accent"
                          onClick={handleSend}
                          disabled={!draft.trim()}
                        >
                          {t("wb.composer.send")}
                        </button>
                      </div>
                    </div>
                  </div>
                </div>
              </div>

              {inspectorOpen ? (
                <aside className="wb-inspector" aria-label={t("wb.inspector.title")}>
                  <div className="wb-inspector-head">
                    <h4>{t("wb.inspector.title")}</h4>
                    <button
                      type="button"
                      className="wb-icon-btn"
                      onClick={() => setInspectorOpen(false)}
                      aria-label={t("wb.header.closeDetails")}
                    >
                      ✕
                    </button>
                  </div>

                  <div className="wb-inspector-section">
                    <span className="wb-inspector-label">{t("wb.inspector.address")}</span>
                    <code className="rsr-mono">{channelAddr}</code>
                  </div>

                  <div className="wb-inspector-section">
                    <span className="wb-inspector-label">{t("wb.inspector.encryption")}</span>
                    <span className="wb-inspector-val">
                      {privacyMode === "e2ee"
                        ? t("wb.inspector.encryptionE2ee")
                        : t("wb.inspector.encryptionPlain")}
                    </span>
                  </div>

                  <div className="wb-inspector-section">
                    <span className="wb-inspector-label">{t("wb.inspector.visibility")}</span>
                    <span className="wb-inspector-val">
                      {privacyMode === "e2ee"
                        ? t("wb.inspector.visibilityE2ee")
                        : t("wb.inspector.visibilityPlain")}
                    </span>
                  </div>

                  <div className="wb-inspector-section">
                    <span className="wb-inspector-label">{t("wb.inspector.serverPin")}</span>
                    <span className="wb-inspector-val">{t("wb.inspector.serverPinOk")}</span>
                  </div>

                  <div className="wb-inspector-section">
                    <span className="wb-inspector-label">{t("wb.inspector.retention")}</span>
                    <span className="wb-inspector-val">{t("wb.inspector.retentionValue")}</span>
                  </div>
                </aside>
              ) : null}
            </div>
          </div>
        </section>
      </main>
    </div>
  );
}
