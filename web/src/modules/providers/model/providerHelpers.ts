import type { NodeDTO, ProviderDescriptorDTO } from '@/api/types';

export type RotateWizardStep = 1 | 2 | 3;

export interface RebindNodeTask {
  nodeId: number;
  nodeName: string;
  usesIp: boolean;
  usesDns: boolean;
  metaKeys: string[];
  status: 'pending' | 'rebinding' | 'bound' | 'failed';
  error?: string;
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

export function buildRebindTasks(nodes: readonly NodeDTO[], providerId: number): RebindNodeTask[] {
  return nodes
    .filter((n) => n.ip_provider_id === providerId || n.dns_provider_id === providerId)
    .map((n) => ({
      nodeId: n.id,
      nodeName: n.name,
      usesIp: n.ip_provider_id === providerId,
      usesDns: n.dns_provider_id === providerId,
      metaKeys: [
        ...(n.ip_provider_id === providerId ? Object.keys(n.ip_provider_meta ?? {}) : []),
        ...(n.dns_provider_id === providerId ? Object.keys(n.dns_provider_meta ?? {}) : []),
      ],
      status: 'pending',
    }));
}
