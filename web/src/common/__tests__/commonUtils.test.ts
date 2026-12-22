import { describe, expect, it } from 'vitest';
import {
  formatBitsPerSec,
  formatBps,
  formatBytes,
  formatBytesAxisTick,
  formatBytesGiB,
  formatBytesParts,
  formatHostPort,
  formatRelativeTime,
  formatSignedUnitDelta,
  formatThroughputAxisTick,
  formatThroughputBitsPerSec,
  formatUptime,
  formatUtcTime,
  formatUtcTimestamp,
} from '../format';
import { parseStrictPort } from '../parsePort';
import { createQueryKeys } from '../queryKeys';
import { sanitizeSvgToDataUri } from '../sanitizeSvg';

describe('common/queryKeys', () => {
  it('builds strongly-typed scoped key tuples', () => {
    const nodes = createQueryKeys('nodes');
    expect(nodes.all).toEqual(['nodes']);
    expect(nodes.of('detail', 42)).toEqual(['nodes', 'detail', 42]);
    expect(nodes.of('list', { enabled: true })).toEqual(['nodes', 'list', { enabled: true }]);
  });
});

describe('common/format', () => {
  it('formats bits/s, bytes, GiB, uptime, UTC timestamps, and relative times', () => {
    expect(formatBitsPerSec(0).formatted).toBe('0.0 Mbps');
    expect(formatBitsPerSec(640).formatted).toBe('640 bps');
    expect(formatBitsPerSec(12_400).formatted).toBe('12.4 Kbps');
    expect(formatBitsPerSec(148_200_000).formatted).toBe('148.2 Mbps');
    expect(formatBitsPerSec(2_450_000_000).formatted).toBe('2.45 Gbps');

    expect(formatBytes(512)).toBe('512 B');
    expect(formatBytes(2048)).toBe('2.0 KiB');
    expect(formatBytes(2 * 1024 ** 3)).toBe('2.0 GiB');

    expect(formatBytesGiB(0)).toBe('0.0 GiB');
    expect(formatBytesGiB(0, { zeroLabel: '0 GiB' })).toBe('0 GiB');
    expect(formatBytesGiB(2 * 1024 ** 3, { highPrecisionUnderTen: true })).toBe('2.00 GiB');

    expect(formatBps(0)).toBe('0 Kbps');
    expect(formatBps(250_000)).toBe('2.0 Mbps');

    expect(formatThroughputBitsPerSec(0)).toBe('0 bps');
    expect(formatThroughputBitsPerSec(750)).toBe('750 bps');
    expect(formatThroughputBitsPerSec(320_000)).toBe('320.0 Kbps');
    expect(formatThroughputBitsPerSec(148_200_000)).toBe('148.2 Mbps');
    expect(formatThroughputBitsPerSec(1_500_000_000)).toBe('1.50 Gbps');

    expect(formatThroughputAxisTick(0, 1_000_000)).toBe('0');
    expect(formatThroughputAxisTick(500_000, 1_000_000)).toBe('0.5 Mbps');
    expect(formatThroughputAxisTick(500_000, 800_000)).toBe('500 Kbps');
    expect(formatThroughputAxisTick(800_000_000, 1_600_000_000)).toBe('0.80 Gbps');
    expect(formatThroughputAxisTick(1_600_000_000, 1_600_000_000)).toBe('1.60 Gbps');

    expect(formatBytesParts(512)).toEqual({ value: '512', unit: 'B', formatted: '512 B' });
    expect(formatBytesParts(512 * 1024 ** 2)).toEqual({ value: '512', unit: 'MiB', formatted: '512 MiB' });
    expect(formatBytesParts(2 * 1024 ** 3)).toEqual({ value: '2.0', unit: 'GiB', formatted: '2.0 GiB' });

    expect(formatBytesAxisTick(0, 4 * 1024 ** 3)).toBe('0');
    expect(formatBytesAxisTick(2 * 1024 ** 3, 4 * 1024 ** 3)).toBe('2.0 GiB');
    expect(formatBytesAxisTick(4 * 1024 ** 3, 4 * 1024 ** 3)).toBe('4.0 GiB');
    expect(formatBytesAxisTick(512 * 1024 ** 2, 2 * 1024 ** 3)).toBe('0.5 GiB');
    expect(formatBytesAxisTick(512 * 1024 ** 2, 768 * 1024 ** 2)).toBe('512 MiB');

    expect(formatSignedUnitDelta(32_200_000, formatThroughputBitsPerSec)).toBe('+32.2 Mbps');
    expect(formatSignedUnitDelta(-14_800_000, formatThroughputBitsPerSec)).toBe('-14.8 Mbps');
    expect(formatSignedUnitDelta(-0.0001, (v) => `${v.toFixed(1)}%`)).toBe('0.0%');
    expect(formatSignedUnitDelta(0, formatThroughputBitsPerSec)).toBe('0 bps');

    expect(formatUptime(-1)).toBe('—');
    expect(formatUptime(180)).toBe('3m');
    expect(formatUptime(7260)).toBe('2h 1m');
    expect(formatUptime(90_000)).toBe('1d 1h');
    expect(formatUptime(180, 'ru')).toBe('3м');
    expect(formatUptime(7260, 'ru')).toBe('2ч 1м');
    expect(formatUptime(90_000, 'ru')).toBe('1д 1ч');

    expect(formatUtcTime(1733074800)).toBe('17:40 UTC');
    expect(formatUtcTime(1733074805, true)).toBe('17:40:05 UTC');
    expect(formatUtcTimestamp('2026-12-01T12:34:56Z')).toBe('2026-12-01 12:34:56 UTC');
    expect(formatUtcTimestamp(null)).toBe('—');

    const now = Date.parse('2026-12-01T12:00:00Z');
    expect(formatRelativeTime('2026-12-01T11:59:55Z', now)).toBe('just now');
    expect(formatRelativeTime('2026-12-01T11:59:20Z', now)).toBe('40s ago');
    expect(formatRelativeTime('2026-12-01T11:45:00Z', now)).toBe('15m ago');
    expect(formatRelativeTime('2026-12-01T09:00:00Z', now)).toBe('3h ago');
    expect(formatRelativeTime('2026-11-29T12:00:00Z', now)).toBe('2d ago');
    expect(formatRelativeTime('2026-12-01T11:59:55Z', now, 'ru')).toBe('только что');
    expect(formatRelativeTime('2026-12-01T11:59:20Z', now, 'ru')).toBe('40с назад');
    expect(formatRelativeTime('2026-12-01T11:45:00Z', now, 'ru')).toBe('15м назад');
    expect(formatRelativeTime('2026-12-01T09:00:00Z', now, 'ru')).toBe('3ч назад');
    expect(formatRelativeTime('2026-11-29T12:00:00Z', now, 'ru')).toBe('2д назад');
  });

  it('formats host and port pairs per RFC 3986 without double-bracketing IPv6', () => {
    expect(formatHostPort('2001:db8::1', 443)).toBe('[2001:db8::1]:443');
    expect(formatHostPort('2001:db8::', 443)).toBe('[2001:db8::]:443');
    expect(formatHostPort('::1', 8080)).toBe('[::1]:8080');
    expect(formatHostPort(' [2001:db8::1] ', 443)).toBe('[2001:db8::1]:443');
    expect(formatHostPort('198.51.100.11', 443)).toBe('198.51.100.11:443');
    expect(formatHostPort('edge.example.com', 8443)).toBe('edge.example.com:8443');
    expect(formatHostPort('2001:db8::2', '8443')).toBe('[2001:db8::2]:8443');
    expect(formatHostPort('2001:db8::2', '')).toBe('2001:db8::2');
    expect(formatHostPort('2001:db8::2', null)).toBe('2001:db8::2');
    expect(formatHostPort('2001:db8::2', 0)).toBe('2001:db8::2');
    expect(formatHostPort('198.51.100.11', undefined)).toBe('198.51.100.11');
    expect(formatHostPort('', 443)).toBe('');
    expect(formatHostPort('   ', 443)).toBe('');
    expect(formatHostPort(null, 443)).toBe('');
    expect(formatHostPort(undefined, undefined)).toBe('');
  });
});

describe('common/parsePort', () => {
  it('validates strict unsigned integer ports with optional zero', () => {
    expect(parseStrictPort('443')).toEqual({ value: 443, error: null });
    expect(parseStrictPort('0', { allowZero: true })).toEqual({ value: 0, error: null });
    expect(parseStrictPort('0').value).toBeNull();
    expect(parseStrictPort('65536').value).toBeNull();
    expect(parseStrictPort('443a').value).toBeNull();
  });
});

describe('common/sanitizeSvg', () => {
  it('strips dangerous elements/attributes and preserves safe SVG paths', () => {
    const raw =
      '<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)" viewBox="0 0 10 10"><script>bad()</script><rect onclick="x()" width="4" height="4" /></svg>';
    const uri = sanitizeSvgToDataUri(raw);
    expect(uri).not.toBeNull();
    const decoded = decodeURIComponent(uri!.replace('data:image/svg+xml;charset=utf-8,', ''));
    expect(decoded).not.toContain('script');
    expect(decoded).not.toContain('onload');
    expect(decoded).not.toContain('onclick');
    expect(decoded).toContain('<rect');
  });
});
