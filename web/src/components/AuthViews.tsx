import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type { AdminDTO, SessionInfoDTO, TOTPSetupResponse } from "../api/types";
import { copyTextToClipboard, type ThemeMode } from "../utils/format";
import {
  buildChangePasswordPayload,
  disableTotpAndRefreshSessions,
  enableTotpAndRefreshSessions,
  revokeOtherSessionsAndRefresh,
  revokeSessionAndRefresh
} from "./authHelpers";
import { LockIcon, MoonIcon, ShieldIcon, SunIcon } from "./Icons";
import { Modal } from "./Modal";
import {
  ActiveSessionsCard,
  PasswordChangeCard,
  RecoveryCodesCard,
  TotpSection
} from "./SecuritySections";

interface LoginScreenProps {
  api: WaygateApiClient;
  theme: ThemeMode;
  onToggleTheme: () => void;
  onAuthenticated: (admin: AdminDTO) => void;
  initialMessage?: string | null;
  initialChallengeToken?: string | null;
}

function LoginCredentialsForm(props: {
  username: string;
  password: string;
  submitting: boolean;
  onUsernameChange: (value: string) => void;
  onPasswordChange: (value: string) => void;
  onSubmit: (event: FormEvent) => void;
}) {
  return (
    <form className="wg-form" onSubmit={props.onSubmit}>
      <div className="wg-field">
        <label htmlFor="wg-login-username">Логин администратора</label>
        <input
          id="wg-login-username"
          className="wg-input"
          type="text"
          autoComplete="username"
          required
          value={props.username}
          onChange={(e) => props.onUsernameChange(e.target.value)}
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
          value={props.password}
          onChange={(e) => props.onPasswordChange(e.target.value)}
          placeholder="••••••••••••"
        />
      </div>
      <button type="submit" className="wg-btn wg-btn-primary" disabled={props.submitting}>
        <LockIcon size={16} />
        {props.submitting ? "Выполняется вход…" : "Войти"}
      </button>
    </form>
  );
}

function TotpChallengeForm(props: {
  totpCode: string;
  submitting: boolean;
  onTotpCodeChange: (value: string) => void;
  onBack: () => void;
  onSubmit: (event: FormEvent) => void;
}) {
  return (
    <form className="wg-form" onSubmit={props.onSubmit}>
      <div className="wg-field">
        <label htmlFor="wg-login-totp">Код 2FA (TOTP или recovery)</label>
        <input
          id="wg-login-totp"
          className="wg-input wg-mono"
          type="text"
          inputMode="text"
          autoComplete="one-time-code"
          required
          value={props.totpCode}
          onChange={(e) => props.onTotpCodeChange(e.target.value)}
          placeholder="123456 или XXXX-XXXX-XXXX-XXXX"
        />
      </div>
      <div className="wg-btn-group">
        <button type="submit" className="wg-btn wg-btn-primary" disabled={props.submitting}>
          {props.submitting ? "Проверка…" : "Подтвердить 2FA"}
        </button>
        <button type="button" className="wg-btn" onClick={props.onBack}>
          Назад
        </button>
      </div>
    </form>
  );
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
  const [challengeToken, setChallengeToken] = useState<string | null>(initialChallengeToken);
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
        <div
          className="wg-brand"
          style={{ borderBottom: "none", padding: 0, marginBottom: 10 }}
        >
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
          <LoginCredentialsForm
            username={username}
            password={password}
            submitting={submitting}
            onUsernameChange={setUsername}
            onPasswordChange={setPassword}
            onSubmit={(event) => void handleLoginSubmit(event)}
          />
        ) : (
          <TotpChallengeForm
            totpCode={totpCode}
            submitting={submitting}
            onTotpCodeChange={setTotpCode}
            onBack={() => {
              setChallengeToken(null);
              setTotpCode("");
              setError(null);
            }}
            onSubmit={(event) => void handleTotpSubmit(event)}
          />
        )}

        <div className="wg-auth-meta">
          <div>
            Статический фронтенд встроен в <code>waygated</code> через <code>go:embed</code>{" "}
            без Node.js в рантайме.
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

