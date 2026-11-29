import { useCallback, useEffect, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type { AdminAccountDTO, AdminDTO } from "../api/types";
import { ConfirmModal } from "../components/ConfirmModal";
import { executeConfirmedDelete } from "../components/confirmHelpers";
import { PlusIcon } from "../components/Icons";
import { Modal } from "../components/Modal";
import { useToast } from "../components/toastContext";
import { useI18n } from "../i18n";
import { formatDateTime } from "../utils/format";

function AdminsTable({
  admins,
  currentAdmin,
  loading,
  busyKey,
  onOpenReset,
  onDelete
}: {
  admins: AdminAccountDTO[];
  currentAdmin: AdminDTO;
  loading: boolean;
  busyKey: string | null;
  onOpenReset: (item: AdminAccountDTO) => void;
  onDelete: (item: AdminAccountDTO) => void;
}) {
  const { t } = useI18n();
  if (loading && admins.length === 0) {
    return <div className="wg-empty">{t("common.loading")}</div>;
  }
  if (admins.length === 0) {
    return <div className="wg-empty">{t("settings.admins.noAdmins")}</div>;
  }
  return (
    <div className="wg-table-wrap">
      <table className="wg-table">
        <thead>
          <tr>
            <th>{t("settings.admins.colUsername")}</th>
            <th>{t("settings.admins.colTwoFa")}</th>
            <th>{t("settings.admins.colCreated")}</th>
            <th>{t("settings.admins.colActions")}</th>
          </tr>
        </thead>
        <tbody>
          {admins.map((item) => {
            const isSelf = item.id === currentAdmin.id;
            const isLast = admins.length <= 1;
            const deleteBlockedReason = isSelf
              ? t("settings.admins.deleteDisabledSelf")
              : isLast
                ? t("settings.admins.deleteDisabledLast")
                : undefined;

            const initial = (item.username.trim()[0] ?? "A").toUpperCase();
            return (
              <tr key={item.id}>
                <td>
                  <div className="wg-kv">
                    <span className="wg-ops-admin-avatar" aria-hidden="true">
                      {initial}
                    </span>
                    <strong className="wg-mono">{item.username}</strong>
                    {isSelf ? (
                      <span className="wg-ops-pill wg-ops-pill-accent">
                        {t("settings.admins.youBadge")}
                      </span>
                    ) : null}
                  </div>
                </td>
                <td>
                  <span
                    className={`wg-ops-pill ${
                      item.totp_enabled ? "wg-ops-pill-healthy" : "wg-ops-pill-warn"
                    }`}
                  >
                    <span className="wg-ops-pill-dot" aria-hidden="true" />
                    {item.totp_enabled ? t("nav.twoFaOn") : t("nav.twoFaOff")}
                  </span>
                </td>
                <td className="wg-small wg-muted wg-mono wg-tabular">
                  {formatDateTime(item.created_at)}
                </td>
                <td>
                  <div className="wg-btn-group">
                    <button
                      type="button"
                      className="wg-btn wg-btn-sm"
                      onClick={() => onOpenReset(item)}
                    >
                      {t("settings.admins.resetPasswordBtn")}
                    </button>
                    <button
                      type="button"
                      className="wg-btn wg-btn-danger wg-btn-sm"
                      disabled={isSelf || isLast || busyKey === `del-${item.id}`}
                      title={deleteBlockedReason}
                      onClick={() => onDelete(item)}
                    >
                      {t("settings.admins.deleteBtn")}
                    </button>
                  </div>
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

export function CreateAdminModal({
  open,
  username,
  password,
  busy,
  modalError,
  onUsername,
  onPassword,
  onClose,
  onSubmit
}: {
  open: boolean;
  username: string;
  password: string;
  busy: boolean;
  modalError: string | null;
  onUsername: (val: string) => void;
  onPassword: (val: string) => void;
  onClose: () => void;
  onSubmit: (event: FormEvent) => void;
}) {
  const { t } = useI18n();
  return (
    <Modal open={open} title={t("settings.admins.modalCreateTitle")} onClose={onClose}>
      <form className="wg-form" onSubmit={onSubmit}>
        {modalError ? (
          <div className="wg-banner wg-banner-error" role="alert">
            <span>{modalError}</span>
          </div>
        ) : null}
        <div className="wg-field">
          <label htmlFor="wg-adm-new-user">{t("settings.admins.fieldUsername")}</label>
          <input
            id="wg-adm-new-user"
            className="wg-input"
            required
            minLength={2}
            maxLength={64}
            value={username}
            onChange={(e) => onUsername(e.target.value)}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-adm-new-pwd">{t("settings.admins.fieldPassword")}</label>
          <input
            id="wg-adm-new-pwd"
            className="wg-input"
            type="password"
            autoComplete="new-password"
            required
            minLength={12}
            maxLength={1024}
            value={password}
            onChange={(e) => onPassword(e.target.value)}
          />
        </div>
        <div className="wg-modal-footer">
          <button type="button" className="wg-btn" onClick={onClose}>
            {t("common.cancel")}
          </button>
          <button type="submit" className="wg-btn wg-btn-primary" disabled={busy}>
            {busy ? t("common.saving") : t("common.create")}
          </button>
        </div>
      </form>
    </Modal>
  );
}

export function ResetAdminPasswordModal({
  target,
  newPwd,
  currentPwd,
  totpCode,
  currentAdminTotp,
  busy,
  modalError,
  onNewPwd,
  onCurrentPwd,
  onTotpCode,
  onClose,
  onSubmit
}: {
  target: AdminAccountDTO | null;
  newPwd: string;
  currentPwd: string;
  totpCode: string;
  currentAdminTotp: boolean;
  busy: boolean;
  modalError: string | null;
  onNewPwd: (val: string) => void;
  onCurrentPwd: (val: string) => void;
  onTotpCode: (val: string) => void;
  onClose: () => void;
  onSubmit: (event: FormEvent) => void;
}) {
  const { t } = useI18n();
  return (
    <Modal
      open={target !== null}
      title={target ? t("settings.admins.modalResetTitle", { username: target.username }) : ""}
      onClose={onClose}
    >
      <form className="wg-form" onSubmit={onSubmit}>
        {modalError ? (
          <div className="wg-banner wg-banner-error" role="alert">
            <span>{modalError}</span>
          </div>
        ) : null}
        <div className="wg-field">
          <label htmlFor="wg-adm-reset-new">{t("settings.admins.fieldNewPassword")}</label>
          <input
            id="wg-adm-reset-new"
            className="wg-input"
            type="password"
            autoComplete="new-password"
            required
            minLength={12}
            maxLength={1024}
            value={newPwd}
            onChange={(e) => onNewPwd(e.target.value)}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-adm-reset-cur">{t("settings.admins.fieldCurrentPassword")}</label>
          <input
            id="wg-adm-reset-cur"
            className="wg-input"
            type="password"
            autoComplete="current-password"
            required
            value={currentPwd}
            onChange={(e) => onCurrentPwd(e.target.value)}
          />
        </div>
        {currentAdminTotp ? (
          <div className="wg-field">
            <label htmlFor="wg-adm-reset-totp">{t("settings.admins.fieldTotpCode")}</label>
            <input
              id="wg-adm-reset-totp"
              className="wg-input wg-mono"
              autoComplete="one-time-code"
              required
              value={totpCode}
              onChange={(e) => onTotpCode(e.target.value)}
              placeholder={t("auth.totpPlaceholder")}
            />
          </div>
        ) : null}
        <div className="wg-modal-footer">
          <button type="button" className="wg-btn" onClick={onClose}>
            {t("common.cancel")}
          </button>
          <button type="submit" className="wg-btn wg-btn-primary" disabled={busy}>
            {busy ? t("common.saving") : t("common.save")}
          </button>
        </div>
      </form>
    </Modal>
  );
}

function useAdminsState(api: WaygateApiClient, initialAdmins: AdminAccountDTO[] | undefined) {
  const { t } = useI18n();
  const toast = useToast();
  const [admins, setAdmins] = useState<AdminAccountDTO[]>(initialAdmins ?? []);
  const [loading, setLoading] = useState(!initialAdmins);

  const loadAdmins = useCallback(async () => {
    setLoading(true);
    try {
      setAdmins((await api.listAdmins()).items);
      toast.dismiss("settings-admins-load");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("settings.admins.loadError"), {
        id: "settings-admins-load"
      });
    } finally {
      setLoading(false);
    }
  }, [api, t, toast]);

  useEffect(() => {
    if (initialAdmins) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const res = await api.listAdmins();
        if (!cancelled) {
          setAdmins(res.items);
          toast.dismiss("settings-admins-load");
        }
      } catch (err) {
        if (!cancelled) {
          toast.error(err instanceof Error ? err.message : t("settings.admins.loadError"), {
            id: "settings-admins-load"
          });
        }
      } finally {
        if (!cancelled) {
          setLoading(false);
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [api, initialAdmins, t, toast]);

  return { admins, loading, loadAdmins };
}

function useAdminModalsState() {
  const [createOpen, setCreateOpen] = useState(false);
  const [newUsername, setNewUsername] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [resetTarget, setResetTarget] = useState<AdminAccountDTO | null>(null);
  const [resetNewPwd, setResetNewPwd] = useState("");
  const [resetCurrentPwd, setResetCurrentPwd] = useState("");
  const [resetTotpCode, setResetTotpCode] = useState("");

  function openResetModal(item: AdminAccountDTO) {
    setResetTarget(item);
    setResetNewPwd("");
    setResetCurrentPwd("");
    setResetTotpCode("");
  }

  return {
    createOpen,
    setCreateOpen,
    newUsername,
    setNewUsername,
    newPassword,
    setNewPassword,
    resetTarget,
    setResetTarget,
    resetNewPwd,
    setResetNewPwd,
    resetCurrentPwd,
    setResetCurrentPwd,
    resetTotpCode,
    setResetTotpCode,
    openResetModal
  };
}

function useAdminActions(
  api: WaygateApiClient,
  currentAdmin: AdminDTO,
  loadAdmins: () => Promise<void>
) {
  const { t } = useI18n();
  const toast = useToast();
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [createModalError, setCreateModalError] = useState<string | null>(null);
  const [resetModalError, setResetModalError] = useState<string | null>(null);
  const modals = useAdminModalsState();

  async function handleCreateAdmin(event: FormEvent) {
    event.preventDefault();
    setBusyKey("create");
    setCreateModalError(null);
    try {
      const created = await api.createAdmin({
        username: modals.newUsername.trim(),
        password: modals.newPassword
      });
      modals.setCreateOpen(false);
      modals.setNewUsername("");
      modals.setNewPassword("");
      toast.success(t("settings.admins.createdNotice", { name: created.username }));
      await loadAdmins();
    } catch (err) {
      setCreateModalError(err instanceof Error ? err.message : t("settings.admins.saveError"));
    } finally {
      setBusyKey(null);
    }
  }

  async function handleResetPassword(event: FormEvent) {
    event.preventDefault();
    if (!modals.resetTarget) {
      return;
    }
    setBusyKey("reset");
    setResetModalError(null);
    try {
      await api.resetAdminPassword(modals.resetTarget.id, {
        new_password: modals.resetNewPwd,
        current_password: modals.resetCurrentPwd,
        totp_code: currentAdmin.totp_enabled ? modals.resetTotpCode.trim() : undefined
      });
      toast.success(t("settings.admins.resetNotice", { name: modals.resetTarget.username }));
      modals.setResetTarget(null);
    } catch (err) {
      setResetModalError(err instanceof Error ? err.message : t("settings.admins.resetError"));
    } finally {
      setBusyKey(null);
    }
  }

  async function handleDeleteAdmin(item: AdminAccountDTO) {
    setBusyKey(`del-${item.id}`);
    try {
      await api.deleteAdmin(item.id);
      toast.success(t("settings.admins.deletedNotice", { name: item.username }));
      await loadAdmins();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("settings.admins.deleteError"));
    } finally {
      setBusyKey(null);
    }
  }

  return {
    busyKey,
    createModalError,
    setCreateModalError,
    resetModalError,
    setResetModalError,
    modals,
    handleCreateAdmin,
    handleResetPassword,
    handleDeleteAdmin
  };
}

export function SettingsAdminsTab({
  api,
  currentAdmin,
  initialAdmins
}: {
  api: WaygateApiClient;
  currentAdmin: AdminDTO;
  initialAdmins?: AdminAccountDTO[];
}) {
  const { t } = useI18n();
  const [pendingDeleteAdmin, setPendingDeleteAdmin] = useState<AdminAccountDTO | null>(null);
  const { admins, loading, loadAdmins } = useAdminsState(api, initialAdmins);
  const {
    busyKey,
    createModalError,
    setCreateModalError,
    resetModalError,
    setResetModalError,
    modals,
    handleCreateAdmin,
    handleResetPassword,
    handleDeleteAdmin
  } = useAdminActions(api, currentAdmin, loadAdmins);

  return (
    <div className="wg-ops-stack">
      <section className="wg-card wg-ops-card" aria-label={t("settings.admins.title")}>
        <div className="wg-ops-card-header">
          <div className="wg-ops-card-head-main">
            <div className="wg-ops-card-title-row">
              <h3 className="wg-card-title">{t("settings.admins.title")}</h3>
              <span className="wg-ops-count-pill">{admins.length}</span>
            </div>
            <p className="wg-card-subtitle">{t("settings.admins.subtitle")}</p>
          </div>
          <button
            type="button"
            className="wg-btn wg-btn-primary wg-btn-sm"
            onClick={() => {
              setCreateModalError(null);
              modals.setCreateOpen(true);
            }}
          >
            <PlusIcon size={14} />
            {t("settings.admins.addAdmin")}
          </button>
        </div>
        <AdminsTable
          admins={admins}
          currentAdmin={currentAdmin}
          loading={loading}
          busyKey={busyKey}
          onOpenReset={(item) => {
            setResetModalError(null);
            modals.openResetModal(item);
          }}
          onDelete={setPendingDeleteAdmin}
        />
      </section>
      <CreateAdminModal
        open={modals.createOpen}
        username={modals.newUsername}
        password={modals.newPassword}
        busy={busyKey === "create"}
        modalError={createModalError}
        onUsername={modals.setNewUsername}
        onPassword={modals.setNewPassword}
        onClose={() => {
          setCreateModalError(null);
          modals.setCreateOpen(false);
        }}
        onSubmit={(e) => void handleCreateAdmin(e)}
      />
      <ResetAdminPasswordModal
        target={modals.resetTarget}
        newPwd={modals.resetNewPwd}
        currentPwd={modals.resetCurrentPwd}
        totpCode={modals.resetTotpCode}
        currentAdminTotp={currentAdmin.totp_enabled}
        busy={busyKey === "reset"}
        modalError={resetModalError}
        onNewPwd={modals.setResetNewPwd}
        onCurrentPwd={modals.setResetCurrentPwd}
        onTotpCode={modals.setResetTotpCode}
        onClose={() => {
          setResetModalError(null);
          modals.setResetTarget(null);
        }}
        onSubmit={(e) => void handleResetPassword(e)}
      />
      <ConfirmModal
        open={pendingDeleteAdmin !== null}
        title={t("settings.admins.deleteConfirmTitle")}
        message={
          pendingDeleteAdmin
            ? t("settings.admins.deleteConfirmMessage", { name: pendingDeleteAdmin.username })
            : ""
        }
        busy={pendingDeleteAdmin !== null && busyKey === `del-${pendingDeleteAdmin.id}`}
        onClose={() => setPendingDeleteAdmin(null)}
        onConfirm={() =>
          void executeConfirmedDelete(
            pendingDeleteAdmin,
            () => setPendingDeleteAdmin(null),
            handleDeleteAdmin
          )
        }
      />
    </div>
  );
}
