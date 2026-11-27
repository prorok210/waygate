import type { FormEvent } from "react";
import type { SessionInfoDTO, TOTPSetupResponse } from "../api/types";
import { useI18n } from "../i18n";
import { formatDateTime } from "../utils/format";
import { CopyIcon, LockIcon, RefreshIcon, ShieldIcon } from "./Icons";
import { SafeQrImage } from "./SafeQrImage";

interface RecoveryCodesCardProps {
  codes: string[];
  onCopy: (text: string, label: string) => void;
}

export function RecoveryCodesCard({ codes, onCopy }: RecoveryCodesCardProps) {
  const { t } = useI18n();
  return (
    <div className="wg-card">
      <div className="wg-card-header">
        <div>
          <h3 className="wg-card-title">{t("settings.security.recoveryTitle")}</h3>
          <p className="wg-card-subtitle">{t("settings.security.recoverySubtitle")}</p>
        </div>
        <button
          type="button"
          className="wg-btn wg-btn-sm"
          onClick={() => onCopy(codes.join("\n"), t("settings.security.recoveryCopiedLabel"))}
        >
          <CopyIcon size={14} />
          {t("settings.security.recoveryCopyAll")}
        </button>
      </div>
      <div className="wg-recovery-grid">
        {codes.map((code) => (
          <div key={code} className="wg-recovery-code">
            {code}
          </div>
        ))}
      </div>
    </div>
  );
}

interface TotpSectionProps {
  totpEnabled: boolean;
  setupData: TOTPSetupResponse | null;
  enableCode: string;
  disablePassword: string;
  disableCode: string;
  busy: boolean;
  onEnableCodeChange: (value: string) => void;
  onDisablePasswordChange: (value: string) => void;
  onDisableCodeChange: (value: string) => void;
  onStartSetup: () => void;
  onCancelSetup: () => void;
  onEnableSubmit: (event: FormEvent) => void;
  onDisableSubmit: (event: FormEvent) => void;
  onCopy: (text: string, label: string) => void;
}

function TotpDisableForm({
  disablePassword,
  disableCode,
  busy,
  onDisablePasswordChange,
  onDisableCodeChange,
  onDisableSubmit
}: {
  disablePassword: string;
  disableCode: string;
  busy: boolean;
  onDisablePasswordChange: (value: string) => void;
  onDisableCodeChange: (value: string) => void;
  onDisableSubmit: (event: FormEvent) => void;
}) {
  const { t } = useI18n();
  return (
    <form className="wg-card wg-form" onSubmit={onDisableSubmit}>
      <h3 className="wg-card-title">{t("settings.security.totpDisableTitle")}</h3>
      <div className="wg-form-row">
        <div className="wg-field">
          <label htmlFor="wg-totp-disable-pwd">
            {t("settings.security.totpCurrentPassword")}
          </label>
          <input
            id="wg-totp-disable-pwd"
            className="wg-input"
            type="password"
            required
            value={disablePassword}
            onChange={(e) => onDisablePasswordChange(e.target.value)}
          />
        </div>
        <div className="wg-field">
          <label htmlFor="wg-totp-disable-code">
            {t("settings.security.totpDisableCode")}
          </label>
          <input
            id="wg-totp-disable-code"
            className="wg-input wg-mono"
            required
            value={disableCode}
            onChange={(e) => onDisableCodeChange(e.target.value)}
            placeholder="123456"
          />
        </div>
      </div>
      <div>
        <button type="submit" className="wg-btn wg-btn-danger" disabled={busy}>
          {busy ? t("settings.security.totpDisabling") : t("settings.security.totpDisableBtn")}
        </button>
      </div>
    </form>
  );
}

