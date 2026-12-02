import { z } from 'zod';
import type { CreateProviderRequest, ProviderCategory, ProviderDescriptorDTO } from '@/api/types';
import { buildInitialFieldValues } from './providerHelpers';

export type ProviderFormErrorCode =
  | 'errNameRequired'
  | 'errKindRequired'
  | 'errReplacementNameRequired'
  | 'errReplacementNameSame'
  | `errFieldRequired:${string}`;

export interface AddProviderFormValues {
  categoryFilter: 'all' | ProviderCategory;
  selectedKind: string;
  name: string;
  configValues: Record<string, string>;
}

export const ADD_PROVIDER_DEFAULT_VALUES: AddProviderFormValues = {
  categoryFilter: 'all',
  selectedKind: '',
  name: '',
  configValues: {},
};

export function resolveEffectiveProviderConfig(
  descriptor: ProviderDescriptorDTO | undefined,
  configValues: Record<string, string>,
): Record<string, string> {
  return {
    ...buildInitialFieldValues(descriptor),
    ...configValues,
  };
}

export function createAddProviderFormSchema(descriptor: ProviderDescriptorDTO | undefined) {
  return z
    .object({
      categoryFilter: z.enum(['all', 'vm', 'dns']),
      selectedKind: z.string(),
      name: z.string(),
      configValues: z.record(z.string(), z.string()),
    })
    .superRefine((values, ctx) => {
      if (!values.name.trim()) {
        ctx.addIssue({
          code: 'custom',
          path: ['name'],
          message: 'errNameRequired' satisfies ProviderFormErrorCode,
        });
      }

      if (!descriptor) {
        ctx.addIssue({
          code: 'custom',
          path: ['selectedKind'],
          message: 'errKindRequired' satisfies ProviderFormErrorCode,
        });
        return;
      }

      const effective = resolveEffectiveProviderConfig(descriptor, values.configValues);
      for (const field of descriptor.fields) {
        if (field.required && !(effective[field.key] ?? '').trim()) {
          ctx.addIssue({
            code: 'custom',
            path: ['configValues', field.key],
            message: `errFieldRequired:${field.label}` satisfies ProviderFormErrorCode,
          });
        }
      }
    });
}

export function buildCreateProviderPayload(
  values: AddProviderFormValues,
  descriptor: ProviderDescriptorDTO,
): CreateProviderRequest {
  const effective = resolveEffectiveProviderConfig(descriptor, values.configValues);
  const trimmedConfig: Record<string, string> = {};
  for (const field of descriptor.fields) {
    const val = (effective[field.key] ?? '').trim();
    if (val) trimmedConfig[field.key] = val;
  }
  return {
    name: values.name.trim(),
    kind: descriptor.kind,
    config: trimmedConfig,
  };
}

export interface RotateProviderStep1Values {
  replacementName: string;
  configValues: Record<string, string>;
}

export function createRotateProviderStep1DefaultValues(
  legacyProviderName: string,
): RotateProviderStep1Values {
  return {
    replacementName: `${legacyProviderName}-rotated`,
    configValues: {},
  };
}

export function createRotateProviderStep1Schema(
  legacyProviderName: string,
  descriptor: ProviderDescriptorDTO | undefined,
) {
  return z
    .object({
      replacementName: z.string(),
      configValues: z.record(z.string(), z.string()),
    })
    .superRefine((values, ctx) => {
      const trimmedName = values.replacementName.trim();
      if (!trimmedName) {
        ctx.addIssue({
          code: 'custom',
          path: ['replacementName'],
          message: 'errReplacementNameRequired' satisfies ProviderFormErrorCode,
        });
      } else if (trimmedName === legacyProviderName) {
        ctx.addIssue({
          code: 'custom',
          path: ['replacementName'],
          message: 'errReplacementNameSame' satisfies ProviderFormErrorCode,
        });
      }

      if (descriptor) {
        const effective = resolveEffectiveProviderConfig(descriptor, values.configValues);
        for (const field of descriptor.fields) {
          if (field.required && !(effective[field.key] ?? '').trim()) {
            ctx.addIssue({
              code: 'custom',
              path: ['configValues', field.key],
              message: `errFieldRequired:${field.label}` satisfies ProviderFormErrorCode,
            });
          }
        }
      }
    });
}

export function buildReplacementProviderPayload(
  values: RotateProviderStep1Values,
  kind: string,
  descriptor: ProviderDescriptorDTO | undefined,
): CreateProviderRequest {
  const effective = resolveEffectiveProviderConfig(descriptor, values.configValues);
  const config: Record<string, string> = {};
  for (const [key, val] of Object.entries(effective)) {
    const trimmed = val.trim();
    if (trimmed) config[key] = trimmed;
  }
  return {
    name: values.replacementName.trim(),
    kind,
    config,
  };
}
