import { useMemo, useState } from 'react';
import { useForm, useStore } from '@tanstack/react-form';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n, usePlural } from '@/i18n';
import {
  buildCreateProviderPayload,
  buildTestProviderPayload,
  createProviderConfigDefaultValues,
  createProviderConfigFormSchema,
  resolveEffectiveProviderConfig,
  validateProviderConfigFields,
} from '../model/provider.schema';
import { toConnectionTestState } from '../model/providerHelpers';
import type { ProviderConnectionTestState } from '../model/providerHelpers';
import { useCloudflareZones } from './useCloudflareZones';
import { useCreateProviderMutation, useTestProviderConfigMutation } from './useProviderMutations';

export function translateProviderFormError(code: string, t: ReturnType<typeof useI18n>['t']): string {
  if (code === 'errNameRequired') return t('providers.errNameRequired');
  if (code === 'errKindRequired') return t('providers.errKindRequired');
  if (code.startsWith('errTokenRequiredForEndpointChange:')) {
    return t('providers.errTokenRequiredForEndpointChange', {
      label: code.slice('errTokenRequiredForEndpointChange:'.length),
    });
  }
  if (code.startsWith('errFieldRequired:')) {
    return t('providers.errFieldRequired', { label: code.slice('errFieldRequired:'.length) });
  }
  return code;
}

export function translateConfigFieldErrors(
  errors: Record<string, string>,
  t: ReturnType<typeof useI18n>['t'],
): Record<string, string> {
  const translated: Record<string, string> = {};
  for (const [key, code] of Object.entries(errors)) {
    translated[key] = translateProviderFormError(code, t);
  }
  return translated;
}

