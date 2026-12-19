import { describe, expect, it } from 'vitest';
import type { TranslateFn } from '@/i18n';
import { draftFromSingboxInbound, singboxInboundFromDraft } from './singboxInboundDraft';
import {
  buildSingboxMasqueradeFromForm,
  formatSingboxMasqueradeSummary,
  masqueradeFormStateFromValue,
  validateSingboxMasqueradeForm,
  validateSingboxMasqueradeValue,
} from './singboxMasquerade';
import { validateSingboxConfig } from './singboxModel';

const passthroughT = ((key: string, params?: Record<string, unknown>) =>
  params ? `${key}:${JSON.stringify(params)}` : key) as unknown as TranslateFn;

describe('singboxMasquerade', () => {
  it('round-trips legacy proxy string, file:// string, and structured objects losslessly', () => {
    const cases = [
      { input: undefined, wantOut: undefined, wantSummary: '' },
      {
        input: 'https://example.com',
        wantOut: 'https://example.com',
        wantSummary: 'https://example.com',
      },
      {
        input: 'file:///var/lib/cover-site',
        wantOut: 'file:///var/lib/cover-site',
        wantSummary: 'file:///var/lib/cover-site',
      },
      {
        input: { type: 'file' as const, directory: '/var/lib/cover-site' },
        wantOut: { type: 'file', directory: '/var/lib/cover-site' },
        wantSummary: 'file:///var/lib/cover-site',
      },
      {
        input: { type: 'proxy' as const, url: 'https://example.com', rewrite_host: true },
        wantOut: { type: 'proxy', url: 'https://example.com', rewrite_host: true },
        wantSummary: 'https://example.com (rewrite_host)',
      },
      {
        input: { type: 'proxy' as const, url: 'https://example.com' },
        wantOut: { type: 'proxy', url: 'https://example.com' },
        wantSummary: 'https://example.com',
      },
      {
        input: {
          type: 'string' as const,
          status_code: 200,
          headers: { 'Content-Type': 'text/plain' },
          content: 'ok',
        },
        wantOut: {
          type: 'string',
          status_code: 200,
          headers: { 'Content-Type': 'text/plain' },
          content: 'ok',
        },
        wantSummary: 'string · HTTP 200',
      },
    ];

    for (const tc of cases) {
      const draft = draftFromSingboxInbound({
        tag: 'hy2-443',
        enabled: true,
        protocol: 'hysteria2',
        port: 443,
        security_mode: 'tls',
        tls_cert_file: '/etc/sing-box/cert.pem',
        tls_key_file: '/etc/sing-box/key.pem',
        masquerade: tc.input,
      });
      const out = singboxInboundFromDraft(draft);
      expect(out.masquerade).toEqual(tc.wantOut);
      expect(formatSingboxMasqueradeSummary(tc.input)).toBe(tc.wantSummary);
    }
  });

  it('normalizes pasted file:/// input and upgrades proxy mode when rewrite_host is enabled', () => {
    const fileState = masqueradeFormStateFromValue(undefined);
    expect(
      buildSingboxMasqueradeFromForm({
        ...fileState,
        masquerade_mode: 'file',
        masquerade_directory: 'file:///var/lib/cover-site',
      }),
    ).toBe('file:///var/lib/cover-site');

    expect(
      buildSingboxMasqueradeFromForm({
        ...fileState,
        masquerade_mode: 'proxy',
        masquerade_url: 'https://example.com',
        masquerade_rewrite_host: true,
      }),
    ).toEqual({
      type: 'proxy',
      url: 'https://example.com',
      rewrite_host: true,
    });
  });

  it('rejects traversal, relative paths, control chars, host authorities, and invalid structured fields', () => {
    const base = masqueradeFormStateFromValue(undefined);

    for (const badDir of [
      '',
      'var/lib/cover-site',
      '/var/lib/../etc',
      'file://localhost/var/lib/cover-site',
      'file:///var/lib/%2e%2e/etc',
      'file:///var/lib/cover-site?x=1',
      'file:///var/lib/cover;site',
      '/var/lib/cover\nsite',
    ]) {
      expect(
        validateSingboxMasqueradeForm(
          { ...base, masquerade_mode: 'file', masquerade_directory: badDir },
          passthroughT,
        ),
      ).toContain('validationMasqueradeDirectory');
    }

    for (const badUrl of ['', 'ftp://example.com', 'https://', 'https://example.com\nbad']) {
      expect(
        validateSingboxMasqueradeForm(
          { ...base, masquerade_mode: 'proxy', masquerade_url: badUrl },
          passthroughT,
        ),
      ).toContain('validationMasqueradeUrl');
    }

    expect(
      validateSingboxMasqueradeForm(
        { ...base, masquerade_mode: 'string', masquerade_status_code: '99' },
        passthroughT,
      ),
    ).toContain('validationMasqueradeStatusCode');

    expect(
      validateSingboxMasqueradeForm(
        { ...base, masquerade_mode: 'string', masquerade_headers_text: 'Bad Header: ok' },
        passthroughT,
      ),
    ).toContain('validationMasqueradeHeaders');

    expect(
      validateSingboxMasqueradeForm(
        { ...base, masquerade_mode: 'string', masquerade_content: 'bad\u0000body' },
        passthroughT,
      ),
    ).toContain('validationMasqueradeContent');

    expect(
      validateSingboxMasqueradeValue(
        { type: 'file', directory: '/var/lib/cover-site', url: 'https://example.com' },
        passthroughT,
      ),
    ).toContain('validationMasqueradeDirectory');

    expect(
      validateSingboxConfig(
        {
          client_inbounds: [
            {
              tag: 'hy2-443',
              protocol: 'hysteria2',
              port: 443,
              security_mode: 'tls',
              tls_cert_file: '/etc/sing-box/cert.pem',
              tls_key_file: '/etc/sing-box/key.pem',
              masquerade: 'file:///var/lib/../etc',
            },
          ],
        },
        passthroughT,
      ),
    ).toContain('validationMasqueradeDirectory');
  });
});
