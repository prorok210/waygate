import {
  ByteBudgetError,
  MAX_JSON_BODY_BYTES,
  MAX_TEMPLATE_BYTES,
  assertByteBudget,
  getUtf8ByteLength,
} from '../../api/client';
import type {
  SubPageAppId,
  UpdateCoreSettingsRequest,
  UpdateGeneralSettingsRequest,
  UpdateSubscriptionPageSettingsRequest,
} from '../../api/types';

export const SUB_PAGE_APPS: ReadonlyArray<{ id: SubPageAppId; label: string }> = [
  { id: 'happ', label: 'Happ' },
  { id: 'v2rayng', label: 'v2rayNG' },
  { id: 'hiddify', label: 'Hiddify' },
  { id: 'streisand', label: 'Streisand' },
  { id: 'shadowrocket', label: 'Shadowrocket' },
  { id: 'clash', label: 'Clash' },
];

export const FINGERPRINT_SUGGESTIONS = [
  'firefox',
  'chrome',
  'safari',
  'ios',
  'android',
  'edge',
  'random',
  'randomized',
] as const;

export const XHTTP_MODES = ['stream-one', 'auto', 'packet-up', 'stream-up', 'multi'] as const;

export function hasAsciiControlChars(value: string): boolean {
  for (let i = 0; i < value.length; i += 1) {
    const code = value.charCodeAt(i);
    if (code < 0x20 || code === 0x7f) {
      return true;
    }
  }
  return false;
}

export function formatKiB(bytes: number): string {
  return `${(bytes / 1024).toFixed(1)} KiB`;
}

export function formatBackupSize(bytes: number): string {
  if (bytes >= 1024 * 1024) {
    return `${(bytes / (1024 * 1024)).toFixed(2)} MiB`;
  }
  if (bytes >= 1024) {
    return `${(bytes / 1024).toFixed(1)} KiB`;
  }
  return `${bytes} B`;
}

export function getBudgetTone(bytes: number, maxBytes = MAX_TEMPLATE_BYTES): 'normal' | 'warn' | 'over' {
  if (bytes > maxBytes) return 'over';
  if (bytes >= maxBytes * 0.85) return 'warn';
  return 'normal';
}

export interface GeneralFormState {
  profile_title: string;
  profile_update_hours: string;
  sub_base_url: string;
  sub_prefix: string;
}

export function validateGeneralForm(form: GeneralFormState): {
  errors: Partial<Record<keyof GeneralFormState, string>>;
  payload: UpdateGeneralSettingsRequest | null;
} {
  const errors: Partial<Record<keyof GeneralFormState, string>> = {};

  const title = form.profile_title.trim();
  if (title.length < 1 || title.length > 128 || hasAsciiControlChars(title)) {
    errors.profile_title = 'Profile title must be 1–128 printable characters.';
  }

  const parsedHours = Number.parseInt(form.profile_update_hours.trim(), 10);
  if (
    !/^\d+$/.test(form.profile_update_hours.trim()) ||
    !Number.isFinite(parsedHours) ||
    parsedHours < 1 ||
    parsedHours > 720
  ) {
    errors.profile_update_hours = 'Update interval must be a whole number from 1 to 720 hours.';
  }

  const baseUrl = form.sub_base_url.trim();
  if (baseUrl.length > 0) {
    if (baseUrl.length > 2048) {
      errors.sub_base_url = 'Subscription base URL must not exceed 2,048 characters.';
    } else {
      try {
        const parsed = new URL(baseUrl);
        if (parsed.protocol !== 'https:') {
          errors.sub_base_url = 'Subscription base URL must use https:// (or leave blank to auto-detect).';
        } else if ((parsed.pathname && parsed.pathname !== '/') || parsed.search || parsed.hash) {
          errors.sub_base_url = 'Provide scheme and host only (no path, query string, or fragment).';
        }
      } catch {
        errors.sub_base_url = 'Enter a valid https:// origin such as https://sub.example.com.';
      }
    }
  }

  const prefix = form.sub_prefix.trim();
  if (prefix.length < 1 || prefix.length > 128 || hasAsciiControlChars(prefix) || /\s/.test(prefix)) {
    errors.sub_prefix = 'Subscription prefix must be 1–128 non-whitespace characters (e.g. /sub).';
  }

  if (Object.keys(errors).length > 0) {
    return { errors, payload: null };
  }

  return {
    errors,
    payload: {
      profile_title: title,
      profile_update_hours: parsedHours,
      sub_base_url: baseUrl,
      sub_prefix: prefix,
    },
  };
}

export interface CoreFormState {
  default_fingerprint: string;
  xhttp_path: string;
  xhttp_mode: string;
  x_padding_bytes: string;
  clash_template: string;
  singbox_template: string;
  xray_json_template: string;
}

