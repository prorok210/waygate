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
  });
});
