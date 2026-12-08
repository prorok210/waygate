import { screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { MOCK_NODES } from '@/app/mocks/fixtures';
import { MOCK_MIRRORS } from '@/app/mocks/mirrorStore';
import { mirrorsEn } from '@/i18n/locales/en/mirrors';
import { mirrorsRu } from '@/i18n/locales/ru/mirrors';
import { renderWithProviders } from '@/test/testUtils';
import {
  DEFAULT_MIRROR_SETTINGS,
  matchDomainToBoundZone,
  resolveEffectiveDefaultTlsMode,
  validateMirrorSettingsDraft,
} from '../model/mirrorSettings';
import {
  composeMirrorDomain,
  generateSubdomainLabel,
  isValidSubdomainLabel,
} from '../model/subdomainGenerator';
import {
  getMirrorCertExpiryStatus,
  isACMETLSMode,
  isShared443Mode,
  isValidMirrorDomain,
  nodeHasExitSniMux,
  parseMirrorPort,
  recommendedListenModeForNode,
  summarizeMirrorsByNode,
  validateMirrorForm,
  type MirrorFormValues,
} from '../model/mirrorValidation';
import { MirrorStatusBadge } from '../ui/MirrorStatusBadge';
import { NodeMirrorIndicator } from '../ui/NodeMirrorIndicator';

const MESSAGES = {
  nodeRequired: 'node required',
  domainRequired: 'domain required',
  domainInvalid: 'domain invalid',
  portRange: 'port range',
  alpnPort443: 'alpn port 443',
  acmeEmailInvalid: 'acme email invalid',
  dnsProviderRequired: 'dns provider required',
  dnsProviderTxtUnsupported: 'dns provider txt unsupported',
  certRequired: 'cert required',
  keyRequired: 'key required',
  certPairRequired: 'cert pair required',
};

function makeValues(overrides: Partial<MirrorFormValues> = {}): MirrorFormValues {
  return {
    node_id: '4',
    domain_mode: 'manual',
    selected_zone_key: '',
    subdomain: '',
    dns_zone_id: '',
    dns_zone_name: '',
    domain: 'sub.example.com',
    listen_mode: 'dedicated_port',
    listen_port: '2096',
    tls_mode: 'custom_pem',
    acme_provider: 'letsencrypt',
    acme_email: '',
    dns_provider_id: '',
    auto_dns: false,
    dns_proxied: false,
    cert_pem: 'CERT_PEM',
    key_pem: 'KEY_PEM',
    replaceCert: true,
    enabled: true,
    ...overrides,
  };
}

describe('mirrorValidation', () => {
  it('validates FQDN hostnames and rejects URLs, spaces, and IPv4 literals', () => {
    expect(isValidMirrorDomain('sub.example.com')).toBe(true);
    expect(isValidMirrorDomain('a-1.cdn.example.org.')).toBe(true);
    expect(isValidMirrorDomain('')).toBe(false);
    expect(isValidMirrorDomain('localhost')).toBe(false);
    expect(isValidMirrorDomain('203.0.113.10')).toBe(false);
    expect(isValidMirrorDomain('https://sub.example.com')).toBe(false);
    expect(isValidMirrorDomain('sub.example.com:2096')).toBe(false);
    expect(isValidMirrorDomain('bad domain.example.com')).toBe(false);
  });

  it('parses mirror ports strictly within 1..65535', () => {
    expect(parseMirrorPort('2096')).toBe(2096);
    expect(parseMirrorPort('443')).toBe(443);
    expect(parseMirrorPort('65535')).toBe(65535);
    expect(parseMirrorPort('0')).toBeNull();
    expect(parseMirrorPort('65536')).toBeNull();
    expect(parseMirrorPort('-1')).toBeNull();
    expect(parseMirrorPort('84a')).toBeNull();
  });

  it('validates create and edit form modes cleanly', () => {
    expect(validateMirrorForm(makeValues(), false, MESSAGES)).toEqual({});

    expect(
      validateMirrorForm(
        makeValues({
          node_id: '',
          domain: '198.51.100.1',
          listen_port: '70000',
          cert_pem: '',
          key_pem: '',
        }),
        false,
        MESSAGES,
      ),
    ).toEqual({
      node_id: MESSAGES.nodeRequired,
      domain: MESSAGES.domainInvalid,
      listen_port: MESSAGES.portRange,
      cert_pem: MESSAGES.certRequired,
      key_pem: MESSAGES.keyRequired,
    });

    // Editing without replacing certificate allows empty cert/key fields
    expect(
      validateMirrorForm(
        makeValues({
          cert_pem: '',
          key_pem: '',
          replaceCert: false,
        }),
        true,
        MESSAGES,
      ),
    ).toEqual({});

    // Providing only one side of cert/key when replaceCert is false requires pair
    expect(
      validateMirrorForm(
        makeValues({
          cert_pem: 'ONLY_CERT',
          key_pem: '',
          replaceCert: false,
        }),
        true,
        MESSAGES,
      ),
    ).toEqual({
      cert_pem: MESSAGES.certPairRequired,
      key_pem: MESSAGES.certPairRequired,
    });
  });

  it('validates ACME DNS-01, ACME TLS-ALPN-01, Auto-DNS, and email rules', () => {
    expect(isACMETLSMode('custom_pem')).toBe(false);
    expect(isACMETLSMode('acme_dns01')).toBe(true);
    expect(isACMETLSMode('acme_alpn01')).toBe(true);

    // acme_dns01 skips PEM requirement but requires TXT-capable DNS provider
    expect(
      validateMirrorForm(
        makeValues({ tls_mode: 'acme_dns01', cert_pem: '', key_pem: '', dns_provider_id: '2' }),
        false,
        MESSAGES,
        { dnsProviderSupportsTxt: true },
      ),
    ).toEqual({});

    expect(
      validateMirrorForm(
        makeValues({ tls_mode: 'acme_dns01', cert_pem: '', key_pem: '', dns_provider_id: '' }),
        false,
        MESSAGES,
      ),
    ).toEqual({ dns_provider_id: MESSAGES.dnsProviderRequired });

    expect(
      validateMirrorForm(
        makeValues({ tls_mode: 'acme_dns01', cert_pem: '', key_pem: '', dns_provider_id: '2' }),
        false,
        MESSAGES,
        { dnsProviderSupportsTxt: false },
      ),
    ).toEqual({ dns_provider_id: MESSAGES.dnsProviderTxtUnsupported });

    // acme_alpn01 requires listen_port 443 and allows empty DNS provider and PEM
    expect(
      validateMirrorForm(
        makeValues({ tls_mode: 'acme_alpn01', listen_port: '2096', cert_pem: '', key_pem: '' }),
        false,
        MESSAGES,
      ),
    ).toEqual({ listen_port: MESSAGES.alpnPort443 });

    expect(
      validateMirrorForm(
        makeValues({ tls_mode: 'acme_alpn01', listen_port: '443', cert_pem: '', key_pem: '' }),
        false,
        MESSAGES,
      ),
    ).toEqual({});

    // Auto-DNS requires dns_provider_id and checks invalid ACME email format
    expect(
      validateMirrorForm(
        makeValues({
          tls_mode: 'acme_alpn01',
          listen_port: '443',
          cert_pem: '',
          key_pem: '',
          acme_email: 'not-an-email',
          auto_dns: true,
        }),
        false,
        MESSAGES,
      ),
    ).toEqual({
      acme_email: MESSAGES.acmeEmailInvalid,
      dns_provider_id: MESSAGES.dnsProviderRequired,
    });
  });

  it('computes certificate expiry threshold and summarizes mirrors by node ID accurately', () => {
    const now = Date.parse('2026-12-01T00:00:00Z');
    expect(getMirrorCertExpiryStatus(undefined, now)).toEqual({ daysLeft: null, level: 'none' });
    expect(getMirrorCertExpiryStatus('2026-11-30T23:59:00Z', now)).toEqual({ daysLeft: 0, level: 'expired' });
    expect(getMirrorCertExpiryStatus('2026-12-06T00:00:00Z', now)).toEqual({
      daysLeft: 5,
      level: 'expiring',
    });
    expect(getMirrorCertExpiryStatus('2027-01-15T00:00:00Z', now)).toEqual({ daysLeft: 45, level: 'ok' });

    const summary = summarizeMirrorsByNode(MOCK_MIRRORS);
    expect(summary[4]).toEqual({
      total: 2,
      active: 1,
      degraded: 1,
      error: 0,
      expiringSoon: 0,
      urls: ['https://sub-fi.example.com', 'https://backup-fi.example.com'],
    });
    expect(summary[99]).toBeUndefined();
  });
});

describe('Mirror status badges and table indicator', () => {
  it('renders localized status labels for each mirror status', () => {
    renderWithProviders(
      <div>
        <MirrorStatusBadge status="active" />
        <MirrorStatusBadge status="provisioning" />
        <MirrorStatusBadge status="degraded" />
        <MirrorStatusBadge status="error" />
        <MirrorStatusBadge status="disabled" />
      </div>,
    );
    expect(screen.getByText('Active')).toBeInTheDocument();
    expect(screen.getByText('Provisioning')).toBeInTheDocument();
    expect(screen.getByText('Degraded')).toBeInTheDocument();
    expect(screen.getByText('Error')).toBeInTheDocument();
    expect(screen.getByText('Disabled')).toBeInTheDocument();
  });

  it('renders NodeMirrorIndicator only when summary has mirrors and marks expiring certs with warn tone', () => {
    const summary = summarizeMirrorsByNode(MOCK_MIRRORS);
    const { rerender } = renderWithProviders(<NodeMirrorIndicator summary={undefined} />);
    expect(screen.queryByTestId('node-mirror-indicator')).not.toBeInTheDocument();

    rerender(<NodeMirrorIndicator summary={summary[4]} />);
    const pill = screen.getByTestId('node-mirror-indicator');
    expect(pill).toHaveTextContent('1/2');

    rerender(
      <NodeMirrorIndicator
        summary={{
          total: 1,
          active: 1,
          degraded: 0,
          error: 0,
          expiringSoon: 1,
          urls: ['https://a.example.com'],
        }}
      />,
    );
    expect(screen.getByTestId('node-mirror-indicator').className).toContain('text-warn');
  });

  it('recommends Stage 3 listen modes by node core_type and exit_sni_mux', () => {
    expect(isShared443Mode('agent_sni_mux')).toBe(true);
    expect(isShared443Mode('haproxy_sni')).toBe(true);
    expect(isShared443Mode('dedicated_port')).toBe(false);

    const xrayMux = { ...MOCK_NODES[0]!, core_type: 'xray' as const, exit_sni_mux: true };
    const xrayDirect = {
      ...MOCK_NODES[2]!,
      core_type: 'xray' as const,
      exit_sni_mux: false,
      behind_sni_mux: false,
    };
    const haproxy = { ...MOCK_NODES[1]!, core_type: 'haproxy' as const };
    const none = { ...MOCK_NODES[3]!, core_type: 'none' as const };

    expect(nodeHasExitSniMux(xrayMux)).toBe(true);
    expect(nodeHasExitSniMux(xrayDirect)).toBe(false);
    expect(recommendedListenModeForNode(xrayMux)).toEqual({
      listen_mode: 'agent_sni_mux',
      listen_port: '443',
    });
    expect(recommendedListenModeForNode(xrayDirect)).toEqual({
      listen_mode: 'dedicated_port',
      listen_port: '8443',
    });
    expect(recommendedListenModeForNode(haproxy)).toEqual({ listen_mode: 'haproxy_sni', listen_port: '443' });
    expect(recommendedListenModeForNode(none)).toEqual({
      listen_mode: 'agent_sni_mux',
      listen_port: '443',
    });

    expect(
      validateMirrorForm(makeValues({ listen_mode: 'agent_sni_mux', listen_port: '2096' }), false, {
        ...MESSAGES,
        sharedModePort443: 'Must be 443',
      }),
    ).toEqual({ listen_port: 'Must be 443' });
  });
});

describe('Subdomain word generator, mirror settings, and copy hygiene', () => {
  it('generates readable word-based subdomains and avoids collisions', () => {
    const pair = generateSubdomainLabel({ strategy: 'word_pair', rng: () => 0 });
    expect(pair).toMatch(/^[a-z]+-[a-z]+$/);
    expect(isValidSubdomainLabel(pair)).toBe(true);

    const nextPair = generateSubdomainLabel({
      strategy: 'word_pair',
      zoneName: 'example.com',
      existingDomains: [composeMirrorDomain(pair, 'example.com')],
      excludeLabel: pair,
    });
    expect(nextPair).not.toBe(pair);
    expect(isValidSubdomainLabel(nextPair)).toBe(true);

    const wordNum = generateSubdomainLabel({ strategy: 'word_number', rng: () => 0.25 });
    expect(wordNum).toMatch(/^[a-z]+-\d{2}$/);

    const prefixWord = generateSubdomainLabel({
      strategy: 'prefix_word',
      prefix: 'cdn',
      rng: () => 0.1,
    });
    expect(prefixWord).toMatch(/^cdn-[a-z]+$/);
  });

  it('validates mirror settings drafts and matches domains to bound zones', () => {
    const badPrefix = validateMirrorSettingsDraft({
      ...DEFAULT_MIRROR_SETTINGS,
      subdomain_strategy: 'prefix_word',
      subdomain_prefix: '',
      default_acme_email: 'invalid-email',
    });
    expect(badPrefix.payload).toBeNull();
    expect(badPrefix.errors).toEqual({
      subdomain_prefix: 'prefixRequired',
      default_acme_email: 'invalidEmail',
    });

    const zones = [
      {
        dns_provider_id: 2,
        zone_id: 'z-1',
        zone_name: 'example.com',
        is_default: true,
        can_manage_txt: true,
      },
      {
        dns_provider_id: 2,
        zone_id: 'z-2',
        zone_name: 'edge.example.com',
        is_default: false,
        can_manage_txt: true,
      },
    ];
    const matched = matchDomainToBoundZone('amber-brook.edge.example.com', zones);
    expect(matched?.zone.zone_id).toBe('z-2');
    expect(matched?.subdomain).toBe('amber-brook');

    expect(
      resolveEffectiveDefaultTlsMode('auto', {
        hasBoundZone: true,
        zoneCanManageTxt: true,
        listenPort: 2096,
        dnsProxied: false,
      }),
    ).toBe('acme_dns01');
  });

  it('keeps internal yamux protocol jargon out of EN and RU mirror copy', () => {
    expect(JSON.stringify(mirrorsEn)).not.toMatch(/yamux/i);
    expect(JSON.stringify(mirrorsRu)).not.toMatch(/yamux/i);
  });
});
