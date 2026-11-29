import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import type { WaygateApiClient } from "../api/client";
import type { AdminDTO, SessionInfoDTO, TOTPSetupResponse } from "../api/types";
import { LangSwitcher, useI18n } from "../i18n";
import { copyTextToClipboard, type ThemeMode } from "../utils/format";
import {
  buildChangePasswordPayload,
  disableTotpAndRefreshSessions,
  enableTotpAndRefreshSessions,
  revokeOtherSessionsAndRefresh,
  revokeSessionAndRefresh
} from "./authHelpers";
import { LockIcon, MoonIcon, ShieldIcon, SunIcon } from "./Icons";
import {
  ActiveSessionsCard,
  PasswordChangeCard,
  RecoveryCodesCard,
  TotpSection
} from "./SecuritySections";
import { useToast } from "./toastContext";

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
  const { t } = useI18n();
  return (
    <form className="wg-form wg-auth-form" onSubmit={props.onSubmit}>
      <div className="wg-field">
        <label htmlFor="wg-login-username">{t("auth.usernameLabel")}</label>
        <input
          id="wg-login-username"
          className="wg-input"
          type="text"
          autoComplete="username"
          required
          value={props.username}
          onChange={(e) => props.onUsernameChange(e.target.value)}
          placeholder={t("auth.usernamePlaceholder")}
        />
      </div>
      <div className="wg-field">
        <label htmlFor="wg-login-password">{t("auth.passwordLabel")}</label>
        <input
          id="wg-login-password"
          className="wg-input"
          type="password"
          autoComplete="current-password"
          required
          value={props.password}
          onChange={(e) => props.onPasswordChange(e.target.value)}
          placeholder={t("auth.passwordPlaceholder")}
        />
      </div>
      <button
        type="submit"
        className="wg-btn wg-btn-primary wg-btn-block"
        disabled={props.submitting}
      >
        <LockIcon size={15} />
        {props.submitting ? t("auth.signingIn") : t("auth.signIn")}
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
  const { t } = useI18n();
  return (
    <form className="wg-form wg-auth-form" onSubmit={props.onSubmit}>
      <div className="wg-field">
        <label htmlFor="wg-login-totp">{t("auth.totpLabel")}</label>
        <input
          id="wg-login-totp"
          className="wg-input wg-mono wg-totp-input"
          type="text"
          inputMode="text"
          autoComplete="one-time-code"
          spellCheck={false}
          required
          value={props.totpCode}
          onChange={(e) => props.onTotpCodeChange(e.target.value)}
          placeholder={t("auth.totpPlaceholder")}
        />
      </div>
      <div className="wg-auth-totp-actions">
        <button
          type="submit"
          className="wg-btn wg-btn-primary wg-btn-block"
          disabled={props.submitting}
        >
          {props.submitting ? t("auth.verifying") : t("auth.verifyTotp")}
        </button>
        <button
          type="button"
          className="wg-btn wg-btn-ghost wg-btn-block"
          onClick={props.onBack}
        >
          {t("auth.back")}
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
  const { lang, setLang, t } = useI18n();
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
      setError(t("auth.loginFailed"));
    } catch (err) {
      setError(err instanceof Error ? err.message : t("auth.authError"));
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
      setError(t("auth.totpInvalid"));
    } catch (err) {
      setError(err instanceof Error ? err.message : t("auth.totpError"));
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <main className="wg-auth-shell">
      <div className="wg-auth-topbar">
        <LangSwitcher lang={lang} onChange={setLang} />
        <button
          type="button"
          className="wg-btn wg-btn-sm"
          onClick={onToggleTheme}
          aria-label={theme === "dark" ? t("common.switchToLight") : t("common.switchToDark")}
        >
          {theme === "dark" ? <SunIcon size={15} /> : <MoonIcon size={15} />}
          {theme === "dark" ? t("common.themeLight") : t("common.themeDark")}
        </button>
      </div>

      <section className="wg-auth-card" aria-label={t("auth.title")}>
        <div className="wg-brand wg-brand-auth">
          <span className="wg-brand-mark">
            <ShieldIcon size={20} />
          </span>
          <div>
            <h1 className="wg-auth-heading">{t("auth.title")}</h1>
            <div className="wg-brand-sub">{t("auth.subtitle")}</div>
          </div>
        </div>

        <p className="wg-auth-subtitle">
          {challengeToken ? t("auth.totpPrompt") : t("auth.loginPrompt")}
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
      </section>
    </main>
  );
}

function useSecuritySessions(
  api: WaygateApiClient,
  loadErrMsg: string,
  initialSessions?: SessionInfoDTO[]
) {
  const toast = useToast();
  const [sessions, setSessions] = useState<SessionInfoDTO[]>(initialSessions ?? []);
  const [sessionsLoading, setSessionsLoading] = useState(initialSessions === undefined);
  const sessionsReqRef = useRef(0);

  const loadSessions = useCallback(async () => {
    const reqId = ++sessionsReqRef.current;
    setSessionsLoading(true);
    toast.dismiss("settings-sessions-load");
    try {
      const res = await api.listSessions();
      if (sessionsReqRef.current === reqId) {
        setSessions(res.items);
      }
    } catch (err) {
      if (sessionsReqRef.current === reqId) {
        toast.error(err instanceof Error ? err.message : loadErrMsg, {
          id: "settings-sessions-load"
        });
      }
    } finally {
      if (sessionsReqRef.current === reqId) {
        setSessionsLoading(false);
      }
    }
  }, [api, loadErrMsg, toast]);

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
          toast.dismiss("settings-sessions-load");
        }
      } catch (err) {
        if (sessionsReqRef.current === reqId) {
          toast.error(err instanceof Error ? err.message : loadErrMsg, {
            id: "settings-sessions-load"
          });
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
  }, [api, initialSessions, loadErrMsg, toast]);

  return {
    sessions,
    setSessions,
    sessionsLoading,
    loadSessions
  };
}

