import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type {
  AdminDTO,
  ChangePasswordInput,
  SessionInfoDTO,
  TOTPDisableResponse,
  TOTPEnableResponse,
  TOTPSetupResponse
} from "../api/types";
import {
  copyTextToClipboard,
  formatDateTime,
  type ThemeMode
} from "../utils/format";
import {
  CopyIcon,
  LockIcon,
  MoonIcon,
  RefreshIcon,
  ShieldIcon,
  SunIcon
} from "./Icons";
import { Modal } from "./Modal";
import { SafeQrImage } from "./SafeQrImage";

interface LoginScreenProps {
  api: WaygateApiClient;
  theme: ThemeMode;
  onToggleTheme: () => void;
  onAuthenticated: (admin: AdminDTO) => void;
  initialMessage?: string | null;
  initialChallengeToken?: string | null;
}

export function LoginScreen({
  api,
  theme,
  onToggleTheme,
  onAuthenticated,
  initialMessage,
  initialChallengeToken = null
}: LoginScreenProps) {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [challengeToken, setChallengeToken] = useState<string | null>(
    initialChallengeToken
  );
  const [totpCode, setTotpCode] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(initialMessage ?? null);

  async function handleLoginSubmit(event: FormEvent) {
    event.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      const res = await api.login(username.trim(), password);
      if (res.totp_required && res.challenge_token) {
        setChallengeToken(res.challenge_token);
        setPassword("");
        return;
      }
      if (res.authenticated && res.admin) {
        setPassword("");
        onAuthenticated(res.admin);
        return;
      }
      setError("Не удалось завершить вход. Проверьте ответ сервера.");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Ошибка аутентификации");
    } finally {
      setSubmitting(false);
    }
  }

  async function handleTotpSubmit(event: FormEvent) {
    event.preventDefault();
    if (!challengeToken) {
      return;
    }
    setError(null);
    setSubmitting(true);
    try {
      const res = await api.verifyTotp(challengeToken, totpCode.trim());
      if (res.authenticated && res.admin) {
        setTotpCode("");
        setChallengeToken(null);
        onAuthenticated(res.admin);
        return;
      }
      setError("Неверный код подтверждения 2FA.");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Ошибка проверки TOTP");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <main className="wg-auth-shell">
      <div className="wg-auth-topbar">
        <span className="wg-badge wg-badge-ok">
          <ShieldIcon size={14} />
          Embedded TypeScript SPA
        </span>
        <button
          type="button"
          className="wg-btn wg-btn-sm"
          onClick={onToggleTheme}
          aria-label="Переключить тему"
        >
          {theme === "dark" ? <SunIcon size={15} /> : <MoonIcon size={15} />}
          {theme === "dark" ? "Светлая тема" : "Тёмная тема"}
        </button>
      </div>

      <section className="wg-auth-card" aria-label="Waygate Control Plane">
        <div className="wg-brand" style={{ borderBottom: "none", padding: 0, marginBottom: 10 }}>
          <span className="wg-brand-mark">
            <ShieldIcon size={20} />
          </span>
          <div>
            <h1 style={{ margin: 0 }}>waygate</h1>
            <div className="wg-brand-sub">Control Plane &amp; Xray Fleet Console</div>
          </div>
        </div>

        <p className="wg-auth-subtitle">
          {challengeToken
            ? "Введите 6-значный TOTP-код из приложения-аутентификатора или одноразовый recovery-код."
            : "Вход для оператора. Сессия защищена HttpOnly-cookie и X-Waygate-CSRF."}
        </p>

        {error ? (
          <div className="wg-banner wg-banner-error" role="alert" style={{ marginBottom: 14 }}>
            <span>{error}</span>
          </div>
        ) : null}

        {!challengeToken ? (
          <form className="wg-form" onSubmit={handleLoginSubmit}>
            <div className="wg-field">
              <label htmlFor="wg-login-username">Логин администратора</label>
              <input
                id="wg-login-username"
                className="wg-input"
                type="text"
                autoComplete="username"
                required
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                placeholder="admin"
              />
            </div>
            <div className="wg-field">
              <label htmlFor="wg-login-password">Пароль</label>
              <input
                id="wg-login-password"
                className="wg-input"
                type="password"
                autoComplete="current-password"
                required
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="••••••••••••"
              />
            </div>
            <button
              type="submit"
              className="wg-btn wg-btn-primary"
              disabled={submitting}
            >
              <LockIcon size={16} />
              {submitting ? "Выполняется вход…" : "Войти"}
            </button>
          </form>
        ) : (
          <form className="wg-form" onSubmit={handleTotpSubmit}>
            <div className="wg-field">
              <label htmlFor="wg-login-totp">Код 2FA (TOTP или recovery)</label>
              <input
                id="wg-login-totp"
                className="wg-input wg-mono"
                type="text"
                inputMode="text"
                autoComplete="one-time-code"
                required
                value={totpCode}
                onChange={(e) => setTotpCode(e.target.value)}
                placeholder="123456 или XXXX-XXXX-XXXX-XXXX"
              />
            </div>
            <div className="wg-btn-group">
              <button
                type="submit"
                className="wg-btn wg-btn-primary"
                disabled={submitting}
              >
                {submitting ? "Проверка…" : "Подтвердить 2FA"}
              </button>
              <button
                type="button"
                className="wg-btn"
                onClick={() => {
                  setChallengeToken(null);
                  setTotpCode("");
                  setError(null);
                }}
              >
                Назад
              </button>
            </div>
          </form>
        )}

        <div className="wg-auth-meta">
          <div>
            Статический фронтенд встроен в <code>waygated</code> через{" "}
            <code>go:embed</code> без Node.js в рантайме.
          </div>
          <ul>
            <li>Admin UI &amp; API isolated on loopback / WireGuard overlay</li>
            <li>Read-only Subscription listener separated from Admin routes</li>
            <li>Mutual mTLS between control plane and node agents</li>
          </ul>
        </div>
      </section>
    </main>
  );
}

