import { useMemo, useState } from 'react';
import { useForm, useStore } from '@tanstack/react-form';
import type { Schemas } from '@/api/types';
import { useToast } from '@/common/ui';
import { useI18n, usePlural } from '@/i18n';
import {
  buildPatchProviderPayload,
  buildTestProviderPayload,
  createEditProviderDefaultValues,
  createEditProviderFormSchema,
  hasProviderConfigChanges,
  resolveEffectiveProviderConfig,
  validateProviderConfigFields,
} from '../model/provider.schema';
import { isProviderBaseUrlChanged, toConnectionTestState } from '../model/providerHelpers';
import type { ProviderConnectionTestState } from '../model/providerHelpers';
import { useCloudflareZones } from './useCloudflareZones';
import { translateConfigFieldErrors, translateProviderFormError } from './useCreateProviderConfigForm';
import { useTestProviderConfigMutation, useUpdateProviderMutation } from './useProviderMutations';

export function useEditProviderForm(options: {
  provider: Schemas['ProviderDTO'];
  descriptor: Schemas['ProviderDescriptorDTO'] | undefined;
  onUpdated?: (updated: Schemas['ProviderDTO']) => void;
  onConnectionTested?: (providerId: number, state: ProviderConnectionTestState, persisted: boolean) => void;
  onClose: () => void;
}) {
  const { provider, descriptor, onUpdated, onConnectionTested, onClose } = options;
  const { t } = useI18n();
  const plural = usePlural();
  const { toast } = useToast();

  const [apiError, setApiError] = useState<string | null>(null);
  const [configErrors, setConfigErrors] = useState<Record<string, string>>({});
  const [testState, setTestState] = useState<ProviderConnectionTestState | null>(null);

  const defaultValues = useMemo(
    () => createEditProviderDefaultValues(provider, descriptor),
    [provider, descriptor],
  );

  const updateMutation = useUpdateProviderMutation({
    onSuccess: (updated) => {
      onUpdated?.(updated);
      toast({
        severity: 'success',
        title: t('providers.toastUpdated', { name: updated.name }),
        description: plural(updated.configured_keys.length, {
          one: t('providers.toastUpdatedDescOne', { kind: updated.kind }),
          few: t('providers.toastUpdatedDescFew', { kind: updated.kind }),
          many: t('providers.toastUpdatedDescMany', { kind: updated.kind }),
          other: t('providers.toastUpdatedDescMany', { kind: updated.kind }),
        }),
      });
      onClose();
    },
    onError: (message) => {
      setApiError(message);
    },
  });

  const form = useForm({
    defaultValues,
    validators: {
      onSubmit: ({ value }) => {
        const parsed = createEditProviderFormSchema(
          descriptor,
          provider.configured_keys,
          provider.public_config,
        ).safeParse(value);
        if (parsed.success) {
          setConfigErrors({});
          const clearedFields: Record<string, undefined> = {};
          for (const f of descriptor?.fields ?? []) {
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
            const isHiddenAdvanced = descriptor?.fields.some((f) => f.key === fieldKey && f.advanced);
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
      updateMutation.mutate({
        id: provider.id,
        body: buildPatchProviderPayload(value, provider, descriptor),
      });
    },
  });

  const configValues = useStore(form.store, (s) => s.values.configValues);
  const nameValue = useStore(form.store, (s) => s.values.name);
  const formValidationError = useStore(form.store, (s) => {
    const first = s.errors[0];
    return typeof first === 'string' && first.length > 0 ? first : null;
  });

  const hasConfigChanges = useMemo(
    () => hasProviderConfigChanges({ name: nameValue, configValues }, provider, descriptor),
    [nameValue, configValues, provider, descriptor],
  );
  const isDirty = nameValue.trim() !== provider.name || hasConfigChanges;

  const effectiveConfigValues = useMemo(
    () => ({
      ...defaultValues.configValues,
      ...resolveEffectiveProviderConfig(descriptor, configValues),
      ...configValues,
    }),
    [defaultValues.configValues, descriptor, configValues],
  );

  const baseUrlChanged = useMemo(
    () => isProviderBaseUrlChanged(descriptor, provider.public_config, effectiveConfigValues),
    [descriptor, provider.public_config, effectiveConfigValues],
  );

  const cloudflareZones = useCloudflareZones({
    enabled: descriptor?.kind === 'cloudflare',
    providerId: provider.id,
    hasStoredToken: provider.configured_keys.includes('api_token') && !baseUrlChanged,
    apiToken: effectiveConfigValues.api_token ?? '',
    baseUrl: effectiveConfigValues.base_url ?? '',
    existingBaseUrl: provider.public_config?.base_url ?? '',
  });

  const testMutation = useTestProviderConfigMutation({
    onSuccess: (result) => {
      const next = toConnectionTestState(result);
      setTestState(next);
      onConnectionTested?.(provider.id, next, !hasConfigChanges);
      if (
        result.ok &&
        provider.kind === 'cloudflare' &&
        cloudflareZones &&
        (!cloudflareZones.loaded || cloudflareZones.error)
      ) {
        cloudflareZones.onLoadZones();
      }
    },
    onError: (message) => {
      const next: ProviderConnectionTestState = { ok: false, detail: message };
      setTestState(next);
      onConnectionTested?.(provider.id, next, false);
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
    const rawErrors = validateProviderConfigFields(descriptor, effectiveConfigValues, {
      configuredKeys: provider.configured_keys,
      preserveConfiguredSecrets: !baseUrlChanged,
      forceRequireSecrets: baseUrlChanged,
    });
    const translated = translateConfigFieldErrors(rawErrors, t);
    const firstKey = Object.keys(translated)[0];
    if (firstKey) {
      setConfigErrors(translated);
      const isHiddenAdvanced = descriptor?.fields.some((f) => f.key === firstKey && f.advanced);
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
        kind: provider.kind,
        descriptor,
        configValues: effectiveConfigValues,
        providerId: provider.id,
        existingPublicConfig: provider.public_config,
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
    isPending: updateMutation.isPending,
    isDirty,
    baseUrlChanged,
    clearApiError: () => setApiError(null),
    setConfigFieldValue,
    handleTestConnection,
    handleSubmit: () => {
      void form.handleSubmit();
    },
  };
}
