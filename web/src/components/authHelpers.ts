import type { WaygateApiClient } from "../api/client";
import type {
  ChangePasswordInput,
  SessionInfoDTO,
  TOTPDisableResponse,
  TOTPEnableResponse
} from "../api/types";
import type { TranslateFn } from "../i18n";

export interface ChangePasswordFormValues {
  currentPassword: string;
  newPassword: string;
  confirmPassword: string;
  totpEnabled: boolean;
  totpCode: string;
}

export function buildChangePasswordPayload(
  values: ChangePasswordFormValues,
  t?: TranslateFn
): {
  payload: ChangePasswordInput | null;
  error: string | null;
} {
  if (!values.currentPassword) {
    return {
      payload: null,
      error: t ? t("settings.security.pwdErrCurrentRequired") : "Enter your current password."
    };
  }
  if (!values.newPassword) {
    return {
      payload: null,
      error: t ? t("settings.security.pwdErrNewRequired") : "Enter a new password."
    };
  }
  if (values.newPassword !== values.confirmPassword) {
    return {
      payload: null,
      error: t
        ? t("settings.security.pwdErrMismatch")
        : "New password and confirmation do not match."
    };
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
        error: t
          ? t("settings.security.pwdErrTotpRequired")
          : "Enter your 2FA code to change password."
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
  values: ChangePasswordFormValues,
  t?: TranslateFn
): Promise<{ ok: boolean; error: string | null }> {
  const { payload, error } = buildChangePasswordPayload(values, t);
  if (error || !payload) {
    return {
      ok: false,
      error: error ?? (t ? t("settings.security.pwdErrGeneric") : "Failed to change password.")
    };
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