export function useCreateProviderConfigForm(options: {
  descriptor: Schemas['ProviderDescriptorDTO'];
  onCreated?: (created: Schemas['ProviderDTO']) => void;
  onClose: () => void;
}) {
  const { descriptor, onCreated, onClose } = options;
  const { t } = useI18n();
  const plural = usePlural();
  const { toast } = useToast();

  const [apiError, setApiError] = useState<string | null>(null);
  const [configErrors, setConfigErrors] = useState<Record<string, string>>({});
  const [testState, setTestState] = useState<ProviderConnectionTestState | null>(null);

  const defaultValues = useMemo(() => createProviderConfigDefaultValues(descriptor), [descriptor]);

  const createMutation = useCreateProviderMutation({
    onSuccess: (created) => {
      onCreated?.(created);
      toast({
        severity: 'success',
        title: t('providers.toastCreated', { name: created.name }),
        description: plural(created.configured_keys.length, {
          one: t('providers.toastCreatedDescOne', { kind: created.kind }),
          few: t('providers.toastCreatedDescFew', { kind: created.kind }),
          many: t('providers.toastCreatedDescMany', { kind: created.kind }),
          other: t('providers.toastCreatedDescMany', { kind: created.kind }),
        }),
      });
      onClose();
    },
    onError: (msg) => {
      setApiError(msg);
    },
  });

  const form = useForm({
    defaultValues,
    validators: {
      onSubmit: ({ value }) => {
        const parsed = createProviderConfigFormSchema(descriptor).safeParse(value);
        if (parsed.success) {
          setConfigErrors({});
          const clearedFields: Record<string, undefined> = {};
          for (const f of descriptor.fields) {
            clearedFields[`configValues.${f.key}`] = undefined;
          }
          return { form: undefined, fields: clearedFields };
        }

        const fields: Record<string, string> = {};
        const nextConfigErrs: Record<string, string> = {};
        let formMsg: string | undefined;

        for (const issue of parsed.error.issues) {
          const translated = translateProviderFormError(issue.message, t);
          const root = issue.path[0];
          if (root === 'name' && !fields.name) {
            fields.name = translated;
          } else if (root === 'configValues' && typeof issue.path[1] === 'string') {
            const fieldKey = issue.path[1];
            nextConfigErrs[fieldKey] = translated;
            fields[`configValues.${fieldKey}`] = translated;
            const isHiddenAdvanced = descriptor.fields.some((f) => f.key === fieldKey && f.advanced);
            if (isHiddenAdvanced && !formMsg) formMsg = translated;
          } else if (!formMsg) {
            formMsg = translated;
          }
        }
        setConfigErrors(nextConfigErrs);
        return { form: formMsg, fields };
      },
    },
    onSubmit: ({ value }) => {
      setApiError(null);
      setConfigErrors({});
      createMutation.mutate(buildCreateProviderPayload(value, descriptor));
    },
  });

  const configValues = useStore(form.store, (s) => s.values.configValues);
  const nameValue = useStore(form.store, (s) => s.values.name);
  const formValidationError = useStore(form.store, (s) => {
    const first = s.errors[0];
    return typeof first === 'string' && first.length > 0 ? first : null;
  });

  const isDirty = useMemo(() => {
    if (nameValue.trim().length > 0) return true;
    for (const [key, val] of Object.entries(configValues)) {
      if (val.trim() !== (defaultValues.configValues[key] ?? '').trim()) {
        return true;
      }
    }
    return false;
  }, [nameValue, configValues, defaultValues.configValues]);

  const effectiveConfigValues = useMemo(
    () => resolveEffectiveProviderConfig(descriptor, configValues),
    [descriptor, configValues],
  );

  const cloudflareZones = useCloudflareZones({
    enabled: descriptor.kind === 'cloudflare',
    apiToken: effectiveConfigValues.api_token ?? '',
    baseUrl: effectiveConfigValues.base_url ?? '',
  });

  const testMutation = useTestProviderConfigMutation({
    onSuccess: (result) => {
      setTestState(toConnectionTestState(result));
      if (
        result.ok &&
        descriptor.kind === 'cloudflare' &&
        cloudflareZones &&
        (!cloudflareZones.loaded || cloudflareZones.error)
      ) {
        cloudflareZones.onLoadZones();
      }
    },
    onError: (message) => {
      setTestState({ ok: false, detail: message });
    },
  });

  const setConfigFieldValue = (key: string, val: string) => {
    form.setFieldValue('configValues', (prev) => ({ ...prev, [key]: val }));
    const metaKey = `configValues.${key}` as never;
    if (form.getFieldMeta(metaKey)) {
      form.setFieldMeta(metaKey, (prev) => ({
        ...prev,
        errorMap: { ...prev.errorMap, onSubmit: undefined },
      }));
    }
    setApiError(null);
    setTestState(null);
    setConfigErrors((prev) => {
      if (!(key in prev)) return prev;
      const next = { ...prev };
      delete next[key];
      return next;
    });
  };

  const handleTestConnection = () => {
    const rawErrors = validateProviderConfigFields(descriptor, effectiveConfigValues);
    const translated = translateConfigFieldErrors(rawErrors, t);
    const firstKey = Object.keys(translated)[0];
    if (firstKey) {
      setConfigErrors(translated);
      const isHiddenAdvanced = descriptor.fields.some((f) => f.key === firstKey && f.advanced);
      if (isHiddenAdvanced) {
        setApiError(translated[firstKey]!);
      }
      return;
    }

    setApiError(null);
    setConfigErrors({});
    setTestState(null);
    testMutation.mutate(
      buildTestProviderPayload({
        kind: descriptor.kind,
        descriptor,
        configValues: effectiveConfigValues,
      }),
    );
  };

  return {
    form,
    effectiveConfigValues,
    cloudflareZones,
    configErrors,
    formError: apiError ?? formValidationError,
    testState,
    isTesting: testMutation.isPending,
    isPending: createMutation.isPending,
    isDirty,
    clearApiError: () => setApiError(null),
    setConfigFieldValue,
    handleTestConnection,
    handleSubmit: () => {
      void form.handleSubmit();
    },
  };
}
