import { cloneConfigObject } from './nodeCoreModel';
import { createDefaultSingboxInbound, updateSingboxClientInbounds } from './singboxModel';

export type CoreQuickPresetId = 'xray-reality' | 'haproxy-relay' | 'singbox-hy2-anytls';

export interface CoreQuickPresetSpec {
  id: CoreQuickPresetId;
  driver: 'xray' | 'haproxy' | 'singbox';
  labelId:
    | 'nodes.coreSetup.presets.xrayRealityLabel'
    | 'nodes.coreSetup.presets.haproxyRelayLabel'
    | 'nodes.coreSetup.presets.singboxHy2AnytlsLabel';
  descriptionId:
    | 'nodes.coreSetup.presets.xrayRealityDesc'
    | 'nodes.coreSetup.presets.haproxyRelayDesc'
    | 'nodes.coreSetup.presets.singboxHy2AnytlsDesc';
}

export const CORE_QUICK_PRESETS: readonly CoreQuickPresetSpec[] = [
  {
    id: 'xray-reality',
    driver: 'xray',
    labelId: 'nodes.coreSetup.presets.xrayRealityLabel',
    descriptionId: 'nodes.coreSetup.presets.xrayRealityDesc',
  },
  {
    id: 'haproxy-relay',
    driver: 'haproxy',
    labelId: 'nodes.coreSetup.presets.haproxyRelayLabel',
    descriptionId: 'nodes.coreSetup.presets.haproxyRelayDesc',
  },
  {
    id: 'singbox-hy2-anytls',
    driver: 'singbox',
    labelId: 'nodes.coreSetup.presets.singboxHy2AnytlsLabel',
    descriptionId: 'nodes.coreSetup.presets.singboxHy2AnytlsDesc',
  },
];

export function resolveCoreQuickPreset(raw: string | null): CoreQuickPresetId | undefined {
  if (raw === 'xray-reality' || raw === 'haproxy-relay' || raw === 'singbox-hy2-anytls') {
    return raw;
  }
  return undefined;
}

export function resolveMatchingCoreQuickPreset(
  preset: CoreQuickPresetId | undefined,
  driver: string,
): CoreQuickPresetId | undefined {
  if (!preset) return undefined;
  const spec = CORE_QUICK_PRESETS.find((p) => p.id === preset);
  return spec?.driver === driver ? preset : undefined;
}

export function buildCoreQuickPresetConfig(
  preset: CoreQuickPresetId,
  baseConfig?: Record<string, unknown>,
): Record<string, unknown> {
  const base = cloneConfigObject(baseConfig);
  switch (preset) {
    case 'xray-reality':
      return {
        ...base,
        direct_port: 443,
        security_mode: 'reality',
        reality_mode: base.reality_mode === 'external' ? 'external' : 'self_steal',
        client_transport:
          typeof base.client_transport === 'string' && base.client_transport.trim()
            ? base.client_transport
            : 'xhttp',
      };
    case 'haproxy-relay':
      return {
        ...base,
        default_listen_port:
          typeof base.default_listen_port === 'number' && base.default_listen_port > 0
            ? base.default_listen_port
            : 443,
      };
    case 'singbox-hy2-anytls': {
      const hy2 = createDefaultSingboxInbound('hysteria2', []);
      const anytls = createDefaultSingboxInbound('anytls', [hy2]);
      return updateSingboxClientInbounds(base, [
        { ...hy2, port: 443, tag: 'hy2-443' },
        { ...anytls, port: 8443, tag: 'anytls-8443' },
      ]);
    }
  }
}
