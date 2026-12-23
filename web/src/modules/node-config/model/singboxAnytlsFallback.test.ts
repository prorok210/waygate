import { describe, expect, it } from 'vitest';
import type { TranslateFn } from '@/i18n';
import { validateAnytlsFallback } from './singboxAnytlsFallback';

const passthroughT = ((key: string, params?: Record<string, unknown>) =>
  params ? `${key}:${JSON.stringify(params)}` : key) as unknown as TranslateFn;

describe('singboxAnytlsFallback', () => {
  it('accepts empty or valid loopback fallback targets', () => {
    expect(validateAnytlsFallback('', '', 443, passthroughT)).toEqual({});
    expect(validateAnytlsFallback('127.0.0.1', '9480', 443, passthroughT)).toEqual({});
    expect(validateAnytlsFallback('::1', '9480', 443, passthroughT)).toEqual({});
  });

  it('rejects non-loopback hosts, reserved API ports, and listen port collisions', () => {
    expect(validateAnytlsFallback('198.51.100.5', '9480', 443, passthroughT).fallback_server).toBeDefined();
    expect(validateAnytlsFallback('example.com', '9480', 443, passthroughT).fallback_server).toBeDefined();
    expect(validateAnytlsFallback('127.0.0.1', '8090', 443, passthroughT).fallback_server_port).toBeDefined();
    expect(validateAnytlsFallback('127.0.0.1', '8091', 443, passthroughT).fallback_server_port).toBeDefined();
    expect(validateAnytlsFallback('127.0.0.1', '9090', 443, passthroughT).fallback_server_port).toBeDefined();
    expect(validateAnytlsFallback('127.0.0.1', '9223', 443, passthroughT).fallback_server_port).toBeDefined();
    expect(
      validateAnytlsFallback('127.0.0.1', '10085', 443, passthroughT).fallback_server_port,
    ).toBeDefined();
    expect(validateAnytlsFallback('127.0.0.1', '443', 443, passthroughT).fallback_server_port).toBeDefined();
  });
});
