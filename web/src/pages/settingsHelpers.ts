import type { WaygateApiClient } from "../api/client";
import type { GeneralSettingsDTO } from "../api/types";
import type { TranslateFn } from "../i18n";

export function parseProfileUpdateHours(rawText: string): number | null {
  const trimmed = rawText.trim();
  if (!trimmed) {
    return null;
  }
  const parsed = Number(trimmed);
  if (!Number.isInteger(parsed) || parsed < 1 || parsed > 720) {
    return null;
  }
  return parsed;
}

export async function submitGeneralSettingsForm(
  api: WaygateApiClient,
  form: GeneralSettingsDTO,
  hoursText: string,
  t: TranslateFn
): Promise<{ ok: true; updated: GeneralSettingsDTO } | { ok: false; error: string }> {
  const validHours = parseProfileUpdateHours(hoursText);
  if (validHours === null) {
    return { ok: false, error: t("settings.general.profileUpdateHoursError") };
  }
  const updated = await api.updateGeneralSettings({
    profile_title: form.profile_title.trim(),
    profile_update_hours: validHours,
    sub_base_url: form.sub_base_url.trim(),
    sub_prefix: form.sub_prefix.trim(),
    default_relay_label: form.default_relay_label.trim(),
    default_exit_label: form.default_exit_label.trim()
  });
  return { ok: true, updated };
}
