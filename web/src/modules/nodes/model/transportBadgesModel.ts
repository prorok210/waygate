import type { Schemas } from '@/api/types';

export type NodeTransportBadgesNode = Pick<
  Schemas['NodeDTO'],
  'core_type' | 'core_configured' | 'client_transport' | 'transit_transport' | 'config_mode'
> &
  Partial<Pick<Schemas['NodeDTO'], 'direct_port' | 'transit_port' | 'core_config' | 'client_inbounds'>>;

type NodeClientInboundItem = NonNullable<Schemas['NodeDTO']['client_inbounds']>[number];

export interface PopoverInboundRow {
  tag: string;
  is_default: boolean;
  protocol: string;
  transport: string;
  security_mode: NodeClientInboundItem['security_mode'];
  listen_port: number;
}

export function resolvePrimaryInboundPresence(node: NodeTransportBadgesNode): {
  isHaproxy: boolean;
  isSingbox: boolean;
  hasPrimaryInbound: boolean;
  firstFallbackInbound: NodeClientInboundItem | undefined;
  client: string;
} {
  const isHaproxy = node.core_type === 'haproxy';
  const isSingbox = node.core_type === 'singbox';
  const isXray = !isHaproxy && !isSingbox && node.core_type !== 'none';
  const hasExplicitPrimaryDisabled =
    isXray &&
    (node.core_config?.primary_inbound_enabled === false ||
      (Array.isArray(node.client_inbounds) &&
        node.client_inbounds.length > 0 &&
        !node.client_inbounds.some((ib) => ib.is_default || ib.tag === '')));
  const hasPrimaryInbound = isXray && !hasExplicitPrimaryDisabled;
  const firstFallbackInbound =
    isSingbox || !hasPrimaryInbound
      ? (node.client_inbounds?.find((ib) => ib.enabled) ?? node.client_inbounds?.[0])
      : undefined;
  const client = isSingbox
    ? firstFallbackInbound
      ? firstFallbackInbound.protocol || firstFallbackInbound.transport || 'hysteria2'
      : '—'
    : !hasPrimaryInbound
      ? firstFallbackInbound
        ? firstFallbackInbound.transport || 'xhttp'
        : '—'
      : node.client_transport || 'xhttp';

  return { isHaproxy, isSingbox, hasPrimaryInbound, firstFallbackInbound, client };
}

export function buildClientInboundDisplay(
  primaryTransport: string,
  node: NodeTransportBadgesNode,
  compact: boolean,
  hasPrimaryInbound: boolean,
): {
  extraTransports: string[];
  overflowCount: number;
  popoverInbounds: PopoverInboundRow[];
} {
  const isSingbox = node.core_type === 'singbox';
  const useNamedAsFirst = isSingbox || !hasPrimaryInbound;
  const labelOf = (ib: NodeClientInboundItem) => (isSingbox ? ib.protocol || ib.transport : ib.transport);
  const allInbounds = node.client_inbounds ?? [];
  const enabledInbounds = allInbounds.filter((ib) => ib.enabled);
  const primaryInbound = useNamedAsFirst
    ? (enabledInbounds[0] ?? allInbounds[0])
    : (enabledInbounds.find((ib) => ib.is_default || ib.tag === '') ??
      allInbounds.find((ib) => ib.is_default || ib.tag === ''));
  const extraEnabled = useNamedAsFirst
    ? enabledInbounds.slice(1)
    : enabledInbounds.filter((ib) => !ib.is_default && ib.tag !== '');

  if (extraEnabled.length === 0) {
    return { extraTransports: [], overflowCount: 0, popoverInbounds: [] };
  }

  const distinctExtra: string[] = [];
  for (const ib of extraEnabled) {
    const protoLabel = labelOf(ib);
    if (protoLabel !== primaryTransport && !distinctExtra.includes(protoLabel)) {
      distinctExtra.push(protoLabel);
    }
  }

  const canShowAllInline =
    !compact && distinctExtra.length === extraEnabled.length && distinctExtra.length <= 2;
  const extraTransports = compact ? [] : canShowAllInline ? distinctExtra : distinctExtra.slice(0, 1);
  const overflowCount = extraEnabled.length - extraTransports.length;

  const primaryRow: PopoverInboundRow = primaryInbound
    ? {
        tag: primaryInbound.tag,
        is_default: primaryInbound.is_default,
        protocol: primaryInbound.protocol,
        transport: labelOf(primaryInbound) || primaryTransport,
        security_mode: primaryInbound.security_mode,
        listen_port: primaryInbound.listen_port,
      }
    : {
        tag: '',
        is_default: true,
        protocol: 'vless',
        transport: primaryTransport,
        security_mode: 'reality',
        listen_port: node.direct_port && node.direct_port > 0 ? node.direct_port : 443,
      };

  return {
    extraTransports,
    overflowCount,
    popoverInbounds: [
      primaryRow,
      ...extraEnabled.map((ib) => ({
        tag: ib.tag,
        is_default: ib.is_default,
        protocol: ib.protocol,
        transport: labelOf(ib),
        security_mode: ib.security_mode,
        listen_port: ib.listen_port,
      })),
    ],
  };
}
