import { useState } from "react";
import { IconClose } from "../components/Icons";
import type { Translator } from "../i18n";
import { chatStore, type ChatSnapshot, type LocalUserView } from "../store/chatStore";

interface StationAuthModalProps {
  snap: ChatSnapshot;
  t: Translator;
}

export function StationAuthModal({ snap, t }: StationAuthModalProps) {
  const [setupUser, setSetupUser] = useState("admin");
  const [setupPass, setSetupPass] = useState("");
  const [oldPass, setOldPass] = useState("");
  const [newPass, setNewPass] = useState("");
  const [newUsername, setNewUsername] = useState("");
  const [newUserPass, setNewUserPass] = useState("");
  const [newUserRole, setNewUserRole] = useState<"user" | "admin">("user");
  const [newUserRoots, setNewUserRoots] = useState<string[]>([]);
  const [confirmDelete, setConfirmDelete] = useState<string | null>(null);
  const [editingUser, setEditingUser] = useState<string | null>(null);
  const [editRole, setEditRole] = useState<"user" | "admin">("user");
  const [editRoots, setEditRoots] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);

  const isAdmin = !snap.authEnabled || snap.currentUser?.role === "admin";

  const toggleRoot = (list: string[], pub: string) =>
    list.includes(pub) ? list.filter((x) => x !== pub) : [...list, pub];

  const handleSetup = async () => {
    if (!setupUser.trim() || !setupPass) return;
    setBusy(true);
    try {
      await chatStore.setupStationAuth(setupUser.trim(), setupPass);
      setSetupPass("");
      chatStore.showToast(t("station.setupDone"));
    } catch (err) {
      chatStore.showError(err);
    } finally {
      setBusy(false);
    }
  };

  const handleChangePassword = async () => {
    if (!oldPass || !newPass) return;
    setBusy(true);
    try {
      await chatStore.changeLocalPassword(oldPass, newPass);
      setOldPass("");
      setNewPass("");
      chatStore.showToast(t("station.passwordChanged"));
    } catch (err) {
      chatStore.showError(err);
    } finally {
      setBusy(false);
    }
  };

  const handleCreateUser = async () => {
    if (!newUsername.trim() || !newUserPass) return;
    setBusy(true);
    try {
      await chatStore.createLocalUser(
        newUsername.trim(),
        newUserPass,
        newUserRole,
        newUserRole === "admin" ? [] : newUserRoots,
      );
      setNewUsername("");
      setNewUserPass("");
      setNewUserRoots([]);
      chatStore.showToast(t("station.userCreated"));
    } catch (err) {
      chatStore.showError(err);
    } finally {
      setBusy(false);
    }
  };

  const startEditUser = (u: LocalUserView) => {
    setEditingUser(u.username);
    setEditRole(u.role === "admin" ? "admin" : "user");
    setEditRoots(u.allowedRoots ?? []);
  };

  const handleSaveUser = async (username: string) => {
    setBusy(true);
    try {
      await chatStore.updateLocalUser(username, editRole, editRole === "admin" ? [] : editRoots);
      setEditingUser(null);
      chatStore.showToast(t("station.userUpdated"));
    } catch (err) {
      chatStore.showError(err);
    } finally {
      setBusy(false);
    }
  };

  const handleDeleteUser = async (username: string) => {
    setBusy(true);
    try {
      await chatStore.deleteLocalUser(username);
      setConfirmDelete(null);
      chatStore.showToast(t("station.userDeleted"));
    } catch (err) {
      chatStore.showError(err);
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <div className="app-modal-head">
        <h2 className="app-modal-title">{t("station.title")}</h2>
        <button type="button" className="rsr-btn app-icon-round" onClick={() => chatStore.setModal(null)} aria-label={t("common.close")}>
          <IconClose size={16} />
        </button>
      </div>

      <section className="app-inspector-section">
        <div className="app-between">
          <span className="app-inspector-label">{t("station.modeLabel")}</span>
          <span className="rsr-badge">
            {snap.coreEmbedded ? t("station.modeEmbedded") : t("station.modeStandalone")}
          </span>
        </div>
        <div className="app-between">
          <span className="app-inspector-label">{t("station.accessProtection")}</span>
          <span className={`rsr-badge ${snap.authEnabled ? "rsr-badge-ok" : "rsr-badge-warn"}`}>
            {snap.authEnabled ? t("station.accessProtected") : t("station.accessUnprotected")}
          </span>
        </div>
        {snap.authEnabled && snap.currentUser && (
          <div className="app-between">
            <span className="app-inspector-label">{t("station.currentUser")}</span>
            <span className="app-row" style={{ gap: 6 }}>
              <strong style={{ fontSize: 13 }}>{snap.currentUser.username}</strong>
              <span className="rsr-badge">
                {snap.currentUser.role === "admin" ? t("station.roleAdmin") : t("station.roleUser")}
              </span>
            </span>
          </div>
        )}
      </section>

      {!snap.authEnabled ? (
        <section className="app-inspector-section">
          <strong style={{ fontSize: 13.5 }}>{t("station.setupTitle")}</strong>
          <p style={{ margin: 0, fontSize: 12.5, color: "var(--rsr-text-secondary)" }}>
            {t("station.setupDesc")}
          </p>
          <input
            className="app-input"
            value={setupUser}
            onChange={(e) => setSetupUser(e.target.value)}
            placeholder={t("auth.username")}
          />
          <input
            className="app-input"
            type="password"
            value={setupPass}
            onChange={(e) => setSetupPass(e.target.value)}
            placeholder={t("auth.password")}
          />
          <button
            type="button"
            className="rsr-btn rsr-btn-accent app-btn-sm"
            disabled={!setupUser.trim() || !setupPass || busy}
            onClick={() => void handleSetup()}
          >
            {t("station.setupBtn")}
          </button>
        </section>
      ) : (
        <>
          <section className="app-inspector-section">
            <div className="app-inspector-label">{t("station.changePassword")}</div>
            <div className="app-row app-backup-lan-row">
              <input
                className="app-input"
                type="password"
                style={{ flex: 1 }}
                value={oldPass}
                onChange={(e) => setOldPass(e.target.value)}
                placeholder={t("station.oldPassword")}
              />
              <input
                className="app-input"
                type="password"
                style={{ flex: 1 }}
                value={newPass}
                onChange={(e) => setNewPass(e.target.value)}
                placeholder={t("station.newPassword")}
              />
            </div>
            <button
              type="button"
              className="rsr-btn app-btn-sm"
              disabled={!oldPass || !newPass || busy}
              onClick={() => void handleChangePassword()}
            >
              {t("common.save")}
            </button>
          </section>

          {isAdmin && (
            <>
              <section className="app-inspector-section">
                <div className="app-inspector-label">{t("station.users")}</div>
                {snap.localUsers.map((u) => {
                  const isEditing = editingUser === u.username;
                  return (
                    <div key={u.username} className="app-member-row" style={{ flexDirection: "column", alignItems: "stretch" }}>
                      <div className="app-between">
                        <div className="app-row" style={{ gap: 6 }}>
                          <strong style={{ fontSize: 13 }}>{u.username}</strong>
                          <span className="rsr-badge">
                            {u.role === "admin" ? t("station.roleAdmin") : t("station.roleUser")}
                          </span>
                        </div>
                        <div className="app-row" style={{ gap: 4 }}>
                          <button
                            type="button"
                            className="rsr-btn app-btn-sm"
                            onClick={() => (isEditing ? setEditingUser(null) : startEditUser(u))}
                          >
                            {isEditing ? t("common.cancel") : t("common.edit")}
                          </button>
                          {u.username !== snap.currentUser?.username && (
                            <button
                              type="button"
                              className="rsr-btn app-btn-sm app-btn-danger"
                              onClick={() => setConfirmDelete(u.username)}
                            >
                              {t("common.delete")}
                            </button>
                          )}
                        </div>
                      </div>
                      <div style={{ fontSize: 11.5, color: "var(--rsr-text-muted)" }}>
                        {u.role === "admin"
                          ? t("station.allRootsAdmin")
                          : u.allowedRoots.length === 0
                            ? t("station.noRootsSelected")
                            : u.allowedRoots
                                .map((rp) => snap.roots.find((r) => r.rootPub === rp)?.label || rp.slice(0, 10))
                                .join(" · ")}
                      </div>

                      {isEditing && (
                        <div className="app-disclosure-panel">
                          <div className="app-segmented app-segmented-compact">
                            {(["user", "admin"] as const).map((r) => (
                              <button
                                key={r}
                                type="button"
                                className={`app-seg-btn ${editRole === r ? "app-seg-btn-active" : ""}`}
                                onClick={() => setEditRole(r)}
                              >
                                {r === "admin" ? t("station.roleAdmin") : t("station.roleUser")}
                              </button>
                            ))}
                          </div>
                          {editRole === "user" && (
                            <div className="app-root-checks">
                              <span className="app-inspector-label">{t("station.allowedRoots")}</span>
                              {snap.roots.map((r) => (
                                <label key={r.rootPub} className="app-check-row">
                                  <input
                                    type="checkbox"
                                    checked={editRoots.includes(r.rootPub)}
                                    onChange={() => setEditRoots((prev) => toggleRoot(prev, r.rootPub))}
                                  />
                                  <span>{r.label}</span>
                                  <code className="rsr-mono" style={{ fontSize: 11, color: "var(--rsr-text-muted)" }}>
                                    {r.rootPub.slice(0, 10)}
                                  </code>
                                </label>
                              ))}
                            </div>
                          )}
                          <button
                            type="button"
                            className="rsr-btn rsr-btn-accent app-btn-sm"
                            disabled={busy}
                            onClick={() => void handleSaveUser(u.username)}
                          >
                            {t("common.save")}
                          </button>
                        </div>
                      )}

                      {confirmDelete === u.username && (
                        <div className="app-confirm-box">
                          <span>{t("station.deleteUserConfirm", { name: u.username })}</span>
                          <div className="app-row" style={{ justifyContent: "flex-end", gap: 6 }}>
                            <button type="button" className="rsr-btn app-btn-sm" onClick={() => setConfirmDelete(null)}>
                              {t("common.cancel")}
                            </button>
                            <button
                              type="button"
                              className="rsr-btn app-btn-sm app-btn-danger"
                              disabled={busy}
                              onClick={() => void handleDeleteUser(u.username)}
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

              <section className="app-inspector-section">
                <div className="app-inspector-label">{t("station.createUser")}</div>
                <div className="app-row app-backup-lan-row">
                  <input
                    className="app-input"
                    style={{ flex: 1 }}
                    value={newUsername}
                    onChange={(e) => setNewUsername(e.target.value)}
                    placeholder={t("auth.username")}
                  />
                  <input
                    className="app-input"
                    type="password"
                    style={{ flex: 1 }}
                    value={newUserPass}
                    onChange={(e) => setNewUserPass(e.target.value)}
                    placeholder={t("auth.password")}
                  />
                </div>
                <div className="app-segmented app-segmented-compact">
                  {(["user", "admin"] as const).map((r) => (
                    <button
                      key={r}
                      type="button"
                      className={`app-seg-btn ${newUserRole === r ? "app-seg-btn-active" : ""}`}
                      onClick={() => setNewUserRole(r)}
                    >
                      {r === "admin" ? t("station.roleAdmin") : t("station.roleUser")}
                    </button>
                  ))}
                </div>
                {newUserRole === "user" && snap.roots.length > 0 && (
                  <div className="app-root-checks">
                    <span className="app-inspector-label">{t("station.allowedRoots")}</span>
                    {snap.roots.map((r) => (
                      <label key={r.rootPub} className="app-check-row">
                        <input
                          type="checkbox"
                          checked={newUserRoots.includes(r.rootPub)}
                          onChange={() => setNewUserRoots((prev) => toggleRoot(prev, r.rootPub))}
                        />
                        <span>{r.label}</span>
                        <code className="rsr-mono" style={{ fontSize: 11, color: "var(--rsr-text-muted)" }}>
                          {r.rootPub.slice(0, 10)}
                        </code>
                      </label>
                    ))}
                  </div>
                )}
                <button
                  type="button"
                  className="rsr-btn rsr-btn-accent app-btn-sm"
                  disabled={!newUsername.trim() || !newUserPass || busy}
                  onClick={() => void handleCreateUser()}
                >
                  {t("common.create")}
                </button>
              </section>
            </>
          )}
        </>
      )}
    </>
  );
}
