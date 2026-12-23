import { describe, expect, it } from 'vitest';
import {
  createEmptyRuleDraft,
  toRoutingRuleConfig,
  validateRoutingProfileDraft,
} from '../model/routingProfileModel';

describe('routingProfileModel', () => {
  it('validates xray and haproxy rules strictly', () => {
    const validXray = {
      name: 'ru-split',
      coreType: 'xray' as const,
      description: 'desc',
      enabled: true,
      rules: [
        {
          ...createEmptyRuleDraft('xray'),
          action: 'gateway' as const,
          domainsText: 'geosite:category-ru, domain:example.com',
          ipsText: 'geoip:ru',
          gatewayId: '3',
        },
      ],
    };
    expect(validateRoutingProfileDraft(validXray)).toBeNull();
    expect(toRoutingRuleConfig('xray', validXray.rules[0]!)).toEqual({
      action: 'gateway',
      domains: ['geosite:category-ru', 'domain:example.com'],
      ips: ['geoip:ru'],
      gateway_id: 3,
    });

    expect(
      validateRoutingProfileDraft({
        ...validXray,
        rules: [{ ...validXray.rules[0]!, gatewayId: '' }],
      }),
    ).toBe('gateway');

    expect(
      validateRoutingProfileDraft({
        name: 'edge-ha',
        coreType: 'haproxy',
        description: '',
        enabled: true,
        rules: [{ ...createEmptyRuleDraft('haproxy'), action: 'backend', sniText: '', backendNodeId: '2' }],
      }),
    ).toBe('backend');

    const validHa = {
      name: 'edge-ha',
      coreType: 'haproxy' as const,
      description: '',
      enabled: true,
      rules: [
        {
          ...createEmptyRuleDraft('haproxy'),
          action: 'rate_limit' as const,
          rateLimitPerSec: '20',
          maxConn: '100',
          rateLimitWindowSec: '10',
        },
      ],
    };
    expect(validateRoutingProfileDraft(validHa)).toBeNull();
    expect(toRoutingRuleConfig('haproxy', validHa.rules[0]!)).toEqual({
      action: 'rate_limit',
      max_conn: 100,
      rate_limit_per_sec: 20,
      rate_limit_window_sec: 10,
    });

    const validSingbox = {
      name: 'sb-split',
      coreType: 'singbox' as const,
      description: 'sing-box 1.12+ rules',
      enabled: true,
      rules: [
        {
          ...createEmptyRuleDraft('singbox'),
          action: 'gateway' as const,
          domainsText: 'domain:example.com, keyword:stream',
          ipsText: 'geoip:private, 198.51.100.0/24',
          ruleSetsText: 'geosite-category-ads, geoip-private',
          gatewayId: '5',
        },
      ],
    };
    expect(validateRoutingProfileDraft(validSingbox)).toBeNull();
    expect(toRoutingRuleConfig('singbox', validSingbox.rules[0]!)).toEqual({
      action: 'gateway',
      domains: ['domain:example.com', 'keyword:stream'],
      ips: ['geoip:private', '198.51.100.0/24'],
      rule_sets: ['geosite-category-ads', 'geoip-private'],
      gateway_id: 5,
    });
    expect(
      validateRoutingProfileDraft({
        ...validSingbox,
        rules: [{ ...validSingbox.rules[0]!, gatewayId: '' }],
      }),
    ).toBe('gateway');
    // rule_sets are omitted when serializing Xray profiles.
    expect(
      toRoutingRuleConfig('xray', {
        ...createEmptyRuleDraft('xray'),
        domainsText: 'domain:example.com',
        ruleSetsText: 'custom-ads',
      }),
    ).toEqual({
      action: 'block',
      domains: ['domain:example.com'],
    });
  });
});