function useTotpState(
  api: WaygateApiClient,
  admin: AdminDTO,
  initialSetupData: TOTPSetupResponse | null,
  onAdminUpdated: (admin: AdminDTO) => void,
  loadSessions: () => Promise<void>
) {
  const { t } = useI18n();
  const toast = useToast();
  const [setupData, setSetupData] = useState<TOTPSetupResponse | null>(initialSetupData);
  const [enableCode, setEnableCode] = useState("");
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
  const [disablePassword, setDisablePassword] = useState("");
  const [disableCode, setDisableCode] = useState("");
  const [busy, setBusy] = useState(false);

  async function handleStartSetup() {
    setBusy(true);
    try {
      setSetupData(await api.totpSetup());
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("settings.security.totpSetupErr"));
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
    try {
      const res = await enableTotpAndRefreshSessions(api, enableCode, loadSessions);
      setRecoveryCodes(res.recovery_codes);
      setSetupData(null);
      setEnableCode("");
      onAdminUpdated({ ...admin, totp_enabled: res.totp_enabled });
      toast.success(t("settings.security.totpEnabledNotice"));
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("settings.security.totpEnableErr"));
    } finally {
      setBusy(false);
    }
  }

  async function handleDisableTotp(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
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
      toast.success(t("settings.security.totpDisabledNotice"));
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("settings.security.totpDisableErr"));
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
  setSessions: (items: SessionInfoDTO[]) => void
) {
  const { t } = useI18n();
  const toast = useToast();
  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [changePasswordTotp, setChangePasswordTotp] = useState("");
  const [changingPassword, setChangingPassword] = useState(false);
  const [revokingSessionId, setRevokingSessionId] = useState<number | null>(null);
  const [revokingOthers, setRevokingOthers] = useState(false);

  async function handleChangePassword(event: FormEvent) {
    event.preventDefault();
    const { payload, error: validationError } = buildChangePasswordPayload(
      {
        currentPassword,
        newPassword,
        confirmPassword,
        totpEnabled: admin.totp_enabled,
        totpCode: changePasswordTotp
      },
      t
    );
    if (validationError || !payload) {
      toast.error(validationError ?? t("settings.security.pwdErrGeneric"));
      return;
    }

    setChangingPassword(true);
    try {
      await api.changePassword(payload);
      setCurrentPassword("");
      setNewPassword("");
      setConfirmPassword("");
      setChangePasswordTotp("");
      toast.success(t("settings.security.pwdSuccess"));
      try {
        setSessions((await api.listSessions()).items);
      } catch {
        // Keep password-change confirmation even if secondary session refresh fails.
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("settings.security.pwdErrGeneric"));
    } finally {
      setChangingPassword(false);
    }
  }

  async function handleRevokeSession(sessionId: number) {
    setRevokingSessionId(sessionId);
    try {
      setSessions(await revokeSessionAndRefresh(api, sessionId));
      toast.success(t("settings.security.sessionRevokedNotice"));
    } catch (err) {
      toast.error(
        err instanceof Error ? err.message : t("settings.security.sessionRevokeErr")
      );
    } finally {
      setRevokingSessionId(null);
    }
  }

  async function handleRevokeOtherSessions() {
    setRevokingOthers(true);
    try {
      const result = await revokeOtherSessionsAndRefresh(api);
      setSessions(result.sessions);
      toast.success(
        t("settings.security.sessionsRevokedOthersNotice", { count: result.revoked })
      );
    } catch (err) {
      toast.error(
        err instanceof Error ? err.message : t("settings.security.sessionRevokeErr")
      );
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

export interface SecuritySettingsPanelProps {
  admin: AdminDTO;
  api: WaygateApiClient;
  onAdminUpdated: (admin: AdminDTO) => void;
  initialSetupData?: TOTPSetupResponse | null;
  initialSessions?: SessionInfoDTO[];
}

export function SecuritySettingsPanel({
  admin,
  api,
  onAdminUpdated,
  initialSetupData = null,
  initialSessions
}: SecuritySettingsPanelProps) {
  const { t } = useI18n();
  const toast = useToast();
  const sess = useSecuritySessions(
    api,
    t("settings.security.sessionsLoadErr"),
    initialSessions
  );
  const totp = useTotpState(api, admin, initialSetupData, onAdminUpdated, sess.loadSessions);
  const actions = usePasswordAndSessionActions(api, admin, sess.setSessions);

  async function handleCopy(text: string, label: string) {
    const ok = await copyTextToClipboard(text);
    if (ok) {
      toast.success(t("common.copied", { label }));
    } else {
      toast.warning(t("common.copyFailed"));
    }
  }

  return (
    <div className="wg-form">
      <div className="wg-nested-panel wg-security-account-bar">
        <span className="wg-kv">
          <span className="wg-admin-avatar" aria-hidden="true">
            {(admin.username.trim().slice(0, 1) || "A").toUpperCase()}
          </span>
          <span>
            {t("settings.security.accountLabel")}: <strong>{admin.username}</strong>
          </span>
        </span>
        <span
          className={`wg-badge wg-badge-dot ${admin.totp_enabled ? "wg-badge-ok" : "wg-badge-warn"}`}
        >
          {admin.totp_enabled
            ? t("settings.security.twoFaEnabled")
            : t("settings.security.twoFaDisabled")}
        </span>
      </div>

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
