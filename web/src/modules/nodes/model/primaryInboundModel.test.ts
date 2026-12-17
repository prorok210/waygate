import { describe, expect, it } from 'vitest';
import type { TranslateFn } from '@/i18n';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import {
  applyPrimaryInboundDraftToCoreConfig,
  draftFromPrimaryCoreConfig,
  isPrimaryInboundStagedDiff,
  validatePrimaryInboundDraft,
} from './primaryInboundModel';

const t: TranslateFn = ((key: string, params?: Record<string, unknown>) =>
  params ? `${key}:${JSON.stringify(params)}` : key) as TranslateFn;

describe('primaryInboundModel', () => {
  it('round-trips primary inbound fields while preserving transit, named inbounds, and keepalive/routing keys', () => {
    const initial: Record<string, unknown> = {
      client_transport: 'xhttp',
      transit_transport: 'vision',
      direct_port: 8443,
      transit_port: 8444,
      cover_tls_port: 9443,
      security_mode: 'reality',
      reality_sni: 'core-de-02.example.com',
      exit_sni_mux: true,
      sockopt: { tcp_fast_open: true, tcp_keep_alive_interval: 30, accept_proxy_protocol: false },
      xmux: { h_keep_alive_period: 30 },
      client_inbounds: [{ tag: 'vision-2443', port: 2443, transport: 'vision', enabled: true }],
    };

    const draft = draftFromPrimaryCoreConfig(initial, MOCK_NODES[0]);
    expect(draft.transport).toBe('xhttp');
    expect(draft.port).toBe('8443');
    expect(draft.behind_sni_mux).toBe(true);
    expect(draft.accept_proxy_mode).toBe('off');

    const updated = applyPrimaryInboundDraftToCoreConfig(initial, {
      ...draft,
      transport: 'vision',
      port: '8445',
      accept_proxy_mode: 'on',
      behind_sni_mux: false,
    });

    expect(updated.client_transport).toBe('vision');
    expect(updated.direct_port).toBe(8445);
    expect(updated.exit_sni_mux).toBe(false);
    expect((updated.sockopt as Record<string, unknown>).accept_proxy_protocol).toBe(true);
    expect((updated.sockopt as Record<string, unknown>).tcp_fast_open).toBe(true);
    expect(updated.transit_transport).toBe('vision');
    expect(updated.transit_port).toBe(8444);
    expect(updated.client_inbounds).toEqual(initial.client_inbounds);
    expect(isPrimaryInboundStagedDiff(updated, initial, MOCK_NODES[0])).toBe(true);
    expect(isPrimaryInboundStagedDiff(initial, initial, MOCK_NODES[0])).toBe(false);
  });

  it('validates primary port collisions, vision+none incompatibility, and TLS cert requirements', () => {
    const coreConfig: Record<string, unknown> = {
      direct_port: 8443,
      transit_port: 8444,
      cover_tls_port: 9443,
      client_inbounds: [{ tag: 'vision-2443', port: 2443, transport: 'vision', enabled: true }],
    };
    const baseDraft = draftFromPrimaryCoreConfig(coreConfig);

    expect(
      validatePrimaryInboundDraft({
        draft: { ...baseDraft, port: '2443' },
        coreConfig,
        t,
      }).port,
    ).toContain('inboundsErrPortDuplicate');

    expect(
      validatePrimaryInboundDraft({
        draft: { ...baseDraft, port: '8444' },
        coreConfig,
        t,
      }).port,
    ).toContain('inboundsErrPortTransit');

    expect(
      validatePrimaryInboundDraft({
        draft: { ...baseDraft, security_mode: 'none', transport: 'vision' },
        coreConfig,
        t,
      }).transport,
    ).toContain('validationNoneVisionIncompatible');

    const tlsErrors = validatePrimaryInboundDraft({
      draft: { ...baseDraft, security_mode: 'tls', tls_cert_file: '', tls_key_file: '' },
      coreConfig,
      t,
    });
    expect(tlsErrors.tls_cert_file).toContain('validationTlsCertRequired');
    expect(tlsErrors.tls_key_file).toContain('validationTlsKeyRequired');
  });
});
