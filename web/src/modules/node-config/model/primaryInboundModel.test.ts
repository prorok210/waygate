import { describe, expect, it } from 'vitest';
import type { TranslateFn } from '@/i18n';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import { validateInboundDraft } from './clientInboundsValidation';
import {
  applyPrimaryInboundDraftToCoreConfig,
  draftFromPrimaryCoreConfig,
  isPrimaryInboundEnabled,
  isPrimaryInboundStagedDiff,
  setPrimaryInboundEnabledConfig,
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
        draft: { ...baseDraft, behind_sni_mux: true, port: '2443' },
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

  it('uses effective primary listen port (443 when not behind SNI mux) and does not falsely reserve cover port on TLS/external nodes', () => {
    const cfgPublic443 = {
      client_transport: 'xhttp',
      security_mode: 'reality',
      exit_sni_mux: false,
      direct_port: 8443,
      transit_port: 8444,
      client_inbounds: [{ tag: 'alt-8443', port: 8443, transport: 'vision', enabled: true }],
    };
    const draft443 = draftFromPrimaryCoreConfig(cfgPublic443);
    expect(validatePrimaryInboundDraft({ draft: draft443, coreConfig: cfgPublic443, t })).toEqual({});

    const cfgTls = {
      client_transport: 'xhttp',
      security_mode: 'tls',
      tls_cert_file: '/etc/ssl/certs/waygate.pem',
      tls_key_file: '/etc/ssl/private/waygate.key',
      cover_tls_port: 9443,
      transit_port: 8444,
    };
    const tlsNamedDraft = {
      ...draftFromPrimaryCoreConfig(cfgTls),
      tag: 'ws-9443',
      port: '9443',
      transport: 'ws' as const,
      security_mode: 'tls' as const,
      behind_sni_mux: false,
    };
    expect(validateInboundDraft({ draft: tlsNamedDraft, coreConfig: cfgTls, t }).port).toBeUndefined();

    const cfgMux = {
      client_transport: 'xhttp',
      security_mode: 'reality',
      exit_sni_mux: true,
      direct_port: 8443,
      transit_port: 8444,
    };
    const muxNamedDraft = {
      ...draftFromPrimaryCoreConfig(cfgMux),
      tag: 'pub-443',
      port: '443',
      transport: 'vision' as const,
      security_mode: 'reality' as const,
      behind_sni_mux: false,
    };
    expect(validateInboundDraft({ draft: muxNamedDraft, coreConfig: cfgMux, t }).port).toContain(
      'inboundsErrPortSniMuxPublic443',
    );
  });

  it('supports managed_acme tls_cert_source and validates domain without custom PEM paths', () => {
    const baseCfg: Record<string, unknown> = {
      client_transport: 'xhttp',
      direct_port: 8443,
      transit_port: 8444,
      security_mode: 'tls',
      tls_cert_source: 'managed_acme',
      tls_acme_challenge: 'dns01',
      tls_sni: 'origin.example.com',
    };
    const draft = draftFromPrimaryCoreConfig(baseCfg, { ...MOCK_NODES[0]!, public_domain: '' });
    expect(draft.tls_cert_source).toBe('managed_acme');
    expect(draft.tls_acme_challenge).toBe('dns01');
    expect(validatePrimaryInboundDraft({ draft, coreConfig: baseCfg, t })).toEqual({});

    // Switching to managed_acme with missing domain and IP fails validation cleanly.
    const badDraft = { ...draft, tls_sni: '192.0.2.10' };
    const errs = validatePrimaryInboundDraft({
      draft: badDraft,
      coreConfig: baseCfg,
      node: { ...MOCK_NODES[0]!, public_domain: '' },
      t,
    });
    expect(errs.tls_sni).toContain('validationTlsAcmeDomainRequired');
    expect(errs.tls_cert_file).toBeUndefined();

    // Serialization preserves tls_cert_source and tls_acme_challenge.
    const serialized = applyPrimaryInboundDraftToCoreConfig(baseCfg, {
      ...draft,
      tls_acme_challenge: 'tls_alpn01',
    });
    expect(serialized.tls_cert_source).toBe('managed_acme');
    expect(serialized.tls_acme_challenge).toBe('tls_alpn01');

    // Zone ownership enforcement rejects domain outside owned dnsZones and missing dns_provider_id.
    const zones = [{ id: 'z1', name: 'example.com', status: 'active' }];
    const nodeWithProvider = { ...MOCK_NODES[0]!, public_domain: '', dns_provider_id: 2 };
    expect(
      validatePrimaryInboundDraft({
        draft: { ...draft, tls_sni: 'edge.example.com' },
        coreConfig: baseCfg,
        node: nodeWithProvider,
        dnsZones: zones,
        t,
      }),
    ).toEqual({});

    const outsideErrs = validatePrimaryInboundDraft({
      draft: { ...draft, tls_sni: 'evil.other.test' },
      coreConfig: baseCfg,
      node: nodeWithProvider,
      dnsZones: zones,
      t,
    });
    expect(outsideErrs.tls_sni).toContain('validationTlsAcmeDomainOutsideZones');

    const missingProvErrs = validatePrimaryInboundDraft({
      draft: { ...draft, tls_sni: 'edge.example.com' },
      coreConfig: baseCfg,
      node: { ...MOCK_NODES[0]!, public_domain: '', dns_provider_id: null },
      dnsZones: zones,
      t,
    });
    expect(missingProvErrs.tls_sni).toContain('validationTlsAcmeDnsProviderRequired');

    const badAlpnPortErrs = validatePrimaryInboundDraft({
      draft: { ...draft, tls_acme_challenge: 'tls_alpn01', tls_sni: 'edge.example.com', cdn_port: '8443' },
      coreConfig: baseCfg,
      node: nodeWithProvider,
      t,
    });
    expect(badAlpnPortErrs.cdn_port).toContain('validationTlsAlpnPort443Required');
  });

  it('toggles primary_inbound_enabled cleanly and detects staged disable/restore diffs', () => {
    const enabledCfg = { client_transport: 'xhttp', transit_transport: 'ws' };
    expect(isPrimaryInboundEnabled(enabledCfg)).toBe(true);

    const disabledCfg = setPrimaryInboundEnabledConfig(enabledCfg, false);
    expect(isPrimaryInboundEnabled(disabledCfg)).toBe(false);
    expect(disabledCfg.primary_inbound_enabled).toBe(false);
    expect(isPrimaryInboundStagedDiff(disabledCfg, enabledCfg)).toBe(true);
    expect(isPrimaryInboundStagedDiff(disabledCfg, disabledCfg)).toBe(false);

    const restoredCfg = setPrimaryInboundEnabledConfig(disabledCfg, true);
    expect(isPrimaryInboundEnabled(restoredCfg)).toBe(true);
    expect(restoredCfg).not.toHaveProperty('primary_inbound_enabled');
    expect(isPrimaryInboundStagedDiff(restoredCfg, disabledCfg)).toBe(true);
  });
});
