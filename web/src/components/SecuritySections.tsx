import type { FormEvent } from "react";
import type { SessionInfoDTO, TOTPSetupResponse } from "../api/types";
import { formatDateTime } from "../utils/format";
import { CopyIcon, LockIcon, RefreshIcon, ShieldIcon } from "./Icons";
import { SafeQrImage } from "./SafeQrImage";

interface RecoveryCodesCardProps {
  codes: string[];
  onCopy: (text: string, label: string) => void;
}

export function RecoveryCodesCard({ codes, onCopy }: RecoveryCodesCardProps) {
  return (
    <div className="wg-card">
      <div className="wg-card-header">
        <div>
          <h3 className="wg-card-title">Одноразовые recovery-коды</h3>
          <p className="wg-card-subtitle">
            Показываются один раз. Сохраните в менеджере паролей.
          </p>
        </div>
        <button
          type="button"
          className="wg-btn wg-btn-sm"
          onClick={() => onCopy(codes.join("\n"), "Recovery-коды")}
        >
          <CopyIcon size={14} />
          Копировать все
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
  if (totpEnabled) {
    return (
      <form className="wg-form" onSubmit={onDisableSubmit}>
        <h3 className="wg-card-title">Отключение 2FA</h3>
        <div className="wg-form-row">
          <div className="wg-field">
            <label htmlFor="wg-totp-disable-pwd">Текущий пароль</label>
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
            <label htmlFor="wg-totp-disable-code">Код TOTP или recovery</label>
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
            {busy ? "Отключение…" : "Отключить 2FA"}
          </button>
        </div>
      </form>
    );
  }

  if (!setupData) {
    return (
      <div className="wg-form">
        <p className="wg-muted" style={{ margin: 0 }}>
          Включите TOTP (RFC 6238) для защиты доступа к панели управления.
        </p>
        <div>
          <button
            type="button"
            className="wg-btn wg-btn-primary"
            disabled={busy}
            onClick={onStartSetup}
          >
            <ShieldIcon size={16} />
            {busy ? "Генерация ключа…" : "Настроить TOTP 2FA"}
          </button>
        </div>
      </div>
    );
  }

  return (
    <form className="wg-form" onSubmit={onEnableSubmit}>
      {setupData.qr_svg ? (
        <div className="wg-field">
          <label>QR-код для приложения-аутентификатора</label>
          <SafeQrImage qrSvg={setupData.qr_svg} alt="TOTP QR" />
        </div>
      ) : null}
      <div className="wg-field">
        <label>Секретный ключ (Base32)</label>
        <div className="wg-btn-group">
          <code style={{ flex: 1, padding: "7px 10px" }}>{setupData.secret}</code>
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            onClick={() => onCopy(setupData.secret, "TOTP-секрет")}
          >
            <CopyIcon size={14} />
            Копировать
          </button>
        </div>
      </div>
      <div className="wg-field">
        <label>otpauth URI (для импорта в аутентификатор)</label>
        <div className="wg-btn-group">
          <input className="wg-input wg-mono" readOnly value={setupData.otpauth_uri} />
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            onClick={() => onCopy(setupData.otpauth_uri, "otpauth URI")}
          >
            <CopyIcon size={14} />
          </button>
        </div>
      </div>
      <div className="wg-field">
        <label htmlFor="wg-totp-enable-code">6-значный код для подтверждения</label>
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
          {busy ? "Активация…" : "Активировать 2FA"}
        </button>
        <button type="button" className="wg-btn" onClick={onCancelSetup}>
          Отмена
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
  return (
    <section className="wg-card" aria-label="Смена пароля">
      <div className="wg-card-header" style={{ marginBottom: 10 }}>
        <div>
          <h3 className="wg-card-title">Смена пароля</h3>
          <p className="wg-card-subtitle">
            Обновление пароля администратора с ротацией CSRF-токена
          </p>
        </div>
      </div>
      <form className="wg-form" onSubmit={onSubmit}>
        <div className="wg-field">
          <label htmlFor="wg-pwd-current">Текущий пароль</label>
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
            <label htmlFor="wg-pwd-new">Новый пароль</label>
            <input
              id="wg-pwd-new"
              className="wg-input"
              type="password"
              autoComplete="new-password"
              required
              value={newPassword}
              onChange={(e) => onNewPasswordChange(e.target.value)}
            />
          </div>
          <div className="wg-field">
            <label htmlFor="wg-pwd-confirm">Подтверждение пароля</label>
            <input
              id="wg-pwd-confirm"
              className="wg-input"
              type="password"
              autoComplete="new-password"
              required
              value={confirmPassword}
              onChange={(e) => onConfirmPasswordChange(e.target.value)}
            />
          </div>
        </div>
        {totpEnabled ? (
          <div className="wg-field">
            <label htmlFor="wg-pwd-totp">Код 2FA (TOTP или recovery)</label>
            <input
              id="wg-pwd-totp"
              className="wg-input wg-mono"
              type="text"
              autoComplete="one-time-code"
              required
              value={totpCode}
              onChange={(e) => onTotpCodeChange(e.target.value)}
              placeholder="123456 или XXXX-XXXX-XXXX-XXXX"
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
            {changingPassword ? "Сохранение…" : "Сменить пароль"}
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
  const hasOtherSessions = sessions.some((session) => !session.current);

  return (
    <section className="wg-card" aria-label="Активные сессии">
      <div className="wg-card-header" style={{ marginBottom: 10 }}>
        <div>
          <h3 className="wg-card-title">Активные сессии</h3>
          <p className="wg-card-subtitle">
            Текущие входы администратора и отзыв посторонних сессий
          </p>
        </div>
        <div className="wg-btn-group">
          <button
            type="button"
            className="wg-btn wg-btn-sm"
            disabled={sessionsLoading}
            onClick={onRefresh}
          >
            <RefreshIcon size={14} />
            Обновить
          </button>
          <button
            type="button"
            className="wg-btn wg-btn-danger wg-btn-sm"
            disabled={busy || revokingOthers || sessionsLoading || !hasOtherSessions}
            onClick={onRevokeOtherSessions}
          >
            {revokingOthers ? "Завершение…" : "Завершить остальные сессии"}
          </button>
        </div>
      </div>

      {sessionsError ? (
        <div className="wg-banner wg-banner-error wg-small" role="alert">
          <span>{sessionsError}</span>
        </div>
      ) : null}

      {sessionsLoading && sessions.length === 0 ? (
        <div className="wg-empty">Загрузка активных сессий…</div>
      ) : sessions.length === 0 ? (
        <div className="wg-empty">Активные сессии не найдены.</div>
      ) : (
        <div className="wg-table-wrap">
          <table className="wg-table">
            <thead>
              <tr>
                <th>Клиент (User-Agent)</th>
                <th>Создана / Активность</th>
                <th>Истекает</th>
                <th>Действия</th>
              </tr>
            </thead>
            <tbody>
              {sessions.map((session) => (
                <tr key={session.id}>
                  <td className="wg-small">
                    <div className="wg-kv">
                      <span>{session.user_agent || "Неизвестный клиент"}</span>
                      {session.current ? (
                        <span className="wg-badge wg-badge-ok">Текущая</span>
                      ) : null}
                    </div>
                  </td>
                  <td className="wg-small wg-muted">
                    <div>Создана: {formatDateTime(session.created_at)}</div>
                    <div>Активность: {formatDateTime(session.last_seen_at)}</div>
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
                        {revokingSessionId === session.id ? "Завершение…" : "Завершить"}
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
