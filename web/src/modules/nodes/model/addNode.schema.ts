import { z } from 'zod';
import type { CreateNodeJoinTokenRequest, CreateNodeRequest } from '@/api/types';
import type { TranslateFn } from '@/i18n';
import { validateAgentAddr, validateProviderMetaEntry, validateSafeName } from './nodeValidation';

export interface AddNodeFormValues {
  name: string;
  hostLabelBase: string;
  agentAddr: string;
  wgIp: string;
  publicIpv4: string;
  publicIpv6: string;
  publicDomain: string;
  enabled: boolean;
  ipProviderId: string;
  dnsProviderId: string;
  ipProviderMeta: Record<string, string>;
  dnsProviderMeta: Record<string, string>;
}

export const ADD_NODE_DEFAULT_VALUES: AddNodeFormValues = {
  name: '',
  hostLabelBase: '',
  agentAddr: '',
  wgIp: '',
  publicIpv4: '',
  publicIpv6: '',
  publicDomain: '',
  enabled: true,
  ipProviderId: '',
  dnsProviderId: '',
  ipProviderMeta: {},
  dnsProviderMeta: {},
};

export const addNodeFormSchema = z
  .object({
    name: z.string(),
    hostLabelBase: z.string(),
    agentAddr: z.string(),
    wgIp: z.string(),
    publicIpv4: z.string(),
    publicIpv6: z.string(),
    publicDomain: z.string(),
    enabled: z.boolean(),
    ipProviderId: z.string(),
    dnsProviderId: z.string(),
    ipProviderMeta: z.record(z.string(), z.string()),
    dnsProviderMeta: z.record(z.string(), z.string()),
  })
  .superRefine((values, ctx) => {
    const nameErr = validateSafeName(values.name);
    if (nameErr) {
      ctx.addIssue({ code: 'custom', path: ['name'], message: nameErr });
    }

    const agentErr = validateAgentAddr(values.agentAddr);
    if (agentErr) {
      ctx.addIssue({ code: 'custom', path: ['agentAddr'], message: agentErr });
    }

    for (const [k, v] of Object.entries(values.ipProviderMeta)) {
      const err = validateProviderMetaEntry(k, v);
      if (err) {
        ctx.addIssue({ code: 'custom', path: ['ipProviderMeta'], message: err });
        break;
      }
    }

    for (const [k, v] of Object.entries(values.dnsProviderMeta)) {
      const err = validateProviderMetaEntry(k, v);
      if (err) {
        ctx.addIssue({ code: 'custom', path: ['dnsProviderMeta'], message: err });
        break;
      }
    }
  });

function cleanMetaRecord(raw: Record<string, string>): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(raw)) {
    const tk = k.trim();
    const tv = v.trim();
    if (tk && tv) out[tk] = tv;
  }
  return out;
}

interface ProviderBindingPayloadFields {
  host_label_base?: string;
  public_domain?: string;
  public_ipv4?: string;
  public_ipv6?: string;
  ip_provider_id?: number | null;
  dns_provider_id?: number | null;
  ip_provider_meta?: Record<string, string> | null;
  dns_provider_meta?: Record<string, string> | null;
}

function applySharedNodePresetsToPayload(
  values: AddNodeFormValues,
  target: ProviderBindingPayloadFields,
): void {
  if (values.hostLabelBase.trim()) target.host_label_base = values.hostLabelBase.trim();
  if (values.publicDomain.trim()) target.public_domain = values.publicDomain.trim();
  if (values.publicIpv4.trim()) target.public_ipv4 = values.publicIpv4.trim();
  if (values.publicIpv6.trim()) target.public_ipv6 = values.publicIpv6.trim();

  if (/^\d+$/.test(values.ipProviderId.trim())) {
    target.ip_provider_id = Number(values.ipProviderId.trim());
  }
  if (/^\d+$/.test(values.dnsProviderId.trim())) {
    target.dns_provider_id = Number(values.dnsProviderId.trim());
  }
  const cleanIpMeta = cleanMetaRecord(values.ipProviderMeta);
  if (Object.keys(cleanIpMeta).length > 0) {
    target.ip_provider_meta = cleanIpMeta;
  }
  const cleanDnsMeta = cleanMetaRecord(values.dnsProviderMeta);
  if (Object.keys(cleanDnsMeta).length > 0) {
    target.dns_provider_meta = cleanDnsMeta;
  }
}

