import { z } from 'zod/mini';
import type { CreateGatewayRequest, GatewayDTO, PatchGatewayRequest } from '@/api/types';

export type GatewayFormErrorCode = 'errRawRequired' | 'errEditRequired';

export interface GatewayFormValues {
  name: string;
  rawConfig: string;
}

export function createGatewayFormDefaultValues(editingGateway: GatewayDTO | null): GatewayFormValues {
  return {
    name: editingGateway?.name ?? '',
    rawConfig: '',
  };
}

export function createGatewayFormSchema(isEdit: boolean) {
  return z
    .object({
      name: z.string(),
      rawConfig: z.string(),
    })
    .check(
      z.superRefine((values, ctx) => {
        const trimmedName = values.name.trim();
        const trimmedRaw = values.rawConfig.trim();

        if (!isEdit && !trimmedRaw) {
          ctx.addIssue({
            code: 'custom',
            path: ['rawConfig'],
            message: 'errRawRequired' satisfies GatewayFormErrorCode,
          });
        }

        if (isEdit && !trimmedName && !trimmedRaw) {
          ctx.addIssue({
            code: 'custom',
            path: [],
            message: 'errEditRequired' satisfies GatewayFormErrorCode,
          });
        }
      }),
    );
}

export function buildCreateGatewayPayload(values: GatewayFormValues): CreateGatewayRequest {
  return {
    name: values.name.trim() || undefined,
    raw_config: values.rawConfig.trim(),
  };
}

export function buildPatchGatewayPayload(values: GatewayFormValues): PatchGatewayRequest {
  return {
    name: values.name.trim() || undefined,
    raw_config: values.rawConfig.trim() || undefined,
  };
}