export function TotpSection({
  totpEnabled,
  setupData,
  enableCode,
  disablePassword,
  disableCode,
  busy,
  onEnableCodeChange,
  onDisablePasswordChange,
  onDisableCodeChange,
  onStartSetup,
  onCancelSetup,
  onEnableSubmit,
  onDisableSubmit,
  onCopy
}: TotpSectionProps) {
  const { t } = useI18n();

  if (totpEnabled) {
    return (
      <TotpDisableForm
        disablePassword={disablePassword}
        disableCode={disableCode}
        busy={busy}
        onDisablePasswordChange={onDisablePasswordChange}
        onDisableCodeChange={onDisableCodeChange}
        onDisableSubmit={onDisableSubmit}
      />
    );
  }

  if (!setupData) {
    return (
      <div className="wg-card wg-form">
        <p className="wg-muted" style={{ margin: 0 }}>
          {t("settings.security.totpEnableDesc")}
        </p>
        <div>
          <button
            type="button"
            className="wg-btn wg-btn-primary"
            disabled={busy}
            onClick={onStartSetup}
          >
            <ShieldIcon size={16} />
            {busy ? t("settings.security.totpSettingUp") : t("settings.security.totpSetupBtn")}
          </button>
        </div>
      </div>
    );
  }

  return (
    <form className="wg-card wg-form" onSubmit={onEnableSubmit}>
      {setupData.qr_svg ? (
        <div className="wg-field">
          <label>{t("settings.security.totpQrLabel")}</label>
          <SafeQrImage qrSvg={setupData.qr_svg} alt={t("settings.security.totpQrAlt")} />
        </div>
      ) : null}
      <div className="wg-field">
        <label>{t("settings.security.totpSecretLabel")}</label>
        <div className="wg-btn-group">
          <code style={{ flex: 1, padding: "7px 10px" }}>{setupData.secret}</code>
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            onClick={() =>
              onCopy(setupData.secret, t("settings.security.totpSecretCopiedLabel"))
            }
          >
            <CopyIcon size={14} />
            {t("common.copy")}
          </button>
        </div>
      </div>
      <div className="wg-field">
        <label>{t("settings.security.totpUriLabel")}</label>
        <div className="wg-btn-group">
          <input className="wg-input wg-mono" readOnly value={setupData.otpauth_uri} />
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            aria-label={t("common.copy")}
            onClick={() =>
              onCopy(setupData.otpauth_uri, t("settings.security.totpUriCopiedLabel"))
            }
          >
            <CopyIcon size={14} />
          </button>
        </div>
      </div>
      <div className="wg-field">
        <label htmlFor="wg-totp-enable-code">
          {t("settings.security.totpConfirmCodeLabel")}
        </label>
        <input
          id="wg-totp-enable-code"
          className="wg-input wg-mono"
          required
          value={enableCode}
          onChange={(e) => onEnableCodeChange(e.target.value)}
          placeholder="123456"
        />
      </div>
      <div className="wg-btn-group">
        <button type="submit" className="wg-btn wg-btn-primary" disabled={busy}>
          {busy
            ? t("settings.security.totpActivating")
            : t("settings.security.totpActivateBtn")}
        </button>
        <button type="button" className="wg-btn" onClick={onCancelSetup}>
          {t("common.cancel")}
        </button>
      </div>
    </form>
  );
}

interface PasswordChangeCardProps {
  totpEnabled: boolean;
  currentPassword: string;
  newPassword: string;
  confirmPassword: string;
  totpCode: string;
  busy: boolean;
  changingPassword: boolean;
  onCurrentPasswordChange: (value: string) => void;
  onNewPasswordChange: (value: string) => void;
  onConfirmPasswordChange: (value: string) => void;
  onTotpCodeChange: (value: string) => void;
  onSubmit: (event: FormEvent) => void;
}

export function PasswordChangeCard({
  totpEnabled,
  currentPassword,
  newPassword,
  confirmPassword,
  totpCode,
  busy,
  changingPassword,
  onCurrentPasswordChange,
  onNewPasswordChange,
  onConfirmPasswordChange,
  onTotpCodeChange,
  onSubmit
}: PasswordChangeCardProps) {
  const { t } = useI18n();
  return (
    <section className="wg-card" aria-label={t("settings.security.pwdTitle")}>
      <div className="wg-card-header" style={{ marginBottom: 10 }}>
        <div>
          <h3 className="wg-card-title">{t("settings.security.pwdTitle")}</h3>
          <p className="wg-card-subtitle">{t("settings.security.pwdSubtitle")}</p>
        </div>
      </div>
      <form className="wg-form" onSubmit={onSubmit}>
        <div className="wg-field">
          <label htmlFor="wg-pwd-current">{t("settings.security.pwdCurrent")}</label>
          <input
            id="wg-pwd-current"
            className="wg-input"
            type="password"
            autoComplete="current-password"
            required
            value={currentPassword}
            onChange={(e) => onCurrentPasswordChange(e.target.value)}
          />
        </div>
        <div className="wg-form-row">
          <div className="wg-field">
            <label htmlFor="wg-pwd-new">{t("settings.security.pwdNew")}</label>
            <input
              id="wg-pwd-new"
              className="wg-input"
              type="password"
              autoComplete="new-password"
              required
              minLength={12}
              maxLength={1024}
              value={newPassword}
              onChange={(e) => onNewPasswordChange(e.target.value)}
            />
          </div>
          <div className="wg-field">
            <label htmlFor="wg-pwd-confirm">{t("settings.security.pwdConfirm")}</label>
            <input
              id="wg-pwd-confirm"
              className="wg-input"
              type="password"
              autoComplete="new-password"
              required
              minLength={12}
              maxLength={1024}
              value={confirmPassword}
              onChange={(e) => onConfirmPasswordChange(e.target.value)}
            />
          </div>
        </div>
        {totpEnabled ? (
          <div className="wg-field">
            <label htmlFor="wg-pwd-totp">{t("settings.security.pwdTotp")}</label>
            <input
              id="wg-pwd-totp"
              className="wg-input wg-mono"
              type="text"
              autoComplete="one-time-code"
              required
              value={totpCode}
              onChange={(e) => onTotpCodeChange(e.target.value)}
              placeholder={t("auth.totpPlaceholder")}
            />
          </div>
        ) : null}
        <div>
          <button
            type="submit"
            className="wg-btn wg-btn-primary"
            disabled={busy || changingPassword}
          >
            <LockIcon size={15} />
            {changingPassword
              ? t("settings.security.pwdSubmitting")
              : t("settings.security.pwdSubmit")}
          </button>
        </div>
      </form>
    </section>
  );
}

