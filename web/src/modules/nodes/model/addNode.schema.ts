import { z } from 'zod';
import type { CreateNodeRequest } from '@/api/types';
import { validateAgentAddr, validateProviderMetaEntry, validateSafeName } from './nodeValidation';

export interface AddNodeFormValues {
  name: string;
  hostLabelBase: string;
  agentAddr: string;
  wgIp: string;
  publicIpv4: string;
  publicIpv6: string;
  publishIpv6: boolean;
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
  publishIpv6: false,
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
    publishIpv6: z.boolean(),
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

export function buildCreateNodePayload(values: AddNodeFormValues): CreateNodeRequest {
  const payload: CreateNodeRequest = {
    name: values.name.trim(),
    core_type: 'none',
    agent_addr: values.agentAddr.trim(),
    enabled: values.enabled,
    publish_ipv6: values.publishIpv6,
  };

  if (values.hostLabelBase.trim()) payload.host_label_base = values.hostLabelBase.trim();
  if (values.wgIp.trim()) payload.wg_ip = values.wgIp.trim();
  if (values.publicIpv4.trim()) payload.public_ipv4 = values.publicIpv4.trim();
  if (values.publicIpv6.trim()) payload.public_ipv6 = values.publicIpv6.trim();
  if (values.publicDomain.trim()) payload.public_domain = values.publicDomain.trim();

  if (/^\d+$/.test(values.ipProviderId.trim())) {
    payload.ip_provider_id = Number(values.ipProviderId.trim());
  }
  if (/^\d+$/.test(values.dnsProviderId.trim())) {
    payload.dns_provider_id = Number(values.dnsProviderId.trim());
  }
  const cleanIpMeta = cleanMetaRecord(values.ipProviderMeta);
  if (Object.keys(cleanIpMeta).length > 0) {
    payload.ip_provider_meta = cleanIpMeta;
  }
  const cleanDnsMeta = cleanMetaRecord(values.dnsProviderMeta);
  if (Object.keys(cleanDnsMeta).length > 0) {
    payload.dns_provider_meta = cleanDnsMeta;
  }

  return payload;
}