interface SecurityModalProps {
  open: boolean;
  admin: AdminDTO;
  api: WaygateApiClient;
  onClose: () => void;
  onAdminUpdated: (admin: AdminDTO) => void;
  initialSetupData?: TOTPSetupResponse | null;
  initialSessions?: SessionInfoDTO[];
}

export interface ChangePasswordFormValues {
  currentPassword: string;
  newPassword: string;
  confirmPassword: string;
  totpEnabled: boolean;
  totpCode: string;
}

export function buildChangePasswordPayload(
  values: ChangePasswordFormValues
): { payload: ChangePasswordInput | null; error: string | null } {
  if (!values.currentPassword) {
    return { payload: null, error: "Введите текущий пароль." };
  }
  if (!values.newPassword) {
    return { payload: null, error: "Введите новый пароль." };
  }
  if (values.newPassword !== values.confirmPassword) {
    return { payload: null, error: "Новый пароль и подтверждение не совпадают." };
  }
  const payload: ChangePasswordInput = {
    current_password: values.currentPassword,
    new_password: values.newPassword
  };
  const trimmedCode = values.totpCode.trim();
  if (values.totpEnabled) {
    if (!trimmedCode) {
      return {
        payload: null,
        error: "Введите код 2FA (TOTP или recovery) для смены пароля."
      };
    }
    payload.totp_code = trimmedCode;
  }
  return { payload, error: null };
}

export async function enableTotpAndRefreshSessions(
  api: WaygateApiClient,
  code: string,
  refreshSessions: () => Promise<void> | void
): Promise<TOTPEnableResponse> {
  const res = await api.totpEnable(code.trim());
  void Promise.resolve(refreshSessions()).catch(() => undefined);
  return res;
}

export async function disableTotpAndRefreshSessions(
  api: WaygateApiClient,
  password: string,
  code: string,
  refreshSessions: () => Promise<void> | void
): Promise<TOTPDisableResponse> {
  const res = await api.totpDisable(password, code.trim());
  void Promise.resolve(refreshSessions()).catch(() => undefined);
  return res;
}

export async function submitChangePassword(
  api: WaygateApiClient,
  values: ChangePasswordFormValues
): Promise<{ ok: boolean; error: string | null }> {
  const { payload, error } = buildChangePasswordPayload(values);
  if (error || !payload) {
    return { ok: false, error: error ?? "Проверьте заполнение формы смены пароля." };
  }
  await api.changePassword(payload);
  return { ok: true, error: null };
}