interface ActiveSessionsCardProps {
  sessions: SessionInfoDTO[];
  sessionsLoading: boolean;
  sessionsError: string | null;
  revokingSessionId: number | null;
  revokingOthers: boolean;
  busy: boolean;
  onRefresh: () => void;
  onRevokeOtherSessions: () => void;
  onRevokeSession: (sessionId: number) => void;
}

export function ActiveSessionsCard({
  sessions,
  sessionsLoading,
  sessionsError,
  revokingSessionId,
  revokingOthers,
  busy,
  onRefresh,
  onRevokeOtherSessions,
  onRevokeSession
}: ActiveSessionsCardProps) {
  const { t } = useI18n();
  const hasOtherSessions = sessions.some((session) => !session.current);

  return (
    <section className="wg-card" aria-label={t("settings.security.sessionsTitle")}>
      <div className="wg-card-header" style={{ marginBottom: 10 }}>
        <div>
          <h3 className="wg-card-title">{t("settings.security.sessionsTitle")}</h3>
          <p className="wg-card-subtitle">{t("settings.security.sessionsSubtitle")}</p>
        </div>
        <div className="wg-btn-group">
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            disabled={sessionsLoading}
            onClick={onRefresh}
          >
            <RefreshIcon size={14} />
            {t("common.refresh")}
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-danger wg-btn-sm"
            disabled={busy || revokingOthers || sessionsLoading || !hasOtherSessions}
            onClick={onRevokeOtherSessions}
          >
            {revokingOthers
              ? t("settings.security.sessionsRevokingOthers")
              : t("settings.security.sessionsRevokeOthers")}
          </button>
        </div>
      </div>

      {sessionsError ? (
        <div className="wg-banner wg-banner-error wg-small" role="alert">
          <span>{sessionsError}</span>
        </div>
      ) : null}

      {sessionsLoading && sessions.length === 0 ? (
        <div className="wg-empty">{t("settings.security.sessionsLoading")}</div>
      ) : sessions.length === 0 ? (
        <div className="wg-empty">{t("settings.security.sessionsEmpty")}</div>
      ) : (
        <div className="wg-table-wrap">
          <table className="wg-table">
            <thead>
              <tr>
                <th>{t("settings.security.colClient")}</th>
                <th>{t("settings.security.colActivity")}</th>
                <th>{t("settings.security.colExpires")}</th>
                <th>{t("common.actions")}</th>
              </tr>
            </thead>
            <tbody>
              {sessions.map((session) => (
                <tr key={session.id}>
                  <td className="wg-small">
                    <div className="wg-kv">
                      <span>
                        {session.user_agent || t("settings.security.sessionsUnknownClient")}
                      </span>
                      {session.current ? (
                        <span className="wg-badge wg-badge-ok">
                          {t("settings.security.sessionsCurrentBadge")}
                        </span>
                      ) : null}
                    </div>
                  </td>
                  <td className="wg-small wg-muted">
                    <div>
                      {t("settings.security.sessionsCreated", {
                        time: formatDateTime(session.created_at)
                      })}
                    </div>
                    <div>
                      {t("settings.security.sessionsLastSeen", {
                        time: formatDateTime(session.last_seen_at)
                      })}
                    </div>
                  </td>
                  <td className="wg-small wg-muted">{formatDateTime(session.expires_at)}</td>
                  <td>
                    {session.current ? (
                      <span className="wg-small wg-muted">—</span>
                    ) : (
                      <button
                        type="button"
                        className="wg-btn wg-btn-danger wg-btn-sm"
                        disabled={busy || revokingOthers || revokingSessionId === session.id}
                        onClick={() => onRevokeSession(session.id)}
                      >
                        {revokingSessionId === session.id
                          ? t("settings.security.sessionsRevoking")
                          : t("settings.security.sessionsRevoke")}
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}