function useSecuritySessions(api: WaygateApiClient, initialSessions?: SessionInfoDTO[]) {
  const [sessions, setSessions] = useState<SessionInfoDTO[]>(initialSessions ?? []);
  const [sessionsLoading, setSessionsLoading] = useState(initialSessions === undefined);
  const [sessionsError, setSessionsError] = useState<string | null>(null);
  const sessionsReqRef = useRef(0);

  const loadSessions = useCallback(async () => {
    const reqId = ++sessionsReqRef.current;
    setSessionsLoading(true);
    setSessionsError(null);
    try {
      const res = await api.listSessions();
      if (sessionsReqRef.current === reqId) {
        setSessions(res.items);
      }
    } catch (err) {
      if (sessionsReqRef.current === reqId) {
        setSessionsError(
          err instanceof Error ? err.message : "Не удалось загрузить активные сессии"
        );
      }
    } finally {
      if (sessionsReqRef.current === reqId) {
        setSessionsLoading(false);
      }
    }
  }, [api]);

  useEffect(() => {
    if (initialSessions !== undefined) {
      return;
    }
    const reqId = ++sessionsReqRef.current;
    void (async () => {
      try {
        const res = await api.listSessions();
        if (sessionsReqRef.current === reqId) {
          setSessions(res.items);
          setSessionsError(null);
        }
      } catch (err) {
        if (sessionsReqRef.current === reqId) {
          setSessionsError(
            err instanceof Error ? err.message : "Не удалось загрузить активные сессии"
          );
        }
      } finally {
        if (sessionsReqRef.current === reqId) {
          setSessionsLoading(false);
        }
      }
    })();
    return () => {
      sessionsReqRef.current += 1;
    };
  }, [api, initialSessions]);

  return {
    sessions,
    setSessions,
    sessionsLoading,
    sessionsError,
    setSessionsError,
    loadSessions
  };
}

function useTotpState(
  api: WaygateApiClient,
  admin: AdminDTO,
  initialSetupData: TOTPSetupResponse | null,
  onAdminUpdated: (admin: AdminDTO) => void,
  loadSessions: () => Promise<void>,
  setError: (msg: string | null) => void,
  setNotice: (msg: string | null) => void
) {
  const [setupData, setSetupData] = useState<TOTPSetupResponse | null>(initialSetupData);
  const [enableCode, setEnableCode] = useState("");
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
  const [disablePassword, setDisablePassword] = useState("");
  const [disableCode, setDisableCode] = useState("");
  const [busy, setBusy] = useState(false);

  async function handleStartSetup() {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      setSetupData(await api.totpSetup());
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
      const res = await enableTotpAndRefreshSessions(api, enableCode, loadSessions);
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
        loadSessions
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

  return {
    setupData,
    setSetupData,
    enableCode,
    setEnableCode,
    recoveryCodes,
    disablePassword,
    setDisablePassword,
    disableCode,
    setDisableCode,
    busy,
    handleStartSetup,
    handleEnableTotp,
    handleDisableTotp
  };
}

function usePasswordAndSessionActions(
  api: WaygateApiClient,
  admin: AdminDTO,
  setSessions: (items: SessionInfoDTO[]) => void,
  setSessionsError: (msg: string | null) => void,
  setError: (msg: string | null) => void,
  setNotice: (msg: string | null) => void
) {
  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [changePasswordTotp, setChangePasswordTotp] = useState("");
  const [changingPassword, setChangingPassword] = useState(false);
  const [revokingSessionId, setRevokingSessionId] = useState<number | null>(null);
  const [revokingOthers, setRevokingOthers] = useState(false);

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
        setSessions((await api.listSessions()).items);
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
      setSessions(await revokeSessionAndRefresh(api, sessionId));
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
      setError(err instanceof Error ? err.message : "Не удалось завершить остальные сессии");
    } finally {
      setRevokingOthers(false);
    }
  }

  return {
    currentPassword,
    setCurrentPassword,
    newPassword,
    setNewPassword,
    confirmPassword,
    setConfirmPassword,
    changePasswordTotp,
    setChangePasswordTotp,
    changingPassword,
    revokingSessionId,
    revokingOthers,
    handleChangePassword,
    handleRevokeSession,
    handleRevokeOtherSessions
  };
}

