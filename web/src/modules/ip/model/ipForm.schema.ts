import { z } from 'zod';
import type { IPFamily, NodeBoundProviderDTO, NodeDTO, PlanRotationRequest } from '@/api/types';

export type ChangeIPMode = 'provider' | 'manual';

export type ChangeNodeIPProviderStrategy = 'quick_rotate' | 'staged_allocate' | 'none';

export type ChangeNodeIPErrorCode =
  | 'valNoAutoProvider'
  | 'valAllocateTargetRequired'
  | 'valManualTargetRequired'
  | 'valInvalidIpv4'
  | 'valInvalidIpv6';

export interface ChangeNodeIPContext {
  node: NodeDTO;
  ipProvider: NodeBoundProviderDTO | null;
  dnsProvider: NodeBoundProviderDTO | null;
}

export interface ChangeNodeIPFormValues {
  mode: ChangeIPMode;
  family: IPFamily;
  dnsProviderId: string;
  domain: string;
  allocateIpv4: boolean;
  allocateIpv6: boolean;
  newIpv4: string;
  newIpv6: string;
}

export function resolveProviderStrategy(
  ipProvider: NodeBoundProviderDTO | null,
): ChangeNodeIPProviderStrategy {
  if (!ipProvider) return 'none';
  if (ipProvider.capabilities.can_rotate_ip) return 'quick_rotate';
  if (ipProvider.capabilities.can_allocate_ip) return 'staged_allocate';
  return 'none';
}

export function createChangeNodeIPDefaultValues({
  node,
  ipProvider,
  dnsProvider,
}: ChangeNodeIPContext): ChangeNodeIPFormValues {
  const strategy = resolveProviderStrategy(ipProvider);
  const resolvedDnsId = dnsProvider
    ? String(dnsProvider.id)
    : node.dns_provider_id
      ? String(node.dns_provider_id)
      : '';
  const resolvedDomain = (node.dns_provider_meta?.record_name || node.public_domain || '').trim();

  return {
    mode: strategy !== 'none' ? 'provider' : 'manual',
    family: 'ipv4',
    dnsProviderId: resolvedDnsId,
    domain: resolvedDomain,
    allocateIpv4: strategy === 'staged_allocate',
    allocateIpv6: false,
    newIpv4: '',
    newIpv6: '',
  };
}

export function createChangeNodeIPSchema(strategy: ChangeNodeIPProviderStrategy) {
  return z
    .object({
      mode: z.enum(['provider', 'manual']),
      family: z.enum(['ipv4', 'ipv6']),
      dnsProviderId: z.string(),
      domain: z.string(),
      allocateIpv4: z.boolean(),
      allocateIpv6: z.boolean(),
      newIpv4: z.string(),
      newIpv6: z.string(),
    })
    .superRefine((values, ctx) => {
      if (values.mode === 'provider') {
        if (strategy === 'none') {
          ctx.addIssue({
            code: 'custom',
            path: [],
            message: 'valNoAutoProvider' satisfies ChangeNodeIPErrorCode,
          });
          return;
        }
        if (strategy === 'staged_allocate' && !values.allocateIpv4 && !values.allocateIpv6) {
          ctx.addIssue({
            code: 'custom',
            path: [],
            message: 'valAllocateTargetRequired' satisfies ChangeNodeIPErrorCode,
          });
        }
        return;
      }

      const trimmedIpv4 = values.newIpv4.trim();
      const trimmedIpv6 = values.newIpv6.trim();

      if (!trimmedIpv4 && !trimmedIpv6) {
        ctx.addIssue({
          code: 'custom',
          path: [],
          message: 'valManualTargetRequired' satisfies ChangeNodeIPErrorCode,
        });
        return;
      }

      if (trimmedIpv4 && !z.ipv4().safeParse(trimmedIpv4).success) {
        ctx.addIssue({
          code: 'custom',
          path: ['newIpv4'],
          message: 'valInvalidIpv4' satisfies ChangeNodeIPErrorCode,
        });
      }

      if (trimmedIpv6 && !z.ipv6().safeParse(trimmedIpv6).success) {
        ctx.addIssue({
          code: 'custom',
          path: ['newIpv6'],
          message: 'valInvalidIpv6' satisfies ChangeNodeIPErrorCode,
        });
      }
    });
}

export function buildChangeNodeIPPlanPayload(
  nodeId: number,
  ipProviderId: number | null,
  values: ChangeNodeIPFormValues,
): PlanRotationRequest {
  const payload: PlanRotationRequest = {
    node_id: nodeId,
  };

  if (values.dnsProviderId) {
    const parsedDnsId = Number.parseInt(values.dnsProviderId, 10);
    if (Number.isFinite(parsedDnsId) && parsedDnsId > 0) {
      payload.dns_provider_id = parsedDnsId;
    }
  }
  const trimmedDomain = values.domain.trim();
  if (trimmedDomain) {
    payload.domain = trimmedDomain;
  }

  if (values.mode === 'provider') {
    if (ipProviderId) payload.provider_id = ipProviderId;
    if (values.allocateIpv4) payload.allocate_ipv4 = true;
    if (values.allocateIpv6) payload.allocate_ipv6 = true;
    return payload;
  }

  // Manual IP entry deliberately omits provider_id (no manual provider entity).
  const trimmedIpv4 = values.newIpv4.trim();
  const trimmedIpv6 = values.newIpv6.trim();
  if (trimmedIpv4) payload.new_ipv4 = trimmedIpv4;
  if (trimmedIpv6) payload.new_ipv6 = trimmedIpv6;

  return payload;
}
