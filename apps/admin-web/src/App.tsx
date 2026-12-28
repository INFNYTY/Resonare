import { useMemo, useState, useSyncExternalStore } from "react";
import { Logo } from "./components/Logo";
import { createAdminTranslator, type AdminTranslator } from "./i18n";
import { adminStore, type AdminPolicy, type AdminSnapshot, type AdminTab } from "./store/adminStore";

function formatTime(ms: number): string {
  if (!ms) return "—";
  return new Date(ms).toLocaleString();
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
        {snap.tab === "policy" && snap.status && <PolicyTab policy={snap.status.policy} t={t} />}
        {snap.tab === "channels" && <ChannelsTab snap={snap} t={t} />}
      </main>

      <footer className="adm-footer">{t("legal.notice")}</footer>
      {snap.toast && <div className="adm-toast">{snap.toast}</div>}
    </div>
  );
}

function LoginView({ snap, t }: { snap: AdminSnapshot; t: AdminTranslator }) {
  const [token, setToken] = useState(snap.token);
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
    { label: t("stat.activeInvites"), value: st.stats.activeInvites },
  ];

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
          <code className="rsr-mono">{st.serverPub}</code>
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
          <button
            type="button"
            className="rsr-btn rsr-btn-accent"
            onClick={() =>
              void adminStore
                .runSweep()
                .then((res) =>
                  adminStore.showToast(
                    t("overview.sweepDone", { deltas: String(res.deletedDeltas), media: String(res.deletedMedia) }),
                  ),
                )
            }
          >
            {t("overview.sweepBtn")}
          </button>
        </div>
      </section>
    </>
  );
}

function InvitesTab({ snap, t }: { snap: AdminSnapshot; t: AdminTranslator }) {
  const [maxUses, setMaxUses] = useState(1);
  const [ttlHours, setTtlHours] = useState(24);
  const [addrHint, setAddrHint] = useState("");

  return (
    <>
      <section className="adm-card">
        <div className="adm-row">
          <label style={{ fontSize: 12.5 }}>
            {t("invites.maxUses")}
            <input className="adm-input" style={{ width: 90, marginLeft: 8 }} type="number" min={1} value={maxUses} onChange={(e) => setMaxUses(Number(e.target.value) || 1)} />
          </label>
          <label style={{ fontSize: 12.5 }}>
            {t("invites.ttlHours")}
            <input className="adm-input" style={{ width: 90, marginLeft: 8 }} type="number" min={1} value={ttlHours} onChange={(e) => setTtlHours(Number(e.target.value) || 24)} />
          </label>
          <input className="adm-input" style={{ flex: 1, minWidth: 200 }} value={addrHint} onChange={(e) => setAddrHint(e.target.value)} placeholder={t("invites.addrHint")} />
          <button type="button" className="rsr-btn rsr-btn-accent" onClick={() => void adminStore.createInvite(maxUses, ttlHours, addrHint.trim())}>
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
                onClick={() => {
                  void navigator.clipboard?.writeText(snap.lastInviteCode);
                  adminStore.showToast(t("invites.copied"));
                }}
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
          snap.invites.map((inv) => (
            <div key={inv.inviteId} className="adm-list-row">
              <div className="adm-between">
                <code className="rsr-mono">{inv.inviteId}</code>
                <div className="adm-row">
                  <span className="rsr-badge">{t("invites.used", { used: String(inv.usedCount), max: String(inv.maxUses) })}</span>
                  {inv.revoked ? (
                    <span className="rsr-badge rsr-badge-err">{t("invites.revoked")}</span>
                  ) : (
                    <button type="button" className="rsr-btn adm-btn-danger" onClick={() => void adminStore.revokeInvite(inv.inviteId)}>
                      {t("invites.revoke")}
                    </button>
                  )}
                </div>
              </div>
              <div style={{ fontSize: 12, color: "var(--rsr-text-muted)" }}>{formatTime(inv.expiresAtMs)}</div>
            </div>
          ))
        )}
      </section>
    </>
  );
}

