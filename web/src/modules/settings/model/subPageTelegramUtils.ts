import type { Schemas } from '@/api/types';
import {
  MAX_JSON_BODY_BYTES,
  MAX_TEMPLATE_BYTES,
  formatKiB,
  getUtf8ByteLength,
  hasAsciiControlChars,
} from './settingsUtils';

export const SUB_PAGE_APPS: ReadonlyArray<{ id: Schemas['SubPageAppId']; label: string }> = [
  { id: 'happ', label: 'Happ' },
  { id: 'v2rayng', label: 'v2rayNG' },
  { id: 'v2raytun', label: 'v2rayTun' },
  { id: 'hiddify', label: 'Hiddify' },
  { id: 'streisand', label: 'Streisand' },
  { id: 'shadowrocket', label: 'Shadowrocket' },
  { id: 'clash', label: 'Clash Verge / Mihomo' },
  { id: 'singbox', label: 'sing-box' },
];

export interface SubPageFormState {
  title: string;
  subtitle: string;
  announcement: string;
  announce_url: string;
  support_url: string;
  default_lang: 'en' | 'ru';
  default_theme: 'system' | 'dark' | 'light';
  enabled_apps: Schemas['SubPageAppId'][];
  custom_template_enabled: boolean;
  custom_template_html: string;
}

export const DEFAULT_SUBPAGE_FORM: SubPageFormState = {
  title: '',
  subtitle: '',
  announcement: '',
  announce_url: '',
  support_url: '',
  default_lang: 'en',
  default_theme: 'system',
  enabled_apps: SUB_PAGE_APPS.map((app) => app.id),
  custom_template_enabled: false,
  custom_template_html: '',
};

export function toSubPageFormState(dto: Schemas['SubscriptionPageSettingsDTO']): SubPageFormState {
  return {
    title: dto.title,
    subtitle: dto.subtitle,
    announcement: dto.announcement,
    announce_url: dto.announce_url ?? '',
    support_url: dto.support_url,
    default_lang: dto.default_lang,
    default_theme: dto.default_theme,
    enabled_apps: Array.isArray(dto.enabled_apps) ? [...dto.enabled_apps] : [],
    custom_template_enabled: dto.custom_template_enabled,
    custom_template_html: dto.custom_template_html,
  };
}

export type SubPageFieldIssue =
  | { kind: 'titleControl' }
  | { kind: 'subtitleControl' }
  | { kind: 'announcementControl' }
  | { kind: 'announceUrlChars' }
  | { kind: 'announceUrlScheme' }
  | { kind: 'announceUrlCredentials' }
  | { kind: 'announceUrlInvalid' }
  | { kind: 'supportUrlChars' }
  | { kind: 'supportUrlScheme' }
  | { kind: 'supportUrlCredentials' }
  | { kind: 'supportUrlInvalid' }
  | { kind: 'customHtmlNul' }
  | { kind: 'customHtmlRequired' }
  | { kind: 'customHtmlBudget'; actualBytes: number; maxBytes: number }
  | { kind: 'payloadTooLarge'; maxLabel: string };

