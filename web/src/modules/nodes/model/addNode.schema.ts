import { z } from 'zod';
import type { ClientTransport, CreateNodeRequest, RealityMode, TransitTransport } from '@/api/types';
import { parseStrictPort } from '@/common/parsePort';
import {
  validateAgentAddr,
  validateProviderMetaEntry,
  validateSafeName,
  validateShortId,
} from './nodeValidation';

export const EXTERNAL_DEST_REQUIRED_CODE = 'externalDestRequired';

export interface AddNodeFormValues {
  name: string;
  hostLabelBase: string;
  coreType: 'xray' | 'haproxy';
  agentAddr: string;
  wgIp: string;
  publicIpv4: string;
  publicIpv6: string;
  publishIpv6: boolean;
  publicDomain: string;
  directPort: string;
  transitPort: string;
  coverTlsPort: string;
  behindSniMux: boolean;
  enabled: boolean;
  clientTransport: ClientTransport;
  transitTransport: TransitTransport;
  realityMode: RealityMode;
  realityDest: string;
  realitySni: string;
  realityPrivateKey: string;
  realityPublicKey: string;
  realityShortId: string;
  ipProviderId: string;
  dnsProviderId: string;
  ipProviderMeta: Record<string, string>;
  dnsProviderMeta: Record<string, string>;
}

export const ADD_NODE_DEFAULT_VALUES: AddNodeFormValues = {
  name: '',
  hostLabelBase: '',
  coreType: 'xray',
  agentAddr: '',
  wgIp: '',
  publicIpv4: '',
  publicIpv6: '',
  publishIpv6: false,
  publicDomain: '',
  directPort: '8443',
  transitPort: '8444',
  coverTlsPort: '9443',
  behindSniMux: false,
  enabled: true,
  clientTransport: 'xhttp',
  transitTransport: 'xhttp',
  realityMode: 'self_steal',
  realityDest: '',
  realitySni: '',
  realityPrivateKey: '',
  realityPublicKey: '',
  realityShortId: '',
  ipProviderId: '',
  dnsProviderId: '',
  ipProviderMeta: {},
  dnsProviderMeta: {},
};

export function isExtendedClientTransportValue(transport: ClientTransport): boolean {
  return transport === 'ws' || transport === 'grpc' || transport === 'httpupgrade';
}

export const addNodeFormSchema = z
  .object({
    name: z.string(),
    hostLabelBase: z.string(),
    coreType: z.enum(['xray', 'haproxy']),
    agentAddr: z.string(),
    wgIp: z.string(),
    publicIpv4: z.string(),
    publicIpv6: z.string(),
    publishIpv6: z.boolean(),
    publicDomain: z.string(),
    directPort: z.string(),
    transitPort: z.string(),
    coverTlsPort: z.string(),
    behindSniMux: z.boolean(),
    enabled: z.boolean(),
    clientTransport: z.enum(['xhttp', 'vision', 'ws', 'grpc', 'httpupgrade']),
    transitTransport: z.enum(['xhttp', 'vision']),
    realityMode: z.enum(['self_steal', 'external']),
    realityDest: z.string(),
    realitySni: z.string(),
    realityPrivateKey: z.string(),
    realityPublicKey: z.string(),
    realityShortId: z.string(),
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

    const directPortCheck = parseStrictPort(values.directPort, {
      label: 'Direct Port',
      allowZero: false,
    });
    if (directPortCheck.error) {
      ctx.addIssue({ code: 'custom', path: ['directPort'], message: directPortCheck.error });
    }

    const transitPortCheck = parseStrictPort(values.transitPort, {
      label: 'Transit Port',
      allowZero: false,
    });
    if (transitPortCheck.error) {
      ctx.addIssue({ code: 'custom', path: ['transitPort'], message: transitPortCheck.error });
    }

    const coverPortCheck = parseStrictPort(values.coverTlsPort, {
      label: 'Cover TLS Port',
      allowZero: false,
    });
    if (coverPortCheck.error) {
      ctx.addIssue({ code: 'custom', path: ['coverTlsPort'], message: coverPortCheck.error });
    }

    if (values.coreType === 'xray') {
      const shortIdErr = validateShortId(values.realityShortId);
      if (shortIdErr) {
        ctx.addIssue({ code: 'custom', path: ['realityShortId'], message: shortIdErr });
      }

      if (values.realityMode === 'external' && !values.realityDest.trim()) {
        ctx.addIssue({
          code: 'custom',
          path: ['realityDest'],
          message: EXTERNAL_DEST_REQUIRED_CODE,
        });
      }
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

export function buildCreateNodePayload(values: AddNodeFormValues): CreateNodeRequest {
  const directPort = parseStrictPort(values.directPort, { label: 'Direct Port', allowZero: false });
  const transitPort = parseStrictPort(values.transitPort, { label: 'Transit Port', allowZero: false });
  const coverTlsPort = parseStrictPort(values.coverTlsPort, {
    label: 'Cover TLS Port',
    allowZero: false,
  });

  if (directPort.value === null || transitPort.value === null || coverTlsPort.value === null) {
    throw new Error(directPort.error ?? transitPort.error ?? coverTlsPort.error ?? 'Invalid port number.');
  }

  const createTransport: ClientTransport =
    values.coreType === 'xray' && isExtendedClientTransportValue(values.clientTransport)
      ? 'xhttp'
      : values.clientTransport;

  const payload: CreateNodeRequest = {
    name: values.name.trim(),
    core_type: values.coreType,
    agent_addr: values.agentAddr.trim(),
    enabled: values.enabled,
    behind_sni_mux: values.behindSniMux,
    publish_ipv6: values.publishIpv6,
    direct_port: directPort.value,
    transit_port: transitPort.value,
    cover_tls_port: coverTlsPort.value,
  };

  if (values.hostLabelBase.trim()) payload.host_label_base = values.hostLabelBase.trim();
  if (values.wgIp.trim()) payload.wg_ip = values.wgIp.trim();
  if (values.publicIpv4.trim()) payload.public_ipv4 = values.publicIpv4.trim();
  if (values.publicIpv6.trim()) payload.public_ipv6 = values.publicIpv6.trim();
  if (values.publicDomain.trim()) payload.public_domain = values.publicDomain.trim();

  if (values.coreType === 'xray') {
    payload.client_transport = createTransport;
    payload.transit_transport = values.transitTransport;
    payload.reality_mode = values.realityMode;
    if (values.realityMode === 'external' && values.realityDest.trim()) {
      payload.reality_dest = values.realityDest.trim();
    }
    if (values.realitySni.trim()) payload.reality_sni = values.realitySni.trim();
    if (values.realityPrivateKey.trim()) payload.reality_private_key = values.realityPrivateKey.trim();
    if (values.realityPublicKey.trim()) payload.reality_public_key = values.realityPublicKey.trim();
    if (values.realityShortId.trim()) payload.reality_short_id = values.realityShortId.trim();
  }

  if (/^\d+$/.test(values.ipProviderId.trim())) {
    payload.ip_provider_id = Number(values.ipProviderId.trim());
  }
  if (/^\d+$/.test(values.dnsProviderId.trim())) {
    payload.dns_provider_id = Number(values.dnsProviderId.trim());
  }
  if (Object.keys(values.ipProviderMeta).length > 0) {
    payload.ip_provider_meta = values.ipProviderMeta;
  }
  if (Object.keys(values.dnsProviderMeta).length > 0) {
    payload.dns_provider_meta = values.dnsProviderMeta;
  }

  return payload;
}
