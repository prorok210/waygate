import type { Schemas } from '@/api/types';
import { type ChainDraft, type ChainHopDraft, getNodeCoreType } from './chainDraft';

export type ChainQuickPresetId = 'xray-reality' | 'haproxy-xray-relay' | 'singbox-hy2-anytls';

export interface ChainQuickPresetSpec {
  id: ChainQuickPresetId;
  labelId:
    | 'chains.presets.xrayRealityLabel'
    | 'chains.presets.haproxyXrayRelayLabel'
    | 'chains.presets.singboxHy2AnytlsLabel';
  descriptionId:
    | 'chains.presets.xrayRealityDesc'
    | 'chains.presets.haproxyXrayRelayDesc'
    | 'chains.presets.singboxHy2AnytlsDesc';
}

export const CHAIN_QUICK_PRESETS: readonly ChainQuickPresetSpec[] = [
  {
    id: 'xray-reality',
    labelId: 'chains.presets.xrayRealityLabel',
    descriptionId: 'chains.presets.xrayRealityDesc',
  },
  {
    id: 'haproxy-xray-relay',
    labelId: 'chains.presets.haproxyXrayRelayLabel',
    descriptionId: 'chains.presets.haproxyXrayRelayDesc',
  },
  {
    id: 'singbox-hy2-anytls',
    labelId: 'chains.presets.singboxHy2AnytlsLabel',
    descriptionId: 'chains.presets.singboxHy2AnytlsDesc',
  },
];

export function resolveChainQuickPreset(raw: string | null): ChainQuickPresetId | undefined {
  if (raw === 'xray-reality' || raw === 'haproxy-xray-relay' || raw === 'singbox-hy2-anytls') {
    return raw;
  }
  return undefined;
}

function makeHop(key: string, nodeId: number | null): ChainHopDraft {
  return {
    clientKey: key,
    kind: 'node',
    nodeId,
    gatewayId: null,
    transitFamily: 'ipv4',
    transitInboundTag: '',
    fallbackTransitInboundTag: '',
    transitUuid: '',
  };
}

function pickNodeByCore(
  nodes: readonly Schemas['NodeDTO'][],
  core: 'xray' | 'haproxy' | 'singbox',
): Schemas['NodeDTO'] | null {
  return (
    nodes.find((n) => n.enabled && getNodeCoreType(n) === core) ??
    nodes.find((n) => getNodeCoreType(n) === core) ??
    null
  );
}

export function buildChainQuickPresetDraft(
  preset: ChainQuickPresetId,
  nodes: readonly Schemas['NodeDTO'][],
  seq = 1,
  localizedLabel?: string,
): ChainDraft {
  const xrayNode = pickNodeByCore(nodes, 'xray');
  const haproxyNode = pickNodeByCore(nodes, 'haproxy');
  const singboxNode = pickNodeByCore(nodes, 'singbox');

  switch (preset) {
    case 'xray-reality':
      return {
        name: 'xray-reality-direct',
        label: localizedLabel ?? '1-Hop Xray REALITY',
        entryPort: 0,
        clientInboundTag: '',
        enabled: true,
        egressMode: 'direct',
        gatewayId: null,
        hops: [makeHop(`preset-xray-${seq}-0`, xrayNode?.id ?? null)],
      };
    case 'haproxy-xray-relay':
      return {
        name: 'haproxy-xray-relay',
        label: localizedLabel ?? '2-Hop HAProxy → Xray',
        entryPort: 0,
        clientInboundTag: '',
        enabled: true,
        egressMode: 'direct',
        gatewayId: null,
        hops: [
          makeHop(`preset-relay-${seq}-0`, haproxyNode?.id ?? null),
          makeHop(`preset-relay-${seq}-1`, xrayNode?.id ?? null),
        ],
      };
    case 'singbox-hy2-anytls':
      return {
        name: 'singbox-hy2-anytls',
        label: localizedLabel ?? 'sing-box Hysteria2 + AnyTLS',
        entryPort: 0,
        clientInboundTag: '',
        enabled: true,
        egressMode: 'direct',
        gatewayId: null,
        hops: [makeHop(`preset-singbox-${seq}-0`, singboxNode?.id ?? null)],
      };
  }
}