export function validateSubPageForm(
  form: SubPageFormState,
  lang: 'en' | 'ru' = 'en',
): {
  errors: Partial<Record<keyof SubPageFormState, SubPageFieldIssue>>;
  payload: Schemas['UpdateSubscriptionPageSettingsRequest'] | null;
} {
  const errors: Partial<Record<keyof SubPageFormState, SubPageFieldIssue>> = {};

  if (hasAsciiControlChars(form.title)) {
    errors.title = { kind: 'titleControl' };
  }
  if (hasAsciiControlChars(form.subtitle)) {
    errors.subtitle = { kind: 'subtitleControl' };
  }
  if (hasAsciiControlChars(form.announcement)) {
    errors.announcement = { kind: 'announcementControl' };
  }

  const announceUrl = form.announce_url.trim();
  if (announceUrl.length > 0) {
    if (hasAsciiControlChars(announceUrl) || /[ \t"'<>\\`]/.test(announceUrl)) {
      errors.announce_url = { kind: 'announceUrlChars' };
    } else {
      try {
        const parsed = new URL(announceUrl);
        if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
          errors.announce_url = { kind: 'announceUrlScheme' };
        } else if (parsed.username || parsed.password) {
          errors.announce_url = { kind: 'announceUrlCredentials' };
        }
      } catch {
        errors.announce_url = { kind: 'announceUrlInvalid' };
      }
    }
  }

  const supportUrl = form.support_url.trim();
  if (supportUrl.length > 0) {
    if (hasAsciiControlChars(supportUrl) || /[ \t"'<>\\`]/.test(supportUrl)) {
      errors.support_url = { kind: 'supportUrlChars' };
    } else {
      try {
        const parsed = new URL(supportUrl);
        if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:' && parsed.protocol !== 'tg:') {
          errors.support_url = { kind: 'supportUrlScheme' };
        } else if (parsed.username || parsed.password) {
          errors.support_url = { kind: 'supportUrlCredentials' };
        }
      } catch {
        errors.support_url = { kind: 'supportUrlInvalid' };
      }
    }
  }

  const normalizedCustomHtml =
    !form.custom_template_enabled && form.custom_template_html.trim() === '' ? '' : form.custom_template_html;

  if (normalizedCustomHtml.includes('\u0000')) {
    errors.custom_template_html = { kind: 'customHtmlNul' };
  } else if (form.custom_template_enabled && normalizedCustomHtml.trim().length === 0) {
    errors.custom_template_html = { kind: 'customHtmlRequired' };
  } else {
    const actualBytes = getUtf8ByteLength(normalizedCustomHtml);
    if (actualBytes > MAX_TEMPLATE_BYTES) {
      errors.custom_template_html = {
        kind: 'customHtmlBudget',
        actualBytes,
        maxBytes: MAX_TEMPLATE_BYTES,
      };
    }
  }

  if (Object.keys(errors).length > 0) {
    return { errors, payload: null };
  }

  const payload: Schemas['UpdateSubscriptionPageSettingsRequest'] = {
    title: form.title.trim(),
    subtitle: form.subtitle.trim(),
    announcement: form.announcement.trim(),
    announce_url: announceUrl,
    support_url: supportUrl,
    default_lang: form.default_lang,
    default_theme: form.default_theme,
    enabled_apps: form.enabled_apps,
    custom_template_enabled: form.custom_template_enabled,
    custom_template_html: normalizedCustomHtml,
  };

  const totalBytes = getUtf8ByteLength(payload);
  if (totalBytes > MAX_JSON_BODY_BYTES) {
    errors.custom_template_html = {
      kind: 'payloadTooLarge',
      maxLabel: formatKiB(MAX_JSON_BODY_BYTES, lang),
    };
    return { errors, payload: null };
  }

  return { errors, payload };
}

export interface TelegramFormBaseline {
  enabled: boolean;
  allowed_chat_ids: number[];
  api_base_url: string;
}

export const DEFAULT_TELEGRAM_BASELINE: TelegramFormBaseline = {
  enabled: false,
  allowed_chat_ids: [],
  api_base_url: 'https://api.telegram.org',
};

export function toTelegramBaseline(dto: Schemas['TelegramSettingsDTO']): TelegramFormBaseline {
  return {
    enabled: dto.enabled,
    allowed_chat_ids: [...dto.allowed_chat_ids],
    api_base_url: dto.api_base_url,
  };
}

export type TelegramApiUrlErrorCode =
  'apiBaseUrlLength' | 'apiBaseUrlScheme' | 'apiBaseUrlOriginOnly' | 'apiBaseUrlInvalid';

export function validateTelegramApiBaseUrl(raw: string): TelegramApiUrlErrorCode | null {
  const trimmed = raw.trim();
  if (trimmed.length === 0) return null;
  if (trimmed.length > 2048) {
    return 'apiBaseUrlLength';
  }
  try {
    const parsed = new URL(trimmed);
    if (parsed.protocol !== 'https:' && parsed.protocol !== 'http:') {
      return 'apiBaseUrlScheme';
    }
    if ((parsed.pathname && parsed.pathname !== '/') || parsed.search || parsed.hash) {
      return 'apiBaseUrlOriginOnly';
    }
  } catch {
    return 'apiBaseUrlInvalid';
  }
  return null;
}

export type ChatIdErrorCode = 'chatIdEmpty' | 'chatIdFormat' | 'chatIdZero';

export function parseChatIdInput(raw: string): {
  value: number | null;
  errorCode: ChatIdErrorCode | null;
} {
  const trimmed = raw.trim();
  if (!trimmed) {
    return { value: null, errorCode: 'chatIdEmpty' };
  }
  if (!/^-?\d+$/.test(trimmed)) {
    return { value: null, errorCode: 'chatIdFormat' };
  }
  const num = Number(trimmed);
  if (!Number.isSafeInteger(num) || num === 0) {
    return { value: null, errorCode: 'chatIdZero' };
  }
  return { value: num, errorCode: null };
}