export function validateCoreForm(form: CoreFormState): {
  errors: Partial<Record<keyof CoreFormState, string>>;
  budgetBanner: string | null;
  payload: UpdateCoreSettingsRequest | null;
} {
  const errors: Partial<Record<keyof CoreFormState, string>> = {};
  let budgetBanner: string | null = null;

  const fp = form.default_fingerprint.trim();
  if (fp.length > 0 && !/^[a-zA-Z0-9_.-]{1,32}$/.test(fp)) {
    errors.default_fingerprint = 'Fingerprint must be 1–32 characters ([a-zA-Z0-9_.-]).';
  }

  const xhttpPath = form.xhttp_path.trim();
  if (xhttpPath.length > 0 && (!xhttpPath.startsWith('/') || /\s/.test(xhttpPath))) {
    errors.xhttp_path = 'XHTTP path must start with "/" and contain no whitespace.';
  }

  const templateFields: Array<{
    key: 'clash_template' | 'singbox_template' | 'xray_json_template';
    label: string;
  }> = [
    { key: 'clash_template', label: 'Clash template' },
    { key: 'singbox_template', label: 'sing-box template' },
    { key: 'xray_json_template', label: 'Xray JSON template' },
  ];

  for (const field of templateFields) {
    const val = form[field.key];
    if (val.includes('\u0000')) {
      errors[field.key] = `${field.label} cannot contain NUL bytes.`;
      continue;
    }
    try {
      assertByteBudget(val, MAX_TEMPLATE_BYTES, field.label);
    } catch (err) {
      if (err instanceof ByteBudgetError) {
        errors[field.key] = err.message;
        budgetBanner ??= err.message;
      }
    }
  }

  const payload: UpdateCoreSettingsRequest = {
    default_fingerprint: fp,
    xhttp_path: xhttpPath,
    xhttp_mode: form.xhttp_mode.trim(),
    x_padding_bytes: form.x_padding_bytes.trim(),
    clash_template: form.clash_template,
    singbox_template: form.singbox_template,
    xray_json_template: form.xray_json_template,
  };

  if (Object.keys(errors).length === 0) {
    try {
      assertByteBudget(payload, MAX_JSON_BODY_BYTES, 'Core settings payload');
    } catch (err) {
      if (err instanceof ByteBudgetError) {
        budgetBanner = err.message;
      }
    }
  }

  if (Object.keys(errors).length > 0 || budgetBanner) {
    return { errors, budgetBanner, payload: null };
  }

  return { errors, budgetBanner: null, payload };
}

export interface SubPageFormState {
  title: string;
  subtitle: string;
  announcement: string;
  support_url: string;
  default_lang: 'en' | 'ru';
  default_theme: 'system' | 'dark' | 'light';
  enabled_apps: SubPageAppId[];
  custom_template_enabled: boolean;
  custom_template_html: string;
}

export function validateSubPageForm(form: SubPageFormState): {
  errors: Partial<Record<keyof SubPageFormState, string>>;
  payload: UpdateSubscriptionPageSettingsRequest | null;
} {
  const errors: Partial<Record<keyof SubPageFormState, string>> = {};

  if (hasAsciiControlChars(form.title)) {
    errors.title = 'Title cannot contain control characters or line breaks.';
  }
  if (hasAsciiControlChars(form.subtitle)) {
    errors.subtitle = 'Subtitle cannot contain control characters or line breaks.';
  }
  if (hasAsciiControlChars(form.announcement)) {
    errors.announcement = 'Announcement cannot contain control characters or line breaks.';
  }

  const supportUrl = form.support_url.trim();
  if (supportUrl.length > 0) {
    if (hasAsciiControlChars(supportUrl) || /[ \t"'<>\\`]/.test(supportUrl)) {
      errors.support_url = 'Support URL contains invalid whitespace or disallowed characters.';
    } else {
      try {
        const parsed = new URL(supportUrl);
        if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:' && parsed.protocol !== 'tg:') {
          errors.support_url = 'Support URL must use http://, https://, or tg://.';
        } else if (parsed.username || parsed.password) {
          errors.support_url = 'Support URL cannot include embedded credentials.';
        }
      } catch {
        errors.support_url = 'Enter a valid http://, https://, or tg:// URL.';
      }
    }
  }

  const normalizedCustomHtml =
    !form.custom_template_enabled && form.custom_template_html.trim() === '' ? '' : form.custom_template_html;

  if (normalizedCustomHtml.includes('\u0000')) {
    errors.custom_template_html = 'Custom HTML template cannot contain NUL bytes.';
  } else if (form.custom_template_enabled && normalizedCustomHtml.trim().length === 0) {
    errors.custom_template_html = 'Provide a non-empty Go HTML template when custom template is enabled.';
  } else {
    try {
      assertByteBudget(normalizedCustomHtml, MAX_TEMPLATE_BYTES, 'Custom HTML template');
    } catch (err) {
      if (err instanceof ByteBudgetError) {
        errors.custom_template_html = err.message;
      }
    }
  }

  if (Object.keys(errors).length > 0) {
    return { errors, payload: null };
  }

  const payload: UpdateSubscriptionPageSettingsRequest = {
    title: form.title.trim(),
    subtitle: form.subtitle.trim(),
    announcement: form.announcement.trim(),
    support_url: supportUrl,
    default_lang: form.default_lang,
    default_theme: form.default_theme,
    enabled_apps: form.enabled_apps,
    custom_template_enabled: form.custom_template_enabled,
    custom_template_html: normalizedCustomHtml,
  };

  const totalBytes = getUtf8ByteLength(payload);
  if (totalBytes > MAX_JSON_BODY_BYTES) {
    errors.custom_template_html = `Total request payload exceeds ${formatKiB(MAX_JSON_BODY_BYTES)}.`;
    return { errors, payload: null };
  }

  return { errors, payload };
}

export function parseChatIdInput(raw: string): { value: number | null; error: string | null } {
  const trimmed = raw.trim();
  if (!trimmed) {
    return { value: null, error: 'Enter a Telegram chat ID.' };
  }
  if (!/^-?\d+$/.test(trimmed)) {
    return { value: null, error: 'Chat ID must be a signed integer (e.g. -1001234567890).' };
  }
  const num = Number(trimmed);
  if (!Number.isSafeInteger(num) || num === 0) {
    return { value: null, error: 'Chat ID must be a non-zero integer.' };
  }
  return { value: num, error: null };
}