export function buildCreateNodePayload(values: AddNodeFormValues): CreateNodeRequest {
  const payload: CreateNodeRequest = {
    name: values.name.trim(),
    core_type: 'none',
    agent_addr: values.agentAddr.trim(),
    enabled: values.enabled,
  };

  if (values.wgIp.trim()) payload.wg_ip = values.wgIp.trim();
  applySharedNodePresetsToPayload(values, payload);
  return payload;
}

export function buildCreateJoinTokenPayload(
  values: AddNodeFormValues,
): Omit<CreateNodeJoinTokenRequest, 'ttl_minutes'> {
  const payload: Omit<CreateNodeJoinTokenRequest, 'ttl_minutes'> = {
    enabled: values.enabled,
  };

  if (values.name.trim()) payload.node_name = values.name.trim();
  applySharedNodePresetsToPayload(values, payload);
  return payload;
}

export interface NodePresetSummaryEntry {
  kind: 'label' | 'domain' | 'ipv4' | 'ipv6' | 'vm' | 'vmServer' | 'dns' | 'dnsRecord' | 'disabled';
  value?: string;
  secondary?: string;
}

export function buildNodePresetSummaryEntries(
  values: AddNodeFormValues,
  ctx: {
    ipProviderName?: string;
    matchedServerName?: string;
    dnsProviderName?: string;
  },
): NodePresetSummaryEntry[] {
  const entries: NodePresetSummaryEntry[] = [];
  if (values.hostLabelBase.trim()) {
    entries.push({ kind: 'label', value: values.hostLabelBase.trim() });
  }
  const dnsRecord = ctx.dnsProviderName ? (values.dnsProviderMeta.record_name ?? '').trim() : '';
  const publicDomain = values.publicDomain.trim();
  if (publicDomain && publicDomain.toLowerCase() !== dnsRecord.toLowerCase()) {
    entries.push({ kind: 'domain', value: publicDomain });
  }
  const hasSelectedVm = Boolean(ctx.ipProviderName && (values.ipProviderMeta.server_id ?? '').trim());
  if (!hasSelectedVm && values.publicIpv4.trim()) {
    entries.push({ kind: 'ipv4', value: values.publicIpv4.trim() });
  }
  if (!hasSelectedVm && values.publicIpv6.trim()) {
    entries.push({ kind: 'ipv6', value: values.publicIpv6.trim() });
  }
  if (ctx.ipProviderName) {
    const srvId = (values.ipProviderMeta.server_id ?? '').trim();
    if (srvId) {
      entries.push({
        kind: 'vmServer',
        value: ctx.ipProviderName,
        secondary: ctx.matchedServerName ?? srvId,
      });
    } else {
      entries.push({ kind: 'vm', value: ctx.ipProviderName });
    }
  }
  if (ctx.dnsProviderName) {
    if (dnsRecord) {
      entries.push({ kind: 'dnsRecord', value: dnsRecord });
    } else {
      entries.push({ kind: 'dns', value: ctx.dnsProviderName });
    }
  }
  if (!values.enabled) {
    entries.push({ kind: 'disabled' });
  }
  return entries;
}

export function formatNodePresetSummaryEntry(entry: NodePresetSummaryEntry, t: TranslateFn): string {
  switch (entry.kind) {
    case 'label':
      return t('nodes.addDrawer.reversePresetHostLabel', { label: entry.value ?? '' });
    case 'domain':
      return t('nodes.addDrawer.reversePresetDomain', { domain: entry.value ?? '' });
    case 'ipv4':
      return t('nodes.addDrawer.reversePresetIpv4', { ip: entry.value ?? '' });
    case 'ipv6':
      return t('nodes.addDrawer.reversePresetIpv6', { ip: entry.value ?? '' });
    case 'vmServer':
      return t('nodes.addDrawer.reversePresetVmWithServer', {
        provider: entry.value ?? '',
        server: entry.secondary ?? '',
      });
    case 'vm':
      return t('nodes.addDrawer.reversePresetVm', { provider: entry.value ?? '' });
    case 'dnsRecord':
      return t('nodes.addDrawer.reversePresetDnsWithRecord', { record: entry.value ?? '' });
    case 'dns':
      return t('nodes.addDrawer.reversePresetDns', { provider: entry.value ?? '' });
    case 'disabled':
      return t('nodes.addDrawer.reversePresetDisabled');
  }
}
