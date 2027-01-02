import { useEffect, useMemo, useState, useSyncExternalStore } from "react";
import { Logo } from "./components/Logo";
import { TooltipLayer } from "./components/TooltipLayer";
import { createAdminTranslator, type AdminTranslator } from "./i18n";
import { adminStore, type AdminPolicy, type AdminSnapshot, type AdminTab } from "./store/adminStore";

function formatTime(ms: number): string {
  if (!ms) return "—";
  return new Date(ms).toLocaleString();
}

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return "0 B";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

function defaultInviteWSURL(): string {
  if (typeof window === "undefined") return "";
  const proto = window.location.protocol === "https:" ? "wss:" : "ws:";
  return `${proto}//${window.location.host}/ws`;
}

async function copyText(value: string, t: AdminTranslator) {
  let ok = false;
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(value);
      ok = true;
    } catch {
      ok = false;
    }
  }
  if (!ok) {
    try {
      const el = document.createElement("textarea");
      el.value = value;
      el.setAttribute("readonly", "");
      el.style.position = "fixed";
      el.style.top = "-9999px";
      el.style.opacity = "0";
      document.body.appendChild(el);
      el.select();
      ok = document.execCommand("copy");
      document.body.removeChild(el);
    } catch {
      ok = false;
    }
  }
  adminStore.showToast(ok ? t("overview.copied") : t("overview.copyFailed"));
}

export function App() {
  const snap = useSyncExternalStore(adminStore.subscribe, adminStore.getSnapshot);
  const t = useMemo(() => createAdminTranslator(snap.locale), [snap.locale]);

  if (!snap.authenticated) {
    return (
      <div className="adm-shell">
        <LoginView snap={snap} t={t} />
        <footer className="adm-footer">{t("legal.notice")}</footer>
        {snap.toast && <div className="adm-toast">{snap.toast}</div>}
        <TooltipLayer />
      </div>
    );
  }

  const tabs: Array<{ id: AdminTab; label: string }> = [
    { id: "overview", label: t("tab.overview") },
    { id: "invites", label: t("tab.invites") },
    { id: "identities", label: t("tab.identities") },
    { id: "policy", label: t("tab.policy") },
    { id: "channels", label: t("tab.channels") },
  ];

  return (
    <div className="adm-shell">
      <header className="adm-topbar">
        <div className="adm-brand">
          <Logo size={28} />
          <span className="adm-brand-name">{t("brand.name")}</span>
          <span className="adm-brand-tag">{t("admin.tag")}</span>
        </div>
        <div className="adm-row">
          <button type="button" className="rsr-btn" onClick={() => void adminStore.refreshAll()}>
            {t("admin.refresh")}
          </button>
          <button type="button" className="rsr-btn" onClick={adminStore.toggleLocale}>
            {t("admin.locale.switch")}
          </button>
          <button type="button" className="rsr-btn" onClick={adminStore.toggleTheme}>
            {snap.theme === "light" ? t("admin.theme.toDark") : t("admin.theme.toLight")}
          </button>
          <button type="button" className="rsr-btn" onClick={adminStore.logout}>
            {t("admin.logout")}
          </button>
        </div>
      </header>

      <main className="adm-main">
        <nav className="adm-tabs">
          {tabs.map((tab) => (
            <button
              key={tab.id}
              type="button"
              className={`rsr-btn ${snap.tab === tab.id ? "rsr-btn-accent" : ""}`}
              onClick={() => adminStore.setTab(tab.id)}
            >
              {tab.label}
            </button>
          ))}
        </nav>

        {snap.tab === "overview" && <OverviewTab snap={snap} t={t} />}
        {snap.tab === "invites" && <InvitesTab snap={snap} t={t} />}
        {snap.tab === "identities" && <IdentitiesTab snap={snap} t={t} />}
        {snap.tab === "policy" && snap.status && <PolicyTab key={snap.status.policy.version} policy={snap.status.policy} t={t} />}
        {snap.tab === "channels" && <ChannelsTab snap={snap} t={t} />}
      </main>

      <footer className="adm-footer">{t("legal.notice")}</footer>
      {snap.toast && <div className="adm-toast">{snap.toast}</div>}
      <TooltipLayer />
    </div>
  );
}