export async function revokeSessionAndRefresh(
  api: WaygateApiClient,
  sessionId: number
): Promise<SessionInfoDTO[]> {
  await api.revokeSession(sessionId);
  const res = await api.listSessions();
  return res.items;
}

export async function revokeOtherSessionsAndRefresh(
  api: WaygateApiClient
): Promise<{ revoked: number; sessions: SessionInfoDTO[] }> {
  const res = await api.revokeOtherSessions();
  const list = await api.listSessions();
  return { revoked: res.revoked, sessions: list.items };
}

export function SecuritySettingsModal({
  open,
  admin,
  api,
  onClose,
  onAdminUpdated,
  initialSetupData = null,
  initialSessions
}: SecurityModalProps) {
  const [setupData, setSetupData] = useState<TOTPSetupResponse | null>(initialSetupData);
  const [enableCode, setEnableCode] = useState("");
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
  const [disablePassword, setDisablePassword] = useState("");
  const [disableCode, setDisableCode] = useState("");

  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [changePasswordTotp, setChangePasswordTotp] = useState("");
  const [changingPassword, setChangingPassword] = useState(false);

  const [sessions, setSessions] = useState<SessionInfoDTO[]>(initialSessions ?? []);
  const [sessionsLoading, setSessionsLoading] = useState(false);
  const [sessionsError, setSessionsError] = useState<string | null>(null);
  const [revokingSessionId, setRevokingSessionId] = useState<number | null>(null);
  const [revokingOthers, setRevokingOthers] = useState(false);

  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const sessionsReqRef = useRef(0);

  const loadSessions = useCallback(async () => {
    const reqId = ++sessionsReqRef.current;
    setSessionsLoading(true);
    setSessionsError(null);
    try {
      const res = await api.listSessions();
      if (sessionsReqRef.current !== reqId) {
        return;
      }
      setSessions(res.items);
    } catch (err) {
      if (sessionsReqRef.current !== reqId) {
        return;
      }
      setSessionsError(
        err instanceof Error ? err.message : "Не удалось загрузить активные сессии"
      );
    } finally {
      if (sessionsReqRef.current === reqId) {
        setSessionsLoading(false);
      }
    }
  }, [api]);

  useEffect(() => {
    if (!open) {
      sessionsReqRef.current += 1;
      setSessionsLoading(false);
      setCurrentPassword("");
      setNewPassword("");
      setConfirmPassword("");
      setChangePasswordTotp("");
      setDisablePassword("");
      setDisableCode("");
      setEnableCode("");
      setSetupData(initialSetupData);
      setRecoveryCodes(null);
      setError(null);
      setNotice(null);
      setSessionsError(null);
      return;
    }
    if (initialSessions !== undefined) {
      sessionsReqRef.current += 1;
      setSessions(initialSessions);
      return;
    }
    void loadSessions();
    return () => {
      sessionsReqRef.current += 1;
    };
  }, [initialSessions, initialSetupData, loadSessions, open]);

  function handleClose() {
    sessionsReqRef.current += 1;
    setSessionsLoading(false);
    setSetupData(null);
    setEnableCode("");
    setRecoveryCodes(null);
    setDisablePassword("");
    setDisableCode("");
    setCurrentPassword("");
    setNewPassword("");
    setConfirmPassword("");
    setChangePasswordTotp("");
    setError(null);
    setNotice(null);
    setSessionsError(null);
    onClose();
  }

  async function handleStartSetup() {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const res = await api.totpSetup();
      setSetupData(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось инициировать TOTP");
    } finally {
      setBusy(false);
    }
  }

  async function handleEnableTotp(event: FormEvent) {
    event.preventDefault();
    if (!setupData) {
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const res = await enableTotpAndRefreshSessions(api, enableCode, () =>
        loadSessions()
      );
      setRecoveryCodes(res.recovery_codes);
      setSetupData(null);
      setEnableCode("");
      onAdminUpdated({ ...admin, totp_enabled: res.totp_enabled });
      setNotice("Двухфакторная аутентификация включена. Сохраните recovery-коды.");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось включить 2FA");
    } finally {
      setBusy(false);
    }
  }

  async function handleDisableTotp(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const res = await disableTotpAndRefreshSessions(
        api,
        disablePassword,
        disableCode,
        () => loadSessions()
      );
      setDisablePassword("");
      setDisableCode("");
      onAdminUpdated({ ...admin, totp_enabled: res.totp_enabled });
      setNotice("Двухфакторная аутентификация отключена.");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось отключить 2FA");
    } finally {
      setBusy(false);
    }
  }

  async function handleChangePassword(event: FormEvent) {
    event.preventDefault();
    setError(null);
    setNotice(null);
    const { payload, error: validationError } = buildChangePasswordPayload({
      currentPassword,
      newPassword,
      confirmPassword,
      totpEnabled: admin.totp_enabled,
      totpCode: changePasswordTotp
    });
    if (validationError || !payload) {
      setError(validationError ?? "Проверьте поля смены пароля.");
      return;
    }

    setChangingPassword(true);
    try {
      await api.changePassword(payload);
      setCurrentPassword("");
      setNewPassword("");
      setConfirmPassword("");
      setChangePasswordTotp("");
      setNotice("Пароль успешно изменён.");
      try {
        const refreshed = await api.listSessions();
        setSessions(refreshed.items);
      } catch {
        // Keep password-change confirmation even if secondary session refresh fails.
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось изменить пароль");
    } finally {
      setChangingPassword(false);
    }
  }

  async function handleRevokeSession(sessionId: number) {
    setRevokingSessionId(sessionId);
    setError(null);
    setNotice(null);
    setSessionsError(null);
    try {
      const updated = await revokeSessionAndRefresh(api, sessionId);
      setSessions(updated);
      setNotice("Сессия завершена.");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось завершить сессию");
    } finally {
      setRevokingSessionId(null);
    }
  }

  async function handleRevokeOtherSessions() {
    setRevokingOthers(true);
    setError(null);
    setNotice(null);
    setSessionsError(null);
    try {
      const result = await revokeOtherSessionsAndRefresh(api);
      setSessions(result.sessions);
      setNotice(`Завершено остальных сессий: ${result.revoked}.`);
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Не удалось завершить остальные сессии"
      );
    } finally {
      setRevokingOthers(false);
    }
  }

  async function handleCopy(text: string, label: string) {
    const ok = await copyTextToClipboard(text);
    setNotice(ok ? `${label} скопировано в буфер обмена.` : "Не удалось скопировать.");
  }

  const hasOtherSessions = sessions.some((session) => !session.current);

  return (
    <Modal open={open} title="Безопасность аккаунта и TOTP 2FA" onClose={handleClose}>
      <div className="wg-form">
        <div className="wg-banner wg-banner-info">
          <span>
            Учётная запись: <strong>{admin.username}</strong>
          </span>
          <span className={`wg-badge ${admin.totp_enabled ? "wg-badge-ok" : "wg-badge-warn"}`}>
            {admin.totp_enabled ? "2FA включена" : "2FA отключена"}
          </span>
        </div>

        {error ? (
          <div className="wg-banner wg-banner-error" role="alert">
            <span>{error}</span>
          </div>
        ) : null}

        {notice ? (
          <div className="wg-banner wg-banner-ok" role="status">
            <span>{notice}</span>
          </div>
        ) : null}

        {recoveryCodes ? (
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
                onClick={() => handleCopy(recoveryCodes.join("\n"), "Recovery-коды")}
              >
                <CopyIcon size={14} />
                Копировать все
              </button>
            </div>
            <div className="wg-recovery-grid">
              {recoveryCodes.map((code) => (
                <div key={code} className="wg-recovery-code">
                  {code}
                </div>
              ))}
            </div>
          </div>
        ) : null}

        {!admin.totp_enabled ? (
          !setupData ? (
            <div className="wg-form">
              <p className="wg-muted" style={{ margin: 0 }}>
                Включите TOTP (RFC 6238) для защиты доступа к панели управления.
              </p>
              <div>
                <button
                  type="button"
                  className="wg-btn wg-btn-primary"
                  disabled={busy}
                  onClick={handleStartSetup}
                >
                  <ShieldIcon size={16} />
                  {busy ? "Генерация ключа…" : "Настроить TOTP 2FA"}
                </button>
              </div>
            </div>
          ) : (
            <form className="wg-form" onSubmit={handleEnableTotp}>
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
                    onClick={() => handleCopy(setupData.secret, "TOTP-секрет")}
                  >
                    <CopyIcon size={14} />
                    Копировать
                  </button>
                </div>
              </div>
              <div className="wg-field">
                <label>otpauth URI (для импорта в аутентификатор)</label>
                <div className="wg-btn-group">
                  <input
                    className="wg-input wg-mono"
                    readOnly
                    value={setupData.otpauth_uri}
                  />
                  <button
                    type="button"
                    className="wg-btn wg-btn-sm"
                    onClick={() => handleCopy(setupData.otpauth_uri, "otpauth URI")}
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
                  onChange={(e) => setEnableCode(e.target.value)}
                  placeholder="123456"
                />
              </div>
              <div className="wg-btn-group">
                <button type="submit" className="wg-btn wg-btn-primary" disabled={busy}>
                  {busy ? "Активация…" : "Активировать 2FA"}
                </button>
                <button
                  type="button"
                  className="wg-btn"
                  onClick={() => setSetupData(null)}
                >
                  Отмена
                </button>
              </div>
            </form>
          )
        ) : (
          <form className="wg-form" onSubmit={handleDisableTotp}>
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
                  onChange={(e) => setDisablePassword(e.target.value)}
                />
              </div>
              <div className="wg-field">
                <label htmlFor="wg-totp-disable-code">Код TOTP или recovery</label>
                <input
                  id="wg-totp-disable-code"
                  className="wg-input wg-mono"
                  required
                  value={disableCode}
                  onChange={(e) => setDisableCode(e.target.value)}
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
        )}

        {/* Password Change */}
        <section className="wg-card" aria-label="Смена пароля">
          <div className="wg-card-header" style={{ marginBottom: 10 }}>
            <div>
              <h3 className="wg-card-title">Смена пароля</h3>
              <p className="wg-card-subtitle">
                Обновление пароля администратора с ротацией CSRF-токена
              </p>
            </div>
          </div>
          <form className="wg-form" onSubmit={handleChangePassword}>
            <div className="wg-field">
              <label htmlFor="wg-pwd-current">Текущий пароль</label>
              <input
                id="wg-pwd-current"
                className="wg-input"
                type="password"
                autoComplete="current-password"
                required
                value={currentPassword}
                onChange={(e) => setCurrentPassword(e.target.value)}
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
                  onChange={(e) => setNewPassword(e.target.value)}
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
                  onChange={(e) => setConfirmPassword(e.target.value)}
                />
              </div>
            </div>
            {admin.totp_enabled ? (
              <div className="wg-field">
                <label htmlFor="wg-pwd-totp">Код 2FA (TOTP или recovery)</label>
                <input
                  id="wg-pwd-totp"
                  className="wg-input wg-mono"
                  type="text"
                  autoComplete="one-time-code"
                  required
                  value={changePasswordTotp}
                  onChange={(e) => setChangePasswordTotp(e.target.value)}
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

        {/* Active Sessions */}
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
                onClick={() => void loadSessions()}
              >
                <RefreshIcon size={14} />
                Обновить
              </button>
              <button
                type="button"
                className="wg-btn wg-btn-danger wg-btn-sm"
                disabled={busy || revokingOthers || sessionsLoading || !hasOtherSessions}
                onClick={() => void handleRevokeOtherSessions()}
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
                      <td className="wg-small wg-muted">
                        {formatDateTime(session.expires_at)}
                      </td>
                      <td>
                        {session.current ? (
                          <span className="wg-small wg-muted">—</span>
                        ) : (
                          <button
                            type="button"
                            className="wg-btn wg-btn-danger wg-btn-sm"
                            disabled={
                              busy || revokingOthers || revokingSessionId === session.id
                            }
                            onClick={() => void handleRevokeSession(session.id)}
                          >
                            {revokingSessionId === session.id
                              ? "Завершение…"
                              : "Завершить"}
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
      </div>
    </Modal>
  );
}
