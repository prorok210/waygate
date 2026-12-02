import { z } from 'zod';
import type { IPFamily, PlanRotationRequest, ProviderDTO, ProviderDescriptorDTO } from '@/api/types';

export type OneClickRotateErrorCode = 'valNodeRequired';

export type PlanRotationErrorCode =
  'valNodeRequired' | 'valTargetRequired' | 'valProviderRequired' | `valProviderUnsupported:${string}`;

export interface OneClickRotateFormValues {
  nodeId: string;
  family: IPFamily;
}

export function createOneClickRotateDefaultValues(initialNodeId: number | null): OneClickRotateFormValues {
  return {
    nodeId: initialNodeId ? String(initialNodeId) : '',
    family: 'ipv4',
  };
}

export const oneClickRotateFormSchema = z
  .object({
    nodeId: z.string(),
    family: z.enum(['ipv4', 'ipv6']),
  })
  .superRefine((values, ctx) => {
    const parsedNodeId = Number.parseInt(values.nodeId, 10);
    if (!Number.isFinite(parsedNodeId) || parsedNodeId <= 0) {
      ctx.addIssue({
        code: 'custom',
        path: ['nodeId'],
        message: 'valNodeRequired' satisfies OneClickRotateErrorCode,
      });
    }
  });

export function buildOneClickRotatePayload(values: OneClickRotateFormValues): {
  targetNodeId: number;
  targetFamily: IPFamily;
} {
  return {
    targetNodeId: Number.parseInt(values.nodeId, 10),
    targetFamily: values.family,
  };
}

export interface PlanRotationFormValues {
  nodeId: string;
  providerId: string;
  dnsProviderId: string;
  domain: string;
  allocateIpv4: boolean;
  newIpv4: string;
  allocateIpv6: boolean;
  newIpv6: string;
}

export function createPlanRotationDefaultValues(initialNodeId: number | null): PlanRotationFormValues {
  return {
    nodeId: initialNodeId ? String(initialNodeId) : '',
    providerId: '',
    dnsProviderId: '',
    domain: '',
    allocateIpv4: false,
    newIpv4: '',
    allocateIpv6: false,
    newIpv6: '',
  };
}

export function createPlanRotationFormSchema(
  vmProviders: readonly ProviderDTO[],
  descriptorByKind: ReadonlyMap<string, ProviderDescriptorDTO>,
) {
  return z
    .object({
      nodeId: z.string(),
      providerId: z.string(),
      dnsProviderId: z.string(),
      domain: z.string(),
      allocateIpv4: z.boolean(),
      newIpv4: z.string(),
      allocateIpv6: z.boolean(),
      newIpv6: z.string(),
    })
    .superRefine((values, ctx) => {
      const parsedNodeId = Number.parseInt(values.nodeId, 10);
      if (!Number.isFinite(parsedNodeId) || parsedNodeId <= 0) {
        ctx.addIssue({
          code: 'custom',
          path: ['nodeId'],
          message: 'valNodeRequired' satisfies PlanRotationErrorCode,
        });
      }

      const trimmedIpv4 = values.allocateIpv4 ? '' : values.newIpv4.trim();
      const trimmedIpv6 = values.allocateIpv6 ? '' : values.newIpv6.trim();

      if (!values.allocateIpv4 && !values.allocateIpv6 && !trimmedIpv4 && !trimmedIpv6) {
        ctx.addIssue({
          code: 'custom',
          path: [],
          message: 'valTargetRequired' satisfies PlanRotationErrorCode,
        });
      }

      if ((values.allocateIpv4 || values.allocateIpv6) && !values.providerId) {
        ctx.addIssue({
          code: 'custom',
          path: ['providerId'],
          message: 'valProviderRequired' satisfies PlanRotationErrorCode,
        });
        return;
      }

      if (values.allocateIpv4 || values.allocateIpv6) {
        const selectedVmProvider = vmProviders.find((p) => String(p.id) === values.providerId) ?? null;
        const caps = selectedVmProvider
          ? descriptorByKind.get(selectedVmProvider.kind)?.capabilities
          : undefined;
        if (selectedVmProvider && caps && !caps.can_allocate_ip) {
          ctx.addIssue({
            code: 'custom',
            path: ['providerId'],
            message: `valProviderUnsupported:${selectedVmProvider.name}` satisfies PlanRotationErrorCode,
          });
        }
      }
    });
}

export function buildPlanRotationPayload(values: PlanRotationFormValues): PlanRotationRequest {
  const payload: PlanRotationRequest = {
    node_id: Number.parseInt(values.nodeId, 10),
  };
  if (values.providerId) payload.provider_id = Number.parseInt(values.providerId, 10);
  if (values.dnsProviderId) payload.dns_provider_id = Number.parseInt(values.dnsProviderId, 10);
  if (values.domain.trim()) payload.domain = values.domain.trim();

  const trimmedIpv4 = values.allocateIpv4 ? '' : values.newIpv4.trim();
  const trimmedIpv6 = values.allocateIpv6 ? '' : values.newIpv6.trim();

  if (values.allocateIpv4) payload.allocate_ipv4 = true;
  else if (trimmedIpv4) payload.new_ipv4 = trimmedIpv4;

  if (values.allocateIpv6) payload.allocate_ipv6 = true;
  else if (trimmedIpv6) payload.new_ipv6 = trimmedIpv6;

  return payload;
}
