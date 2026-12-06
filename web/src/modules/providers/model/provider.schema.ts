import { z } from 'zod';
import type {
  CreateProviderRequest,
  PatchProviderRequest,
  ProviderCategory,
  ProviderDTO,
  ProviderDescriptorDTO,
  TestProviderRequest,
} from '@/api/types';
import { buildEditFieldValues, buildInitialFieldValues, isSecretProviderField } from './providerHelpers';

export type ProviderFormErrorCode = 'errNameRequired' | 'errKindRequired' | `errFieldRequired:${string}`;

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

export interface EditProviderFormValues {
  name: string;
  configValues: Record<string, string>;
}

export function resolveEffectiveProviderConfig(
  descriptor: ProviderDescriptorDTO | undefined,
  configValues: Record<string, string>,
): Record<string, string> {
  return {
    ...buildInitialFieldValues(descriptor),
    ...configValues,
  };
}

export function validateProviderConfigFields(
  descriptor: ProviderDescriptorDTO | undefined,
  configValues: Record<string, string>,
  options?: { configuredKeys?: readonly string[]; preserveConfiguredSecrets?: boolean },
): Record<string, ProviderFormErrorCode> {
  const errors: Record<string, ProviderFormErrorCode> = {};
  if (!descriptor) return errors;

  const effective = resolveEffectiveProviderConfig(descriptor, configValues);
  const configuredSet = new Set(options?.configuredKeys ?? []);

  for (const field of descriptor.fields) {
    if (!field.required) continue;
    const isPreservedSecret =
      Boolean(options?.preserveConfiguredSecrets) &&
      isSecretProviderField(field) &&
      configuredSet.has(field.key);
    if (isPreservedSecret) continue;
    if (!(effective[field.key] ?? '').trim()) {
      errors[field.key] = `errFieldRequired:${field.label}`;
    }
  }
  return errors;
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

      const fieldErrors = validateProviderConfigFields(descriptor, values.configValues);
      for (const [key, code] of Object.entries(fieldErrors)) {
        ctx.addIssue({
          code: 'custom',
          path: ['configValues', key],
          message: code,
        });
      }
    });
}

function collectTrimmedConfig(
  descriptor: ProviderDescriptorDTO | undefined,
  configValues: Record<string, string>,
): Record<string, string> {
  const trimmedConfig: Record<string, string> = {};
  if (!descriptor) {
    for (const [key, val] of Object.entries(configValues)) {
      const trimmed = val.trim();
      if (trimmed) trimmedConfig[key] = trimmed;
    }
    return trimmedConfig;
  }

  const effective = resolveEffectiveProviderConfig(descriptor, configValues);
  for (const field of descriptor.fields) {
    const val = (effective[field.key] ?? '').trim();
    if (val) trimmedConfig[field.key] = val;
  }
  return trimmedConfig;
}

export function buildCreateProviderPayload(
  values: AddProviderFormValues,
  descriptor: ProviderDescriptorDTO,
): CreateProviderRequest {
  return {
    name: values.name.trim(),
    kind: descriptor.kind,
    config: collectTrimmedConfig(descriptor, values.configValues),
  };
}

export function createEditProviderDefaultValues(
  provider: ProviderDTO,
  descriptor: ProviderDescriptorDTO | undefined,
): EditProviderFormValues {
  return {
    name: provider.name,
    configValues: buildEditFieldValues(descriptor, provider),
  };
}

export function createEditProviderFormSchema(
  descriptor: ProviderDescriptorDTO | undefined,
  configuredKeys: readonly string[],
) {
  return z
    .object({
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

      const fieldErrors = validateProviderConfigFields(descriptor, values.configValues, {
        configuredKeys,
        preserveConfiguredSecrets: true,
      });
      for (const [key, code] of Object.entries(fieldErrors)) {
        ctx.addIssue({
          code: 'custom',
          path: ['configValues', key],
          message: code,
        });
      }
    });
}

export function hasProviderConfigChanges(
  values: EditProviderFormValues,
  provider: ProviderDTO,
  descriptor: ProviderDescriptorDTO | undefined,
): boolean {
  const initialPublic = provider.public_config ?? {};
  const nextConfig = collectTrimmedConfig(descriptor, values.configValues);
  const fields = descriptor?.fields ?? [];

  for (const field of fields) {
    const nextVal = nextConfig[field.key] ?? '';
    if (isSecretProviderField(field)) {
      if (nextVal !== '') return true;
      continue;
    }
    const prevVal = (initialPublic[field.key] ?? '').trim();
    if (nextVal !== prevVal) return true;
  }

  for (const [key, prevVal] of Object.entries(initialPublic)) {
    if ((nextConfig[key] ?? '') !== prevVal.trim()) {
      return true;
    }
  }
  return false;
}

export function buildPatchProviderPayload(
  values: EditProviderFormValues,
  provider: ProviderDTO,
  descriptor: ProviderDescriptorDTO | undefined,
): PatchProviderRequest {
  const trimmedConfig = collectTrimmedConfig(descriptor, values.configValues);
  const configChanged = hasProviderConfigChanges(values, provider, descriptor);
  return {
    name: values.name.trim(),
    ...(configChanged ? { config: trimmedConfig } : {}),
  };
}

export function buildTestProviderPayload(options: {
  kind: string;
  descriptor?: ProviderDescriptorDTO;
  configValues: Record<string, string>;
  providerId?: number;
}): TestProviderRequest {
  return {
    kind: options.kind,
    config: collectTrimmedConfig(options.descriptor, options.configValues),
    ...(options.providerId !== undefined ? { provider_id: options.providerId } : {}),
  };
}
