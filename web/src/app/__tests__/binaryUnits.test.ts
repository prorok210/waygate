import { describe, expect, it } from 'vitest';
import { formatBytes, formatBytesParts } from '@/common/format';
import { formatByteBudget } from '@/modules/node-config/model/configSyntax';
import { formatBytesCompact } from '@/modules/subscriptions/model/formatters';

describe('binary byte unit localization (EN/RU)', () => {
  it('formats EN binary IEC units consistently across formatters', () => {
    expect(formatBytesParts(2 * 1024 ** 3, 'en').unit).toBe('GiB');
    expect(formatBytes(2048, 'en')).toBe('2.0 KiB');
    expect(formatBytesCompact(5 * 1024 ** 3, 'en')).toBe('5.00 GiB');
    expect(formatByteBudget(2048, 65536, 'en')).toContain('KiB');
  });

  it('formats RU binary IEC units consistently across formatters', () => {
    expect(formatBytesParts(2 * 1024 ** 3, 'ru').unit).toBe('ГиБ');
    expect(formatBytes(2048, 'ru')).toBe('2.0 КиБ');
    expect(formatBytesCompact(5 * 1024 ** 3, 'ru')).toBe('5.00 ГиБ');
    expect(formatByteBudget(2048, 65536, 'ru')).toContain('КиБ');
  });
});
