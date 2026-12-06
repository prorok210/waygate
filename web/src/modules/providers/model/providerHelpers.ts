import type {
  NodeDTO,
  ProviderDTO,
  ProviderDescriptorDTO,
  ProviderFieldDTO,
  ProviderTestResponse,
} from '@/api/types';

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

export function isSecretProviderField(field: ProviderFieldDTO): boolean {
  return field.secret || field.type === 'password';
}

export function buildInitialFieldValues(
  descriptor: ProviderDescriptorDTO | undefined,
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
  descriptor: ProviderDescriptorDTO | undefined,
  provider: ProviderDTO,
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

export function toConnectionTestState(res: ProviderTestResponse): ProviderConnectionTestState {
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

export function groupBoundNodesByProvider(nodes: readonly NodeDTO[]): Map<number, NodeDTO[]> {
  const map = new Map<number, NodeDTO[]>();
  for (const node of nodes) {
    if (node.ip_provider_id !== null) {
      const list = map.get(node.ip_provider_id) ?? [];
      list.push(node);
      map.set(node.ip_provider_id, list);
    }
    if (node.dns_provider_id !== null && node.dns_provider_id !== node.ip_provider_id) {
      const list = map.get(node.dns_provider_id) ?? [];
      list.push(node);
      map.set(node.dns_provider_id, list);
    }
  }
  return map;
}
