import { describe, expect, it } from 'vitest';
import { formatApiError } from '../formatApiError';

describe('formatApiError', () => {
  it('hides screaming BAD_REQUEST badge and humanizes Go validation prefix chains', () => {
    const res = formatApiError({
      code: 'BAD_REQUEST',
      message: 'sync: node config validation failed: core: invalid raw config: missing inbounds array',
      lang: 'ru',
    });

    expect(res.title).toBe('Ошибка проверки');
    expect(res.displayCode).toBeUndefined();
    expect(res.message).toBe('В сыром JSON-конфиге Xray отсутствует обязательный массив "inbounds".');
    expect(res.details).toEqual([]);
  });

  it('splits multi-issue messages into structured bullet details', () => {
    const res = formatApiError({
      code: 'VALIDATION_FAILED',
      message: 'core: missing inbounds array · Agent dry-run: port 443 already in use',
      lang: 'en',
    });

    expect(res.title).toBe('Validation Failed');
    expect(res.displayCode).toBeUndefined();
    expect(res.message).toBe('2 validation issues detected');
    expect(res.details).toEqual([
      'Raw Xray JSON config is missing the required "inbounds" array.',
      'Agent dry-run: port 443 already in use',
    ]);
  });

  it('keeps workbench guard codes with localized titles', () => {
    const res = formatApiError({
      code: 'SECRETS_REVEALED',
      message: 'Secret-Reveal active.',
      lang: 'ru',
    });

    expect(res.title).toBe('Секреты раскрыты в этой сессии');
    expect(res.displayCode).toBe('SECRETS_REVEALED');
    expect(res.message).toBe('Secret-Reveal active.');
  });

  it('strips internal xray Go package prefix from sing-box validation errors', () => {
    const res = formatApiError({
      code: 'BAD_REQUEST',
      message:
        'sync: node config validation failed: xray: invalid singbox core_config_json: json: unknown field "short_ids"',
      lang: 'en',
    });

    expect(res.title).toBe('Validation Error');
    expect(res.message).toBe('Invalid singbox core_config_json: json: unknown field "short_ids"');
  });
});
