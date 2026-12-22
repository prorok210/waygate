import { z } from 'zod/mini';
import type { Schemas } from '@/api/types';
import {
  buildEditFieldValues,
  buildInitialFieldValues,
  isProviderBaseUrlChanged,
  isSecretProviderField,
} from './providerHelpers';

export type ProviderFormErrorCode =
  | 'errNameRequired'
  | 'errKindRequired'
  | `errFieldRequired:${string}`
  | `errTokenRequiredForEndpointChange:${string}`;

export interface EditProviderFormValues {
  name: string;
  configValues: Record<string, string>;
}

export function resolveEffectiveProviderConfig(
  descriptor: Schemas['ProviderDescriptorDTO'] | undefined,
  configValues: Record<string, string>,
): Record<string, string> {
  return {
    ...buildInitialFieldValues(descriptor),
    ...configValues,
  };
}

export function validateProviderConfigFields(
  descriptor: Schemas['ProviderDescriptorDTO'] | undefined,
  configValues: Record<string, string>,
  options?: {
    configuredKeys?: readonly string[];
    preserveConfiguredSecrets?: boolean;
    forceRequireSecrets?: boolean;
  },
): Record<string, ProviderFormErrorCode> {
  const errors: Record<string, ProviderFormErrorCode> = {};
  if (!descriptor) return errors;

  const effective = resolveEffectiveProviderConfig(descriptor, configValues);
  const configuredSet = new Set(options?.configuredKeys ?? []);

  for (const field of descriptor.fields) {
    const isSecret = isSecretProviderField(field);
    const mustResupplySecret =
      Boolean(options?.forceRequireSecrets) && isSecret && (field.required || configuredSet.has(field.key));
    if (!field.required && !mustResupplySecret) continue;
    const isPreservedSecret =
      !mustResupplySecret &&
      Boolean(options?.preserveConfiguredSecrets) &&
      isSecret &&
      configuredSet.has(field.key);
    if (isPreservedSecret) continue;
    if (!(effective[field.key] ?? '').trim()) {
      errors[field.key] = mustResupplySecret
        ? `errTokenRequiredForEndpointChange:${field.label}`
        : `errFieldRequired:${field.label}`;
    }
  }
  return errors;
}

