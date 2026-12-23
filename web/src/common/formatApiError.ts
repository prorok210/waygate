export type ApiErrorLang = 'en' | 'ru';

export interface FormattedApiError {
  title: string;
  message: string;
  details: string[];
  displayCode?: string;
}

interface CodeSpec {
  titleEn: string;
  titleRu: string;
  keepCode: boolean;
}

const CODE_SPECS: Record<string, CodeSpec> = {
  // Technical HTTP codes: shown via clear localized titles instead of screaming raw codes.
  bad_request: {
    titleEn: 'Validation Error',
    titleRu: 'Ошибка проверки',
    keepCode: false,
  },
  validation_failed: {
    titleEn: 'Validation Failed',
    titleRu: 'Ошибка валидации',
    keepCode: false,
  },
  conflict: {
    titleEn: 'Resource Conflict',
    titleRu: 'Конфликт данных',
    keepCode: false,
  },
  not_found: {
    titleEn: 'Resource Not Found',
    titleRu: 'Ресурс не найден',
    keepCode: false,
  },
  unauthorized: {
    titleEn: 'Session Expired',
    titleRu: 'Требуется авторизация',
    keepCode: false,
  },
  forbidden: {
    titleEn: 'Access Denied',
    titleRu: 'Доступ запрещён',
    keepCode: false,
  },
  bad_gateway: {
    titleEn: 'Node Agent Unreachable',
    titleRu: 'Агент узла недоступен',
    keepCode: false,
  },
  service_unavailable: {
    titleEn: 'Service Unavailable',
    titleRu: 'Сервис временно недоступен',
    keepCode: false,
  },
  rate_limited: {
    titleEn: 'Too Many Requests',
    titleRu: 'Слишком много запросов',
    keepCode: false,
  },
  too_many_requests: {
    titleEn: 'Too Many Requests',
    titleRu: 'Слишком много запросов',
    keepCode: false,
  },
  internal_error: {
    titleEn: 'Internal Server Error',
    titleRu: 'Внутренняя ошибка сервера',
    keepCode: false,
  },
  payload_too_large: {
    titleEn: 'Payload Too Large',
    titleRu: 'Превышен размер запроса',
    keepCode: false,
  },
  agent_error: {
    titleEn: 'Agent Dry-Run Error',
    titleRu: 'Ошибка проверки на агенте',
    keepCode: false,
  },
  placeholder_url: {
    titleEn: 'Placeholder URL Configured',
    titleRu: 'Используется шаблонный URL',
    keepCode: false,
  },
  rollback: {
    titleEn: 'Automatic Rollback',
    titleRu: 'Автоматический откат',
    keepCode: false,
  },

  // Workbench guard & state codes: paired with clean localized title + subtle technical tag.
  secrets_revealed: {
    titleEn: 'Secrets Revealed in Session',
    titleRu: 'Секреты раскрыты в этой сессии',
    keepCode: true,
  },
  secrets_redacted: {
    titleEn: 'Secrets Masked',
    titleRu: 'Секреты скрыты',
    keepCode: true,
  },
  byte_budget_exceeded: {
    titleEn: 'Size Limit Exceeded',
    titleRu: 'Превышен лимит размера',
    keepCode: true,
  },
  apply_deferred: {
    titleEn: 'Saved Without Live Apply',
    titleRu: 'Сохранено без применения на узле',
    keepCode: true,
  },
  remote_update: {
    titleEn: 'Remote Status Updated',
    titleRu: 'Статус обновлён на сервере',
    keepCode: true,
  },
  empty_config_template: {
    titleEn: 'Empty Configuration Buffer',
    titleRu: 'Пустой буфер конфигурации',
    keepCode: true,
  },
  invalid_core_field_json: {
    titleEn: 'Invalid JSON in Core Fields',
    titleRu: 'Некорректный JSON в полях ядра',
    keepCode: true,
  },
  invalid_core_field_integer: {
    titleEn: 'Invalid Integer in Core Fields',
    titleRu: 'Некорректное число в полях ядра',
    keepCode: true,
  },
  legacy_template_mode: {
    titleEn: 'Legacy Template Mode',
    titleRu: 'Устаревший режим шаблона',
    keepCode: true,
  },
};

const GO_PREFIX_RE =
  /^(?:(?:sync|core|xray|handlers|server|agent|chain|node|config):\s*(?:node config validation failed:\s*)?(?:invalid raw config:\s*|invalid config:\s*)?)+/i;

function humanizeSingleMessage(raw: string, lang: ApiErrorLang): string {
  const cleaned = raw.replace(GO_PREFIX_RE, '').trim();
  const text = cleaned || raw.trim();
  const lower = text.toLowerCase();

  if (lower.includes('missing inbounds array')) {
    return lang === 'ru'
      ? 'В сыром JSON-конфиге Xray отсутствует обязательный массив "inbounds".'
      : 'Raw Xray JSON config is missing the required "inbounds" array.';
  }
  if (lower.includes('missing outbounds array')) {
    return lang === 'ru'
      ? 'В сыром JSON-конфиге Xray отсутствует обязательный массив "outbounds".'
      : 'Raw Xray JSON config is missing the required "outbounds" array.';
  }
  if (lower.includes('duplicate inbound tag')) {
    return lang === 'ru'
      ? `Обнаружен дублирующийся тег inbound (${text}).`
      : `Duplicate inbound tag detected (${text}).`;
  }
  if (lower.includes('invalid json')) {
    return lang === 'ru' ? `Синтаксическая ошибка JSON: ${text}.` : `JSON syntax error: ${text}.`;
  }
  if (lower.startsWith('agent dry-run:')) {
    const rest = text.slice('agent dry-run:'.length).trim();
    return lang === 'ru' ? `Пробный запуск агента: ${rest}` : `Agent dry-run: ${rest}`;
  }
  return text.charAt(0).toUpperCase() + text.slice(1);
}

/**
 * Normalizes backend Go error chains and HTTP/guard codes into clear localized UI copy.
 */
export function formatApiError(input: {
  code?: string;
  message: string;
  details?: readonly string[];
  lang: ApiErrorLang;
}): FormattedApiError {
  const { code, message, details = [], lang } = input;
  const trimmedCode = code?.trim();
  const spec = trimmedCode ? CODE_SPECS[trimmedCode.toLowerCase()] : undefined;

  const title = spec ? (lang === 'ru' ? spec.titleRu : spec.titleEn) : '';
  const displayCode = trimmedCode
    ? spec
      ? spec.keepCode
        ? trimmedCode
        : undefined
      : trimmedCode
    : undefined;

  const rawParts =
    details.length > 0
      ? [...details]
      : message
          .split(/\s+·\s+|\n+/)
          .map((part) => part.trim())
          .filter(Boolean);

  if (rawParts.length > 1) {
    const formattedDetails = rawParts.map((part) => humanizeSingleMessage(part, lang));
    return {
      title: title || (lang === 'ru' ? 'Обнаружены ошибки' : 'Issues Detected'),
      message:
        lang === 'ru'
          ? `Найдено проблем: ${formattedDetails.length}`
          : `${formattedDetails.length} validation issues detected`,
      details: formattedDetails,
      displayCode,
    };
  }

  const single = rawParts[0] ?? message;
  return {
    title,
    message: single ? humanizeSingleMessage(single, lang) : '',
    details: [],
    displayCode,
  };
}