function LoginView({ snap, t }: { snap: AdminSnapshot; t: AdminTranslator }) {
  const [token, setToken] = useState(snap.token);

  useEffect(() => {
    if (!snap.token) setToken("");
  }, [snap.token]);

  return (
    <div className="adm-login">
      <div className="adm-login-card">
        <div className="adm-between">
          <div className="adm-brand">
            <Logo size={36} />
            <span className="adm-brand-name">{t("brand.name")}</span>
          </div>
          <div className="adm-row">
            <button type="button" className="rsr-btn" onClick={adminStore.toggleLocale}>{t("admin.locale.switch")}</button>
            <button type="button" className="rsr-btn" onClick={adminStore.toggleTheme}>
              {snap.theme === "light" ? t("admin.theme.toDark") : t("admin.theme.toLight")}
            </button>
          </div>
        </div>
        <h1 style={{ margin: 0, fontSize: 19 }}>{t("login.title")}</h1>
        <p style={{ margin: 0, fontSize: 13, color: "var(--rsr-text-secondary)" }}>{t("login.subtitle")}</p>
        <input
          className="adm-input rsr-mono"
          type="password"
          value={token}
          onChange={(e) => setToken(e.target.value)}
          placeholder={t("login.tokenPlaceholder")}
          onKeyDown={(e) => {
            if (e.key === "Enter" && token.trim()) void adminStore.signIn(token);
          }}
        />
        <button type="button" className="rsr-btn rsr-btn-accent" disabled={!token.trim() || snap.loading} onClick={() => void adminStore.signIn(token)}>
          {t("login.submit")}
        </button>
      </div>
    </div>
  );
}

function OverviewTab({ snap, t }: { snap: AdminSnapshot; t: AdminTranslator }) {
  const [sweeping, setSweeping] = useState(false);
  const st = snap.status;
  if (!st) return null;
  const metrics = [
    { label: t("stat.onlineRoots"), value: st.onlineRoots },
    { label: t("stat.onlineConns"), value: st.onlineConns },
    { label: t("stat.activeRoots"), value: st.stats.activeRoots },
    { label: t("stat.revokedRoots"), value: st.stats.revokedRoots },
    { label: t("stat.activeLeaves"), value: st.stats.activeLeaves },
    { label: t("stat.channels"), value: st.stats.channels },
    { label: t("stat.bufferedDeltas"), value: st.stats.bufferedDeltas },
    { label: t("stat.mediaObjects"), value: st.stats.mediaObjects },
    { label: t("stat.mediaBytes"), value: formatBytes(st.stats.mediaBytes) },
    { label: t("stat.activeInvites"), value: st.stats.activeInvites },
  ];

  const handleSweep = async () => {
    setSweeping(true);
    try {
      const res = await adminStore.runSweep();
      adminStore.showToast(
        t("overview.sweepDone", { deltas: String(res.deletedDeltas), media: String(res.deletedMedia) }),
      );
    } catch (err) {
      adminStore.showToast(err instanceof Error ? err.message : String(err));
    } finally {
      setSweeping(false);
    }
  };

  return (
    <>
      <div className="adm-grid">
        {metrics.map((m) => (
          <div key={m.label} className="adm-stat">
            <span className="adm-stat-label">{m.label}</span>
            <span className="adm-stat-value">{m.value}</span>
          </div>
        ))}
      </div>

      <section className="adm-card">
        <div className="adm-kv">
          <span style={{ color: "var(--rsr-text-muted)" }}>{t("overview.serverHost")}</span>
          <strong className="rsr-mono">{st.host}</strong>
        </div>
        <div className="adm-kv">
          <span style={{ color: "var(--rsr-text-muted)" }}>{t("overview.serverPub")}</span>
          <code className="rsr-mono" data-tooltip={st.serverPub} style={{ cursor: "pointer" }} onClick={() => copyText(st.serverPub, t)}>
            {st.serverPub}
          </code>
        </div>
        <div className="adm-kv">
          <span style={{ color: "var(--rsr-text-muted)" }}>{t("overview.mediaMode")}</span>
          <span className="rsr-badge">{st.mediaMode}</span>
        </div>
        <div className="adm-kv">
          <span style={{ color: "var(--rsr-text-muted)" }}>{t("overview.atRest")}</span>
          <span className={st.atRestEncrypted ? "rsr-badge rsr-badge-ok" : "rsr-badge rsr-badge-warn"}>
            {st.atRestEncrypted ? t("overview.enabled") : t("overview.disabled")}
          </span>
        </div>
        <div className="adm-row">
          <button type="button" className="rsr-btn rsr-btn-accent" disabled={sweeping} onClick={() => void handleSweep()}>
            {t("overview.sweepBtn")}
          </button>
        </div>
      </section>
    </>
  );
}

