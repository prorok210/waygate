import { useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type { AdminDTO, TOTPSetupResponse } from "../api/types";
import { copyTextToClipboard, type ThemeMode } from "../utils/format";
import { CopyIcon, LockIcon, MoonIcon, ShieldIcon, SunIcon } from "./Icons";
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
}

export function SecuritySettingsModal({
  open,
  admin,
  api,
  onClose,
  onAdminUpdated,
  initialSetupData = null
}: SecurityModalProps) {
  const [setupData, setSetupData] = useState<TOTPSetupResponse | null>(initialSetupData);
  const [enableCode, setEnableCode] = useState("");
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
  const [disablePassword, setDisablePassword] = useState("");
  const [disableCode, setDisableCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  function handleClose() {
    setSetupData(null);
    setEnableCode("");
    setRecoveryCodes(null);
    setDisablePassword("");
    setDisableCode("");
    setError(null);
    setNotice(null);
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
      const res = await api.totpEnable(enableCode.trim());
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
      const res = await api.totpDisable(disablePassword, disableCode.trim());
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

  async function handleCopy(text: string, label: string) {
    const ok = await copyTextToClipboard(text);
    setNotice(ok ? `${label} скопировано в буфер обмена.` : "Не удалось скопировать.");
  }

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
      </div>
    </Modal>
  );
}