function IdentitiesTab({ snap, t }: { snap: AdminSnapshot; t: AdminTranslator }) {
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
                <code className="rsr-mono">{rt.rootPub.slice(0, 24)}…</code>
                <span className={rt.online ? "rsr-badge rsr-badge-ok" : "rsr-badge"}>
                  {rt.online ? t("identities.online") : t("identities.offline")}
                </span>
                <span className={rt.status === "active" ? "rsr-badge rsr-badge-ok" : "rsr-badge rsr-badge-err"}>
                  {rt.status === "active" ? t("identities.active") : t("identities.revoked")}
                </span>
                {rt.botDeclared && <span className="rsr-badge rsr-badge-warn">{t("identities.botBadge")}</span>}
              </div>
              {rt.status === "active" && (
                <button type="button" className="rsr-btn adm-btn-danger" onClick={() => void adminStore.revokeRoot(rt.rootPub)}>
                  {t("identities.revokeRoot")}
                </button>
              )}
            </div>
            <div style={{ fontSize: 12, color: "var(--rsr-text-muted)" }}>
              {t("identities.leavesCount", { count: String(rt.leaves.length) })}
            </div>
            {rt.leaves.length > 0 && (
              <div className="adm-row" style={{ gap: 6 }}>
                {rt.leaves.map((lf) => (
                  <code key={lf.leafPub} className="rsr-badge rsr-mono">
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
  const [retentionSec, setRetentionSec] = useState(policy.bufferRetentionSec);
  const [mediaRetentionSec, setMediaRetentionSec] = useState(policy.mediaRetentionSec || 86400);
  const [maxLeaves, setMaxLeaves] = useState(policy.maxLeavesPerRoot);
  const [maxChannels, setMaxChannels] = useState(policy.maxChannelsPerRoot);
  const [maxPersonal, setMaxPersonal] = useState(policy.maxPersonalPerLeaf);
  const [maxMediaMB, setMaxMediaMB] = useState(Math.max(1, Math.round((policy.maxMediaBytes || 10 * 1024 * 1024) / (1024 * 1024))));
  const [chRateHr, setChRateHr] = useState(policy.maxChannelCreatePerHour);

  const handleSave = async () => {
    try {
      const updated = await adminStore.updatePolicy({
        allowDME2EE,
        requireBotDeclaration: requireBot,
        allowPublicCreate: allowPublic,
        allowPrivateCreate: allowPrivate,
        bufferRetentionSec: retentionSec,
        mediaRetentionSec,
        maxLeavesPerRoot: maxLeaves,
        maxChannelsPerRoot: maxChannels,
        maxPersonalPerLeaf: maxPersonal,
        maxMediaBytes: Math.max(1, maxMediaMB) * 1024 * 1024,
        maxChannelCreatePerHour: chRateHr,
      });
      adminStore.showToast(t("policy.saved", { v: String(updated.version) }));
    } catch (err) {
      adminStore.showToast(err instanceof Error ? err.message : String(err));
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
        <input className="adm-input" style={{ width: 160 }} type="number" min={60} value={retentionSec} onChange={(e) => setRetentionSec(Number(e.target.value) || 604800)} />
      </div>

      <div className="adm-toggle">
        <strong>{t("policy.mediaRetentionSec")}</strong>
        <input className="adm-input" style={{ width: 160 }} type="number" min={60} value={mediaRetentionSec} onChange={(e) => setMediaRetentionSec(Number(e.target.value) || 86400)} />
      </div>

      <div className="adm-toggle">
        <strong>{t("policy.maxLeaves")}</strong>
        <input className="adm-input" style={{ width: 160 }} type="number" min={0} value={maxLeaves} onChange={(e) => setMaxLeaves(Math.max(0, Number(e.target.value) || 0))} />
      </div>

      <div className="adm-toggle">
        <strong>{t("policy.maxChannels")}</strong>
        <input className="adm-input" style={{ width: 160 }} type="number" min={0} value={maxChannels} onChange={(e) => setMaxChannels(Math.max(0, Number(e.target.value) || 0))} />
      </div>

      <div className="adm-toggle">
        <strong>{t("policy.maxPersonal")}</strong>
        <input className="adm-input" style={{ width: 160 }} type="number" min={0} value={maxPersonal} onChange={(e) => setMaxPersonal(Math.max(0, Number(e.target.value) || 0))} />
      </div>

      <div className="adm-toggle">
        <strong>{t("policy.maxMediaMB")}</strong>
        <input className="adm-input" style={{ width: 160 }} type="number" min={1} max={50} value={maxMediaMB} onChange={(e) => setMaxMediaMB(Math.max(1, Math.min(50, Number(e.target.value) || 10)))} />
      </div>

      <div className="adm-toggle">
        <strong>{t("policy.chRateHr")}</strong>
        <input className="adm-input" style={{ width: 160 }} type="number" min={0} value={chRateHr} onChange={(e) => setChRateHr(Math.max(0, Number(e.target.value) || 0))} />
      </div>

      <div className="adm-row">
        <button type="button" className="rsr-btn rsr-btn-accent" onClick={() => void handleSave()}>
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
                <span className="rsr-badge rsr-mono">{log.action}</span>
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