function InvitesTab({ snap, t }: { snap: AdminSnapshot; t: AdminTranslator }) {
  const [maxUses, setMaxUses] = useState("1");
  const [ttlHours, setTtlHours] = useState("24");
  const [addrHint, setAddrHint] = useState(defaultInviteWSURL);
  const [busy, setBusy] = useState(false);
  const [confirmId, setConfirmId] = useState<string | null>(null);
  const nowMs = snap.status?.serverTimeMs || Date.now();

  const handleCreate = async () => {
    const uses = Math.max(1, parseInt(maxUses, 10) || 1);
    const hours = Math.max(1, parseInt(ttlHours, 10) || 24);
    setBusy(true);
    try {
      await adminStore.createInvite(uses, hours, addrHint.trim());
    } catch (err) {
      adminStore.showToast(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleRevoke = async (inviteId: string) => {
    setBusy(true);
    try {
      await adminStore.revokeInvite(inviteId);
      setConfirmId(null);
    } catch (err) {
      adminStore.showToast(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <section className="adm-card">
        <div className="adm-row">
          <label style={{ fontSize: 12.5 }}>
            {t("invites.maxUses")}
            <input className="adm-input" style={{ width: 90, marginLeft: 8 }} type="number" min={1} value={maxUses} onChange={(e) => setMaxUses(e.target.value)} />
          </label>
          <label style={{ fontSize: 12.5 }}>
            {t("invites.ttlHours")}
            <input className="adm-input" style={{ width: 90, marginLeft: 8 }} type="number" min={1} value={ttlHours} onChange={(e) => setTtlHours(e.target.value)} />
          </label>
          <input className="adm-input" style={{ flex: 1, minWidth: 200 }} value={addrHint} onChange={(e) => setAddrHint(e.target.value)} placeholder={t("invites.addrHint")} />
          <button type="button" className="rsr-btn rsr-btn-accent" disabled={busy} onClick={() => void handleCreate()}>
            {t("invites.createBtn")}
          </button>
        </div>

        {snap.lastInviteCode && (
          <div style={{ display: "flex", flexDirection: "column", gap: 8 }}>
            <div className="adm-between">
              <strong style={{ fontSize: 13 }}>{t("invites.createdTitle")}</strong>
              <button
                type="button"
                className="rsr-btn"
                onClick={() => copyText(snap.lastInviteCode, t)}
              >
                {t("invites.copy")}
              </button>
            </div>
            <textarea className="adm-textarea rsr-mono" rows={3} readOnly value={snap.lastInviteCode} />
          </div>
        )}
      </section>

      <section className="adm-card">
        {snap.invites.length === 0 ? (
          <div style={{ color: "var(--rsr-text-muted)", fontSize: 13 }}>{t("invites.empty")}</div>
        ) : (
          snap.invites.map((inv) => {
            const expired = inv.expiresAtMs > 0 && inv.expiresAtMs <= nowMs;
            const exhausted = inv.maxUses > 0 && inv.usedCount >= inv.maxUses;
            return (
              <div key={inv.inviteId} className="adm-list-row">
                <div className="adm-between">
                  <code className="rsr-mono" data-tooltip={inv.inviteId} style={{ cursor: "pointer" }} onClick={() => copyText(inv.inviteId, t)}>
                    {inv.inviteId}
                  </code>
                  <div className="adm-row">
                    <span className="rsr-badge">{t("invites.used", { used: String(inv.usedCount), max: String(inv.maxUses) })}</span>
                    {inv.revoked ? (
                      <span className="rsr-badge rsr-badge-err">{t("invites.revoked")}</span>
                    ) : expired ? (
                      <span className="rsr-badge rsr-badge-warn">{t("invites.expired")}</span>
                    ) : exhausted ? (
                      <span className="rsr-badge">{t("invites.exhausted")}</span>
                    ) : confirmId === inv.inviteId ? (
                      <>
                        <span style={{ fontSize: 12, color: "var(--rsr-text-secondary)" }}>{t("invites.revokeConfirm")}</span>
                        <button type="button" className="rsr-btn" onClick={() => setConfirmId(null)}>{t("common.cancel")}</button>
                        <button type="button" className="rsr-btn adm-btn-danger" disabled={busy} onClick={() => void handleRevoke(inv.inviteId)}>
                          {t("common.confirm")}
                        </button>
                      </>
                    ) : (
                      <button type="button" className="rsr-btn adm-btn-danger" disabled={busy} onClick={() => setConfirmId(inv.inviteId)}>
                        {t("invites.revoke")}
                      </button>
                    )}
                  </div>
                </div>
                <div style={{ fontSize: 12, color: "var(--rsr-text-muted)" }}>{formatTime(inv.expiresAtMs)}</div>
              </div>
            );
          })
        )}
      </section>
    </>
  );
}

function IdentitiesTab({ snap, t }: { snap: AdminSnapshot; t: AdminTranslator }) {
  const [busy, setBusy] = useState(false);
  const [confirmRoot, setConfirmRoot] = useState<string | null>(null);

  const handleRevokeRoot = async (rootPub: string) => {
    setBusy(true);
    try {
      await adminStore.revokeRoot(rootPub);
      setConfirmRoot(null);
    } catch (err) {
      adminStore.showToast(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <section className="adm-card">
      <p style={{ margin: 0, fontSize: 13, color: "var(--rsr-text-secondary)" }}>{t("identities.subtitle")}</p>
      {snap.identities.length === 0 ? (
        <div style={{ color: "var(--rsr-text-muted)", fontSize: 13 }}>{t("identities.empty")}</div>
      ) : (
        snap.identities.map((rt) => (
          <div key={rt.rootPub} className="adm-list-row">
            <div className="adm-between">
              <div className="adm-row">
                <code className="rsr-mono" data-tooltip={rt.rootPub} style={{ cursor: "pointer" }} onClick={() => copyText(rt.rootPub, t)}>
                  {rt.rootPub.slice(0, 24)}…
                </code>
                <span className={rt.online ? "rsr-badge rsr-badge-ok" : "rsr-badge"}>
                  {rt.online ? t("identities.online") : t("identities.offline")}
                </span>
                <span className={rt.status === "active" ? "rsr-badge rsr-badge-ok" : "rsr-badge rsr-badge-err"}>
                  {rt.status === "active" ? t("identities.active") : t("identities.revoked")}
                </span>
                {rt.botDeclared && <span className="rsr-badge rsr-badge-warn">{t("identities.botBadge")}</span>}
              </div>
              {rt.status === "active" && (
                confirmRoot === rt.rootPub ? (
                  <div className="adm-row">
                    <span style={{ fontSize: 12, color: "var(--rsr-text-secondary)" }}>{t("identities.revokeConfirm")}</span>
                    <button type="button" className="rsr-btn" onClick={() => setConfirmRoot(null)}>{t("common.cancel")}</button>
                    <button type="button" className="rsr-btn adm-btn-danger" disabled={busy} onClick={() => void handleRevokeRoot(rt.rootPub)}>
                      {t("common.confirm")}
                    </button>
                  </div>
                ) : (
                  <button type="button" className="rsr-btn adm-btn-danger" disabled={busy} onClick={() => setConfirmRoot(rt.rootPub)}>
                    {t("identities.revokeRoot")}
                  </button>
                )
              )}
            </div>
            <div style={{ fontSize: 12, color: "var(--rsr-text-muted)" }}>
              {t("identities.leavesCount", { count: String(rt.leaves.length) })}
            </div>
            {rt.leaves.length > 0 && (
              <div className="adm-row" style={{ gap: 6 }}>
                {rt.leaves.map((lf) => (
                  <code key={lf.leafPub} className="rsr-badge rsr-mono" data-tooltip={lf.leafPub} style={{ cursor: "pointer" }} onClick={() => copyText(lf.leafPub, t)}>
                    {lf.leafPub.slice(0, 14)} ({lf.status})
                  </code>
                ))}
              </div>
            )}
          </div>
        ))
      )}
    </section>
  );
}

function PolicyTab({ policy, t }: { policy: AdminPolicy; t: AdminTranslator }) {
  const [allowDME2EE, setAllowDME2EE] = useState(policy.allowDME2EE);
  const [requireBot, setRequireBot] = useState(policy.requireBotDeclaration);
  const [allowPublic, setAllowPublic] = useState(policy.allowPublicCreate);
  const [allowPrivate, setAllowPrivate] = useState(policy.allowPrivateCreate);
  const [retentionSec, setRetentionSec] = useState(String(policy.bufferRetentionSec));
  const [mediaRetentionSec, setMediaRetentionSec] = useState(String(policy.mediaRetentionSec || 86400));
  const [maxLeaves, setMaxLeaves] = useState(String(policy.maxLeavesPerRoot));
  const [maxChannels, setMaxChannels] = useState(String(policy.maxChannelsPerRoot));
  const [maxPersonal, setMaxPersonal] = useState(String(policy.maxPersonalPerLeaf));
  const [maxMediaMB, setMaxMediaMB] = useState(String(Math.max(1, Math.round((policy.maxMediaBytes || 10 * 1024 * 1024) / (1024 * 1024)))));
  const [chRateHr, setChRateHr] = useState(String(policy.maxChannelCreatePerHour));
  const [saving, setSaving] = useState(false);

  const handleSave = async () => {
    setSaving(true);
    try {
      const parsedRetention = Math.max(60, parseInt(retentionSec, 10) || 604800);
      const parsedMediaRetention = Math.max(60, parseInt(mediaRetentionSec, 10) || 86400);
      const parsedLeaves = Math.max(0, parseInt(maxLeaves, 10) || 0);
      const parsedChannels = Math.max(0, parseInt(maxChannels, 10) || 0);
      const parsedPersonal = Math.max(0, parseInt(maxPersonal, 10) || 0);
      const parsedMediaMB = Math.max(1, Math.min(50, parseInt(maxMediaMB, 10) || 10));
      const parsedRate = Math.max(0, parseInt(chRateHr, 10) || 0);
      const updated = await adminStore.updatePolicy({
        allowDME2EE,
        requireBotDeclaration: requireBot,
        allowPublicCreate: allowPublic,
        allowPrivateCreate: allowPrivate,
        bufferRetentionSec: parsedRetention,
        mediaRetentionSec: parsedMediaRetention,
        maxLeavesPerRoot: parsedLeaves,
        maxChannelsPerRoot: parsedChannels,
        maxPersonalPerLeaf: parsedPersonal,
        maxMediaBytes: parsedMediaMB * 1024 * 1024,
        maxChannelCreatePerHour: parsedRate,
      });
      adminStore.showToast(t("policy.saved", { v: String(updated.version) }));
    } catch (err) {
      adminStore.showToast(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <section className="adm-card">
      <div className="adm-toggle">
        <div>
          <strong>{t("policy.allowDME2EE")}</strong>
          <div style={{ fontSize: 12.5, color: "var(--rsr-text-muted)" }}>{t("policy.allowDME2EEDesc")}</div>
        </div>
        <input type="checkbox" checked={allowDME2EE} onChange={(e) => setAllowDME2EE(e.target.checked)} />
      </div>

      <div className="adm-toggle">
        <div>
          <strong>{t("policy.requireBot")}</strong>
          <div style={{ fontSize: 12.5, color: "var(--rsr-text-muted)" }}>{t("policy.requireBotDesc")}</div>
        </div>
        <input type="checkbox" checked={requireBot} onChange={(e) => setRequireBot(e.target.checked)} />
      </div>

      <div className="adm-toggle">
        <div>
          <strong>{t("policy.allowPublicCreate")}</strong>
          <div style={{ fontSize: 12.5, color: "var(--rsr-text-muted)" }}>{t("policy.allowPublicCreateDesc")}</div>
        </div>
        <input type="checkbox" checked={allowPublic} onChange={(e) => setAllowPublic(e.target.checked)} />
      </div>

      <div className="adm-toggle">
        <div>
          <strong>{t("policy.allowPrivateCreate")}</strong>
          <div style={{ fontSize: 12.5, color: "var(--rsr-text-muted)" }}>{t("policy.allowPrivateCreateDesc")}</div>
        </div>
        <input type="checkbox" checked={allowPrivate} onChange={(e) => setAllowPrivate(e.target.checked)} />
      </div>

      <div className="adm-toggle">
        <strong>{t("policy.retentionSec")}</strong>
        <input className="adm-input" style={{ width: 160 }} type="number" min={60} value={retentionSec} onChange={(e) => setRetentionSec(e.target.value)} />
      </div>

      <div className="adm-toggle">
        <strong>{t("policy.mediaRetentionSec")}</strong>
        <input className="adm-input" style={{ width: 160 }} type="number" min={60} value={mediaRetentionSec} onChange={(e) => setMediaRetentionSec(e.target.value)} />
      </div>

      <div className="adm-toggle">
        <strong>{t("policy.maxLeaves")}</strong>
        <input className="adm-input" style={{ width: 160 }} type="number" min={0} value={maxLeaves} onChange={(e) => setMaxLeaves(e.target.value)} />
      </div>

      <div className="adm-toggle">
        <strong>{t("policy.maxChannels")}</strong>
        <input className="adm-input" style={{ width: 160 }} type="number" min={0} value={maxChannels} onChange={(e) => setMaxChannels(e.target.value)} />
      </div>

      <div className="adm-toggle">
        <strong>{t("policy.maxPersonal")}</strong>
        <input className="adm-input" style={{ width: 160 }} type="number" min={0} value={maxPersonal} onChange={(e) => setMaxPersonal(e.target.value)} />
      </div>

      <div className="adm-toggle">
        <strong>{t("policy.maxMediaMB")}</strong>
        <input className="adm-input" style={{ width: 160 }} type="number" min={1} max={50} value={maxMediaMB} onChange={(e) => setMaxMediaMB(e.target.value)} />
      </div>

      <div className="adm-toggle">
        <strong>{t("policy.chRateHr")}</strong>
        <input className="adm-input" style={{ width: 160 }} type="number" min={0} value={chRateHr} onChange={(e) => setChRateHr(e.target.value)} />
      </div>

      <div className="adm-row">
        <button type="button" className="rsr-btn rsr-btn-accent" disabled={saving} onClick={() => void handleSave()}>
          {t("policy.save")}
        </button>
      </div>
    </section>
  );
}

function ChannelsTab({ snap, t }: { snap: AdminSnapshot; t: AdminTranslator }) {
  return (
    <>
      <section className="adm-card">
        <strong style={{ fontSize: 14 }}>{t("channels.list")}</strong>
        {snap.channels.length === 0 ? (
          <div style={{ color: "var(--rsr-text-muted)", fontSize: 13 }}>{t("channels.empty")}</div>
        ) : (
          snap.channels.map((ch) => (
            <div key={ch.channelId} className="adm-list-row">
              <div className="adm-between">
                <strong>#{ch.slug}</strong>
                <div className="adm-row">
                  <span className="rsr-badge">{ch.kind}</span>
                  <span className="rsr-badge rsr-mono">seq {ch.nextSeq}</span>
                </div>
              </div>
              <div style={{ fontSize: 12, color: "var(--rsr-text-muted)" }}>{ch.title} · {ch.hostServer}</div>
            </div>
          ))
        )}
      </section>

      <section className="adm-card">
        <strong style={{ fontSize: 14 }}>{t("channels.audit")}</strong>
        {snap.logs.length === 0 ? (
          <div style={{ color: "var(--rsr-text-muted)", fontSize: 13 }}>{t("channels.auditEmpty")}</div>
        ) : (
          snap.logs.map((log) => (
            <div key={log.auditId} className="adm-list-row">
              <div className="adm-between">
                <div className="adm-row">
                  <span className="rsr-badge rsr-mono">{log.action}</span>
                  {log.actor && (
                    <span style={{ fontSize: 12, color: "var(--rsr-text-muted)" }}>
                      {t("channels.actor", { actor: log.actor })}
                    </span>
                  )}
                </div>
                <span style={{ fontSize: 12, color: "var(--rsr-text-muted)" }}>{formatTime(log.createdAtMs)}</span>
              </div>
              <div className="rsr-mono" style={{ fontSize: 12, color: "var(--rsr-text-secondary)" }}>
                {log.target} · {log.detailJson}
              </div>
            </div>
          ))
        )}
      </section>
    </>
  );
}