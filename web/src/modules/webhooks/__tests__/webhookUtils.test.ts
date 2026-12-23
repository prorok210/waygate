import { describe, expect, it } from 'vitest';
import {
  ALL_WEBHOOK_EVENTS,
  formatPayloadPreview,
  getDeliveryBadgeVariant,
  validateWebhookForm,
  validateWebhookUrl,
} from '../model/webhookUtils';

describe('webhookUtils', () => {
  it('validates HTTPS webhook URLs and rejects insecure or credentialed URLs', () => {
    expect(validateWebhookUrl('https://hooks.example.com/waygate')).toBeNull();
    expect(validateWebhookUrl('https://hooks.example.com:8443/events?env=prod')).toBeNull();

    expect(validateWebhookUrl('')).toBe('urlRequired');
    expect(validateWebhookUrl('http://hooks.example.com/waygate')).toBe('urlHttps');
    expect(validateWebhookUrl('https://user:pass@hooks.example.com/waygate')).toBe('urlCredentials');
    expect(validateWebhookUrl('https://hooks.example.com/waygate#frag')).toBe('urlInvalid');
    expect(validateWebhookUrl('not-a-url')).toBe('urlInvalid');
  });

  it('validates create/edit webhook form drafts', () => {
    const invalid = validateWebhookForm({
      name: '  ',
      url: 'http://hooks.example.com/hook',
      timeoutSeconds: '0',
      enabled: true,
      events: [],
    });
    expect(invalid.payload).toBeNull();
    expect(invalid.errors).toEqual({
      name: 'nameRequired',
      url: 'urlHttps',
      timeout_seconds: 'timeoutRange',
      events: 'eventsRequired',
    });

    const valid = validateWebhookForm({
      name: ' ops-pager ',
      url: ' https://hooks.example.com/events ',
      timeoutSeconds: '12',
      enabled: false,
      events: ['node.offline', 'alert.fired', 'node.offline'],
    });
    expect(valid.errors).toEqual({});
    expect(valid.payload).toEqual({
      name: 'ops-pager',
      url: 'https://hooks.example.com/events',
      timeout_seconds: 12,
      enabled: false,
      events: ['node.offline', 'alert.fired'],
    });
    expect(ALL_WEBHOOK_EVENTS).toHaveLength(11);
  });

  it('maps delivery statuses to badge variants and pretty-prints JSON payloads', () => {
    expect(getDeliveryBadgeVariant('delivered')).toBe('active');
    expect(getDeliveryBadgeVariant('failed')).toBe('degraded');
    expect(getDeliveryBadgeVariant('dead')).toBe('failed');
    expect(getDeliveryBadgeVariant('pending')).toBe('muted');

    expect(formatPayloadPreview('{"ok":true}')).toBe('{\n  "ok": true\n}');
    expect(formatPayloadPreview('not-json')).toBe('not-json');
  });
});
