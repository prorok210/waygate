import type { Schemas } from '@/api/types';

export type ProviderCapabilityBadgeKey = 'providers.capManageDns' | 'providers.capManageTxt';

export type ProviderCapabilityHelpKey = 'providers.capManageDnsHelp' | 'providers.capManageTxtHelp';

export type ProviderCapabilityTone = 'teal' | 'violet' | 'ok' | 'info' | 'muted';

export interface ProviderCapabilityItem {
  id: string;
  labelKey: ProviderCapabilityBadgeKey;
  helpKey: ProviderCapabilityHelpKey;
  tone: ProviderCapabilityTone;
}

export function listProviderCapabilities(
  capabilities: Schemas['ProviderCapabilitiesDTO'],
): ProviderCapabilityItem[] {
  const items: ProviderCapabilityItem[] = [];
  if (capabilities.can_manage_dns) {
    items.push({
      id: 'manage_dns',
      labelKey: 'providers.capManageDns',
      helpKey: 'providers.capManageDnsHelp',
      tone: 'ok',
    });
  }
  if (capabilities.can_manage_txt) {
    items.push({
      id: 'manage_txt',
      labelKey: 'providers.capManageTxt',
      helpKey: 'providers.capManageTxtHelp',
      tone: 'info',
    });
  }
  return items;
}

export type ProviderConnectionTestState =
  | {
      ok: true;
      latencyMs: number;
      detail: string;
      accountHint?: string;
    }
  | {
      ok: false;
      latencyMs?: number;
      detail: string;
    };

export function isSecretProviderField(field: Schemas['ProviderFieldDTO']): boolean {
  return field.secret || field.type === 'password';
}

export function isEndpointProviderField(field: Schemas['ProviderFieldDTO']): boolean {
  return field.key === 'base_url' || field.key === 'api_base_url';
}

export function isSelectableEndpointProviderField(field: Schemas['ProviderFieldDTO']): boolean {
  return isEndpointProviderField(field) && field.type === 'select' && (field.options?.length ?? 0) > 0;
}

export function isReadOnlyEndpointProviderField(field: Schemas['ProviderFieldDTO']): boolean {
  return isEndpointProviderField(field) && !isSelectableEndpointProviderField(field);
}

export function canonicalComparableBaseUrl(raw: string | undefined, defaultUrl?: string): string {
  const trimmed = (raw ?? '').trim().replace(/\/+$/, '').toLowerCase();
  if (trimmed) return trimmed;
  return (defaultUrl ?? '').trim().replace(/\/+$/, '').toLowerCase();
}

export function isProviderBaseUrlChanged(
  descriptor: Schemas['ProviderDescriptorDTO'] | undefined,
  existingPublicConfig: Record<string, string> | undefined,
  configValues: Record<string, string>,
): boolean {
  if (!descriptor) return false;
  const endpointField = descriptor.fields.find(isEndpointProviderField);
  if (!endpointField) return false;
  const prev = canonicalComparableBaseUrl(
    existingPublicConfig?.[endpointField.key],
    endpointField.placeholder,
  );
  const next = canonicalComparableBaseUrl(configValues[endpointField.key], endpointField.placeholder);
  return prev !== next;
}

export function buildInitialFieldValues(
  descriptor: Schemas['ProviderDescriptorDTO'] | undefined,
): Record<string, string> {
  const out: Record<string, string> = {};
  if (!descriptor) return out;
  for (const field of descriptor.fields) {
    if (field.required && field.type === 'select' && field.options && field.options.length > 0) {
      out[field.key] = field.options[0]!;
    } else {
      out[field.key] = '';
    }
  }
  return out;
}

export function buildEditFieldValues(
  descriptor: Schemas['ProviderDescriptorDTO'] | undefined,
  provider: Schemas['ProviderDTO'],
): Record<string, string> {
  const out: Record<string, string> = {};
  const publicCfg = provider.public_config ?? {};
  if (!descriptor) {
    for (const [k, v] of Object.entries(publicCfg)) {
      out[k] = v;
    }
    return out;
  }

  for (const field of descriptor.fields) {
    if (isSecretProviderField(field)) {
      out[field.key] = '';
      continue;
    }
    const existing = publicCfg[field.key];
    if (existing !== undefined) {
      out[field.key] = existing;
    } else if (field.required && field.type === 'select' && field.options && field.options.length > 0) {
      out[field.key] = field.options[0]!;
    } else {
      out[field.key] = '';
    }
  }
  return out;
}

export function toConnectionTestState(res: Schemas['ProviderTestResponse']): ProviderConnectionTestState {
  if (res.ok) {
    return {
      ok: true,
      latencyMs: res.latency_ms,
      detail: res.detail,
      accountHint: res.account_hint || undefined,
    };
  }
  return {
    ok: false,
    latencyMs: res.latency_ms,
    detail: res.detail,
  };
}

export function resolveProviderConnectionState(
  provider: Schemas['ProviderDTO'],
  liveState?: ProviderConnectionTestState,
): ProviderConnectionTestState | undefined {
  if (liveState !== undefined) return liveState;
  if (provider.last_test_ok === true) {
    return {
      ok: true,
      latencyMs: 0,
      detail: provider.last_test_detail ?? '',
    };
  }
  if (provider.last_test_ok === false) {
    return {
      ok: false,
      detail: provider.last_test_detail ?? '',
    };
  }
  return undefined;
}

export function groupBoundNodesByProvider(
  nodes: readonly Schemas['NodeDTO'][],
): Map<number, Schemas['NodeDTO'][]> {
  const map = new Map<number, Schemas['NodeDTO'][]>();
  for (const node of nodes) {
    if (node.dns_provider_id !== null) {
      const list = map.get(node.dns_provider_id) ?? [];
      list.push(node);
      map.set(node.dns_provider_id, list);
    }
  }
  return map;
}