function collectTrimmedConfig(
  descriptor: Schemas['ProviderDescriptorDTO'] | undefined,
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

export interface CreateProviderConfigFormValues {
  name: string;
  configValues: Record<string, string>;
}

export function createProviderConfigDefaultValues(
  descriptor: Schemas['ProviderDescriptorDTO'] | undefined,
): CreateProviderConfigFormValues {
  return {
    name: '',
    configValues: buildInitialFieldValues(descriptor),
  };
}

export function createProviderConfigFormSchema(descriptor: Schemas['ProviderDescriptorDTO'] | undefined) {
  return z
    .object({
      name: z.string(),
      configValues: z.record(z.string(), z.string()),
    })
    .check(
      z.superRefine((values, ctx) => {
        if (!descriptor) {
          ctx.addIssue({
            code: 'custom',
            path: ['name'],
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
      }),
    );
}

export function buildCreateProviderPayload(
  values: Pick<CreateProviderConfigFormValues, 'name' | 'configValues'>,
  descriptor: Schemas['ProviderDescriptorDTO'],
): Schemas['CreateProviderRequest'] {
  const trimmedName = values.name.trim();
  return {
    ...(trimmedName ? { name: trimmedName } : {}),
    kind: descriptor.kind,
    config: collectTrimmedConfig(descriptor, values.configValues),
  };
}

export function createEditProviderDefaultValues(
  provider: Schemas['ProviderDTO'],
  descriptor: Schemas['ProviderDescriptorDTO'] | undefined,
): EditProviderFormValues {
  return {
    name: provider.name,
    configValues: buildEditFieldValues(descriptor, provider),
  };
}

export function createEditProviderFormSchema(
  descriptor: Schemas['ProviderDescriptorDTO'] | undefined,
  configuredKeys: readonly string[],
  existingPublicConfig?: Record<string, string>,
) {
  return z
    .object({
      name: z.string(),
      configValues: z.record(z.string(), z.string()),
    })
    .check(
      z.superRefine((values, ctx) => {
        if (!values.name.trim()) {
          ctx.addIssue({
            code: 'custom',
            path: ['name'],
            message: 'errNameRequired' satisfies ProviderFormErrorCode,
          });
        }

        const baseUrlChanged = isProviderBaseUrlChanged(
          descriptor,
          existingPublicConfig,
          values.configValues,
        );
        const fieldErrors = validateProviderConfigFields(descriptor, values.configValues, {
          configuredKeys,
          preserveConfiguredSecrets: !baseUrlChanged,
          forceRequireSecrets: baseUrlChanged,
        });
        for (const [key, code] of Object.entries(fieldErrors)) {
          ctx.addIssue({
            code: 'custom',
            path: ['configValues', key],
            message: code,
          });
        }
      }),
    );
}

function buildPartialConfigDelta(
  values: EditProviderFormValues,
  provider: Schemas['ProviderDTO'],
  descriptor: Schemas['ProviderDescriptorDTO'] | undefined,
): Record<string, string> {
  const initialPublic = provider.public_config ?? {};
  const nextTrimmed = collectTrimmedConfig(descriptor, values.configValues);
  const delta: Record<string, string> = {};
  const fields = descriptor?.fields ?? [];
  const handledKeys = new Set<string>();

  for (const field of fields) {
    handledKeys.add(field.key);
    const nextVal = nextTrimmed[field.key] ?? '';
    if (isSecretProviderField(field)) {
      if (nextVal !== '') {
        delta[field.key] = nextVal;
      }
      continue;
    }
    const prevVal = (initialPublic[field.key] ?? '').trim();
    if (nextVal !== prevVal) {
      delta[field.key] = nextVal;
    }
  }

  for (const [key, prevVal] of Object.entries(initialPublic)) {
    if (handledKeys.has(key)) continue;
    const nextVal = nextTrimmed[key] ?? '';
    if (nextVal !== prevVal.trim()) {
      delta[key] = nextVal;
    }
  }

  return delta;
}

export function hasProviderConfigChanges(
  values: EditProviderFormValues,
  provider: Schemas['ProviderDTO'],
  descriptor: Schemas['ProviderDescriptorDTO'] | undefined,
): boolean {
  return Object.keys(buildPartialConfigDelta(values, provider, descriptor)).length > 0;
}

export function buildPatchProviderPayload(
  values: EditProviderFormValues,
  provider: Schemas['ProviderDTO'],
  descriptor: Schemas['ProviderDescriptorDTO'] | undefined,
): Schemas['PatchProviderRequest'] {
  const delta = buildPartialConfigDelta(values, provider, descriptor);
  return {
    name: values.name.trim(),
    ...(Object.keys(delta).length > 0 ? { config: delta } : {}),
  };
}

export function buildTestProviderPayload(options: {
  kind: string;
  descriptor?: Schemas['ProviderDescriptorDTO'];
  configValues: Record<string, string>;
  providerId?: number;
  existingPublicConfig?: Record<string, string>;
}): Schemas['TestProviderRequest'] {
  const config = collectTrimmedConfig(options.descriptor, options.configValues);
  if (options.providerId !== undefined && options.existingPublicConfig) {
    const secretKeys = new Set(
      (options.descriptor?.fields ?? []).filter(isSecretProviderField).map((f) => f.key),
    );
    for (const [key, prevVal] of Object.entries(options.existingPublicConfig)) {
      if (secretKeys.has(key)) continue;
      if (prevVal.trim() !== '' && !(key in config)) {
        config[key] = '';
      }
    }
  }
  return {
    kind: options.kind,
    config,
    ...(options.providerId !== undefined ? { provider_id: options.providerId } : {}),
  };
}

export function buildListProviderZonesPayload(options: {
  kind: string;
  apiToken?: string;
  baseUrl?: string;
  existingBaseUrl?: string;
  providerId?: number;
}): Schemas['ListProviderZonesRequest'] {
  const config: Record<string, string> = {};
  const token = (options.apiToken ?? '').trim();
  const baseUrl = (options.baseUrl ?? '').trim();
  const existingBaseUrl = (options.existingBaseUrl ?? '').trim();
  if (token) config.api_token = token;
  if (baseUrl) {
    config.base_url = baseUrl;
  } else if (options.providerId !== undefined && existingBaseUrl) {
    config.base_url = '';
  }
  return {
    kind: options.kind,
    ...(Object.keys(config).length > 0 ? { config } : {}),
    ...(options.providerId !== undefined ? { provider_id: options.providerId } : {}),
  };
}
