import { describe, expect, it } from 'vitest';
import type { NodeDNSRecordChangeDTO } from '@/api/types';
import {
  resolveDnsSyncTtlDisplay,
  isCloudflareDnsKind,
  resolveNodeDnsSyncPreview,
  summarizeDnsSyncChanges,
} from './dnsSync';

describe('dnsSync model helpers', () => {
  it('prefers dns_meta.record_name over public_domain and respects publish_ipv6', () => {
    const skippedV6 = resolveNodeDnsSyncPreview({
      publicDomain: 'fallback.example.com',
      publicIpv4: '198.51.100.10',
      publicIpv6: '2001:db8::10',
      publishIpv6: false,
      dnsMeta: { record_name: 'custom.example.com', zone_id: 'z-1', ttl: '120', proxied: 'true' },
    });

    expect(skippedV6.ready).toBe(true);
    expect(skippedV6.domain).toBe('custom.example.com');
    expect(skippedV6.zoneId).toBe('z-1');
    expect(skippedV6.ipv6).toBe('');
    expect(skippedV6.ipv6Skipped).toBe(true);
    expect(skippedV6.proxied).toBe(true);
    expect(skippedV6.records).toEqual([{ type: 'A', name: 'custom.example.com', content: '198.51.100.10' }]);

    const withV6 = resolveNodeDnsSyncPreview({
      publicDomain: 'node.example.com',
      publicIpv4: '198.51.100.10',
      publicIpv6: '2001:db8::10',
      publishIpv6: true,
    });

    expect(withV6.ready).toBe(true);
    expect(withV6.ipv6Skipped).toBe(false);
    expect(withV6.records).toEqual([
      { type: 'A', name: 'node.example.com', content: '198.51.100.10' },
      { type: 'AAAA', name: 'node.example.com', content: '2001:db8::10' },
    ]);
  });

  it('reports disabled reasons for missing domain, missing IP, and unpublished IPv6-only nodes', () => {
    expect(
      resolveNodeDnsSyncPreview({
        publicDomain: '',
        publicIpv4: '198.51.100.10',
      }).disabledReasonKey,
    ).toBe('missingDomain');

    expect(
      resolveNodeDnsSyncPreview({
        publicDomain: 'node.example.com',
        publicIpv4: '',
        publicIpv6: '',
      }).disabledReasonKey,
    ).toBe('missingIp');

    const v6Hidden = resolveNodeDnsSyncPreview({
      publicDomain: 'node.example.com',
      publicIpv4: '',
      publicIpv6: '2001:db8::10',
      publishIpv6: false,
    });
    expect(v6Hidden.ready).toBe(false);
    expect(v6Hidden.disabledReasonKey).toBe('ipv6NotPublished');
    expect(v6Hidden.ipv6Skipped).toBe(true);
  });

  it('summarizes record change counts and formats TTL', () => {
    const changes: NodeDNSRecordChangeDTO[] = [
      {
        type: 'A',
        name: 'node.example.com',
        action: 'updated',
        zone_id: 'z-1',
        record_id: 'r-1',
        previous_content: '192.0.2.1',
        content: '198.51.100.1',
        ttl: 120,
        proxied: false,
      },
      {
        type: 'AAAA',
        name: 'node.example.com',
        action: 'created',
        zone_id: 'z-1',
        record_id: 'r-2',
        content: '2001:db8::1',
        ttl: 1,
        proxied: false,
      },
      {
        type: 'AAAA',
        name: 'alt.example.com',
        action: 'unchanged',
        zone_id: 'z-1',
        record_id: 'r-3',
        content: '2001:db8::2',
        ttl: 60,
        proxied: true,
      },
    ];

    expect(summarizeDnsSyncChanges(changes)).toEqual({
      total: 3,
      created: 1,
      updated: 1,
      unchanged: 1,
    });
    expect(resolveDnsSyncTtlDisplay(undefined)).toEqual({ kind: 'default' });
    expect(resolveDnsSyncTtlDisplay('')).toEqual({ kind: 'default' });
    expect(resolveDnsSyncTtlDisplay(0)).toEqual({ kind: 'default' });
    expect(resolveDnsSyncTtlDisplay(1)).toEqual({ kind: 'auto' });
    expect(resolveDnsSyncTtlDisplay('300', { isCloudflare: true, proxied: true })).toEqual({ kind: 'auto' });
    expect(resolveDnsSyncTtlDisplay('120')).toEqual({ kind: 'seconds', seconds: '120' });
    expect(resolveDnsSyncTtlDisplay('120', { isCloudflare: true, proxied: false })).toEqual({
      kind: 'seconds',
      seconds: '120',
    });
    expect(isCloudflareDnsKind('Cloudflare')).toBe(true);
    expect(isCloudflareDnsKind('custom-dns')).toBe(false);
  });
});
