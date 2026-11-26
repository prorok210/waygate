import type { WaygateApiClient } from "../api/client";
import type {
  ChangePasswordInput,
  SessionInfoDTO,
  TOTPDisableResponse,
  TOTPEnableResponse
} from "../api/types";

export interface ChangePasswordFormValues {
  currentPassword: string;
  newPassword: string;
  confirmPassword: string;
  totpEnabled: boolean;
  totpCode: string;
}

export function buildChangePasswordPayload(values: ChangePasswordFormValues): {
  payload: ChangePasswordInput | null;
  error: string | null;
} {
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
