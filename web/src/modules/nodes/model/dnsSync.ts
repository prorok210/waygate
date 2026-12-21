import type { NodeDNSRecordChangeDTO } from '@/api/types';
import type { TranslateFn } from '@/i18n';
import { parseProxiedFlag } from './dnsConfig';

export type DnsSyncDisabledReasonKey = 'missingDomain' | 'missingIp' | 'ipv6NotPublished';

export type DnsSyncTtlDisplay = { kind: 'default' } | { kind: 'auto' } | { kind: 'seconds'; seconds: string };

export interface DnsSyncRecordTarget {
  type: 'A' | 'AAAA';
  name: string;
  content: string;
}

export interface NodeDnsSyncPreview {
  domain: string;
  zoneId: string;
  ipv4: string;
  ipv6: string;
  ipv6Skipped: boolean;
  ttl: string;
  proxied: boolean;
  records: DnsSyncRecordTarget[];
  ready: boolean;
  disabledReasonKey: DnsSyncDisabledReasonKey | null;
}

export interface DnsSyncSummaryCounts {
  total: number;
  created: number;
  updated: number;
  unchanged: number;
}

export function resolveNodeDnsSyncPreview(params: {
  publicDomain?: string | null;
  publicIpv4?: string | null;
  publicIpv6?: string | null;
  publishIpv6?: boolean;
  dnsMeta?: Record<string, string> | null;
}): NodeDnsSyncPreview {
  const meta = params.dnsMeta ?? {};
  const domain = (meta.record_name ?? '').trim() || (params.publicDomain ?? '').trim();
  const zoneId = (meta.zone_id ?? '').trim();
  const rawIpv4 = (params.publicIpv4 ?? '').trim();
  const rawIpv6 = (params.publicIpv6 ?? '').trim();
  const publishIpv6 = Boolean(params.publishIpv6);
  const ipv4 = rawIpv4;
  const ipv6 = publishIpv6 ? rawIpv6 : '';
  const ipv6Skipped = !publishIpv6 && rawIpv6 !== '';
  const ttl = (meta.ttl ?? '').trim();
  const proxied = parseProxiedFlag(meta.proxied);

  const records: DnsSyncRecordTarget[] = [];
  if (domain && ipv4) {
    records.push({ type: 'A', name: domain, content: ipv4 });
  }
  if (domain && ipv6) {
    records.push({ type: 'AAAA', name: domain, content: ipv6 });
  }

  let disabledReasonKey: DnsSyncDisabledReasonKey | null = null;
  if (!domain) {
    disabledReasonKey = 'missingDomain';
  } else if (!ipv4 && !ipv6) {
    disabledReasonKey = ipv6Skipped ? 'ipv6NotPublished' : 'missingIp';
  }

  return {
    domain,
    zoneId,
    ipv4,
    ipv6,
    ipv6Skipped,
    ttl,
    proxied,
    records,
    ready: disabledReasonKey === null,
    disabledReasonKey,
  };
}

export function summarizeDnsSyncChanges(
  changes: readonly NodeDNSRecordChangeDTO[] | undefined,
): DnsSyncSummaryCounts {
  const counts: DnsSyncSummaryCounts = {
    total: 0,
    created: 0,
    updated: 0,
    unchanged: 0,
  };
  if (!changes) return counts;
  for (const ch of changes) {
    counts.total += 1;
    if (ch.action === 'created') counts.created += 1;
    else if (ch.action === 'updated') counts.updated += 1;
    else counts.unchanged += 1;
  }
  return counts;
}

export function resolveDnsSyncTtlDisplay(
  ttl: number | string | undefined,
  opts?: { proxied?: boolean; isCloudflare?: boolean },
): DnsSyncTtlDisplay {
  if (opts?.isCloudflare && opts?.proxied) {
    return { kind: 'auto' };
  }
  const raw = typeof ttl === 'number' ? String(ttl) : (ttl ?? '').trim();
  if (!raw || raw === '0') return { kind: 'default' };
  if (raw === '1') return { kind: 'auto' };
  return { kind: 'seconds', seconds: raw };
}

export function formatDnsSyncTtlLabel(
  ttl: number | string | undefined,
  t: TranslateFn,
  opts?: { proxied?: boolean; isCloudflare?: boolean },
): string {
  const display = resolveDnsSyncTtlDisplay(ttl, opts);
  if (display.kind === 'auto') return t('nodes.addDrawer.dnsTtlAuto');
  if (display.kind === 'default') return t('nodes.addDrawer.dnsTtlDefault');
  return t('nodes.addDrawer.dnsTtlSeconds', { seconds: display.seconds });
}

export function isCloudflareDnsKind(kind?: string | null): boolean {
  return (kind ?? '').trim().toLowerCase() === 'cloudflare';
}