function SecuritySettingsBody({
  admin,
  api,
  onAdminUpdated,
  initialSetupData,
  initialSessions
}: {
  admin: AdminDTO;
  api: WaygateApiClient;
  onAdminUpdated: (admin: AdminDTO) => void;
  initialSetupData: TOTPSetupResponse | null;
  initialSessions?: SessionInfoDTO[];
}) {
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const sess = useSecuritySessions(api, initialSessions);
  const totp = useTotpState(
    api,
    admin,
    initialSetupData,
    onAdminUpdated,
    sess.loadSessions,
    setError,
    setNotice
  );
  const actions = usePasswordAndSessionActions(
    api,
    admin,
    sess.setSessions,
    sess.setSessionsError,
    setError,
    setNotice
  );

  async function handleCopy(text: string, label: string) {
    const ok = await copyTextToClipboard(text);
    setNotice(ok ? `${label} скопировано в буфер обмена.` : "Не удалось скопировать.");
  }

  return (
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

      {totp.recoveryCodes ? (
        <RecoveryCodesCard
          codes={totp.recoveryCodes}
          onCopy={(text, label) => void handleCopy(text, label)}
        />
      ) : null}

      <TotpSection
        totpEnabled={admin.totp_enabled}
        setupData={totp.setupData}
        enableCode={totp.enableCode}
        disablePassword={totp.disablePassword}
        disableCode={totp.disableCode}
        busy={totp.busy}
        onEnableCodeChange={totp.setEnableCode}
        onDisablePasswordChange={totp.setDisablePassword}
        onDisableCodeChange={totp.setDisableCode}
        onStartSetup={() => void totp.handleStartSetup()}
        onCancelSetup={() => totp.setSetupData(null)}
        onEnableSubmit={(event) => void totp.handleEnableTotp(event)}
        onDisableSubmit={(event) => void totp.handleDisableTotp(event)}
        onCopy={(text, label) => void handleCopy(text, label)}
      />

      <PasswordChangeCard
        totpEnabled={admin.totp_enabled}
        currentPassword={actions.currentPassword}
        newPassword={actions.newPassword}
        confirmPassword={actions.confirmPassword}
        totpCode={actions.changePasswordTotp}
        busy={totp.busy}
        changingPassword={actions.changingPassword}
        onCurrentPasswordChange={actions.setCurrentPassword}
        onNewPasswordChange={actions.setNewPassword}
        onConfirmPasswordChange={actions.setConfirmPassword}
        onTotpCodeChange={actions.setChangePasswordTotp}
        onSubmit={(event) => void actions.handleChangePassword(event)}
      />

      <ActiveSessionsCard
        sessions={sess.sessions}
        sessionsLoading={sess.sessionsLoading}
        sessionsError={sess.sessionsError}
        revokingSessionId={actions.revokingSessionId}
        revokingOthers={actions.revokingOthers}
        busy={totp.busy}
        onRefresh={() => void sess.loadSessions()}
        onRevokeOtherSessions={() => void actions.handleRevokeOtherSessions()}
        onRevokeSession={(id) => void actions.handleRevokeSession(id)}
      />
    </div>
  );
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
  return (
    <Modal open={open} title="Безопасность аккаунта и TOTP 2FA" onClose={onClose}>
      <SecuritySettingsBody
        admin={admin}
        api={api}
        onAdminUpdated={onAdminUpdated}
        initialSetupData={initialSetupData}
        initialSessions={initialSessions}
      />
    </Modal>
  );
}
